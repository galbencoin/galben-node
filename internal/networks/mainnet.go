//go:build !testnet

package networks

import (
	"encoding/hex"
	"errors"

	"galben.org/node/internal/block"
	"galben.org/node/internal/poas/pow"
	"galben.org/node/internal/protocol"
)

const (
	MainnetChainID          = "ff51500b4ccc587c6ec893b9b4cff5488d46ed51bd45699feca5776e53f9daff"
	MainnetGenesisBlockHash = ""

	// Functional defaults only. Review and calibrate before production.
	MainnetBaseDifficulty           = pow.BaseDifficulty
	MainnetDifficultyGrowthInterval = pow.DifficultyGrowthInterval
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
