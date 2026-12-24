package monetary

// Shared allocation parameters are independent of the block codec.
const (
	GenesisTotalAmount      = 1_000 * UnitsPerCoin
	GenesisTransactionCount = 10
	GenesisInitialAmount    = GenesisTotalAmount / GenesisTransactionCount
)
