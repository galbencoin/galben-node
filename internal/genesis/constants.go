package genesis

import (
	"galben.org/node/internal/block"
	"galben.org/node/internal/monetary"
	"galben.org/node/internal/transaction"
)

const (
	// Genesis height and equal issuances in minimum units.
	Height           = 0
	TotalAmount      = 1_000 * monetary.UnitsPerCoin
	TransactionCount = 10
	InitialAmount    = TotalAmount / TransactionCount

	// Serialized genesis block size in bytes.
	BlockSize = block.FixedSize + TransactionCount * transaction.GenesisIssuanceSize
)
