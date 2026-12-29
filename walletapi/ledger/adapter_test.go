package ledger

import (
	"errors"
	"testing"

	"galben.org/node/internal/block"
	"galben.org/node/internal/config"
	"galben.org/node/internal/genesis"
	"galben.org/node/internal/identity"
	core "galben.org/node/internal/ledger"
	"galben.org/node/internal/protocol"
	"galben.org/node/internal/storage/disk"
	"galben.org/node/internal/transaction"
	api "galben.org/node/walletapi"
)

// Check the concrete adapter without adding a dependency on the wallet module.
var _ interface {
	Tip() (api.Tip, error)
	Account(api.Address) (api.Account, error)
	Reserve(api.ID) (api.Amount, error)
	ActiveHash(uint64) ([64]byte, error)
	Movements(api.Address, func(api.Movement) error) error
	Pending(func([]byte) error) error
	Submit([]byte) error
} = Adapter{}

func must[T any](x T, err error) T {
	if err != nil {
		panic(err)
	}
	return x
}

func TestSubmitErrors(t *testing.T) {
	chain := block.ChainID{1}
	g := must(genesis.CreateGenesisBlock(chain, 0, must(identity.GenerateKey())))
	net := protocol.NetworkConfig{Mode: protocol.CompiledNetworkMode, ChainID: chain, GenesisBlockHash: g.Hash, Consensus: protocol.Consensus{BaseDifficulty: 1000, DifficultyGrowthInterval: 105120}}
	c := must(config.Load(map[string]string{"GALBEN_DATA_DIR": t.TempDir(), "GALBEN_MIN_FREE_DISK_GIB": "0", "GALBEN_DB_CACHE_MIB": "4"}))
	l := must(core.Open(c, net, must(g.MarshalBinary()), nil, func() uint64 { return 0 }))
	defer l.Close()
	ctx := g.Header.Context(chain)
	withdrawal := func(source [48]byte) []byte {
		tx := must(transaction.NewGenesisWithdrawal(0, 20, source, transaction.Recipient{RecipientAddress: identity.Address{5}, Amount: must(api.Parse("0.1"))}))
		return must(transaction.Marshal(tx))
	}
	if err := (Adapter{l}).Submit(withdrawal([48]byte{1})); !errors.Is(err, api.ErrRejected) {
		t.Fatal("invalid transaction not rejected", err)
	}
	l.BeginClose()
	if err := (Adapter{l}).Submit(withdrawal(must(ctx.Hash(g.Body[0])))); !errors.Is(err, disk.ErrClosed) || errors.Is(err, api.ErrRejected) {
		t.Fatal("closed ledger reported a rejection", err)
	}
}
