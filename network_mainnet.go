//go:build !testnet

package node

import (
	"errors"

	"galben.org/node/internal/networks"
	"galben.org/node/internal/protocol"
)

func compiledNetwork() (protocol.NetworkConfig, []byte, error) {
	if _, err := networks.Mainnet(); err != nil {
		return protocol.NetworkConfig{}, nil, err
	}
	return protocol.NetworkConfig{}, nil, errors.New("mainnet startup requires an approved genesis and calibrated difficulty")
}
