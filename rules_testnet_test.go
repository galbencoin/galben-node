//go:build testnet

// Two nodes in one process with different rules.

package node

import (
	"context"
	"testing"
	"time"

	"galben.org/node/internal/networks"
)

func TestIsolatedTestnetRules(t *testing.T) {
	r, err := DefaultTestnetRules()
	if err != nil {
		t.Fatal(err)
	}
	r.MinimumBlockInterval, r.ASRWindow = 7, 1
	r.StakeActivationHeight, r.StakeLockBlocks = 2, 4
	r.BlockReconstructionTimeoutSeconds = 3
	r.MaxBlockSize, r.MaxTransactionsPerBlock, r.MaxRecipientsPerTransaction = 32768, 3, 2
	want := r
	open := func(rules *TestnetRules) *Node {
		t.Helper()
		c := testConfig(t)
		c.P2P.LocalOnly = true
		c.P2P.ListenAddress = "127.0.0.1"
		n, err := OpenWithRules(context.Background(), c, nil, nil, nil, false, nil, rules)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := n.Close(); err != nil {
				t.Error(err)
			}
		})
		d := n.Diagnostics()
		if d.ChainID != networks.TestnetChainID || d.Genesis != networks.TestnetGenesisBlockHash || d.Tip != d.Genesis {
			t.Fatal("network identity changed", d)
		}
		return n
	}
	a := open(&r)
	r.ASRWindow = 99
	b := open(nil)
	if BlockRules(a.service.Ledger.View().Config().Rules) != want.BlockRules || a.service.Ledger.ReconstructionTimeout() != 3*time.Second {
		t.Fatal("custom rules changed")
	}
	if BlockRules(b.service.Ledger.View().Config().Rules) != (BlockRules{}) || b.service.Ledger.ReconstructionTimeout() != 30*time.Second {
		t.Fatal("rules leaked to a different node")
	}
}
