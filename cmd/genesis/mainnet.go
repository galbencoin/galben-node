//go:build !testnet

package main

import (
	"galben.org/node/internal/networks"
)

const (
	networkName  = "mainnet"
	hashConstant = "MainnetGenesisBlockHash"
	genesisHash  = networks.MainnetGenesisBlockHash
)

var (
	networkID         = networks.MainnetID
	newNetwork        = networks.NewMainnet
	configuredNetwork = networks.Mainnet
)
