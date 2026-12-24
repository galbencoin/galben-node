package service

import (
	"context"
	"errors"
	"sync"

	"galben.org/node/internal/block"
	"galben.org/node/internal/ledger"
	"galben.org/node/internal/p2p"
	chainsync "galben.org/node/internal/p2p/sync"
	"galben.org/node/internal/storage/disk"
	"github.com/libp2p/go-libp2p/core/peer"
)

func (s *Service) synchronize() {
	list := s.ranked()
	if len(list) == 0 {
		s.set(Offline)
		return
	}
	// Compare distinct tips, even when reported height and work are equal.
	visited := map[p2p.Hash]bool{}
	unresolved := map[p2p.Hash]bool{}
	for _, r := range list {
		if s.ctx.Err() != nil {
			return
		}
		if visited[r.status.Tip] || s.Ledger.View().Tip() == r.status.Tip {
			continue
		}
		s.mu.Lock()
		s.progress = Progress{Target: r.status.Tip, TargetHeight: r.status.Height, Dependency: r.status.Tip}
		s.mu.Unlock()
		err := s.Ledger.Compare(r.status.Tip)
		if err == nil || errors.Is(err, disk.ErrMissing) && s.follow(r, list) {
			visited[r.status.Tip] = true
		} else {
			unresolved[r.status.Tip] = true
			s.mu.Lock()
			if s.progress.Err == nil {
				s.progress.Err = err
			}
			s.mu.Unlock()
		}
	}
	base := s.Ledger.View()
	if s.Ledger.HasPendingActivation() {
		s.set(SyncingBlocks)
		return
	}
	for _, p := range s.ranked() {
		if p.status.Tip == base.Tip() {
			continue
		}
		if !visited[p.status.Tip] || s.Ledger.Compare(p.status.Tip) != nil {
			s.set(SyncingHeaders)
			if !unresolved[p.status.Tip] {
				s.signal()
			}
			return
		}
	}
	if s.Ledger.View() != base || s.Ledger.HasPendingActivation() {
		s.set(SyncingHeaders)
		s.signal()
		return
	}
	s.mu.Lock()
	if !s.closed && len(s.peers) > 0 {
		s.phase = Synced
		for _, p := range s.peers {
			if p.status.Tip != base.Tip() && !visited[p.status.Tip] {
				s.phase = SyncingHeaders
				break
			}
		}
	}
	synced := s.phase == Synced
	if synced {
		s.progress = Progress{ValidatedHeight: base.Height()}
	}
	s.mu.Unlock()
	if synced {
		s.run(func() { s.syncPool(list) })
	}
}
func (s *Service) follow(r remote, list []remote) bool {
	cursor := s.Ledger.Branch()
	var last p2p.Hash
	var height uint64
	for s.allowed(r.id) && s.ctx.Err() == nil {
		s.mu.Lock()
		current, ok := s.peers[r.id]
		s.mu.Unlock()
		if !ok || current.status.Tip != r.status.Tip {
			return false
		}
		s.set(SyncingHeaders)
		loc := chainsync.Locator(s.Ledger.View(), s.cfg.MaxPendingHeaders)
		if last != (p2p.Hash{}) {
			loc.Hashes = []p2p.Hash{last, s.net.GenesisBlockHash}
		}
		loc.Stop = r.status.Tip
		anchors := map[p2p.Hash]uint64{}
		for _, id := range loc.Hashes {
			rec, e := s.Ledger.Record(id)
			if e != nil {
				return false
			}
			anchors[id] = rec.Header.Height
		}
		raw, free, e := s.host.Request(s.ctx, r.id, p2p.MessageGetHeaders, loc.Bytes())
		if e != nil {
			return false
		}
		headers, e := p2p.ParseHeaders(raw, loc.Max)
		free()
		if e != nil {
			s.host.Fault(r.id, 30)
			return false
		}
		if len(headers) == 0 {
			return false
		}
		hashes, e := chainsync.Check(headers, anchors, s.net.GenesisBlockHash)
		if e != nil || headers[len(headers)-1].Height > r.status.Height {
			s.host.Fault(r.id, 30)
			return false
		}
		if height != 0 && headers[0].PreviousBlockHash != last {
			return false
		}
		s.set(SyncingBlocks)
		if !s.download(cursor, r, list, headers, hashes) {
			return false
		}
		last = hashes[len(hashes)-1]
		height = headers[len(headers)-1].Height
		if last == r.status.Tip {
			return height == r.status.Height
		}
		if len(headers) < int(loc.Max) {
			return false
		}
	}
	return false
}
func (s *Service) download(cursor *ledger.Branch, r remote, list []remote, headers []block.Header, hashes []p2p.Hash) bool {
	parallel := min(s.cfg.MaxConcurrentBlockDownloads, s.cfg.MaxSyncPeers, max(1, s.cfg.MemoryMiB/272))
	for offset := 0; offset < len(hashes); {
		n := min(parallel, len(hashes)-offset)
		frames := make([]frame, n)
		failures := make([]error, n)
		var wg sync.WaitGroup
		for j := range n {
			i := offset + j
			h, id := headers[i].Height, hashes[i]
			var sources []peer.ID
			for _, p := range list {
				if p.status.Earliest <= h && p.status.Height >= h && p.id != r.id {
					sources = append(sources, p.id)
				}
			}
			if r.status.Earliest <= h {
				sources = append([]peer.ID{r.id}, sources...)
			}
			if len(sources) == 0 {
				failures[j] = ErrNoSource
				continue
			}
			sources = sources[:min(len(sources), s.cfg.MaxSyncPeers)]
			start := i % len(sources)
			sources = append(sources[start:], sources[:start]...)
			wg.Add(1)
			go func() {
				defer wg.Done()
				if r.status.Height-h < 6 {
					frames[j], failures[j] = s.recent(s.ctx, id, sources)
				} else {
					frames[j], failures[j] = s.full(s.ctx, id, sources)
				}
			}()
		}
		wg.Wait()
		ok := true
		for i, f := range frames {
			frames[i] = frame{}
			if !ok {
				if f.release != nil {
					f.release()
				}
				continue
			}
			id := hashes[offset+i]
			s.mu.Lock()
			s.progress.Dependency = id
			s.mu.Unlock()
			err := failures[i]
			if err == nil {
				err = s.ctx.Err()
			}
			if err == nil {
				err = cursor.Adopt([][]byte{f.raw})
			}
			s.mu.Lock()
			if err != nil {
				ok = false
				s.progress.Err = err
			} else {
				s.progress.ValidatedHeight = headers[offset+i].Height
				s.progress.Dependency = p2p.Hash{}
			}
			s.mu.Unlock()
			if f.release != nil {
				f.release()
			}
		}
		if !ok {
			return false
		}
		offset += n
	}
	return true
}

// Retain a bounded window of parents. Long gaps use normal header sync.
func (s *Service) recoverParents(ctx context.Context, src peer.ID, h block.Header) bool {
	ids := s.sources(src)
	cursor := s.Ledger.Branch()
	var path []frame
	defer func() {
		for _, f := range path {
			if f.release != nil {
				f.release()
			}
		}
	}()
	for {
		if h.Height == 0 || ctx.Err() != nil {
			return false
		}
		id := h.PreviousBlockHash
		if h.Height == 1 && id != s.net.GenesisBlockHash {
			return false
		}
		if rec, e := s.Ledger.Record(id); e == nil {
			if rec.Header.Height != h.Height-1 {
				return false
			}
			break
		}
		if h.Height == 1 || len(path) >= min(128, s.cfg.MaxPendingHeaders) {
			return false
		}

		f, e := s.recent(ctx, id, ids)
		if e != nil {
			return false
		}
		var parent block.Header
		e = parent.UnmarshalBinary(f.raw[64 : 64+block.HeaderSize])
		path = append(path, f)
		if e != nil || parent.Height != h.Height-1 {
			return false
		}
		h = parent
	}
	for i := len(path) - 1; i >= 0; i-- {
		if ctx.Err() != nil {
			return false
		}
		f := path[i]
		e := cursor.Adopt([][]byte{f.raw})
		f.release()
		path[i] = frame{}
		if e != nil {
			return false
		}
	}
	return true
}
