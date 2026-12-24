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
	// Keep the candidate path and the active undo suffix needed to replay it.
	pinned := make(map[Hash]bool)
	retainAfter := tip
	for id := range s.intents {
		for !pinned[id] {
			if busy != nil && busy() {
				return nil
			}
			r, e := s.record(id)
			if e != nil {
				return e
			}
			active, e := s.active(r.Header.Height)
			if e != nil && !errors.Is(e, ErrMissing) {
				return e
			}
			if active == id {
				retainAfter = min(retainAfter, r.Header.Height)
				break
			}
			if r.Header.Height == 0 {
				return blockfile.ErrCorrupt
			}
			pinned[id] = true
			id = r.Header.PreviousBlockHash
		}
	}
	var candidates []victim
	pressure := limit != 0 && (s.used > limit || s.shrinking)
	s.shrinking = pressure
	target := limit / 100 * config.PruneTargetPercent
	records := s.alternatives
	if pressure {
		records = s.live
	}
	expiredByID := make(map[Hash]bool)
	for id, r := range records {
		if busy != nil && busy() {
			return nil
		}
		if r.height == 0 || id == s.tip {
			continue
		}
		_, side := s.alternatives[id]
		if pinned[id] || (!side && r.height > retainAfter) {
			continue
		}
		expired := false
		if side {
			h, parent := r.height-1, r.parent
			var path []Hash
			for {
				if busy != nil && busy() {
					return nil
				}
				if known, ok := expiredByID[parent]; ok {
					expired = known
					break
				}
				path = append(path, parent)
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
			for _, hash := range path {
				expiredByID[hash] = expired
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
	encoded, err := r.encode()
	if err != nil {
		return err
	}
	if err = b.Set(key('B', id), encoded, nil); err != nil {
		return err
	}
	if err = b.Commit(pebble.Sync); err != nil {
		return err
	}
	if _, side := s.alternatives[id]; !side {
		s.earliest = max(s.earliest, old.height+1)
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
	if len(s.dirty) == 0 {
		return nil
	}
	groups := make(map[segment][]Hash)
	for id, r := range s.live {
		if busy != nil && busy() {
			return nil
		}
		add := func(seg segment) {
			if s.dirty[seg] {
				ids := groups[seg]
				if len(ids) == 0 || ids[len(ids)-1] != id {
					groups[seg] = append(ids, id)
				}
			}
		}
		add(segment{false, r.body.File})
		for _, u := range r.undo {
			add(segment{true, u.File})
		}
	}
	// Reclaim empty files first, before allocating space for mixed files.
	for seg := range s.dirty {
		if busy != nil && busy() {
			return nil
		}
		if len(groups[seg]) != 0 {
			continue
		}
		f := s.files
		if seg.undo {
			f = s.undo
		}
		if err := f.Remove(seg.file); err != nil {
			return err
		}
		delete(s.dirty, seg)
	}
	for seg := range s.dirty {
		if busy != nil && busy() {
			return nil
		}
		f := s.files
		if seg.undo {
			f = s.undo
		}
		s.segmentKnown = false
		f.Rotate()
		for _, id := range groups[seg] {
			if busy != nil && busy() {
				return nil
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
			encoded, err := r.encode()
			if err != nil {
				return err
			}
			if err = s.db.Set(key('B', id), encoded, pebble.Sync); err != nil {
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
	return s.earliest
}

func (s *Store) updateEarliest() {
	s.earliest = 0
	id := s.tip
	for {
		r, ok := s.live[id]
		if !ok || r.height == 0 {
			return
		}
		if _, ok = s.live[r.parent]; !ok {
			s.earliest = r.height
			return
		}
		id = r.parent
	}
}
