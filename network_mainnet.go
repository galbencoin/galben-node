//go:build !testnet

package node

import (
	"errors"

	"galben.org/node/internal/networks"
	"galben.org/node/internal/protocol"
)

// errTestnetConsensus rejects experimental settings in production builds.
var errTestnetConsensus = errors.New("experimental consensus is available only in testnet")

// testnetProfile always fails in this build.
func testnetProfile() (protocol.NetworkConfig, error) {
	return protocol.NetworkConfig{}, errTestnetConsensus
}

// compiledNetwork returns the network to open and its genesis. Mainnet
// remains disabled until its genesis is approved.
func compiledNetwork(consensus *TestnetConsensus) (protocol.NetworkConfig, []byte, error) {
	if consensus != nil {
		return protocol.NetworkConfig{}, nil, errTestnetConsensus
	}
	if _, err := networks.Mainnet(); err != nil {
		return protocol.NetworkConfig{}, nil, err
	}
	return protocol.NetworkConfig{}, nil, errors.New("mainnet startup requires an approved genesis and calibrated difficulty")
}

// walletNetworkProfile returns the identity that a wallet needs.
func walletNetworkProfile() (protocol.NetworkConfig, error) {
	return networks.Mainnet()
}
