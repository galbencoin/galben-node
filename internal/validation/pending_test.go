package validation

import (
	"testing"

	"galben.org/node/internal/identity"
	"galben.org/node/internal/state"
	"galben.org/node/internal/transaction"
)

func TestPendingAndReservation(t *testing.T) {
	f := setup()
	p := f.initial
	first := f.candidate(p)
	other := f
	other.key = must(identity.GenerateKey())
	second := other.candidate(p)
	now := uint64(290)
	q := f.v.NewPending(func() uint64 { return now })
	if !q.Reserve(first.Header, first.Hash) || q.Reserve(first.Header, first.Hash) {
		t.Fatal("renewed reservation")
	}
	raw := must(second.MarshalBinary())
	if r := q.Submit(p, raw); r.Status != PendingActivation {
		t.Fatal(r)
	}
	if r := q.Submit(p, raw); r.Status != Duplicate {
		t.Fatal(r)
	}
	raw[len(raw)-1] ^= 1
	if _, _, ok := q.Take(p); ok {
		t.Fatal("early activation")
	}
	now = 300
	if _, _, ok := q.Take(p); ok {
		t.Fatal("ignored reservation")
	}
	if r := q.Submit(p, must(first.MarshalBinary())); r.Status != Valid {
		t.Fatal(r)
	}
	r, _, ok := q.Take(p)
	if !ok || r.View().Tip() != first.Hash {
		t.Fatal("lost order")
	}
	r, _, ok = q.Take(p)
	if !ok || r.View().Tip() != second.Hash {
		t.Fatal("lost alternative")
	}
	if n, m, b := q.Stats(); n+m != 0 || b != 0 {
		t.Fatal(n, m, b)
	}
	if r := q.Submit(p, must(first.MarshalBinary())); r.Status != Duplicate {
		t.Fatal("already delivered")
	}
	q.Retire(p.Tip())
	if !q.Reserve(first.Header, first.Hash) {
		t.Fatal("new reservation")
	}
	if r := q.Submit(p, must(second.MarshalBinary())); r.Status != Valid {
		t.Fatal(r)
	}
	now += 30
	if _, _, ok := q.Take(p); !ok {
		t.Fatal("timeout extended")
	}
}

func TestFutureAndLimits(t *testing.T) {
	f := setup()
	p := f.initial
	b := f.candidate(p)
	b.Header.Timestamp = 100
	seal(b, f.id, f.key)
	raw := must(b.MarshalBinary())
	now := uint64(39)
	clock := func() uint64 { return now }
	limits := DefaultLimits()
	limits.MaxPendingBlocksMemory = uint64(len(raw) - 1)
	q := must(New(limits)).NewPending(clock)
	if r := q.Submit(p, raw); r.Status != ResourceLimit {
		t.Fatal(r)
	}
	q = f.v.NewPending(clock)
	if r := q.Submit(p, raw); r.Status != PendingValidation {
		t.Fatal(r)
	}
	if n, m, _ := q.Stats(); n != 0 || m != 1 {
		t.Fatal(n, m)
	}
	now = 40
	if res := q.RetryFuture(p); len(res) != 1 || res[0].Status != PendingActivation {
		t.Fatal(res)
	}
	if n, m, _ := q.Stats(); n != 1 || m != 0 {
		t.Fatal(n, m)
	}
	now = 300
	if r, _, ok := q.Take(p); !ok || r.Status != Valid {
		t.Fatal(r)
	}
}
func TestCircularPaymentsAndBatch(t *testing.T) {
	f := setup()
	p := f.initial
	a, b := f.key, must(identity.GenerateKey())
	fromA, fromB := identity.DeriveAddress(a.PublicKey()), identity.DeriveAddress(b.PublicKey())
	ctx := transaction.Context{ChainID: f.id}
	tx := must(transaction.NewTransfer(0, 20, a.PublicKey(), recipient(fromB, "5"), amount("0.0001")))
	batch := must(transaction.NewBatchTransfer(0, 20, b.PublicKey(), []transaction.Recipient{recipient(fromA, "5"), recipient(identity.Address{3}, "1")}, amount("0.0001")))
	if err := ctx.Sign(tx, a); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Sign(batch, b); err != nil {
		t.Fatal(err)
	}
	wdA := f.withdrawal(0, 10, fromA, "0.0001")
	wdB := f.withdrawal(0, 10, fromB, "1.0001")
	for _, order := range [][]transaction.Transaction{{tx, batch, wdA, wdB}, {wdB, batch, wdA, tx}} {
		r := f.v.ValidateBlock(p, f.candidate(p, order...), 300)
		if r.Status != Valid || r.View().Balance(fromA) != (state.Amount{}) || r.View().Balance(fromB) != (state.Amount{}) || r.View().Audit() != nil {
			t.Fatal(r)
		}
	}
}

func TestArrivalBeforePrecheck(t *testing.T) {
	f := setup()
	b := f.candidate(f.initial)
	now := uint64(270)
	q := f.v.NewPending(func() uint64 { return now })
	a := q.Arrival()
	now = 275
	if !q.ReserveArrival(b.Header, b.Hash, a) {
		t.Fatal("missing reservation")
	}
	r := q.reserved[owner(&b.Header)]
	if !r.live(299) || r.live(300) {
		t.Fatal("precheck extended reservation")
	}
}
