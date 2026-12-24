package service

import (
	"context"
	"sync"

	"galben.org/node/internal/block"
	"galben.org/node/internal/p2p"
	chainsync "galben.org/node/internal/p2p/sync"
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
		if _, e := s.Ledger.Record(r.status.Tip); e == nil {
			continue
		}
		if s.follow(r, list) {
			visited[r.status.Tip] = true
		} else {
			s.mu.Lock()
			current, ok := s.peers[r.id]
			if ok && current.status.Tip == r.status.Tip {
				current.stalled++
				s.peers[r.id] = current
				unresolved[r.status.Tip] = true
			}
			s.mu.Unlock()
			if current.stalled > s.cfg.MaxRequestRetries {
				s.host.Network().ClosePeer(r.id)
			}
		}
	}
	for tip := range unresolved {
		if visited[tip] {
			continue
		}
		s.set(SyncingHeaders)
		return
	}
	s.set(Synced)
	s.run(func() { s.syncPool(list) })
}
func (s *Service) follow(r remote, list []remote) bool {
	var last p2p.Hash
	var height uint64
	for s.allowed(r.id) && s.ctx.Err() == nil {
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
		if !s.download(r, list, headers, hashes) {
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
func (s *Service) download(r remote, list []remote, headers []block.Header, hashes []p2p.Hash) bool {
	parallel := min(s.cfg.MaxConcurrentBlockDownloads, s.cfg.MaxSyncPeers, max(1, s.cfg.MemoryMiB/272))
	for offset := 0; offset < len(hashes); {
		n := min(parallel, len(hashes)-offset)
		frames := make([]frame, n)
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
				continue
			}
			sources = sources[:min(len(sources), s.cfg.MaxSyncPeers)]
			start := i % len(sources)
			sources = append(sources[start:], sources[:start]...)
			wg.Add(1)
			go func() {
				defer wg.Done()
				if r.status.Height-h < 6 {
					frames[j], _ = s.recent(s.ctx, id, sources)
				} else {
					frames[j], _ = s.full(s.ctx, id, sources)
				}
			}()
		}
		wg.Wait()
		ok := true
		for _, f := range frames {
			if f.raw == nil {
				ok = false
				continue
			}
			if ok && s.Ledger.Adopt([][]byte{f.raw}) != nil {
				ok = false
			}
			f.release()
		}
		if !ok {
			return false
		}
		offset += n
	}
	return true
}

// Walk backward by hash. Keep only identifiers, then validate in forward order.
// The configured genesis is the only acceptable height-zero anchor.
func (s *Service) recoverParents(ctx context.Context, src peer.ID, h block.Header) bool {
	ids := s.sources(src)
	var path []p2p.Hash
	defer func() { s.host.Memory.Release(64 * len(path)) }()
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
		if h.Height == 1 || !s.host.Memory.Take(64) {
			return false
		}
		path = append(path, id)
		f, e := s.recent(ctx, id, ids)
		if e != nil {
			return false
		}
		var parent block.Header
		e = parent.UnmarshalBinary(f.raw[64 : 64+block.HeaderSize])
		f.release()
		if e != nil || parent.Height != h.Height-1 {
			return false
		}
		h = parent
	}
	for i := len(path) - 1; i >= 0; i-- {
		f, e := s.full(ctx, path[i], ids)
		if e != nil {
			return false
		}
		e = s.Ledger.Adopt([][]byte{f.raw})
		f.release()
		if e != nil {
			return false
		}
	}
	return true
}
