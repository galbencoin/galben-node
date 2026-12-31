//go:build testnet

// Stake deposits supplied to the block builder, and options of the opening.

package node

import (
	"context"
	"encoding/binary"
	"errors"
	"slices"
	"sync/atomic"
	"testing"

	"galben.org/node/internal/block"
	"galben.org/node/internal/bootstrap"
	"galben.org/node/internal/state"
	api "galben.org/node/walletapi"
)

func TestMiningWithStake(t *testing.T) {
	_, _, start := testWithdrawal(t, 0)
	var now atomic.Uint64
	now.Store(start + 100)
	const activation = 3
	edit := func(r *TestnetRules) { r.StakeActivationHeight = activation }
	n, m := openMiningNode(t, testConfig(t), &now, edit)
	l := n.service.Ledger

	// Mining after the first block needs a peer.
	d := n.Diagnostics()
	c := testConfig(t)
	c.P2P.LocalOnly, c.P2P.ListenAddress = true, "127.0.0.1"
	rules, err := DefaultTestnetRules()
	if err != nil {
		t.Fatal(err)
	}
	edit(&rules)
	peer, err := OpenWithOptions(context.Background(), c, Options{Clock: now.Load, Consensus: &TestnetConsensus{BaseDifficulty: 2, DifficultyGrowthInterval: 100}, Rules: &rules, Bootstrap: []string{d.ListenAddresses[0] + "/p2p/" + d.PeerID}})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()

	// Fund the account that supplies the stake.
	key := api.Key([api.SeedSize]byte{7})
	backend, err := n.WalletBackend()
	if err != nil {
		t.Fatal(err)
	}
	net, err := bootstrap.TestnetNetwork()
	if err != nil {
		t.Fatal(err)
	}
	var genesis block.Block
	if err := genesis.UnmarshalBinary(bootstrap.TestnetGenesis()); err != nil {
		t.Fatal(err)
	}
	ctx := api.Context{ChainID: net.ChainID}
	one, _ := api.Parse("1")
	for i := range 6 {
		source, _ := ctx.Hash(genesis.Body[i])
		tx, err := api.Withdrawal(start+uint64(i), 20, source, api.Recipient{RecipientAddress: api.AddressOf(key.PublicKey()), Amount: one})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := api.Marshal(tx)
		if err := backend.Submit(raw); err != nil {
			t.Fatal(err)
		}
	}
	sign := func(r StakeRequirement) SignedStake {
		t.Helper()
		fee, _ := api.Parse("0.00001")
		tx, err := api.Deposit(key.PublicKey(), r.Amount, fee)
		if err != nil {
			t.Fatal(err)
		}
		ctx := api.Context{ChainID: r.Network.ChainID, PreviousBlockHash: r.Parent, PublicKey: r.Producer}
		if err := ctx.Sign(tx, key); err != nil {
			t.Fatal(err)
		}
		raw, err := api.Marshal(tx)
		if err != nil {
			t.Fatal(err)
		}
		return SignedStake{r.Parent, raw}
	}
	five, _ := api.Parse("5")
	var previous []SignedStake
	for height := uint64(1); height <= activation+2; height++ {
		waitUntil(t, "ready to mine", m.Ready)
		r, err := m.Stake()
		if err != nil || r.Height != height || r.Parent != l.View().Tip() || r.Producer != m.signer.PublicKey() || r.Network.ChainID != net.ChainID || r.Maximum != five {
			t.Fatal("wrong requirement", r.Height, r.Amount, r.Maximum, err)
		}
		var stakes []SignedStake
		if height < activation {
			if r.Amount != (api.Amount{}) {
				t.Fatal("stake required too early", height)
			}
		} else {
			if r.Amount != five {
				t.Fatal("wrong amount", r.Amount)
			}
			if _, err := m.Build(); !errors.Is(err, state.ErrStake) {
				t.Fatal("block without stake", err)
			}
			// The deposit of another parent is not a defect of the candidate.
			if len(previous) != 0 {
				_, err := m.Build(previous...)
				if cause, normal := MiningBuildCause(err); cause != "parent_changed" || !normal {
					t.Fatal(err, cause)
				}
			}
			stakes = []SignedStake{sign(r)}
			previous = stakes
		}
		job, err := m.Build(stakes...)
		if err != nil {
			t.Fatal(height, err)
		}
		challenge := job.Challenge()
		if got := job.Complete(miningNonce(t, challenge, true)); got.Status != MiningPendingActivation {
			t.Fatal(height, got)
		}
		now.Store(binary.BigEndian.Uint64(challenge[81:89]))
		waitUntil(t, "activation", func() bool { return l.Process() == nil && l.View().Height() == height })
		waitUntil(t, "peer", func() bool { return peer.Diagnostics().Height == height })
	}
	if _, err := m.Build(SignedStake{Raw: []byte("invalid")}); err == nil {
		t.Fatal("invalid deposit accepted")
	}
	if p := peer.Diagnostics(); p.PeerCounts != (PeerCounts{Connected: 1, Outbound: 1}) || p.Peers[0].Direction != "Outbound" {
		t.Fatal(p.PeerCounts, p.Peers)
	}
	waitUntil(t, "synchronized", func() bool { p := peer.Diagnostics().Progress; return p.Percent != nil && *p.Percent == 100 })
}

func TestOpenProgress(t *testing.T) {
	c := testConfig(t)
	var stages []string
	report := func(stage string, _, _ uint64) { stages = append(stages, stage) }
	for _, want := range [][]string{
		{StageOpeningStorage, StageStartingNetwork},
		{StageOpeningStorage, StageRestoringState, StageStartingNetwork},
		{StageOpeningStorage, StageRestoringState, StageRebuildingIndexes, StageStartingNetwork},
	} {
		stages = nil
		c.TxIndex = len(want) == 4
		n, err := OpenWithOptions(context.Background(), c, Options{Clock: func() uint64 { return 1 }, Progress: report})
		if err != nil {
			t.Fatal(err)
		}
		if err := n.Close(); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(stages, want) {
			t.Fatal(stages, want)
		}
	}
	// Stop while the storage opens. The next opening must work.
	ctx, cancel := context.WithCancel(context.Background())
	if _, err := OpenWithOptions(ctx, c, Options{Progress: func(stage string, _, _ uint64) {
		if stage == StageRestoringState {
			cancel()
		}
	}}); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled opening", err)
	}
	openTestNode(t, context.Background(), c)
}
