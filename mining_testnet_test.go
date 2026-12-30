//go:build testnet

// Mining on an isolated test network.

package node

import (
	"bytes"
	"context"
	"crypto/sha3"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"galben.org/node/internal/block"
	"galben.org/node/internal/bootstrap"
	"galben.org/node/internal/identity"
	"galben.org/node/internal/state"
	api "galben.org/node/walletapi"
)

func miningNonce(t *testing.T, challenge [2925]byte, valid bool) [16]byte {
	t.Helper()
	var nonce [16]byte
	for i := uint64(0); i < 100000; i++ {
		binary.BigEndian.PutUint64(nonce[8:], i)
		hash := sha3.Sum512(append(challenge[:], nonce[:]...))
		if (bytes.Compare(hash[:], challenge[2861:]) < 0) == valid {
			return nonce
		}
	}
	t.Fatal("no fixture nonce found")
	return nonce
}

func TestIsolatedMiningGenesis(t *testing.T) {
	var genesis block.Block
	if err := genesis.UnmarshalBinary(bootstrap.TestnetGenesis()); err != nil {
		t.Fatal(err)
	}
	var now atomic.Uint64
	now.Store(genesis.Header.ActivationTimestamp)
	c := testConfig(t)
	c.P2P.LocalOnly = true
	c.P2P.ListenAddress = "127.0.0.1"
	rules, err := DefaultTestnetRules()
	if err != nil {
		t.Fatal(err)
	}
	rules.MinimumBlockInterval = 10
	params := TestnetConsensus{BaseDifficulty: 2, DifficultyGrowthInterval: 100}
	n, err := OpenWithRules(context.Background(), c, now.Load, nil, nil, false, &params, &rules)
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()
	if _, err := os.Stat(filepath.Join(c.DataDir, "testnet", "mining.seed")); !os.IsNotExist(err) {
		t.Fatal("non-mining node created a block signer", err)
	}
	payout, err := identity.EncodeAddress(identity.Address{42})
	if err != nil {
		t.Fatal(err)
	}
	m, err := n.OpenMining(payout, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.OpenMining(payout, true); err == nil {
		t.Fatal("multiple mining owners")
	}
	deadline := time.Now().Add(5 * time.Second)
	for !m.Ready() {
		if time.Now().After(deadline) {
			t.Fatal("isolated genesis not ready", n.Diagnostics())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if n.service.MiningReady(false) {
		t.Fatal("offline mining allowed without opt-in")
	}
	job, err := m.Build()
	if err != nil {
		t.Fatal(err)
	}
	invalid := miningNonce(t, job.Challenge(), false)
	if got := job.Complete(invalid); got.Status != MiningInvalidSolution {
		t.Fatal(got)
	}
	if got := job.Complete(invalid); got.Status != MiningStale {
		t.Fatal("duplicate nonce accepted", got)
	}
	job, err = m.Build()
	if err != nil {
		t.Fatal(err)
	}
	challenge := job.Challenge()
	now.Store(binary.BigEndian.Uint64(challenge[81:89]))
	if !job.Refresh() || job.Complete(miningNonce(t, challenge, true)).Status != MiningStale {
		t.Fatal("expired job accepted")
	}
	job, err = m.Build()
	if err != nil {
		t.Fatal(err)
	}
	challenge = job.Challenge()
	got := job.Complete(miningNonce(t, challenge, true))
	if got.Status != MiningPendingActivation || got.BlockID == "" || n.Diagnostics().Height != 0 || m.Ready() {
		t.Fatal("pending candidate mishandled", got, n.Diagnostics())
	}
	now.Store(binary.BigEndian.Uint64(challenge[81:89]))
	// The service may already be processing the candidate concurrently.
	deadline = time.Now().Add(5 * time.Second)
	for n.Diagnostics().Height == 0 {
		if err := n.service.Ledger.Process(); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatal("activation timeout", n.Diagnostics())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if d := n.Diagnostics(); d.Height != 1 || d.Tip != got.BlockID || m.Ready() {
		t.Fatal("activation or isolated height policy failed", d)
	}
}

func openMiningNode(t *testing.T, c Config, now *atomic.Uint64, edit func(*TestnetRules)) (*Node, *Mining) {
	t.Helper()
	c.P2P.LocalOnly = true
	c.P2P.ListenAddress = "127.0.0.1"
	rules, err := DefaultTestnetRules()
	if err != nil {
		t.Fatal(err)
	}
	edit(&rules)
	params := TestnetConsensus{BaseDifficulty: 2, DifficultyGrowthInterval: 100}
	n, err := OpenWithRules(context.Background(), c, now.Load, nil, nil, false, &params, &rules)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { n.Close() })
	payout, err := identity.EncodeAddress(identity.Address{42})
	if err != nil {
		t.Fatal(err)
	}
	m, err := n.OpenMining(payout, true)
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "isolated genesis", m.Ready)
	return n, m
}

func waitUntil(t *testing.T, name string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatal("timeout: ", name)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// testWithdrawal returns a request for one genesis issuance of the testnet.
func testWithdrawal(t *testing.T, issuance int) (raw []byte, id api.ID, now uint64) {
	t.Helper()
	net, err := bootstrap.TestnetNetwork()
	if err != nil {
		t.Fatal(err)
	}
	var genesis block.Block
	if err := genesis.UnmarshalBinary(bootstrap.TestnetGenesis()); err != nil {
		t.Fatal(err)
	}
	ctx := api.Context{ChainID: net.ChainID}
	source, err := ctx.Hash(genesis.Body[issuance])
	if err != nil {
		t.Fatal(err)
	}
	amount, err := api.Parse("0.5")
	if err != nil {
		t.Fatal(err)
	}
	now = genesis.Header.ActivationTimestamp
	tx, err := api.Withdrawal(now, 20, source, api.Recipient{RecipientAddress: identity.Address{5}, Amount: amount})
	if err != nil {
		t.Fatal(err)
	}
	if raw, err = api.Marshal(tx); err != nil {
		t.Fatal(err)
	}
	if id, err = ctx.Hash(tx); err != nil {
		t.Fatal(err)
	}
	return raw, id, now
}

func TestSolutionAfterMempoolChange(t *testing.T) {
	raw, _, start := testWithdrawal(t, 0)
	var now atomic.Uint64
	now.Store(start)
	c := testConfig(t)
	n, m := openMiningNode(t, c, &now, func(r *TestnetRules) { r.MinimumBlockInterval = 300 })
	job, err := m.Build()
	if err != nil {
		t.Fatal(err)
	}
	backend, err := n.WalletBackend()
	if err != nil {
		t.Fatal(err)
	}
	if err := backend.Submit(raw); err != nil {
		t.Fatal(err)
	}
	now.Add(c.MiningRefreshSeconds)
	if !job.Refresh() {
		t.Fatal("template not renewed")
	}
	if got := job.Complete(miningNonce(t, job.Challenge(), true)); got.Status != MiningPendingActivation || got.Cause != "" {
		t.Fatal("valid solution discarded", got)
	}
	if cause := m.WaitReason(); cause != "pending_activation" {
		t.Fatal(cause)
	}
}

func TestMissingStakeCause(t *testing.T) {
	_, _, start := testWithdrawal(t, 0)
	var now atomic.Uint64
	now.Store(start)
	n, m := openMiningNode(t, testConfig(t), &now, func(r *TestnetRules) { r.StakeActivationHeight = 2 })
	job, err := m.Build()
	if err != nil {
		t.Fatal(err)
	}
	challenge := job.Challenge()
	if got := job.Complete(miningNonce(t, challenge, true)); got.Status != MiningPendingActivation {
		t.Fatal(got)
	}
	now.Store(binary.BigEndian.Uint64(challenge[81:89]))
	l := n.service.Ledger
	waitUntil(t, "first block", func() bool { return l.Process() == nil && l.View().Height() == 1 })
	_, err = l.Build(m.signer.PublicKey(), m.reward, nil)
	if cause, normal := MiningBuildCause(err); !errors.Is(err, state.ErrStake) || cause != "invalid_stake" || normal {
		t.Fatal(err, cause, normal)
	}
	// Offline mining ends with the first block.
	_, err = m.Build()
	if cause, normal := MiningBuildCause(err); cause != "waiting_for_sync" || !normal || cause != m.WaitReason() {
		t.Fatal(err, cause, normal)
	}
}

func TestMiningSeedDirectory(t *testing.T) {
	payout, err := identity.EncodeAddress(identity.Address{42})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"relative", "link"} {
		t.Run(name, func(t *testing.T) {
			first, second := t.TempDir(), t.TempDir()
			other := filepath.Join(second, "data", "testnet")
			if err := os.MkdirAll(other, 0700); err != nil {
				t.Fatal(err)
			}
			c := testConfig(t)
			t.Chdir(first)
			c.DataDir = "data"
			link := filepath.Join(first, "link")
			if name == "link" {
				if err := os.Mkdir("data", 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(first, "data"), link); err != nil {
					t.Skip("symlink unavailable", err)
				}
				c.DataDir = link
			}
			n := openTestNode(t, context.Background(), c)
			// Both changes would redirect a path resolved again.
			t.Chdir(second)
			if name == "link" {
				if err := errors.Join(os.Remove(link), os.Symlink(filepath.Join(second, "data"), link)); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := n.OpenMining(payout, false); err != nil {
				t.Fatal(err)
			}
			for _, file := range []string{"node.lock", "mining.seed"} {
				if _, err := os.Stat(filepath.Join(first, "data", "testnet", file)); err != nil {
					t.Fatal(err)
				}
			}
			if files, err := os.ReadDir(other); err != nil || len(files) != 0 {
				t.Fatal("unlocked directory changed", files, err)
			}
		})
	}
}
