//go:build !testnet

// Calibrated difficulty of the production network.

package networks

import (
	"testing"

	"galben.org/node/internal/block"
	"galben.org/node/internal/protocol"
)

// These values are consensus rules. Update them only with an approved calibration.
func TestMainnetDifficulty(t *testing.T) {
	cfg, err := NewMainnet(block.ChainID{1}, [block.HashSize]byte{2})
	if err != nil {
		t.Fatal(err)
	}
	want := protocol.Consensus{BaseDifficulty: 1_000_000_000, DifficultyGrowthInterval: 105_120}
	if cfg.Consensus != want {
		t.Fatal("unexpected mainnet difficulty", cfg.Consensus)
	}
}
