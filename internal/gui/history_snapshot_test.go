package gui

import (
	"testing"
	"time"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
)

func TestHistoryUnversionedSnapshotAndFilters(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	a := New(fake.New())
	s := &a.history
	now := time.Now()
	entry := historyEntry("same", "https://example.test/OLD", model.MethodGet, now)
	rebuild := func() { s.rebuild([]model.HistoryEntry{entry}, a.S.History, now) }
	rebuild()
	key := s.rows[1].key
	s.search = "missing"
	rebuild()
	if len(s.rows) != 0 {
		t.Fatal("empty group header retained")
	}
	entry.Request.URL = "https://example.test/Missing"
	rebuild()
	if len(s.rows) != 2 || s.rows[1].key != key || s.rows[1].entry.Request.URL != entry.Request.URL {
		t.Fatal("replacement did not preserve the correct filtered row")
	}
	s.rows[1].prepareDetail(a.S.History)
	entry.Request.Body = model.Body{Mode: model.BodyRaw, Text: "new body"}
	rebuild()
	s.rows[1].prepareDetail(a.S.History)
	if s.rows[1].preview != "new body" {
		t.Fatal("stale details after replacement")
	}
}
