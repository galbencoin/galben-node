//go:build testnet

package networks

import (
	"encoding/hex"
	"errors"

	"galben.org/node/internal/block"
	"galben.org/node/internal/protocol"
)

// Identity of the test network. Both values are public and must match the
// embedded genesis.
const (
	TestnetChainID = "cf7db4e559e6c84a099018bb4f5c9a6ad7072f156a958712a12e7c9d3f0cb378"

	TestnetGenesisBlockHash = "97906ababc6740eb3055682da4508b780772c1ecfcb1cc6f60e5683c27a5e7f966e411529c90e36bc1aedcbd0151ea69e33219c99dea39148f27a26557e0c903"
)

// TestnetID decodes the chain ID.
func TestnetID() (block.ChainID, error) {
	var id block.ChainID

	raw, err := hex.DecodeString(TestnetChainID)
	if err != nil {
		return id, err
	}

	if len(raw) != len(id) {
		return id, errors.New("invalid testnet chain ID length")
	}

	copy(id[:], raw)

	if id == (block.ChainID{}) {
		return id, errors.New("empty testnet chain ID")
	}

	return id, nil
}

// Testnet returns the validated configuration of the test network.
func Testnet() (protocol.NetworkConfig, error) {
	var hash [block.HashSize]byte

	id, err := TestnetID()
	if err != nil {
		return protocol.NetworkConfig{}, err
	}

	if TestnetGenesisBlockHash == "" {
		return protocol.NetworkConfig{}, errors.New("testnet genesis block hash is not configured")
	}

	raw, err := hex.DecodeString(TestnetGenesisBlockHash)
	if err != nil {
		return protocol.NetworkConfig{}, err
	}

	if len(raw) != len(hash) {
		return protocol.NetworkConfig{}, errors.New("invalid testnet genesis block hash length")
	}

	copy(hash[:], raw)

	return protocol.NewTestNetwork(id, hash)
}
