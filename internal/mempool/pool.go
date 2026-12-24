// Package mempool maintains a bounded, volatile set of standalone transactions.
package mempool

import (
	"errors"
	"math/big"
	"sort"
	"sync"

	"galben.org/node/internal/config"
	"galben.org/node/internal/identity"
	"galben.org/node/internal/p2p"
	"galben.org/node/internal/protocol"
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
	positions [indexCount]int
	slot
	id         state.ID
	raw        []byte
	fee, order uint64
	pending    bool
	until      uint64
	source     state.ID
	cost       *big.Int
	shortID    p2p.Short
}

func (e *entry) size() uint64 { return uint64(len(e.raw)) + 384 }
func (e *entry) higher(other *entry) bool {
	return e.fee > other.fee || e.fee == other.fee && e.order < other.order
}

type Pool struct {
	eviction                                           [indexCount]evictionIndex
	mu                                                 sync.RWMutex
	validator                                          *validation.Validator
	parent                                             *state.View
	limit, used, pending, withdrawals, order, revision uint64
	entries                                            map[state.ID]*entry
	pageIDs                                            []state.ID
	short                                              map[p2p.Short][]*entry
	priority                                           []*entry
	indexRevision                                      uint64
	slots                                              map[slot]*entry
}

func New(v *validation.Validator, parent *state.View, limit uint64) *Pool {
	return &Pool{short: make(map[p2p.Short][]*entry), validator: v, parent: parent, limit: limit, entries: make(map[state.ID]*entry), slots: make(map[slot]*entry)}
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
	e := &entry{shortID: p2p.ShortID(raw), id: id, raw: raw, order: p.order + 1, pending: r.Status == validation.PendingFunding}
	switch x := tx.(type) {
	case *transaction.Transfer:
		e.until = x.ValidUntilHeight
		e.cost = new(big.Int).Add(x.Fee.Units(), x.Amount.Units())
		e.slot = slot{identity.DeriveAddress(x.SenderPublicKey), x.Timestamp, false}
		e.fee = x.Fee.Units().Uint64()
	case *transaction.BatchTransfer:
		e.until = x.ValidUntilHeight
		e.cost = x.Fee.Units()
		for _, r := range x.Recipients {
			e.cost.Add(e.cost, r.Amount.Units())
		}
		e.slot = slot{identity.DeriveAddress(x.SenderPublicKey), x.Timestamp, false}
		e.fee = x.Fee.Units().Uint64()
	case *transaction.GenesisWithdrawal:
		e.until = x.ValidUntilHeight
		e.source = x.GenesisTransactionHash
		e.cost = x.Amount.Units()
		e.slot = slot{x.RecipientAddress, x.Timestamp, true}
	}
	old := p.slots[e.slot]
	if old != nil {
		if e.withdrawal || e.fee <= old.fee || !transaction.SamePayment(raw, old.raw) {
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
	if p.priority != nil {
		return p.priority
	}
	a := make([]*entry, 0, len(p.entries))
	for _, e := range p.entries {
		a = append(a, e)
	}
	sort.Slice(a, func(i, j int) bool { return a[i].higher(a[j]) })
	p.priority = a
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
		p.track(x, false)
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
	for pending > capPending || wd > capWD || used > p.limit {
		kind := allEntries
		if pending > capPending {
			kind = pendingEntries
		} else if wd > capWD {
			kind = withdrawalEntries
		}
		a := p.eviction[kind].items
		if len(a) == 0 || !e.higher(a[0]) {
			for _, x := range victims {
				p.track(x, true)
			}
			return false
		}
		remove(a[0])
	}
	for _, x := range victims {
		p.unlink(x)
	}
	p.track(e, true)
	p.used, p.pending, p.withdrawals = used, pending, wd
	p.priority = nil
	p.short[e.shortID] = append(p.short[e.shortID], e)
	p.entries[e.id] = e
	p.slots[e.slot] = e
	p.revision++
	return true
}

func (p *Pool) unlink(x *entry) {
	p.priority = nil
	p.pageIDs = nil
	bucket := p.short[x.shortID]
	for i, item := range bucket {
		if item == x {
			last := len(bucket) - 1
			bucket[i] = bucket[last]
			bucket[last] = nil
			bucket = bucket[:last]
			break
		}
	}
	if len(bucket) == 0 {
		delete(p.short, x.shortID)
	} else {
		p.short[x.shortID] = bucket
	}
	delete(p.entries, x.id)
	delete(p.slots, x.slot)
}

func (p *Pool) drop(e *entry) {
	p.track(e, false)
	p.unlink(e)
	p.used -= e.size()
	if e.pending {
		p.pending -= e.size()
	}
	if e.withdrawal {
		p.withdrawals -= e.size()
	}
}

func (p *Pool) Rebase(parent *state.View, detached []transaction.Transaction, now uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	sameChain := p.parent.Config().ChainID == parent.Config().ChainID
	p.parent = parent
	if p.indexRevision == p.revision {
		p.indexRevision++
	}
	p.revision++
	for _, e := range p.entries {
		wasPending := e.pending
		if !sameChain || !e.eligible(parent, now) {
			p.drop(e)
			continue
		}
		if wasPending != e.pending {
			p.updateIndex(e, pendingEntries, e.pending)
			if e.pending {
				p.pending += e.size()
			} else {
				p.pending -= e.size()
			}
		}
	}
	// Preserve greedy admission order even when the remaining quota
	// can fit a smaller, lower-priority transaction.
	if left := p.limit / 100 * config.PendingFundingPercent; p.pending > left {
		for _, e := range p.sorted() {
			if !e.pending {
				continue
			}
			if e.size() > left {
				p.drop(e)
			} else {
				left -= e.size()
			}
		}
	}
	for _, tx := range detached {
		p.add(tx, now)
	}
}

// Snapshot returns independent copies in fee and arrival order.
func (p *Pool) Snapshot(parent state.Hash) ([]transaction.Transaction, uint64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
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

// Only entries admitted after full validation reach this path. All fields
// used here are owned by the pool, including the original signed bytes.
func (e *entry) eligible(parent *state.View, now uint64) bool {
	if !protocol.WithinClockLimit(e.timestamp, now) || transaction.CheckValidity(parent.Height()+1, e.until) != nil {
		return false
	}
	if e.withdrawal {
		if last, ok := parent.WithdrawalHistory(e.address); ok && e.timestamp <= last.Timestamp {
			return false
		}
		n, ok := parent.Reserve(e.source)
		return ok && n.Units().Cmp(e.cost) >= 0
	}
	if last, ok := parent.TransferHistory(e.address); ok && e.timestamp <= last.Timestamp {
		return false
	}
	a := parent.Account(e.address)
	funds := a.AvailableBalance.Units()
	funds.Add(funds, a.LockedBalance.Units()).Add(funds, a.ImmatureBalance.Units())
	e.pending = funds.Cmp(e.cost) < 0
	return true
}

// Candidates reads immutable transaction bytes in priority order.
// A single consumer advances the two independent cursors.
type Candidates struct {
	entries                []*entry
	transfers, withdrawals int
}

func (p *Pool) Candidates(parent state.Hash) (*Candidates, uint64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if parent != p.parent.Tip() {
		return nil, 0, state.ErrParent
	}
	return &Candidates{entries: p.sorted()}, p.revision, nil
}

func (c *Candidates) Next(withdrawal bool) (transaction.Transaction, error) {
	i := &c.transfers
	if withdrawal {
		i = &c.withdrawals
	}
	for *i < len(c.entries) {
		e := c.entries[*i]
		(*i)++
		if e.withdrawal == withdrawal {
			return transaction.Unmarshal(e.raw)
		}
	}
	return nil, nil
}
