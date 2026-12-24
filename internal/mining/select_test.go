package mining

import (
	"galben.org/node/internal/block"
	"galben.org/node/internal/genesis"
	"galben.org/node/internal/identity"
	"galben.org/node/internal/monetary"
	"galben.org/node/internal/protocol"
	"galben.org/node/internal/transaction"
	"testing"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestRefillAndStakeOwnership(t *testing.T) {
	key := must(identity.GenerateKey())
	other := must(identity.GenerateKey())
	chain := block.ChainID{1}
	g := must(genesis.CreateGenesisBlock(chain, 0, key))
	v := must(genesis.InitializeGenesisState(must(protocol.NewTestNetwork(chain, g.Hash)), must(g.MarshalBinary())))
	ctx := g.Header.Context(chain)
	amount := must(monetary.ParseGLB("1"))
	fee := must(monetary.ParseGLB("0.0001"))
	dest := transaction.Recipient{RecipientAddress: identity.Address{5}, Amount: amount}
	a := must(transaction.NewTransfer(0, 20, other.PublicKey(), dest, fee))
	b := must(transaction.NewTransfer(0, 20, key.PublicKey(), dest, fee))
	w := must(transaction.NewGenesisWithdrawal(0, 20, must(ctx.Hash(g.Body[0])), transaction.Recipient{RecipientAddress: identity.DeriveAddress(key.PublicKey()), Amount: must(monetary.ParseGLB("2"))}))
	backing := block.Body{a}
	body := selectSlots(v, []transaction.Transaction{a, b, w}, backing[:0], 0, 2)
	if len(body) != 2 || body[0] != b || body[1] != w || backing[0] != a {
		t.Fatal("refill or alias")
	}
}

func TestSharedWithdrawalReserve(t *testing.T) {
	key := must(identity.GenerateKey())
	chain := block.ChainID{1}
	g := must(genesis.CreateGenesisBlock(chain, 0, key))
	v := must(genesis.InitializeGenesisState(must(protocol.NewTestNetwork(chain, g.Hash)), must(g.MarshalBinary())))
	ctx := g.Header.Context(chain)
	source := must(ctx.Hash(g.Body[0]))
	reserve, ok := v.Reserve(source)
	if !ok {
		t.Fatal("missing reserve")
	}
	withdrawal := func(i byte) *transaction.GenesisWithdrawal {
		return must(transaction.NewGenesisWithdrawal(0, 20, source, transaction.Recipient{RecipientAddress: identity.Address{i}, Amount: reserve}))
	}
	a, b := withdrawal(1), withdrawal(2)
	body := selectSlots(v, []transaction.Transaction{a, b}, nil, 0, 2)
	if len(body) != 1 || body[0] != a {
		t.Fatal("reserve overspent or order changed")
	}
}
