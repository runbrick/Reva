package gui

import (
	"fmt"
	"os"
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

// These two opt-in probes let the comparison driver prepare the fixture
// outside the measured process and sample Windows memory at its first frame.
func TestSeedLaunchFixture(t *testing.T) {
	dir := os.Getenv("REVA_BENCH_FIXTURE")
	if dir == "" {
		t.Skip("requires an empty benchmark directory")
	}
	if err := os.CopyFS(dir, os.DirFS(workspaceFixture(t))); err != nil {
		t.Fatal(err)
	}
}

func TestWorkspaceProcess(t *testing.T) {
	dir := os.Getenv("REVA_BENCH_FIXTURE")
	if dir == "" {
		t.Skip("requires the comparison driver")
	}
	t.Setenv("REVA_HOME", dir)
	d := workspaceDriver(t, dir)
	defer d.Close()
	fmt.Println("FRAME")
	var signal [1]byte
	if _, err := os.Stdin.Read(signal[:]); err != nil {
		t.Fatal(err)
	}
}
