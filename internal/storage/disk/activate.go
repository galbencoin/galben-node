package disk

import (
	"bytes"
	"errors"

	"github.com/cockroachdb/pebble/v2"

	"galben.org/node/internal/block"
	"galben.org/node/internal/state"
	"galben.org/node/internal/storage/blockfile"
)

func (s *Store) discard(g byte) error {
	b := s.db.NewBatch()
	defer b.Close()
	for _, p := range []byte{'H' + g, 'D' + g} {
		if err := b.DeleteRange([]byte{p}, []byte{p + 1}, nil); err != nil {
			return err
		}
	}
	return b.Commit(pebble.Sync)
}

func storeRecord(b *pebble.Batch, g byte, r state.Record) error {
	k := append([]byte{'D' + g}, r.Key...)
	if !r.Present {
		return b.Delete(k, nil)
	}
	return b.Set(k, r.Value[:], nil)
}

// A normal extension takes one synchronous batch. A reorganization builds a
// separate generation in bounded batches. "current" is the commit record:
// recovery discards the other generation on either side of the atomic switch.
func (s *Store) Activate(previous Hash, v *state.View) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return ErrClosed
	}
	if previous != s.tip || v == nil || v.Config() != s.net {
		return state.ErrParent
	}
	if err := s.checkSpace(); err != nil {
		return err
	}
	tip, err := s.record(v.Tip())
	if err != nil {
		return err
	}
	if tip.Body.Length == 0 {
		return ErrMissing
	}
	g := s.generation
	var alternatives map[Hash]liveRecord
	batch := s.db.NewBatch()
	defer func() { batch.Close() }()
	if s.initialized && tip.Header.PreviousBlockHash == previous {
		for _, k := range v.ChangedKeys() {
			if err = storeRecord(batch, g, v.Record(k)); err != nil {
				return err
			}
		}
		id := v.Tip()
		if err = batch.Set(at('H'+g, v.Height()), id[:], nil); err != nil {
			return err
		}
	} else {
		g = 1 - g
		alternatives = make(map[Hash]liveRecord)
		for id, r := range s.live {
			alternatives[id] = r
		}
		if err = s.discard(g); err != nil {
			return err
		}
		flush := func() error {
			if batch.Len() < 16<<20 {
				return nil
			}
			if e := s.checkSpace(); e != nil {
				return e
			}
			if e := batch.Commit(pebble.Sync); e != nil {
				return e
			}
			batch.Close()
			batch = s.db.NewBatch()
			return nil
		}
		if err = v.Walk(func(r state.Record) error {
			if e := storeRecord(batch, g, r); e != nil {
				return e
			}
			return flush()
		}); err != nil {
			return err
		}
		for h := uint64(0); ; h++ {
			header, ok := v.Header(h)
			if !ok {
				return state.ErrContext
			}
			id, e := header.Hash()
			if e != nil {
				return e
			}
			delete(alternatives, id)
			if e = batch.Set(at('H'+g, h), id[:], nil); e != nil {
				return e
			}
			if e = flush(); e != nil {
				return e
			}
			if h == v.Height() {
				break
			}
		}
	}
	if err = batch.Delete(key('J', v.Tip()), nil); err != nil {
		return err
	}
	marker := append([]byte{g}, v.Metadata()...)
	if err = batch.Set([]byte("current"), marker, nil); err != nil {
		return err
	}
	if err = batch.Commit(pebble.Sync); err != nil {
		current, readErr := s.get([]byte("current"))
		if readErr != nil || !bytes.Equal(current, marker) {
			return errors.Join(err, readErr)
		}
	}
	if alternatives != nil {
		s.alternatives = alternatives
	} else {
		delete(s.alternatives, v.Tip())
	}
	s.tip = v.Tip()
	s.initialized = true
	s.generation = g
	delete(s.intents, s.tip)
	if alternatives != nil {
		s.updateEarliest()
	}
	return nil
}

func (s *Store) Restore() (*state.View, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.initialized {
		return nil, ErrMissing
	}
	meta, err := s.get([]byte("current"))
	if err != nil {
		return nil, err
	}
	v, err := s.restore(meta[1:], func(visit func(state.Record) error) error {
		return s.scan([]byte{'D' + s.generation}, func(k, data []byte) error {
			if len(data) != 16 {
				return blockfile.ErrCorrupt
			}
			return visit(state.Record{Key: string(k[1:]), Value: state.Amount(data), Present: true})
		})
	})
	if errors.Is(err, ErrMissing) {
		return nil, blockfile.ErrCorrupt
	}
	return v, err
}

func (s *Store) restore(meta []byte, scan func(func(state.Record) error) error) (*state.View, error) {
	return state.Restore(s.net, meta, func(h uint64) (block.Header, error) {
		id, e := s.active(h)
		if e != nil {
			return block.Header{}, e
		}
		r, e := s.record(id)
		return r.Header, e
	}, scan)
}
