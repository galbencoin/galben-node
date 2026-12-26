package node

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"galben.org/node/internal/identity"
	"galben.org/node/internal/ledger"
	"galben.org/node/internal/mining"
	"galben.org/node/internal/poas/pow"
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
	signer, err := miningSigner(n.dataDir)
	if err != nil {
		return nil, err
	}
	n.miningOpened = true
	return &Mining{node: n, signer: signer, reward: reward, allowOffline: allowOffline}, nil
}

func miningSigner(dir string) (*identity.PrivateKey, error) {
	path := filepath.Join(dir, "mining.seed")
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		var seed [identity.SeedSize]byte
		defer clear(seed[:])
		if _, err := rand.Read(seed[:]); err != nil {
			return nil, err
		}
		f, err := os.CreateTemp(dir, ".mining.seed-*")
		if err != nil {
			return nil, err
		}
		defer os.Remove(f.Name())
		_, writeErr := f.Write(seed[:])
		if err = errors.Join(writeErr, f.Sync(), f.Close()); err != nil {
			return nil, err
		}
		if err = os.Link(f.Name(), path); err != nil {
			return nil, err
		}
		if err := os.Remove(f.Name()); err != nil {
			return nil, err
		}
		if runtime.GOOS != "windows" {
			d, err := os.Open(dir)
			if err != nil {
				return nil, err
			}
			if err := errors.Join(d.Sync(), d.Close()); err != nil {
				return nil, err
			}
		}
		return identity.NewKeyFromSeed(seed), nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() != identity.SeedSize ||
		runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("invalid mining seed file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, errors.New("invalid mining seed file")
	}
	var seed [identity.SeedSize]byte
	defer clear(seed[:])
	if _, err := io.ReadFull(f, seed[:]); err != nil {
		return nil, err
	}
	var extra [1]byte
	if _, err := f.Read(extra[:]); err != io.EOF {
		return nil, errors.New("invalid mining seed file")
	}
	return identity.NewKeyFromSeed(seed), nil
}

func (m *Mining) Ready() bool {
	return m.node.service.MiningReady(m.allowOffline)
}

// MiningJob is opaque; only the public fixed-size challenge leaves Go.
type MiningJob struct {
	owner *Mining
	job   *mining.Job
	mu    sync.Mutex
	used  bool
}

func (m *Mining) Build() (*MiningJob, error) {
	if !m.Ready() {
		return nil, errors.New("mining is not ready")
	}
	j, err := m.node.service.Ledger.Build(m.signer.PublicKey(), m.reward, nil)
	if err != nil {
		return nil, err
	}
	return &MiningJob{owner: m, job: j}, nil
}

func (j *MiningJob) Challenge() [2925]byte { return j.job.Challenge() }

func (j *MiningJob) Refresh() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.used || !j.owner.Ready() || j.owner.node.service.Ledger.Refresh(j.job)
}

type MiningStatus string

const (
	MiningStale             MiningStatus = "Stale"
	MiningRejected          MiningStatus = "Rejected"
	MiningInvalidSolution   MiningStatus = "InvalidSolution"
	MiningPendingActivation MiningStatus = "PendingActivation"
	MiningValid             MiningStatus = "Valid"
)

type MiningResult struct {
	Status     MiningStatus
	BlockID    string
	RelayError error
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
	if !j.owner.Ready() || s.Ledger.Refresh(j.job) {
		return MiningResult{Status: MiningStale}
	}
	raw, result := s.Ledger.CompleteFresh(j.job, mining.Nonce(nonce), j.owner.signer)
	if errors.Is(result.Err, ledger.ErrStaleMiningJob) {
		return MiningResult{Status: MiningStale}
	}
	if errors.Is(result.Err, pow.ErrTarget) {
		return MiningResult{Status: MiningInvalidSolution}
	}
	if result.Err != nil || len(raw) < 64 {
		return MiningResult{Status: MiningRejected}
	}
	var status MiningStatus
	switch result.Status {
	case validation.PendingActivation:
		status = MiningPendingActivation
	case validation.Valid:
		status = MiningValid
	default:
		return MiningResult{Status: MiningRejected}
	}
	id := [64]byte(raw[:64])
	return MiningResult{Status: status, BlockID: hex.EncodeToString(id[:]), RelayError: s.BroadcastBlock(id)}
}
