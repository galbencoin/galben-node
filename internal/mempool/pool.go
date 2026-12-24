// Package mempool maintains a bounded, volatile set of standalone transactions.
package mempool

import (
	"bytes"
	"errors"
	"sort"
	"sync"

	"galben.org/node/internal/config"
	"galben.org/node/internal/identity"
	"galben.org/node/internal/state"
	"galben.org/node/internal/transaction"
	"galben.org/node/internal/validation"
)

var ErrConflict = errors.New("conflicting transaction or insufficient fee increase")

type slot struct {
	address    state.Address
	timestamp  uint64
	withdrawal bool
}

type entry struct {
	slot
	id         state.ID
	raw        []byte
	fee, order uint64
	pending    bool
}

func (e *entry) size() uint64 { return uint64(len(e.raw)) + 384 }
func (e *entry) higher(other *entry) bool {
	return e.fee > other.fee || e.fee == other.fee && e.order < other.order
}

type Pool struct {
	mu                                                 sync.RWMutex
	validator                                          *validation.Validator
	parent                                             *state.View
	limit, used, pending, withdrawals, order, revision uint64
	entries                                            map[state.ID]*entry
	pageIDs                                            []state.ID
	short                                              map[[8]byte]*entry
	indexRevision                                      uint64
	slots                                              map[slot]*entry
}

func New(v *validation.Validator, parent *state.View, limit uint64) *Pool {
	return &Pool{validator: v, parent: parent, limit: limit, entries: make(map[state.ID]*entry), slots: make(map[slot]*entry)}
}

func (p *Pool) Stats() (count int, used, pending, revision uint64) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return len(p.entries), p.used, p.pending, p.revision
}

func (p *Pool) Add(tx transaction.Transaction, now uint64) validation.Result {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.add(tx, now)
}

func (p *Pool) add(tx transaction.Transaction, now uint64) validation.Result {
	ctx := transaction.Context{ChainID: p.parent.Config().ChainID}
	id, err := ctx.Hash(tx)
	if err != nil {
		return validation.Result{Err: err}
	}
	if p.entries[id] != nil {
		return validation.Result{Status: validation.Duplicate}
	}
	r := p.validator.ValidateTransaction(p.parent, tx, now)
	if r.Status != validation.Valid && r.Status != validation.PendingFunding {
		return r
	}
	raw, err := transaction.Marshal(tx)
	if err != nil {
		return validation.Result{Err: err}
	}
	e := &entry{id: id, raw: raw, order: p.order + 1, pending: r.Status == validation.PendingFunding}
	switch x := tx.(type) {
	case *transaction.Transfer:
		e.slot = slot{identity.DeriveAddress(x.SenderPublicKey), x.Timestamp, false}
		e.fee = x.Fee.Units().Uint64()
	case *transaction.BatchTransfer:
		e.slot = slot{identity.DeriveAddress(x.SenderPublicKey), x.Timestamp, false}
		e.fee = x.Fee.Units().Uint64()
	case *transaction.GenesisWithdrawal:
		e.slot = slot{x.RecipientAddress, x.Timestamp, true}
	}
	old := p.slots[e.slot]
	if old != nil {
		end := len(raw) - identity.SignatureSize - len(state.Amount{})
		if e.withdrawal || e.fee <= old.fee || len(raw) != len(old.raw) || !bytes.Equal(raw[:end], old.raw[:end]) {
			return validation.Result{Err: ErrConflict}
		}
	}
	if !p.insert(e, old) {
		return validation.Result{Status: validation.ResourceLimit, Err: validation.ErrCapacity}
	}
	p.order = e.order
	return r
}

func (p *Pool) sorted() []*entry {
	a := make([]*entry, 0, len(p.entries))
	for _, e := range p.entries {
		a = append(a, e)
	}
	sort.Slice(a, func(i, j int) bool { return a[i].higher(a[j]) })
	return a
}

// Plan all evictions before altering the original set, including replacements.
func (p *Pool) insert(e, old *entry) bool {
	used, pending, wd := p.used+e.size(), p.pending, p.withdrawals
	if e.pending {
		pending += e.size()
	}
	if e.withdrawal {
		wd += e.size()
	}
	var victims []*entry
	remove := func(x *entry) {
		victims = append(victims, x)
		used -= x.size()
		if x.pending {
			pending -= x.size()
		}
		if x.withdrawal {
			wd -= x.size()
		}
	}
	if old != nil {
		remove(old)
	}
	capPending := p.limit / 100 * config.PendingFundingPercent
	capWD := p.limit / 10
	if pending > capPending || wd > capWD || used > p.limit {
		list := p.sorted()
		for pass := 0; pass < 2; pass++ {
			for i := len(list) - 1; i >= 0; i-- {
				x := list[i]
				if x == nil || x == old || !e.higher(x) {
					continue
				}
				if pass == 0 && (pending > capPending && x.pending || wd > capWD && x.withdrawal) || pass == 1 && used > p.limit {
					remove(x)
					list[i] = nil
				}
			}
		}
		if pending > capPending || wd > capWD || used > p.limit {
			return false
		}
	}
	for _, x := range victims {
		delete(p.entries, x.id)
		delete(p.slots, x.slot)
	}
	p.used, p.pending, p.withdrawals = used, pending, wd
	p.entries[e.id] = e
	p.slots[e.slot] = e
	p.revision++
	return true
}

func (p *Pool) Rebase(parent *state.View, detached []transaction.Transaction, now uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	list := p.sorted()
	clear(p.entries)
	clear(p.slots)
	p.used, p.pending, p.withdrawals = 0, 0, 0
	p.parent = parent
	p.revision++
	for _, e := range list {
		tx, err := transaction.Unmarshal(e.raw)
		if err != nil {
			continue
		}
		r := p.validator.ValidateTransaction(parent, tx, now)
		if r.Status == validation.Valid || r.Status == validation.PendingFunding {
			e.pending = r.Status == validation.PendingFunding
			p.insert(e, nil)
		}
	}
	for _, tx := range detached {
		p.add(tx, now)
	}
}

// Snapshot returns independent copies in fee and arrival order.
func (p *Pool) Snapshot(parent state.Hash) ([]transaction.Transaction, uint64, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if parent != p.parent.Tip() {
		return nil, 0, state.ErrParent
	}
	result := make([]transaction.Transaction, 0, len(p.entries))
	for _, e := range p.sorted() {
		tx, err := transaction.Unmarshal(e.raw)
		if err != nil {
			return nil, 0, err
		}
		result = append(result, tx)
	}
	return result, p.revision, nil
}
