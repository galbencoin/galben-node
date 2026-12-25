//go:build testnet

package networks

import (
	"encoding/hex"
	"errors"

	"galben.org/node/internal/block"
	"galben.org/node/internal/protocol"
)

const (
	TestnetChainID = "cf7db4e559e6c84a099018bb4f5c9a6ad7072f156a958712a12e7c9d3f0cb378"

	TestnetGenesisBlockHash = "1b3a1dbb79aa804fb0d91397adb56338bb068de831732acb2fb13fbca79a8c45b9e2a24325d133f680ba6d6cca2bbecbc5b627b6ddbada4fb7f79ae26a25096b"
)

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
