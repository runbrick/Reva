package recent

import (
	"slices"
	"sync"
	"testing"
)

func TestWrapClearAndReuse(t *testing.T) {
	for _, n := range []int{1, 2, 7, 500} {
		b := New(n, func(v int) int { return v })
		for i := range n*4 + 1 {
			b.Add(i)
		}
		got := b.Snapshot()
		if len(got) != n {
			t.Fatal(len(got))
		}
		for i, v := range got {
			if v != n*4-i {
				t.Fatalf("capacity %d: row %d = %d", n, i, v)
			}
		}
		b.Clear()
		b.Add(-1)
		if !slices.Equal(b.Snapshot(), []int{-1}) || b.Version() != uint64(n*4+3) {
			t.Fatal("reuse after clear")
		}
	}
}

func TestConcurrentReadersAndWriters(t *testing.T) {
	b := New(37, func(v int) int { return v })
	var wg sync.WaitGroup
	for writer := range 8 {
		wg.Go(func() {
			for i := range 5000 {
				b.Add(writer*5000 + i)
				if i%100 == 0 && len(b.Snapshot()) > 37 {
					t.Error("unbounded snapshot")
				}
			}
		})
	}
	wg.Wait()
	if b.Version() != 40000 || len(b.Snapshot()) != 37 {
		t.Fatal("lost updates")
	}
}
