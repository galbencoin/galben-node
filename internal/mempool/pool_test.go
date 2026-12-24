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

func TestShortCollision(t *testing.T) {
	p := New(nil, nil, 10000)
	a := &entry{id: state.ID{1}, raw: []byte{1}, fee: 1}
	b := &entry{id: state.ID{2}, raw: []byte{2}, fee: 2, slot: slot{timestamp: 1}}
	if !p.insert(a, nil) || !p.insert(b, nil) || p.Match(a.shortID) != nil {
		t.Fatal("ambiguous match")
	}
	c := &entry{id: state.ID{3}, raw: []byte{3}, fee: 3, shortID: [8]byte{1}, slot: b.slot}
	if !p.insert(c, b) || len(p.Match(a.shortID)) != 1 || p.pageIDs != nil {
		t.Fatal("collision removal or eager page sort")
	}
}

func BenchmarkShortMatch(b *testing.B) {
	p := New(nil, nil, 1<<30)
	for i := range 10000 {
		id := state.ID{byte(i), byte(i >> 8)}
		p.insert(&entry{id: id, shortID: [8]byte{byte(i), byte(i >> 8)}, raw: []byte{1}, slot: slot{timestamp: uint64(i)}}, nil)
	}
	for b.Loop() {
		p.Match([8]byte{2})
	}
}

func TestEvictionRollback(t *testing.T) {
	p := New(nil, nil, 2000)
	makeEntry := func(id byte, fee uint64, size int) *entry {
		return &entry{id: state.ID{id}, slot: slot{timestamp: uint64(id)}, raw: make([]byte, size-384), fee: fee, order: uint64(id), pending: true}
	}
	for i := byte(1); i <= 4; i++ {
		if !p.insert(makeEntry(i, uint64(i), 500), nil) {
			t.Fatal(i)
		}
	}
	old := p.entries[state.ID{2}]
	if p.insert(makeEntry(5, 3, 1500), old) {
		t.Fatal("evicted a higher priority entry")
	}
	for _, kind := range []int{allEntries, pendingEntries} {
		h := &p.eviction[kind]
		if h.Len() != 4 || h.items[0].fee != 1 {
			t.Fatal("rollback lost entries")
		}
		for i, e := range h.items {
			if e.positions[kind] != i || p.entries[e.id] != e {
				t.Fatal("stale position")
			}
		}
	}
	if !p.insert(makeEntry(6, 5, 1500), old) || len(p.entries) != 2 || p.entries[state.ID{4}] == nil || p.used != 2000 || p.pending != 2000 {
		t.Fatal("multi-entry replacement")
	}
}
