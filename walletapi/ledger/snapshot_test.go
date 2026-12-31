// Pinned reads, genesis issuances and history from a height.

package ledger

import (
	"errors"
	"maps"
	"testing"

	"galben.org/node/internal/block"
	"galben.org/node/internal/identity"
	"galben.org/node/internal/monetary"
	"galben.org/node/internal/transaction"
	api "galben.org/node/walletapi"
)

func TestSnapshot(t *testing.T) {
	f := setup(t)
	f.now = 5
	l := f.open(t, t.TempDir(), true)
	a, address := Adapter{l}, identity.Address{5}
	if err := a.Submit(f.withdraw(1, address)); err != nil {
		t.Fatal(err)
	}
	f.mine(t, l)
	pinned := must(a.Snapshot())
	before := must(pinned.Tip())
	account := must(pinned.Account(address))
	ctx := f.g.Header.Context(f.net.ChainID)
	source := must(ctx.Hash(f.g.Body[0]))
	left := must(pinned.Reserve(source))
	if err := a.Submit(f.withdraw(2, address)); err != nil {
		t.Fatal(err)
	}
	f.mine(t, l)
	if must(a.Tip()).Height != 2 || must(a.Account(address)) == account || must(a.Reserve(source)) == left {
		t.Fatal("the active state did not change")
	}
	if must(pinned.Tip()) != before || must(pinned.Account(address)) != account || must(pinned.Reserve(source)) != left {
		t.Fatal("the snapshot changed")
	}
	if must(pinned.ActiveHash(1)) != before.Hash {
		t.Fatal("wrong pinned hash")
	}
	if _, err := pinned.ActiveHash(2); err == nil {
		t.Fatal("block above the snapshot")
	}
	visits := 0
	err := pinned.Movements(address, func(m api.Movement) error {
		if visits++; m.Height != 1 {
			t.Fatal("movement above the snapshot", m.Height)
		}
		return nil
	})
	if err != nil || visits != 1 {
		t.Fatal(err, visits)
	}
	if again := must(pinned.(api.SnapshotBackend).Snapshot()); must(again.Tip()) != before {
		t.Fatal("snapshot of a snapshot")
	}
}

// Blocks that arrive during a long scan must not force it to start again.
func TestScanDuringGrowth(t *testing.T) {
	f := setup(t)
	f.now = 1000
	l := f.open(t, t.TempDir(), true)
	a, address := Adapter{l}, identity.Address{5}
	const heights, each = 5, 60
	for h := range uint64(heights) {
		for i := range uint64(each) {
			if err := a.Submit(f.withdraw(h*each+i, address)); err != nil {
				t.Fatal(err)
			}
		}
		f.mine(t, l)
	}
	pinned := must(a.Snapshot()).(api.RangeBackend)
	visits, seen := 0, make(map[api.ID]uint64)
	err := pinned.MovementsFrom(address, 2, func(m api.Movement) error {
		if visits++; visits == 100 || visits == 200 {
			f.mine(t, l)
		}
		seen[m.ID] = m.Height
		return nil
	})
	if err != nil || len(seen) != (heights-1)*each || visits >= 2*len(seen) {
		t.Fatal("wrong scan", err, len(seen), visits)
	}
	for _, height := range seen {
		if height < 2 || height > heights {
			t.Fatal("movement outside the range", height)
		}
	}
}

func TestSnapshotReorganization(t *testing.T) {
	f := setup(t)
	l, other := f.open(t, t.TempDir(), true), f.open(t, t.TempDir(), true)
	branch := [][]byte{f.mine(t, other), f.mine(t, other)}
	f.now = 5
	address := identity.Address{5}
	if err := (Adapter{l}).Submit(f.withdraw(1, address)); err != nil {
		t.Fatal(err)
	}
	f.mine(t, l)
	pinned := must(Adapter{l}.Snapshot())
	f.now = 2 * block.MinimumBlockInterval
	for _, raw := range branch {
		if r := l.Submit(raw); r.Err != nil {
			t.Fatal(r)
		}
	}
	if must(pinned.Tip()).Height != 1 || must(Adapter{l}.Tip()).Height != 2 {
		t.Fatal("branch not adopted")
	}
	if err := pinned.Movements(address, func(api.Movement) error { return nil }); !errors.Is(err, api.ErrChanged) {
		t.Fatal("abandoned branch accepted", err)
	}
}

func TestIssuances(t *testing.T) {
	f := setup(t)
	f.now = 5
	l := f.open(t, t.TempDir(), true)
	a := Adapter{l}
	list := func(b api.GenesisBackend) map[api.ID]api.Amount {
		found := make(map[api.ID]api.Amount)
		if err := b.Issuances(func(id api.ID, n api.Amount) error { found[id] = n; return nil }); err != nil {
			t.Fatal(err)
		}
		return found
	}
	initial, pinned := list(a), must(a.Snapshot()).(api.GenesisBackend)
	if len(initial) != monetary.GenesisTransactionCount {
		t.Fatal(len(initial))
	}
	ctx := f.g.Header.Context(f.net.ChainID)
	empty, partial := must(ctx.Hash(f.g.Body[1])), must(ctx.Hash(f.g.Body[2]))
	all := initial[empty]
	some := must(api.Parse("0.25"))
	for i, x := range []struct {
		id     api.ID
		amount api.Amount
	}{{empty, all}, {partial, some}} {
		tx := must(api.Withdrawal(uint64(i), 20, x.id, transaction.Recipient{RecipientAddress: identity.Address{6}, Amount: x.amount}))
		if err := a.Submit(must(api.Marshal(tx))); err != nil {
			t.Fatal(err)
		}
	}
	f.mine(t, l)
	want := maps.Clone(initial)
	delete(want, empty)
	want[partial] = must(all.Sub(some))
	if !maps.Equal(list(a), want) || !maps.Equal(list(pinned), initial) {
		t.Fatal("wrong issuances")
	}
	stop, visits := errors.New("stop"), 0
	if err := a.Issuances(func(api.ID, api.Amount) error { visits++; return stop }); !errors.Is(err, stop) || visits != 1 {
		t.Fatal(err, visits)
	}
	if height, err := a.EarliestHeight(); err != nil || height != 0 {
		t.Fatal("complete history", height, err)
	}
}
