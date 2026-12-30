//go:build testnet

package bootstrap

import (
	"bytes"
	_ "embed"
	"fmt"

	"galben.org/node/internal/config"
	"galben.org/node/internal/genesis"
	"galben.org/node/internal/ledger"
	"galben.org/node/internal/networks"
	"galben.org/node/internal/protocol"
)

//go:embed testnet.genesis
var testnetGenesis []byte

// TestnetGenesis returns a copy of the embedded genesis file.
func TestnetGenesis() []byte {
	return bytes.Clone(testnetGenesis)
}

// TestnetNetwork returns the network configuration after validating the
// embedded genesis against it.
func TestnetNetwork() (protocol.NetworkConfig, error) {
	cfg, err := networks.Testnet()
	if err != nil {
		return protocol.NetworkConfig{}, err
	}

	if _, err := genesis.InitializeGenesisState(cfg, testnetGenesis); err != nil {
		return protocol.NetworkConfig{}, fmt.Errorf("invalid embedded testnet genesis: %w", err)
	}

	return cfg, nil
}

// OpenTestnet opens a ledger for the test network without the P2P service.
func OpenTestnet(c config.Config, fetch ledger.Fetch, clock func() uint64) (*ledger.Ledger, error) {
	cfg, err := networks.Testnet()
	if err != nil {
		return nil, err
	}

	return ledger.Open(c, cfg, TestnetGenesis(), fetch, clock)
}
