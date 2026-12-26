//go:build testnet

package main

import (
	"galben.org/node/internal/networks"
	"galben.org/node/internal/protocol"
)

const (
	networkName  = "testnet"
	hashConstant = "TestnetGenesisBlockHash"
	genesisHash  = networks.TestnetGenesisBlockHash
)

var (
	networkID         = networks.TestnetID
	newNetwork        = protocol.NewTestNetwork
	configuredNetwork = networks.Testnet
)
