package disk

import (
	"errors"
	"sort"

	"github.com/cockroachdb/pebble/v2"

	"galben.org/node/internal/block"
	"galben.org/node/internal/config"
	"galben.org/node/internal/storage/blockfile"
)

var ErrBusy = errors.New("foreground access in progress")

type liveRecord struct {
	height, size uint64
	parent       Hash
	body         blockfile.Ref
	undo         []blockfile.Ref
}

func (s *Store) track(id Hash, r Record) {
	if r.Body.Length != 0 {
		s.live[id] = liveRecord{r.Header.Height, r.Size(), r.Header.PreviousBlockHash, r.Body, r.Undo}
	}
}

type victim struct {
	id            Hash
	height        uint64
	side, expired bool
}

// Prune yields before publishing each deletion if foreground work arrives.
// A cancelled pass can be restarted without rebuilding any consensus state.
func (s *Store) Prune(busy func() bool) error {
	if !s.mu.TryLock() {
		return ErrBusy
	}
	defer s.mu.Unlock()
	return s.prune(s.cfg.PruneGiB*config.GiB, busy)
}

func (s *Store) prune(limit uint64, busy func() bool) error {
	if s.db == nil {
		return ErrClosed
	}
	if !s.initialized {
		return nil
	}
	tip := s.live[s.tip].height
	var candidates []victim
	pressure := limit != 0 && (s.used > limit || s.shrinking)
	s.shrinking = pressure
	target := limit / 100 * config.PruneTargetPercent
	records := s.alternatives
	if pressure {
		records = s.live
	}
	for id, r := range records {
		if busy != nil && busy() {
			return nil
		}
		if r.height == 0 || id == s.tip {
			continue
		}
		_, side := s.alternatives[id]
		expired := false
		if side {
			h, parent := r.height-1, r.parent
			for {
				if h < tip && tip-h > config.MaxAlternativeBranchDepth {
					expired = true
					break
				}
				hash, e := s.active(h)
				if e != nil && !errors.Is(e, ErrMissing) {
					return e
				}
				if hash == parent {
					break
				}
				if h == 0 {
					return blockfile.ErrCorrupt
				}
				prev, e := s.record(parent)
				if e != nil {
					return e
				}
				parent = prev.Header.PreviousBlockHash
				h--
			}
		}
		if expired || pressure {
			candidates = append(candidates, victim{id, r.height, side, expired})
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.expired != b.expired {
			return a.expired
		}
		if a.side != b.side {
			return a.side
		}
		return a.height < b.height
	})
	for _, v := range candidates {
		if !v.expired && s.used <= target {
			break
		}
		if busy != nil && busy() {
			return nil
		}
		if err := s.drop(v.id); err != nil {
			return err
		}
	}
	s.shrinking = false
	return s.compact(busy)
}

func (s *Store) drop(id Hash) error {
	r, err := s.record(id)
	if err != nil {
		return err
	}
	b := s.db.NewBatch()
	defer b.Close()
	if s.cfg.TxIndex || s.cfg.AddressIndex {
		raw, e := s.files.Read(r.Body)
		if e != nil {
			return e
		}
		var body block.Block
		if e = body.UnmarshalBinary(raw); e != nil {
			return e
		}
		if e = s.index(b, &body, true); e != nil {
			return e
		}
	}
	old := s.live[id]
	r.Body = blockfile.Ref{}
	r.Undo = nil
	if err = b.Set(key('B', id), r.encode(), nil); err != nil {
		return err
	}
	if err = b.Commit(pebble.Sync); err != nil {
		return err
	}
	delete(s.live, id)
	delete(s.alternatives, id)
	s.used -= old.size
	s.dirty[segment{false, old.body.File}] = true
	for _, ref := range old.undo {
		s.dirty[segment{true, ref.File}] = true
	}
	return nil
}

type segment struct {
	undo bool
	file uint64
}

// Move surviving records before unlinking a mixed segment. Each reference
// switch is durable, so a crash leaves only unreferenced bytes to reclaim.
func (s *Store) compact(busy func() bool) error {
	for seg := range s.dirty {
		f := s.files
		if seg.undo {
			f = s.undo
		}
		f.Rotate()
		for id, live := range s.live {
			if busy != nil && busy() {
				return nil
			}
			match := !seg.undo && live.body.File == seg.file
			if seg.undo {
				for _, u := range live.undo {
					if u.File == seg.file {
						match = true
						break
					}
				}
			}
			if !match {
				continue
			}
			r, err := s.record(id)
			if err != nil {
				return err
			}
			move := func(ref *blockfile.Ref) error {
				data, e := f.Read(*ref)
				if e != nil {
					return e
				}
				*ref, e = f.Append(data)
				return e
			}
			if seg.undo {
				for i, u := range r.Undo {
					if u.File == seg.file {
						if err = move(&r.Undo[i]); err != nil {
							return err
						}
					}
				}
			} else if err = move(&r.Body); err != nil {
				return err
			}
			if err = s.db.Set(key('B', id), r.encode(), pebble.Sync); err != nil {
				return err
			}
			s.track(id, r)
			if _, ok := s.alternatives[id]; ok {
				s.alternatives[id] = s.live[id]
			}
		}
		if err := f.Remove(seg.file); err != nil {
			return err
		}
		delete(s.dirty, seg)
	}
	return nil
}

// Earliest returns the beginning of the continuous, locally available suffix.
func (s *Store) Earliest() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id := s.tip
	for {
		r, ok := s.live[id]
		if !ok || r.height == 0 {
			return 0
		}
		if _, ok = s.live[r.parent]; !ok {
			return r.height
		}
		id = r.parent
	}
}
