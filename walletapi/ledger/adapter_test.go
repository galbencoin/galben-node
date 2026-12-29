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
	"galben.org/node/internal/storage/disk"
	"galben.org/node/internal/transaction"
	"galben.org/node/internal/validation"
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
	withdrawal := func(source [48]byte, ts uint64) []byte {
		tx := must(transaction.NewGenesisWithdrawal(ts, 20, source, transaction.Recipient{RecipientAddress: identity.Address{5}, Amount: must(api.Parse("0.1"))}))
		return must(transaction.Marshal(tx))
	}
	if err := (Adapter{l}).Submit(withdrawal([48]byte{1}, 0)); !errors.Is(err, api.ErrRejected) {
		t.Fatal("invalid transaction not rejected", err)
	}
	if err := (Adapter{l}).Submit(withdrawal(must(ctx.Hash(g.Body[0])), 3600)); !errors.Is(err, transaction.ErrTimestamp) || errors.Is(err, api.ErrRejected) {
		t.Fatal("early timestamp reported as a rejection", err)
	}
	l.BeginClose()
	if err := (Adapter{l}).Submit(withdrawal(must(ctx.Hash(g.Body[0])), 0)); !errors.Is(err, disk.ErrClosed) || errors.Is(err, api.ErrRejected) {
		t.Fatal("closed ledger reported a rejection", err)
	}
}

func TestMovementsDuringTipChange(t *testing.T) {
	chain := block.ChainID{1}
	key := must(identity.GenerateKey())
	g := must(genesis.CreateGenesisBlock(chain, 0, key))
	net := protocol.NetworkConfig{Mode: protocol.CompiledNetworkMode, ChainID: chain, GenesisBlockHash: g.Hash, Consensus: protocol.Consensus{BaseDifficulty: 2, DifficultyGrowthInterval: 105120}}
	c := must(config.Load(map[string]string{"GALBEN_DATA_DIR": t.TempDir(), "GALBEN_MIN_FREE_DISK_GIB": "0", "GALBEN_DB_CACHE_MIB": "4", "GALBEN_TX_INDEX": "true", "GALBEN_ADDRESS_INDEX": "true"}))
	now := uint64(1000)
	l := must(core.Open(c, net, must(g.MarshalBinary()), nil, func() uint64 { return now }))
	defer l.Close()
	mine := func() {
		t.Helper()
		job := must(l.Build(key.PublicKey(), identity.Address{99}, nil))
		prefix := job.Challenge()
		var nonce [16]byte
		for i := uint64(0); ; i++ {
			binary.BigEndian.PutUint64(nonce[8:], i)
			hash := crypto.SHA3Sum512(append(prefix[:], nonce[:]...))
			if bytes.Compare(hash[:], prefix[len(prefix)-block.TargetSize:]) < 0 {
				break
			}
		}
		if _, r := l.Complete(job, nonce, key); r.Status != validation.PendingActivation {
			t.Fatal(r)
		}
		now += block.MinimumBlockInterval
		if err := l.Process(); err != nil {
			t.Fatal(err)
		}
	}
	ctx := g.Header.Context(chain)
	source := must(ctx.Hash(g.Body[0]))
	address := identity.Address{5}
	// More than one page of movements.
	const count = 140
	for i := uint64(0); i < count; i++ {
		tx := must(transaction.NewGenesisWithdrawal(i, 20, source, transaction.Recipient{RecipientAddress: address, Amount: must(api.Parse("0.0001"))}))
		if r := l.Add(tx); r.Status != validation.Valid {
			t.Fatal(r)
		}
	}
	mine()
	visits := 0
	seen := make(map[api.ID]bool)
	err := (Adapter{l}).Movements(address, func(m api.Movement) error {
		if visits++; visits == 1 {
			mine()
		}
		seen[m.ID] = true
		return nil
	})
	if err != nil || len(seen) != count || visits <= count {
		t.Fatal("scan not restarted", err, len(seen), visits)
	}
	// A history that never settles ends with an error.
	visits = 0
	err = (Adapter{l}).Movements(address, func(api.Movement) error {
		if visits++; visits%128 == 1 {
			mine()
		}
		return nil
	})
	if !errors.Is(err, disk.ErrCursorExpired) || visits != 128*movementAttempts {
		t.Fatal(err, visits)
	}
	stop := errors.New("stop")
	if err := (Adapter{l}).Movements(address, func(api.Movement) error { return stop }); !errors.Is(err, stop) {
		t.Fatal(err)
	}
}
