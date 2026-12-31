package node

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"galben.org/node/internal/block"
	"galben.org/node/internal/identity"
	"galben.org/node/internal/ledger"
	"galben.org/node/internal/mining"
	"galben.org/node/internal/poas/pow"
	"galben.org/node/internal/protocol"
	"galben.org/node/internal/state"
	"galben.org/node/internal/storage/blockfile"
	"galben.org/node/internal/storage/disk"
	"galben.org/node/internal/storage/files"
	"galben.org/node/internal/validation"
)

// ValidateMiningAddress checks the canonical payout address without opening data.
func ValidateMiningAddress(address string) error {
	_, err := identity.DecodeAddress(address)
	return err
}

// Mining owns a dedicated block signer, never the P2P identity or a wallet key.
type Mining struct {
	node         *Node
	signer       *identity.PrivateKey
	reward       identity.Address
	allowOffline bool
}

// OpenMining is an explicit permission to load or create the local block
// signing seed. The node directory remains exclusively locked by this node.
func (n *Node) OpenMining(address string, allowOffline bool) (*Mining, error) {
	reward, err := identity.DecodeAddress(address)
	if err != nil {
		return nil, err
	}
	if allowOffline && (CompiledNetwork() != "testnet" || !n.localOnly) {
		return nil, errors.New("offline genesis mining requires isolated testnet")
	}
	n.miningMu.Lock()
	defer n.miningMu.Unlock()
	if n.closing || n.miningOpened {
		return nil, errors.New("mining signer unavailable")
	}
	_, missing := os.Lstat(filepath.Join(n.dataDir, "mining.seed"))
	signer, err := miningSigner(n.dataDir)
	if err != nil {
		return nil, err
	}
	n.logger.Info("[node] Block signer ready", "created", errors.Is(missing, os.ErrNotExist), "allow_offline", allowOffline)
	n.miningOpened = true
	return &Mining{node: n, signer: signer, reward: reward, allowOffline: allowOffline}, nil
}

// miningSigner loads the signing seed of a data directory, or creates it on
// first use.
func miningSigner(dir string) (*identity.PrivateKey, error) {
	path := filepath.Join(dir, "mining.seed")
	seed, _, err := files.ReadPrivate(path, identity.SeedSize, identity.SeedSize)
	if errors.Is(err, os.ErrNotExist) {
		seed = make([]byte, identity.SeedSize)
		if _, err = rand.Read(seed); err == nil {
			// The new file must be durable before using the key. This never
			// replaces an existing seed.
			_, err = files.Publish(path, ".mining.seed-", seed, false)
		}
	}
	defer clear(seed)
	if err != nil {
		return nil, fmt.Errorf("mining seed file: %w", err)
	}
	return identity.NewKeyFromSeed([identity.SeedSize]byte(seed)), nil
}

// Ready reports whether a job can be built or completed now.
func (m *Mining) Ready() bool {
	return m.node.service.MiningReady(m.allowOffline)
}

// WaitReason reports a stable readiness category, without changing the
// service's eligibility policy. Readiness is a snapshot and can change.
func (m *Mining) WaitReason() string {
	if m.Ready() {
		return ""
	}
	if m.node.service.Ledger.HasPendingActivation() {
		return "pending_activation"
	}
	if m.node.service.MaintenanceError() != nil {
		return "node_maintenance"
	}
	return "waiting_for_sync"
}

// miningNotReadyError reports that the node stopped being ready before the
// job was built.
type miningNotReadyError struct{ cause string }

func (e miningNotReadyError) Error() string { return "mining is not ready" }

// MiningBuildCause classifies only known errors and never exposes underlying
// candidate or storage diagnostics. The boolean identifies a readiness race.
func MiningBuildCause(err error) (string, bool) {
	var waiting miningNotReadyError
	switch {
	case errors.As(err, &waiting):
		return waiting.cause, true
	case errors.Is(err, protocol.ErrBeforeParent):
		return "before_parent_activation", false
	case errors.Is(err, protocol.ErrTimeOverflow), errors.Is(err, protocol.ErrInvalidInterval):
		return "candidate_time", false
	case errors.Is(err, state.ErrContext), errors.Is(err, state.ErrParent):
		return "candidate_context", false
	case errors.Is(err, state.ErrStake):
		return "invalid_stake", false
	case errors.Is(err, state.ErrReward):
		return "invalid_rewards", false
	case errors.Is(err, block.ErrFormat):
		// Body validation precedes CheckStake; format errors are ambiguous.
		return "candidate_format", false
	case errors.Is(err, disk.ErrClosed):
		return "ledger_closed", false
	default:
		return "candidate_build_failed", false
	}
}

// MiningJob is opaque; only the public fixed-size challenge leaves Go.
type MiningJob struct {
	owner *Mining
	job   *mining.Job
	mu    sync.Mutex
	used  bool
}

// Build creates a job for the next block. It does not supply stake deposits.
func (m *Mining) Build() (*MiningJob, error) {
	if cause := m.WaitReason(); cause != "" {
		return nil, miningNotReadyError{cause}
	}
	j, err := m.node.service.Ledger.Build(m.signer.PublicKey(), m.reward, nil)
	if err != nil {
		return nil, err
	}
	return &MiningJob{owner: m, job: j}, nil
}

// Challenge returns the header bytes that precede the nonce.
func (j *MiningJob) Challenge() [2925]byte { return j.job.Challenge() }

// Refresh reports whether the worker needs a new job.
func (j *MiningJob) Refresh() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.used || !j.owner.Ready() || j.owner.node.service.Ledger.Refresh(j.job)
}

// MiningStatus is the result of a completed job.
type MiningStatus string

// Possible results. Only the last two are blocks accepted by the ledger.
const (
	MiningStale             MiningStatus = "Stale"
	MiningRejected          MiningStatus = "Rejected"
	MiningInvalidSolution   MiningStatus = "InvalidSolution"
	MiningPendingActivation MiningStatus = "PendingActivation"
	MiningValid             MiningStatus = "Valid"
)

// MiningResult reports the local decision. Cause is a stable category that is
// safe to log. It is set only when Status is MiningRejected.
type MiningResult struct {
	Status     MiningStatus
	BlockID    string
	Cause      string
	RelayError error
}

// miningFailure classifies a candidate that the ledger did not accept.
func miningFailure(r validation.Result) MiningResult {
	switch {
	case errors.Is(r.Err, ledger.ErrStaleMiningJob), errors.Is(r.Err, state.ErrParent):
		// Another block can activate while this one is being signed.
		return MiningResult{Status: MiningStale}
	case errors.Is(r.Err, pow.ErrTarget):
		return MiningResult{Status: MiningInvalidSolution}
	case errors.Is(r.Err, disk.ErrClosed):
		return MiningResult{Status: MiningRejected, Cause: "ledger_closed"}
	case errors.Is(r.Err, disk.ErrUncertain):
		return MiningResult{Status: MiningRejected, Cause: "storage_uncertain"}
	case errors.Is(r.Err, validation.ErrCapacity), errors.Is(r.Err, disk.ErrLocalCapacity), errors.Is(r.Err, blockfile.ErrSpace):
		return MiningResult{Status: MiningRejected, Cause: "resources"}
	default:
		return MiningResult{Status: MiningRejected, Cause: "candidate_rejected"}
	}
}

// Complete consumes a job once. A locally validated pending candidate may be
// relayed before activation, exactly as Service.BroadcastBlock permits.
func (j *MiningJob) Complete(nonce [16]byte) MiningResult {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.used {
		return MiningResult{Status: MiningStale}
	}
	j.used = true
	s := j.owner.node.service
	// The node may have lost its synchronization while the worker was
	// searching.
	if !j.owner.Ready() {
		return MiningResult{Status: MiningStale}
	}
	raw, result := s.Ledger.CompleteFresh(j.job, mining.Nonce(nonce), j.owner.signer)
	if result.Err != nil || len(raw) < 64 {
		j.owner.node.logger.Debug("[node] Mined block not accepted", "status", result.Status.String(), "cause", ledger.Cause(result.Err))
		return miningFailure(result)
	}
	var status MiningStatus
	switch result.Status {
	case validation.PendingActivation:
		status = MiningPendingActivation
	case validation.Valid:
		status = MiningValid
	default:
		return miningFailure(result)
	}
	// The frame starts with the block hash.
	id := [64]byte(raw[:64])
	return MiningResult{Status: status, BlockID: hex.EncodeToString(id[:]), RelayError: s.BroadcastBlock(id)}
}
