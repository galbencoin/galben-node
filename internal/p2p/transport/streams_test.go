package transport

import (
	"sync"
	"testing"
)

func TestSharedBudget(t *testing.T) {
	b := NewBudget(1024)
	if !b.Take(1024) || b.Take(1) || b.Take(-1) {
		t.Fatal("limit")
	}
	b.Release(1024)
	var wg sync.WaitGroup
	for range 64 {
		wg.Go(func() {
			if b.Take(128) {
				b.Release(128)
			}
		})
	}
	wg.Wait()
	if b.available.Load() != 1024 {
		t.Fatal("lost budget")
	}
}
