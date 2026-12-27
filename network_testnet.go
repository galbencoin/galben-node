//go:build testnet

package node

import (
	"galben.org/node/internal/bootstrap"
	"galben.org/node/internal/networks"
	"galben.org/node/internal/protocol"
)

func testnetProfile() (protocol.NetworkConfig, error) {
	return networks.Testnet()
}

func compiledNetwork(consensus *TestnetConsensus) (protocol.NetworkConfig, []byte, error) {
	net, err := bootstrap.TestnetNetwork()
	if err != nil {
		return protocol.NetworkConfig{}, nil, err
	}
	if consensus != nil {
		if err := consensus.apply(&net); err != nil {
			return protocol.NetworkConfig{}, nil, err
		}
	}
	return net, bootstrap.TestnetGenesis(), nil
}

func walletNetworkProfile() (protocol.NetworkConfig, error) {
	return networks.Testnet()
}
