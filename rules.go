package node

import (
	"errors"
	"math"
	"time"

	"galben.org/node/internal/block"
	"galben.org/node/internal/p2p"
)

// BlockRules applies to ordinary blocks only. Size is measured in bytes,
// the interval in seconds and the ASR and stake settings in blocks.
type BlockRules block.Rules

// TestnetRules separates consensus rules from the local priority timeout.
type TestnetRules struct {
	BlockRules
	BlockReconstructionTimeoutSeconds uint64
}

// DefaultTestnetRules returns a copy of the compiled testnet rules. It fails
// in other builds.
func DefaultTestnetRules() (TestnetRules, error) {
	if _, err := testnetProfile(); err != nil {
		return TestnetRules{}, err
	}
	return TestnetRules{BlockRules: BlockRules(block.DefaultRules()), BlockReconstructionTimeoutSeconds: p2p.BlockReconstructionTimeout}, nil
}

// Validate checks the range of every rule and the local timeout.
func (r TestnetRules) Validate() error {
	if _, err := testnetProfile(); err != nil {
		return err
	}
	if r.BlockReconstructionTimeoutSeconds == 0 || r.BlockReconstructionTimeoutSeconds > math.MaxInt64/uint64(time.Second) {
		return errors.New("invalid block reconstruction timeout")
	}
	return block.ValidateRules(block.Rules(r.BlockRules))
}
