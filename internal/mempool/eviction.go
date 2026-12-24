package mempool

import "container/heap"

const (
	allEntries = iota
	pendingEntries
	withdrawalEntries
	indexCount
)

// Each index exposes the least competitive entry in its quota.
type evictionIndex struct {
	kind  int
	items []*entry
}

func (h *evictionIndex) Len() int           { return len(h.items) }
func (h *evictionIndex) Less(i, j int) bool { return h.items[j].higher(h.items[i]) }
func (h *evictionIndex) Swap(i, j int) {
	h.items[i], h.items[j] = h.items[j], h.items[i]
	h.items[i].positions[h.kind], h.items[j].positions[h.kind] = i, j
}
func (h *evictionIndex) Push(value any) {
	e := value.(*entry)
	e.positions[h.kind] = len(h.items)
	h.items = append(h.items, e)
}
func (h *evictionIndex) Pop() any {
	i := len(h.items) - 1
	e := h.items[i]
	h.items[i] = nil
	h.items = h.items[:i]
	return e
}
func (p *Pool) updateIndex(e *entry, kind int, add bool) {
	h := &p.eviction[kind]
	if add {
		h.kind = kind
		heap.Push(h, e)
	} else {
		heap.Remove(h, e.positions[kind])
	}
}
func (p *Pool) track(e *entry, add bool) {
	p.updateIndex(e, allEntries, add)
	if e.pending {
		p.updateIndex(e, pendingEntries, add)
	}
	if e.withdrawal {
		p.updateIndex(e, withdrawalEntries, add)
	}
}
