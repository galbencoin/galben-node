// Wallet backend: submission errors and history during tip changes.

package ledger

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strconv"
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
	l := must(core.OpenWithLogger(c, net, must(g.MarshalBinary()), nil, func() uint64 { return 0 }, nil))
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
	l := must(core.OpenWithLogger(c, net, must(g.MarshalBinary()), nil, func() uint64 { return now }, nil))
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
		if _, r := l.CompleteFresh(job, nonce, key); r.Status != validation.PendingActivation {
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

type fixture struct {
	key *identity.PrivateKey
	g   *block.Block
	net protocol.NetworkConfig
	now uint64
}

func setup(t *testing.T) *fixture {
	t.Helper()
	chain := block.ChainID{1}
	key := must(identity.GenerateKey())
	g := must(genesis.CreateGenesisBlock(chain, 0, key))
	net := protocol.NetworkConfig{Mode: protocol.CompiledNetworkMode, ChainID: chain, GenesisBlockHash: g.Hash, Consensus: protocol.Consensus{BaseDifficulty: 2, DifficultyGrowthInterval: 105120}}
	return &fixture{key: key, g: g, net: net}
}

func (f *fixture) open(t *testing.T, dir string, index bool) *Ledger {
	t.Helper()
	flag := strconv.FormatBool(index)
	c := must(config.Load(map[string]string{"GALBEN_DATA_DIR": dir, "GALBEN_MIN_FREE_DISK_GIB": "0", "GALBEN_DB_CACHE_MIB": "4", "GALBEN_TX_INDEX": flag, "GALBEN_ADDRESS_INDEX": flag}))
	l := must(core.OpenWithLogger(c, f.net, must(f.g.MarshalBinary()), nil, func() uint64 { return f.now }, nil))
	t.Cleanup(func() { l.Close() })
	return l
}

// mine activates one block and returns its frame.
func (f *fixture) mine(t *testing.T, l *Ledger) []byte {
	t.Helper()
	job := must(l.Build(f.key.PublicKey(), identity.Address{99}, nil))
	prefix := job.Challenge()
	var nonce [16]byte
	for i := uint64(0); ; i++ {
		binary.BigEndian.PutUint64(nonce[8:], i)
		hash := crypto.SHA3Sum512(append(prefix[:], nonce[:]...))
		if bytes.Compare(hash[:], prefix[len(prefix)-block.TargetSize:]) < 0 {
			break
		}
	}
	raw, r := l.CompleteFresh(job, nonce, f.key)
	if r.Status != validation.PendingActivation {
		t.Fatal(r)
	}
	f.now += block.MinimumBlockInterval
	if err := l.Process(); err != nil {
		t.Fatal(err)
	}
	return raw
}

func (f *fixture) withdraw(ts uint64, address identity.Address) []byte {
	ctx := f.g.Header.Context(f.net.ChainID)
	tx := must(transaction.NewGenesisWithdrawal(ts, 20, must(ctx.Hash(f.g.Body[0])), transaction.Recipient{RecipientAddress: address, Amount: must(api.Parse("0.0001"))}))
	return must(transaction.Marshal(tx))
}

func TestMovementsDuringReorganization(t *testing.T) {
	f := setup(t)
	l, other := f.open(t, t.TempDir(), true), f.open(t, t.TempDir(), true)
	branch := [][]byte{f.mine(t, other), f.mine(t, other)}
	address := identity.Address{5}
	const count = 5
	f.now = count
	for ts := range uint64(count) {
		if err := (Adapter{l}).Submit(f.withdraw(ts, address)); err != nil {
			t.Fatal(err)
		}
	}
	f.mine(t, l)
	f.now = 2 * block.MinimumBlockInterval
	visits := 0
	err := (Adapter{l}).Movements(address, func(m api.Movement) error {
		if visits++; visits == 1 {
			// The other branch has more work and none of these movements.
			for _, raw := range branch {
				if r := l.Submit(raw); r.Err != nil {
					t.Fatal(r)
				}
			}
			if l.View().Tip() != [64]byte(branch[1][:64]) {
				t.Fatal("branch not adopted")
			}
		}
		return nil
	})
	if err != nil || visits != 1 {
		t.Fatal("scan not restarted", err, visits)
	}
	// The withdrawals return to the mempool and confirm on the new branch.
	f.mine(t, l)
	visits = 0
	err = (Adapter{l}).Movements(address, func(m api.Movement) error {
		if visits++; m.Height != 3 {
			t.Fatal("movement outside the active chain", m.Height)
		}
		return nil
	})
	if err != nil || visits != count {
		t.Fatal(err, visits)
	}
}

func TestSubmitConfirmed(t *testing.T) {
	for _, index := range []bool{true, false} {
		f := setup(t)
		f.now = 5
		l := f.open(t, t.TempDir(), index)
		a := Adapter{l}
		first, last, unused := f.withdraw(1, identity.Address{5}), f.withdraw(3, identity.Address{5}), f.withdraw(2, identity.Address{5})
		for _, raw := range [][]byte{first, last, first} {
			if err := a.Submit(raw); err != nil {
				t.Fatal(err)
			}
		}
		f.mine(t, l)
		for _, x := range []struct {
			name      string
			raw       []byte
			confirmed bool
		}{{"first", first, true}, {"last", last, true}, {"superseded", unused, false}} {
			err := a.Submit(x.raw)
			if errors.Is(err, api.ErrRejected) || errors.Is(err, api.ErrUndetermined) == (index && x.confirmed) || (err == nil) != (index && x.confirmed) {
				t.Fatal(x.name, index, err)
			}
		}
	}
}

func TestSubmitCapacity(t *testing.T) {
	f := setup(t)
	c := must(config.Load(map[string]string{"GALBEN_DATA_DIR": t.TempDir(), "GALBEN_MIN_FREE_DISK_GIB": "0", "GALBEN_DB_CACHE_MIB": "4", "GALBEN_MEMPOOL_MIB": "1"}))
	l := must(core.OpenWithLogger(c, f.net, must(f.g.MarshalBinary()), nil, func() uint64 { return f.now }, nil))
	defer l.Close()
	ctx := f.g.Header.Context(f.net.ChainID)
	// Payments without funds share a small part of the pool.
	for ts := range uint64(50) {
		tx := must(api.Payment(ts, 20, f.key.PublicKey(), []api.Recipient{{RecipientAddress: identity.Address{5}, Amount: must(api.Parse("1"))}}, must(api.Parse("0.00000001"))))
		if err := ctx.Sign(tx, f.key); err != nil {
			t.Fatal(err)
		}
		err := (Adapter{l}).Submit(must(api.Marshal(tx)))
		if err == nil {
			continue
		}
		if ts == 0 || !errors.Is(err, validation.ErrCapacity) || errors.Is(err, api.ErrRejected) || errors.Is(err, api.ErrUndetermined) {
			t.Fatal(ts, err)
		}
		return
	}
	t.Fatal("mempool without a limit")
}

func TestReads(t *testing.T) {
	f := setup(t)
	f.now = 5
	l := f.open(t, t.TempDir(), true)
	a := Adapter{l}
	address := identity.Address{5}
	raw := f.withdraw(1, address)
	if err := a.Submit(raw); err != nil {
		t.Fatal(err)
	}
	var pending [][]byte
	visit := func(raw []byte) error { pending = append(pending, raw); return nil }
	if err := a.Pending(visit); err != nil || len(pending) != 1 || !bytes.Equal(pending[0], raw) {
		t.Fatal(err, len(pending))
	}
	stop := errors.New("stop")
	if err := a.Pending(func([]byte) error { return stop }); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	ctx := f.g.Header.Context(f.net.ChainID)
	source := must(ctx.Hash(f.g.Body[0]))
	before := must(a.Reserve(source))
	mined := f.mine(t, l)
	tip := must(a.Tip())
	if tip.Height != 1 || tip.Hash != [64]byte(mined[:64]) || tip.Network != (api.Network{ChainID: f.net.ChainID, Genesis: f.g.Hash}) {
		t.Fatal(tip)
	}
	if hash, err := a.ActiveHash(1); err != nil || hash != tip.Hash {
		t.Fatal(hash, err)
	}
	if _, err := a.ActiveHash(2); err == nil {
		t.Fatal("block above the tip")
	}
	amount := must(api.Parse("0.0001"))
	if x := must(a.Account(address)); x.Available != amount || x.LastWithdrawal != 1 || x.LastTransfer != 0 {
		t.Fatal(x)
	}
	if x := must(a.Account(identity.Address{6})); x != (api.Account{}) {
		t.Fatal("unknown account", x)
	}
	if after := must(a.Reserve(source)); must(after.Add(amount)) != before {
		t.Fatal(before, after)
	}
	if _, err := a.Reserve(api.ID{1}); err == nil {
		t.Fatal("unknown issuance")
	}
	pending = nil
	if err := a.Pending(visit); err != nil || len(pending) != 0 {
		t.Fatal(err, len(pending))
	}
	l.BeginClose()
	if err := a.Pending(visit); !errors.Is(err, disk.ErrClosed) {
		t.Fatal(err)
	}
	if _, err := a.ActiveHash(1); !errors.Is(err, disk.ErrClosed) {
		t.Fatal(err)
	}
}
