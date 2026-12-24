package mempool

import (
	"testing"

	"galben.org/node/internal/state"
)

func TestQuotaEvictionAndOrder(t *testing.T) {
	// Pending funding can use the entire pool. Fill it before testing eviction.
	p := New(nil, nil, 1000)
	add := func(id byte, fee uint64, pending, withdrawal bool) *entry {
		return &entry{slot: slot{address: state.Address{id}, withdrawal: withdrawal}, id: state.ID{id}, raw: make([]byte, 116), fee: fee, order: uint64(id), pending: pending}
	}
	for i := byte(1); i <= 2; i++ {
		if !p.insert(add(i, 3, true, false), nil) {
			t.Fatal(i)
		}
	}
	if p.insert(add(3, 3, true, false), nil) || p.pending != 1000 {
		t.Fatal("pending quota or arrival order")
	}
	if !p.insert(add(4, 4, true, false), nil) || p.entries[state.ID{2}] != nil {
		t.Fatal("fee priority")
	}
	p.limit = 10000
	for i := byte(5); i <= 6; i++ {
		if !p.insert(add(i, 0, false, true), nil) {
			t.Fatal(i)
		}
	}
	if p.insert(add(7, 0, false, true), nil) || p.pending != 1000 || p.withdrawals != 1000 {
		t.Fatal("independent withdrawal quota")
	}
	original := p.entries[state.ID{4}]
	large := add(8, 5, true, false)
	large.raw = make([]byte, p.limit+1)
	if p.insert(large, original) || p.entries[original.id] != original || len(p.entries) != 4 {
		t.Fatal("failed replacement changed pool")
	}
}
