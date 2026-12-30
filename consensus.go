package node

import "galben.org/node/internal/protocol"

// TestnetConsensus contains the complete experimental difficulty settings.
// Keep local settings in Config and use the same consensus on every test peer.
type TestnetConsensus struct {
	BaseDifficulty           uint64
	DifficultyGrowthInterval uint64
}

// DefaultTestnetConsensus returns a fresh copy of the compiled testnet defaults.
func DefaultTestnetConsensus() (TestnetConsensus, error) {
	net, err := testnetProfile()
	if err != nil {
		return TestnetConsensus{}, err
	}
	return TestnetConsensus(net.Consensus), nil
}

// Validate checks the compiled network and the existing protocol rules.
func (p TestnetConsensus) Validate() error {
	net, err := testnetProfile()
	if err != nil {
		return err
	}
	return p.apply(&net)
}

// apply replaces the difficulty of a network and validates the result.
func (p TestnetConsensus) apply(net *protocol.NetworkConfig) error {
	net.Consensus = protocol.Consensus(p)
	return net.Validate()
}
