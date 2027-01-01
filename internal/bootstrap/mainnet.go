//go:build !testnet

package bootstrap

import (
	"bytes"
	_ "embed"
	"fmt"

	"galben.org/node/internal/genesis"
	"galben.org/node/internal/networks"
	"galben.org/node/internal/protocol"
)

//go:embed mainnet.genesis
var mainnetGenesis []byte

// MainnetGenesis returns a copy of the embedded genesis file.
func MainnetGenesis() []byte {
	return bytes.Clone(mainnetGenesis)
}

// MainnetNetwork returns the network configuration after validating the
// embedded genesis against it.
func MainnetNetwork() (protocol.NetworkConfig, error) {
	cfg, err := networks.Mainnet()
	if err != nil {
		return protocol.NetworkConfig{}, err
	}

	if _, err := genesis.InitializeGenesisState(cfg, mainnetGenesis); err != nil {
		return protocol.NetworkConfig{}, fmt.Errorf("invalid embedded mainnet genesis: %w", err)
	}

	return cfg, nil
}
