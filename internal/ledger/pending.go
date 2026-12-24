package ledger

import (
	"errors"
	"sort"

	"galben.org/node/internal/block"
	"galben.org/node/internal/state"
	"galben.org/node/internal/storage/disk"
	"galben.org/node/internal/validation"
)

func (l *Ledger) Reserve(h block.Header, id state.Hash) bool { return l.queue.Reserve(h, id) }
func (l *Ledger) Cancel(h block.Header, id state.Hash)       { l.queue.Cancel(h, id) }

// Submit queues a candidate. Process is also called by the host on clock
// boundaries to retry future frames and release eligible siblings.
func (l *Ledger) Submit(raw []byte) validation.Result {
	l.busy.Add(1)
	defer l.busy.Add(-1)
	return l.submit(raw, nil)
}

// Validation against immutable parents can proceed concurrently. Serialize
// only the handoff to fork choice and the durable commit.
func (l *Ledger) submit(raw []byte, expected *state.View) validation.Result {
	l.mu.RLock()
	parent, r := l.enqueue(raw, expected)
	l.mu.RUnlock()
	if parent == nil && r.Status != validation.MissingContext {
		return r
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return validation.Result{Err: disk.ErrClosed}
	}
	if expected != nil && expected != l.active {
		return validation.Result{Err: state.ErrParent}
	}
	if parent == nil {
		if errors.Is(r.Err, state.ErrContext) {
			deferred := l.queue.DeferContext(raw)
			if deferred.Status != validation.MissingContext {
				return deferred
			}
			var h block.Header
			if err := h.UnmarshalBinary(raw[block.HashSize : block.HashSize+block.HeaderSize]); err != nil {
				return validation.Result{Err: err}
			}
			l.schedule(h.PreviousBlockHash)
		}
		return r
	}
	if !l.queue.HasParent(parent.Tip()) {
		return r
	}
	l.schedule(parent.Tip())
	if r.Status == validation.Valid {
		if err := l.process(parent.Tip()); err != nil {
			return validation.Result{Status: validation.MissingContext, Err: err}
		}
	}
	return r
}

func (l *Ledger) enqueue(raw []byte, expected *state.View) (*state.View, validation.Result) {
	if expected != nil && expected != l.active {
		return nil, validation.Result{Err: state.ErrParent}
	}
	if l.closed {
		return nil, validation.Result{Err: disk.ErrClosed}
	}
	if len(raw) < block.FixedSize || len(raw) > block.MaxBlockSize {
		return nil, validation.Result{Err: block.ErrFormat}
	}
	var h block.Header
	if err := h.UnmarshalBinary(raw[block.HashSize : block.HashSize+block.HeaderSize]); err != nil {
		return nil, validation.Result{Err: err}
	}
	id := state.Hash(raw[:block.HashSize])
	if rec, e := l.db.Record(id); e == nil && rec.Body.Length != 0 {
		active, err := l.db.ActiveHash(rec.Header.Height)
		if err == nil && active == id {
			return nil, validation.Result{Status: validation.Duplicate}
		}
	}
	parent, _, err := l.resolve(h.PreviousBlockHash, false)
	if err != nil {
		return nil, validation.Result{Status: validation.MissingContext, Err: err}
	}
	r := l.queue.Submit(parent, raw)
	if r.Status == validation.PendingActivation || r.Status == validation.PendingValidation || r.Status == validation.Valid {
		return parent, r
	}
	return nil, r
}

func (l *Ledger) Process() error {
	l.busy.Add(1)
	defer l.busy.Add(-1)
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return disk.ErrClosed
	}
	var err error
	for _, id := range l.order() {
		if e := l.process(id); e != nil {
			err = errors.Join(err, e)
		}
	}
	return err
}

func (l *Ledger) process(id state.Hash) error {
	parent, fork, err := l.resolve(id, true)
	if err != nil {
		return err
	}
	l.queue.RetryFuture(parent)
	for {
		r, raw, ok := l.queue.Take(parent)
		if !ok {
			break
		}
		var b block.Block
		if err = b.UnmarshalBinary(raw); err != nil {
			return err
		}
		if err = l.db.Save(&b, parent, r.View()); err != nil {
			l.queue.Release(b.Hash)
			return err
		}
		l.dirty = true
		if err = l.publish(r.View(), fork); err != nil {
			l.queue.Release(b.Hash)
			return err
		}
	}
	if !l.queue.HasParent(id) {
		delete(l.pending, id)
		l.queue.Retire(id)
	}
	return nil
}

func (l *Ledger) order() []state.Hash {
	ids := make([]state.Hash, 0, len(l.pending))
	for id := range l.pending {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return l.pending[ids[i]] < l.pending[ids[j]] })
	return ids
}

func (l *Ledger) schedule(id state.Hash) {
	if l.pending[id] == 0 {
		l.sequence++
		l.pending[id] = l.sequence
	}
}
