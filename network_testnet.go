//go:build testnet

package node

import (
	"galben.org/node/internal/bootstrap"
	"galben.org/node/internal/protocol"
)

func compiledNetwork() (protocol.NetworkConfig, []byte, error) {
	net, err := bootstrap.TestnetNetwork()
	if err != nil {
		return protocol.NetworkConfig{}, nil, err
	}
	return net, bootstrap.TestnetGenesis(), nil
}
