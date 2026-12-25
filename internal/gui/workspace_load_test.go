package gui

import (
	"runtime"
	"testing"

	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/store"
)

func BenchmarkCollectionLoad(b *testing.B) {
	dir := workspaceFixture(b)
	for b.Loop() {
		s, err := store.Open(dir)
		if err != nil || len(s.LoadErrors()) != 0 {
			b.Fatal("failed to open fixture", err)
		}
	}
}

func BenchmarkCollectionRefresh(b *testing.B) {
	s, err := store.Open(workspaceFixture(b))
	if err != nil {
		b.Fatal(err)
	}
	svc := fake.New()
	svc.Collections = s.Collections()
	a := NewDesktop(svc)
	for b.Loop() {
		a.collections.revision = 0
		a.refreshCollections()
	}
	if len(a.collections.all) != 1001 {
		b.Fatal("incomplete tree")
	}
}

func TestInitialHeap(t *testing.T) {
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	t.Logf("initial heap %d bytes", stats.HeapAlloc)
}
