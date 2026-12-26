//go:build !testnet

package networks

import (
	"encoding/hex"
	"errors"

	"galben.org/node/internal/block"
	"galben.org/node/internal/protocol"
)

const (
	MainnetChainID          = "ff51500b4ccc587c6ec893b9b4cff5488d46ed51bd45699feca5776e53f9daff"
	MainnetGenesisBlockHash = "53e7fdb329f9de169ed363e204acc474f715ad1058a6806b89f18fb20d106999e2e5d8c88317abd41d549ad81eecb376f2c54e68e05239eeaa5ece5ecd072293"

	// Set the calibrated production parameters before genesis creation.
	MainnetBaseDifficulty           = 1_000
	MainnetDifficultyGrowthInterval = 105_120
)

func NewMainnet(id block.ChainID, hash [block.HashSize]byte) (protocol.NetworkConfig, error) {
	if MainnetBaseDifficulty <= 1 || MainnetDifficultyGrowthInterval == 0 {
		return protocol.NetworkConfig{}, errors.New("configure mainnet difficulty parameters in internal/networks/mainnet.go")
	}

	return protocol.NewProductionNetwork(id, hash, protocol.Consensus{
		BaseDifficulty:           MainnetBaseDifficulty,
		DifficultyGrowthInterval: MainnetDifficultyGrowthInterval,
	})
}

func MainnetID() (block.ChainID, error) {
	var id block.ChainID

	raw, err := hex.DecodeString(MainnetChainID)
	if err != nil {
		return id, err
	}

	if len(raw) != len(id) {
		return id, errors.New("invalid mainnet chain ID length")
	}

	copy(id[:], raw)

	if id == (block.ChainID{}) {
		return id, errors.New("empty mainnet chain ID")
	}

	return id, nil
}

func Mainnet() (protocol.NetworkConfig, error) {
	var hash [block.HashSize]byte

	id, err := MainnetID()
	if err != nil {
		return protocol.NetworkConfig{}, err
	}

	if MainnetGenesisBlockHash == "" {
		return protocol.NetworkConfig{}, errors.New("mainnet genesis block hash is not configured")
	}

	raw, err := hex.DecodeString(MainnetGenesisBlockHash)
	if err != nil {
		return protocol.NetworkConfig{}, err
	}

	if len(raw) != len(hash) {
		return protocol.NetworkConfig{}, errors.New("invalid mainnet genesis block hash length")
	}

	copy(hash[:], raw)

	return NewMainnet(id, hash)
}
