//go:build !testnet

package node

import (
	"errors"

	"galben.org/node/internal/networks"
	"galben.org/node/internal/protocol"
)

var errTestnetConsensus = errors.New("experimental consensus is available only in testnet")

func testnetProfile() (protocol.NetworkConfig, error) {
	return protocol.NetworkConfig{}, errTestnetConsensus
}

func compiledNetwork(consensus *TestnetConsensus) (protocol.NetworkConfig, []byte, error) {
	if consensus != nil {
		return protocol.NetworkConfig{}, nil, errTestnetConsensus
	}
	if _, err := networks.Mainnet(); err != nil {
		return protocol.NetworkConfig{}, nil, err
	}
	return protocol.NetworkConfig{}, nil, errors.New("mainnet startup requires an approved genesis and calibrated difficulty")
}

func walletNetworkProfile() (protocol.NetworkConfig, error) {
	return networks.Mainnet()
}
