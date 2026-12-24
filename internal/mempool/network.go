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

// Rebuild once per revision. A nil entry records a collision.
func (p *Pool) index() {
	if p.short != nil && p.revision == p.indexRevision {
		return
	}
	p.short = make(map[p2p.Short]*entry, len(p.entries))
	p.pageIDs = make([]state.ID, 0, len(p.entries))
	for id, e := range p.entries {
		p.pageIDs = append(p.pageIDs, id)
		k := p2p.ShortID(e.raw)
		if _, ok := p.short[k]; ok {
			p.short[k] = nil
		} else {
			p.short[k] = e
		}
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
	p.mu.Lock()
	defer p.mu.Unlock()
	p.index()
	if e := p.short[k]; e != nil {
		return bytes.Clone(e.raw)
	}
	return nil
}
