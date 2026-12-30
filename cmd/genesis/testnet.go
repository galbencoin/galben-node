//go:build testnet

package main

import (
	"galben.org/node/internal/networks"
	"galben.org/node/internal/protocol"
)

// Names and hash of the network supported by this build.
const (
	networkName  = "testnet"
	hashConstant = "TestnetGenesisBlockHash"
	genesisHash  = networks.TestnetGenesisBlockHash
)

// Functions that the commands use to configure the network.
var (
	networkID         = networks.TestnetID
	newNetwork        = protocol.NewTestNetwork
	configuredNetwork = networks.Testnet
)
