//go:build !testnet

package main

import (
	"galben.org/node/internal/networks"
)

// Names and hash of the network supported by this build.
const (
	networkName  = "mainnet"
	hashConstant = "MainnetGenesisBlockHash"
	genesisHash  = networks.MainnetGenesisBlockHash
)

// Functions that the commands use to configure the network.
var (
	networkID         = networks.MainnetID
	newNetwork        = networks.NewMainnet
	configuredNetwork = networks.Mainnet
)
