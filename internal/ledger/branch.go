package ledger

import (
	"errors"
	"fmt"

	"galben.org/node/internal/block"
	"galben.org/node/internal/chain"
	"galben.org/node/internal/state"
	"galben.org/node/internal/storage/disk"
	"galben.org/node/internal/transaction"
	"galben.org/node/internal/validation"
)

func (l *Ledger) body(id state.Hash) ([]byte, error) {
	raw, err := l.db.Block(id)
	if errors.Is(err, disk.ErrMissing) && l.fetch != nil {
		raw, err = l.fetch(id)
	}
	if errors.Is(err, disk.ErrMissing) {
		return nil, fmt.Errorf("%w: %x", state.ErrContext, id)
	}
	if err != nil {
		return nil, err
	}
	if len(raw) < block.FixedSize || len(raw) > block.MaxBlockSize || state.Hash(raw[:block.HashSize]) != id {
		return nil, block.ErrHash
	}
	return raw, nil
}

func (l *Ledger) replay(parent *state.View, id state.Hash, save bool) (*state.View, error) {
	raw, err := l.body(id)
	if err != nil {
		return nil, err
	}
	var b block.Block
	if err = b.UnmarshalBinary(raw); err != nil {
		return nil, err
	}
	r := l.validator.ValidateBlock(parent, &b, l.now())
	if r.Err != nil {
		return nil, r.Err
	}
	if r.Status != validation.Valid {
		return nil, state.ErrContext
	}
	if save {
		if err = l.db.Save(&b, parent, r.View()); err != nil {
			return nil, err
		}
	}
	return r.View(), nil
}

func (l *Ledger) ancestor(height uint64) (*state.View, error) {
	v := l.active
	for v.Height() > height {
		data, err := l.db.Undo(v.Tip())
		if errors.Is(err, disk.ErrMissing) {
			break
		}
		if err != nil {
			return nil, err
		}
		v, err = v.Undo(data)
		if err != nil {
			return nil, err
		}
	}
	if v.Height() == height {
		return v, nil
	}
	v, err := l.db.Checkpoint(height)
	if errors.Is(err, disk.ErrMissing) {
		v = l.initial
	} else if err != nil {
		return nil, err
	}
	for v.Height() < height {
		id, e := l.db.ActiveHash(v.Height() + 1)
		if e != nil {
			return nil, e
		}
		v, e = l.replay(v, id, false)
		if e != nil {
			return nil, e
		}
	}
	return v, nil
}

// resolve rebuilds the exact branch from its common ancestor without
// publishing any provisional changes. A retention limit is never a fork rule.
func (l *Ledger) resolve(id state.Hash, save bool) (*state.View, uint64, error) {
	if root, err := l.db.ActiveHash(0); err != nil || root != l.initial.Tip() || root != l.active.Config().GenesisBlockHash {
		return nil, 0, state.ErrParent
	}
	if id == l.active.Tip() {
		return l.active, l.active.Height(), nil
	}
	var path []state.Hash
	for {
		r, err := l.db.Record(id)
		if errors.Is(err, disk.ErrMissing) {
			return nil, 0, fmt.Errorf("%w: %x", state.ErrContext, id)
		}
		if err != nil {
			return nil, 0, err
		}
		h := r.Header.Height
		if h <= l.active.Height() {
			active, e := l.db.ActiveHash(h)
			if e != nil {
				return nil, 0, e
			}
			if active == id {
				v, e := l.ancestor(h)
				if e != nil {
					return nil, 0, e
				}
				for i := len(path) - 1; i >= 0; i-- {
					v, e = l.replay(v, path[i], save)
					if e != nil {
						return nil, 0, e
					}
				}
				return v, h, nil
			}
		}
		if h == 0 {
			return nil, 0, state.ErrParent
		}
		path = append(path, id)
		id = r.Header.PreviousBlockHash
	}
}

func rank(v *state.View, active bool) chain.Rank {
	h, _ := v.Header(v.Height())
	return chain.Rank{Work: v.Work(), Height: v.Height(), Parent: h.PreviousBlockHash, Active: active}
}

func (l *Ledger) publish(v *state.View, fork uint64) error {
	genesis, ok := v.Header(0)
	root, err := genesis.Hash()
	if !ok || err != nil || root != l.initial.Tip() || root != v.Config().GenesisBlockHash {
		return state.ErrParent
	}
	old := l.active
	if !chain.Better(rank(v, false), rank(old, true)) {
		return nil
	}
	if err := l.db.Activate(old.Tip(), v); err != nil {
		return err
	}
	l.active = v
	l.dirty = true
	now := l.now()
	l.pool.Rebase(v, nil, now)
	// Stream detached transactions in original order. Missing historical
	// bodies must never veto a winning branch.
	for h := fork; h < old.Height(); {
		h++
		if h < v.Height() && v.Height()-h >= transaction.MaxTransactionValidityBlocks {
			continue
		}
		header, _ := old.Header(h)
		id, err := header.Hash()
		if err != nil {
			l.maintenanceErr = err
			continue
		}
		raw, err := l.body(id)
		if err != nil {
			l.maintenanceErr = err
			continue
		}
		var b block.Block
		if err = b.UnmarshalBinary(raw); err != nil {
			l.maintenanceErr = err
			continue
		}
		if err = b.Verify(old.Config().ChainID); err != nil {
			l.maintenanceErr = err
			continue
		}
		for _, tx := range b.Body[2:] {
			if tx.TypeCode() != transaction.TypeStakeDeposit {
				l.pool.Add(tx, now)
			}
		}
	}
	if n := l.cfg.SnapshotInterval; n != 0 && v.Height()%n == 0 {
		l.checkpoint = v
	}
	return nil
}

// Adopt evaluates a contiguous historical branch as one unit. Individual
// validated records may survive interruption, but the active tip changes once.
func (l *Ledger) Adopt(frames [][]byte) error {
	l.busy.Add(1)
	defer l.busy.Add(-1)
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return disk.ErrClosed
	}
	if len(frames) == 0 {
		return block.ErrFormat
	}
	var v *state.View
	var fork uint64
	for i, raw := range frames {
		var b block.Block
		if err := b.UnmarshalBinary(raw); err != nil {
			return err
		}
		if i == 0 {
			var err error
			v, fork, err = l.resolve(b.Header.PreviousBlockHash, true)
			if err != nil {
				return err
			}
		}
		r := l.validator.ValidateBlock(v, &b, l.now())
		if r.Err != nil {
			return r.Err
		}
		if r.Status != validation.Valid {
			return state.ErrContext
		}
		if err := l.db.Save(&b, v, r.View()); err != nil {
			return err
		}
		l.dirty = true
		v = r.View()
	}
	return l.publish(v, fork)
}
