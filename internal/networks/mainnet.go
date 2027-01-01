//go:build !testnet

package networks

import (
	"encoding/hex"
	"errors"

	"galben.org/node/internal/block"
	"galben.org/node/internal/protocol"
)

// Identity and difficulty of the production network. An empty genesis hash
// means that the network has not been launched.
const (
	MainnetChainID          = "ff51500b4ccc587c6ec893b9b4cff5488d46ed51bd45699feca5776e53f9daff"
	MainnetGenesisBlockHash = "4f3ce26256a08b93d89085798d4b480af3eb8109eaf804c8421e3bb4fa5ec462fdca2f1e4910c62a745b3beca0c131f1072f988fa8542af9328a2186a1c75313"

	// Calibrated so that one home PC can keep the chain moving at launch. Four
	// CPU cores at 3.3 MH/s each need 76 seconds on average, within the
	// 300-second block interval. The difficulty doubles after about one year
	// and never adjusts to the hash rate. Changing either value after launch
	// requires a coordinated consensus upgrade.
	MainnetBaseDifficulty           = 50_000_000_000
	MainnetDifficultyGrowthInterval = 52_560
)

// NewMainnet builds a production configuration with the calibrated
// difficulty.
func NewMainnet(id block.ChainID, hash [block.HashSize]byte) (protocol.NetworkConfig, error) {
	if MainnetBaseDifficulty <= 1 || MainnetDifficultyGrowthInterval == 0 {
		return protocol.NetworkConfig{}, errors.New("configure mainnet difficulty parameters in internal/networks/mainnet.go")
	}

	return protocol.NewProductionNetwork(id, hash, protocol.Consensus{
		BaseDifficulty:           MainnetBaseDifficulty,
		DifficultyGrowthInterval: MainnetDifficultyGrowthInterval,
	})
}

// MainnetID decodes the chain ID.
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

// Mainnet returns the configuration of the production network. It fails while
// the genesis hash is empty.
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
