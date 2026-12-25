package gui

import (
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/storage"
)

func TestHistoryPreviewKeepsCompleteUnicodeCharacters(t *testing.T) {
	body := strings.Repeat("\u754c", 512) + "tail"
	row := historyRow{entry: &model.HistoryEntry{Request: model.Request{Body: model.Body{Mode: model.BodyRaw, Text: body}}}}
	row.prepareDetail(New(fake.New()).S.History)
	if row.preview != strings.TrimSuffix(body, "tail") || row.entry.Request.Body.Text != body {
		t.Fatal("preview split a character or changed the original")
	}
}

func TestWorkspaceFilterAndDeletionReleaseKeys(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	svc := fake.New()
	svc.Collections = workspaceStore(t).Collections()
	col := workbenchOrderCollection("en")
	authMust(t, svc.Collections.Save(col))
	h := newHarness(t, svc)
	s := &h.App.collections
	key := s.visible[0].key
	s.filter = "create"
	s.flattenVisible()
	if len(s.visible) != 1 {
		t.Fatalf("filter returned %d rows", len(s.visible))
	}
	s.filter = ""
	s.flattenVisible()
	if len(s.visible) != len(col.Items) || s.visible[0].key != key {
		t.Fatal("search changed the tree")
	}
	for i := range 30 {
		col.Items[1].ID = strings.Repeat("x", i+1)
		authMust(t, svc.Collections.Save(col))
		h.App.refreshCollections()
		if len(s.keys) != len(col.Items)+1 || s.visible[0].key != key {
			t.Fatal("deleted identity retained or surviving identity changed")
		}
	}
	authMust(t, svc.Collections.Delete(col.ID))
	h.App.refreshCollections()
	if len(s.visible) != 0 || len(s.keys) != 0 {
		t.Fatal("deleted collection still visible")
	}
}
