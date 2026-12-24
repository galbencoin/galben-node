package validation

import (
	"bytes"
	"errors"
	"math/big"
	"sync"
	"time"

	"galben.org/node/internal/block"
	"galben.org/node/internal/chain"
	"galben.org/node/internal/identity"
	"galben.org/node/internal/p2p"
	"galben.org/node/internal/protocol"
	"galben.org/node/internal/state"
)

var ErrCapacity = errors.New("local candidate queue limit reached")

type producer struct {
	parent  state.Hash
	address identity.Address
}
type entry struct {
	raw               []byte
	hash              state.Hash
	owner             producer
	order, activation uint64
	work              *big.Int
}
type reservation struct {
	hash                        state.Hash
	work                        *big.Int
	order, received, activation uint64
	open                        bool
}

func (r reservation) live(now uint64) bool {
	return r.open && now >= r.received && now-r.received < p2p.BlockReconstructionTimeout
}

// Pending keeps immutable wire frames, not unbounded provisional account trees.
// Each queue belongs to one network. The clock returns current Unix seconds.
type Pending struct {
	mu        sync.Mutex
	validator *Validator
	now       func() uint64
	seq, used uint64
	ready     map[producer]*entry
	future    map[state.Hash]*entry
	reserved  map[producer]reservation
	waits     map[state.Hash]producer
	delivered map[state.Hash]state.Hash
}

func (v *Validator) NewPending(now func() uint64) *Pending {
	if now == nil {
		now = func() uint64 { return uint64(time.Now().Unix()) }
	}
	return &Pending{
		validator: v, now: now,
		ready:     make(map[producer]*entry),
		future:    make(map[state.Hash]*entry),
		reserved:  make(map[producer]reservation),
		waits:     make(map[state.Hash]producer),
		delivered: make(map[state.Hash]state.Hash),
	}
}

func owner(h *block.Header) producer {
	return producer{h.PreviousBlockHash, identity.DeriveAddress(h.PublicKey)}
}

// Reserve is called after the compact announcement passes preliminary checks.
// Closed reservations remain as tombstones until the parent is retired.
func (q *Pending) Reserve(h block.Header, hash state.Hash) bool {
	return q.ReserveArrival(h, hash, q.Arrival())
}

// Arrival is captured before preliminary checks. Sequence is shared with Submit.
type Arrival struct{ order, received uint64 }

func (q *Pending) Arrival() Arrival {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.seq++
	return Arrival{q.seq, q.now()}
}

func (q *Pending) ReserveArrival(h block.Header, hash state.Hash, a Arrival) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if a.order == 0 || a.order > q.seq {
		return false
	}
	k := owner(&h)
	if _, used := q.reserved[k]; used || q.ready[k] != nil || len(q.reserved) >= q.validator.limits.MaxPendingBlocks {
		return false
	}
	work, err := chain.BlockWork(h.Height, h.PowTarget)
	if err != nil || h.Height == 0 {
		return false
	}
	q.reserved[k] = reservation{hash, work, a.order, a.received, h.ActivationTimestamp, true}
	return true
}

func (q *Pending) Cancel(h block.Header, hash state.Hash) {
	q.mu.Lock()
	defer q.mu.Unlock()
	k := owner(&h)
	if r, ok := q.reserved[k]; ok && r.hash == hash {
		r.open = false
		q.reserved[k] = r
	}
}

func (q *Pending) Stats() (pending, future int, wireBytes uint64) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.ready), len(q.future), q.used
}

// Submit validates outside the queue lock. Only fully validated blocks can
// occupy a producer's slot. Future frames have no priority or slot rights.
func (q *Pending) Submit(parent *state.View, raw []byte) Result {
	if len(raw) < block.FixedSize || len(raw) > block.MaxBlockSize {
		return failure(block.ErrFormat)
	}
	var h block.Header
	if err := h.UnmarshalBinary(raw[block.HashSize : block.HashSize+block.HeaderSize]); err != nil {
		return failure(err)
	}
	hash := state.Hash(raw[:block.HashSize])
	k := owner(&h)
	q.mu.Lock()
	stored := q.ready[k]
	_, seen := q.delivered[hash]
	q.mu.Unlock()
	if seen || (stored != nil && stored.hash == hash) {
		return Result{Status: Duplicate}
	}
	r := q.validator.ValidateBytes(parent, raw, q.now())
	if r.Status == Invalid {
		q.Cancel(h, hash)
		return r
	}
	if r.Status == MissingContext {
		return r
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if _, seen := q.delivered[hash]; seen {
		return Result{Status: Duplicate}
	}
	l := q.validator.limits
	size := uint64(len(raw))
	full := Result{Status: ResourceLimit, Err: ErrCapacity}
	if r.Status == PendingValidation {
		if q.future[hash] != nil {
			return Result{Status: Duplicate}
		}
		if len(q.future) >= l.MaxFutureBlocks || size > l.MaxPendingBlocksMemory-q.used {
			return full
		}
		q.future[hash] = &entry{raw: bytes.Clone(raw), owner: k, hash: hash, activation: h.Timestamp}
		q.used += size
		return r
	}
	if old := q.future[hash]; old != nil {
		delete(q.future, hash)
		q.used -= uint64(len(old.raw))
	}
	if q.ready[k] != nil {
		return Result{Status: Duplicate}
	}
	if len(q.ready) >= l.MaxPendingBlocks || size > l.MaxPendingBlocksMemory-q.used {
		return full
	}
	q.seq++
	order := q.seq
	if res, ok := q.reserved[k]; ok {
		if res.hash == hash && res.live(q.now()) {
			order = res.order
		}
		res.open = false
		q.reserved[k] = res
	}
	work := new(big.Int).Sub(r.View().Work(), parent.Work())
	q.ready[k] = &entry{bytes.Clone(raw), hash, k, order, h.ActivationTimestamp, work}
	q.used += size
	// Activation is mediated by Take, which rechecks the context.
	return Result{Status: r.Status}
}

// RetryFuture rechecks frames when their timestamp enters the clock window.
func (q *Pending) RetryFuture(parent *state.View) []Result {
	if parent == nil {
		return []Result{failure(state.ErrContext)}
	}
	q.mu.Lock()
	now := q.now()
	var due []*entry
	for hash, e := range q.future {
		if e.owner.parent == parent.Tip() && protocol.WithinClockLimit(e.activation, now) {
			due = append(due, e)
			delete(q.future, hash)
			q.used -= uint64(len(e.raw))
		}
	}
	q.mu.Unlock()
	out := make([]Result, 0, len(due))
	for _, e := range due {
		out = append(out, q.Submit(parent, e.raw))
	}
	return out
}

// best selects only siblings. Work takes precedence over local arrival order.
func (q *Pending) best(parent state.Hash, now uint64) *entry {
	var best *entry
	for _, e := range q.ready {
		if e.owner.parent != parent || e.activation > now {
			continue
		}
		if best == nil || e.work.Cmp(best.work) > 0 || (e.work.Cmp(best.work) == 0 && e.order < best.order) {
			best = e
		}
	}
	if best == nil {
		return nil
	}
	if k, ok := q.waits[best.hash]; ok {
		if r := q.reserved[k]; r.live(now) && r.activation <= now {
			return nil
		}
		return best
	}
	var first producer
	var order uint64
	for k, r := range q.reserved {
		if k.parent == parent && r.order < best.order && r.activation <= now && r.live(now) && r.work.Cmp(best.work) == 0 && (order == 0 || r.order < order) {
			first, order = k, r.order
		}
	}
	if order != 0 {
		q.waits[best.hash] = first
		return nil
	}
	return best
}

// Take returns a freshly validated eligible sibling and its original bytes.
// Other siblings remain available as alternatives for the chain selector.
func (q *Pending) Take(parent *state.View) (Result, []byte, bool) {
	if parent == nil {
		return failure(state.ErrContext), nil, false
	}
	q.mu.Lock()
	e := q.best(parent.Tip(), q.now())
	q.mu.Unlock()
	if e == nil {
		return Result{}, nil, false
	}
	r := q.validator.ValidateBytes(parent, e.raw, q.now())
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.best(parent.Tip(), q.now()) != e || r.Status != Valid {
		return r, nil, false
	}
	q.delivered[e.hash] = e.owner.parent
	delete(q.ready, e.owner)
	delete(q.waits, e.hash)
	q.used -= uint64(len(e.raw))
	return r, e.raw, true
}

// Retire releases a parent's local queue after its alternatives have been handed off.
func (q *Pending) Retire(parent state.Hash) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for hash, p := range q.delivered {
		if p == parent {
			delete(q.delivered, hash)
		}
	}
	for k, r := range q.reserved {
		if k.parent == parent {
			delete(q.reserved, k)
			delete(q.waits, r.hash)
		}
	}
	for k, e := range q.ready {
		if k.parent == parent {
			delete(q.ready, k)
			delete(q.waits, e.hash)
			q.used -= uint64(len(e.raw))
		}
	}
	for hash, e := range q.future {
		if e.owner.parent == parent {
			delete(q.future, hash)
			q.used -= uint64(len(e.raw))
		}
	}
}

// Release lets a candidate be retried after a failed storage commit.
func (q *Pending) Release(id state.Hash) { q.mu.Lock(); defer q.mu.Unlock(); delete(q.delivered, id) }
func (q *Pending) HasParent(id state.Hash) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	for k := range q.ready {
		if k.parent == id {
			return true
		}
	}
	for _, e := range q.future {
		if e.owner.parent == id {
			return true
		}
	}
	return false
}

// DeferContext shares the bounded future-frame budget. Unverified frames
// receive neither a producer slot nor arrival priority.
func (q *Pending) DeferContext(raw []byte) Result {
	if len(raw) < block.FixedSize || len(raw) > block.MaxBlockSize {
		return failure(block.ErrFormat)
	}
	var h block.Header
	if err := h.UnmarshalBinary(raw[block.HashSize : block.HashSize+block.HeaderSize]); err != nil {
		return failure(err)
	}
	hash, err := h.Hash()
	if err != nil || hash != state.Hash(raw[:block.HashSize]) || h.Height == 0 {
		return failure(block.ErrHash)
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.future[hash] != nil {
		return Result{Status: Duplicate}
	}
	l := q.validator.limits
	if len(q.future) >= l.MaxFutureBlocks || uint64(len(raw)) > l.MaxPendingBlocksMemory-q.used {
		return Result{Status: ResourceLimit, Err: ErrCapacity}
	}
	q.future[hash] = &entry{raw: bytes.Clone(raw), owner: owner(&h), hash: hash, activation: h.Timestamp}
	q.used += uint64(len(raw))
	return Result{Status: MissingContext, Err: state.ErrContext}
}

// ReadyFrame only serves candidates that passed complete prevalidation.
func (q *Pending) ReadyFrame(id state.Hash) []byte {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, e := range q.ready {
		if e.hash == id {
			return bytes.Clone(e.raw)
		}
	}
	return nil
}

func (q *Pending) ReadySize(id state.Hash) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, e := range q.ready {
		if e.hash == id {
			return len(e.raw)
		}
	}
	return 0
}
