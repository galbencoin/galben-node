package mempool

import (
	"bytes"
	"galben.org/node/internal/p2p"
	"galben.org/node/internal/state"
	"sort"
)

func (p *Pool) Raw(id state.ID) []byte {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if e := p.entries[id]; e != nil {
		return bytes.Clone(e.raw)
	}
	return nil
}

// Pagination is independent of compact block matching.
func (p *Pool) index() {
	if p.pageIDs != nil && p.revision == p.indexRevision {
		return
	}
	p.pageIDs = p.pageIDs[:0]
	for id := range p.entries {
		p.pageIDs = append(p.pageIDs, id)
	}
	sort.Slice(p.pageIDs, func(i, j int) bool { return bytes.Compare(p.pageIDs[i][:], p.pageIDs[j][:]) < 0 })
	p.indexRevision = p.revision
}
func (p *Pool) Page(cursor []byte) []state.ID {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.index()
	i := sort.Search(len(p.pageIDs), func(i int) bool { return bytes.Compare(p.pageIDs[i][:], cursor) > 0 })
	return append([]state.ID(nil), p.pageIDs[i:min(i+p2p.MaxMempoolIDsPerMessage, len(p.pageIDs))]...)
}
func (p *Pool) Match(k p2p.Short) []byte {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if bucket := p.short[k]; len(bucket) == 1 {
		return bytes.Clone(bucket[0].raw)
	}
	return nil
}

func (p *Pool) MatchBatch(keys []p2p.Short) [][]byte {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([][]byte, len(keys))
	for i, k := range keys {
		if bucket := p.short[k]; len(bucket) == 1 {
			out[i] = bytes.Clone(bucket[0].raw)
		}
	}
	return out
}
