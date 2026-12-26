//go:build testnet

package node

import (
	"bytes"
	"context"
	"crypto/sha3"
	"encoding/binary"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"galben.org/node/internal/block"
	"galben.org/node/internal/bootstrap"
	"galben.org/node/internal/identity"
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
