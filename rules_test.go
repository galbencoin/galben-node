// Public API of the experimental rules in both profiles.

package node

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"galben.org/node/internal/block"
)

func TestTestnetRulesAPI(t *testing.T) {
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.DataDir = filepath.Join(t.TempDir(), "not-created")
	reject := func(r TestnetRules) {
		t.Helper()
		if r.Validate() == nil {
			t.Fatal("invalid rules accepted", r)
		}
		n, err := OpenWithRules(context.Background(), cfg, nil, nil, nil, false, nil, &r)
		if err == nil {
			n.Close()
			t.Fatal("opened with invalid rules", r)
		}
		if _, err := os.Stat(cfg.DataDir); !os.IsNotExist(err) {
			t.Fatal("unexpected data directory", err)
		}
	}
	defaults, err := DefaultTestnetRules()
	if CompiledNetwork() != "testnet" {
		if err == nil {
			t.Fatal("mainnet provided experimental defaults")
		}
		reject(TestnetRules{BlockRules: BlockRules(block.DefaultRules()), BlockReconstructionTimeoutSeconds: 30})
		return
	}
	if err != nil || defaults.BlockRules != BlockRules(block.DefaultRules()) || defaults.BlockReconstructionTimeoutSeconds != 30 {
		t.Fatal(defaults, err)
	}
	for _, change := range []func(*TestnetRules){
		func(r *TestnetRules) { r.MinimumBlockInterval = 0 },
		func(r *TestnetRules) { r.ASRWindow = 0 },
		func(r *TestnetRules) { r.ASRWindow++ },
		func(r *TestnetRules) { r.StakeActivationHeight = 1 },
		func(r *TestnetRules) { r.StakeActivationHeight = math.MaxUint64 },
		func(r *TestnetRules) { r.StakeLockBlocks = 0 },
		func(r *TestnetRules) { r.StakeLockBlocks = math.MaxUint64 },
		func(r *TestnetRules) { r.BlockReconstructionTimeoutSeconds = 0 },
		func(r *TestnetRules) { r.BlockReconstructionTimeoutSeconds = math.MaxInt64/uint64(time.Second) + 1 },
		func(r *TestnetRules) { r.MaxBlockSize = block.MinOrdinaryBlockSize },
		func(r *TestnetRules) { r.MaxBlockSize++ },
		func(r *TestnetRules) { r.MaxTransactionsPerBlock = 2 },
		func(r *TestnetRules) { r.MaxTransactionsPerBlock++ },
		func(r *TestnetRules) { r.MaxRecipientsPerTransaction = 1 },
		func(r *TestnetRules) { r.MaxRecipientsPerTransaction++ },
	} {
		r := defaults
		change(&r)
		reject(r)
	}
}
