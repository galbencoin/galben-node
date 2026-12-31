//go:build testnet

// Experimental difficulty: limits, mining and restart.

package node

import (
	"bytes"
	"context"
	"crypto/sha3"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"galben.org/node/internal/block"
	"galben.org/node/internal/bootstrap"
	"galben.org/node/internal/identity"
	"galben.org/node/internal/networks"
	"galben.org/node/internal/poas/pow"
)

func TestConsensusBounds(t *testing.T) {
	defaults, err := DefaultTestnetConsensus()
	if err != nil || defaults != (TestnetConsensus{10, 105120}) {
		t.Fatal(defaults, err)
	}
	for _, p := range []TestnetConsensus{defaults, {2, 1}, {math.MaxUint64, math.MaxUint64}} {
		if err := p.Validate(); err != nil {
			t.Fatal(p, err)
		}
	}
	c := testConfig(t)
	c.DataDir = filepath.Join(c.DataDir, "not-created")
	for _, p := range []TestnetConsensus{{}, {0, 1}, {1, 1}, {2, 0}} {
		if err := p.Validate(); err == nil {
			t.Fatal("invalid difficulty accepted", p)
		}
		n, err := OpenWithConsensus(context.Background(), c, nil, nil, nil, false, &p)
		if err == nil {
			n.Close()
			t.Fatal("invalid difficulty opened", p)
		}
		if _, err := os.Stat(c.DataDir); !os.IsNotExist(err) {
			t.Fatal("invalid difficulty created data", err)
		}
	}
}

func TestConsensusBuildValidateRestart(t *testing.T) {
	var genesis block.Block
	if err := genesis.UnmarshalBinary(bootstrap.TestnetGenesis()); err != nil {
		t.Fatal(err)
	}
	var now atomic.Uint64
	now.Store(genesis.Header.ActivationTimestamp)
	c := testConfig(t)
	c.P2P.LocalOnly = true
	c.P2P.ListenAddress = "127.0.0.1"
	open := func(c Config, p *TestnetConsensus) *Node {
		t.Helper()
		n, err := OpenWithConsensus(context.Background(), c, now.Load, nil, nil, false, p)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := n.Close(); err != nil {
				t.Error(err)
			}
		})
		d := n.Diagnostics()
		if d.ChainID != networks.TestnetChainID || d.Genesis != networks.TestnetGenesisBlockHash {
			t.Fatal("network identity changed", d)
		}
		return n
	}
	params := TestnetConsensus{2, 1}
	n := open(c, &params)
	params.BaseDifficulty = 3
	l := n.service.Ledger
	key, err := identity.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	job, err := l.Build(key.PublicKey(), identity.Address{12}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// At height one with no fees, 2 * (1 + log2(1 + 1/1)) = 4.
	challenge := job.Challenge()
	want := [block.TargetSize]byte{0x40}
	if !bytes.Equal(challenge[len(challenge)-len(want):], want[:]) {
		t.Fatal("unexpected target for the first block")
	}
	var nonce [block.NonceSize]byte
	for i := uint64(0); ; i++ {
		if i == 1024 {
			t.Fatal("no test nonce found")
		}
		binary.BigEndian.PutUint64(nonce[8:], i)
		hash := sha3.Sum512(append(challenge[:], nonce[:]...))
		if bytes.Compare(hash[:], want[:]) < 0 {
			break
		}
	}
	raw, result := l.CompleteFresh(job, nonce, key)
	if result.Err != nil || len(raw) == 0 {
		t.Fatal("custom target rejected", result)
	}
	now.Add(block.MinimumBlockInterval)
	if err := l.Process(); err != nil {
		t.Fatal(err)
	}
	before := n.Diagnostics()
	if before.Height != 1 || before.Tip == before.Genesis {
		t.Fatal("block not activated", before)
	}
	if err := n.Close(); err != nil {
		t.Fatal(err)
	}
	params.BaseDifficulty = 2
	c.P2P.Port = freePort(t)
	reopened := open(c, &params)
	after := reopened.Diagnostics()
	if after.Height != 1 || after.Tip != before.Tip || after.PeerID != before.PeerID || TestnetConsensus(reopened.service.Ledger.View().Config().Consensus) != params {
		t.Fatal("restart changed chain, identity or parameters", after)
	}
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}
	c.DataDir = t.TempDir()
	c.P2P.Port = freePort(t)
	standard := open(c, nil)
	if TestnetConsensus(standard.service.Ledger.View().Config().Consensus) != (TestnetConsensus{10, 105120}) {
		t.Fatal("custom consensus leaked into defaults")
	}
	if r := standard.service.Ledger.Submit(raw); !errors.Is(r.Err, pow.ErrTarget) {
		t.Fatal("expected default validation to reject the custom target", r)
	}
}
