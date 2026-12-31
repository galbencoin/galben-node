// Funds available to an address in the next block.

package ledger

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"galben.org/node/internal/block"
	"galben.org/node/internal/config"
	"galben.org/node/internal/crypto"
	"galben.org/node/internal/genesis"
	"galben.org/node/internal/identity"
	core "galben.org/node/internal/ledger"
	"galben.org/node/internal/protocol"
	"galben.org/node/internal/state"
	"galben.org/node/internal/transaction"
	"galben.org/node/internal/validation"
	api "galben.org/node/walletapi"
)

// A deposit can finance the next one in the following block.
func TestNextBlockFunds(t *testing.T) {
	chain := block.ChainID{1}
	key := must(identity.GenerateKey())
	g := must(genesis.CreateGenesisBlock(chain, 0, key))
	net := protocol.NetworkConfig{Mode: protocol.CompiledNetworkMode, ChainID: chain, GenesisBlockHash: g.Hash, Consensus: protocol.Consensus{BaseDifficulty: 2, DifficultyGrowthInterval: 105120}}
	c := must(config.Load(map[string]string{"GALBEN_DATA_DIR": t.TempDir(), "GALBEN_MIN_FREE_DISK_GIB": "0", "GALBEN_DB_CACHE_MIB": "4"}))
	now := uint64(0)
	l := must(core.OpenWithLogger(c, net, must(g.MarshalBinary()), nil, func() uint64 { return now }, nil))
	defer l.Close()
	a := Adapter{l}
	address := identity.DeriveAddress(key.PublicKey())
	mine := func(stakes ...*transaction.StakeDeposit) {
		t.Helper()
		job := must(l.Build(key.PublicKey(), identity.Address{99}, stakes))
		prefix := job.Challenge()
		var nonce [16]byte
		for i := uint64(0); ; i++ {
			binary.BigEndian.PutUint64(nonce[8:], i)
			hash := crypto.SHA3Sum512(append(prefix[:], nonce[:]...))
			if bytes.Compare(hash[:], prefix[len(prefix)-block.TargetSize:]) < 0 {
				break
			}
		}
		if _, r := l.CompleteFresh(job, nonce, key); r.Status != validation.PendingActivation {
			t.Fatal(r)
		}
		now += block.MinimumBlockInterval
		if err := l.Process(); err != nil {
			t.Fatal(err)
		}
	}
	stake := func(value string) *transaction.StakeDeposit {
		tx := must(api.Deposit(key.PublicKey(), must(api.Parse(value)), must(api.Parse("0.00001"))))
		ctx := api.Context{ChainID: chain, PreviousBlockHash: l.View().Tip(), PublicKey: key.PublicKey()}
		if err := ctx.Sign(tx, key); err != nil {
			t.Fatal(err)
		}
		return tx
	}
	expect := func(available, locked, next string) {
		t.Helper()
		x := must(a.Account(address))
		if x.Available != must(api.Parse(available)) || x.Locked != must(api.Parse(locked)) || x.NextBlock != must(api.Parse(next)) {
			t.Fatal("wrong funds", x.Available, x.Locked, x.NextBlock)
		}
	}
	ctx := g.Header.Context(chain)
	funds := transaction.Recipient{RecipientAddress: address, Amount: must(api.Parse("0.6"))}
	if err := a.Submit(must(transaction.Marshal(must(transaction.NewGenesisWithdrawal(0, 20, must(ctx.Hash(g.Body[0])), funds))))); err != nil {
		t.Fatal(err)
	}
	mine()
	expect("0.6", "0", "0.6")
	mine(stake("0.5"))
	expect("0.09999", "0.5", "0.59999")
	if _, err := l.Build(key.PublicKey(), identity.Address{99}, []*transaction.StakeDeposit{stake("0.6")}); !errors.Is(err, state.ErrStake) {
		t.Fatal("deposit above the reported funds accepted", err)
	}
	mine(stake("0.5"))
	expect("0.09998", "0.5", "0.59998")
	mine()
	expect("0.59998", "0", "0.59998")
}
