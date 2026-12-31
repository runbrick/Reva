package gui

import (
	"slices"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/model"
)

func TestScriptCollectionVariablesPersist(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)
	col, err := h.Svc.Collections.Create("API")
	if err != nil {
		t.Fatal(err)
	}
	col.Variables = []model.KV{{Key: "Token", Value: "old", Description: "kept"}, {Key: "stale", Value: "x"}}
	if err := h.Svc.Collections.Save(col); err != nil {
		t.Fatal(err)
	}
	r := model.NewRequest("r")
	r.URL = "https://example.test/login"
	r.TestScript = `pm.collectionVariables.set("Token", "new"); pm.collectionVariables.set("added", "1"); pm.collectionVariables.unset("stale");`
	h.App.OpenRequest(r, col.ID)
	requestRepaint(h)
	h.click(h.App.S.Request.SendAccessible)
	tab := h.App.Active()
	h.waitFor("response", func() bool { return tab.Response != nil })
	got, _ := h.Svc.Collections.Get(col.ID)
	want := []model.KV{{Key: "Token", Value: "new", Description: "kept"}, {Key: "added", Value: "1"}}
	if len(got.Variables) != len(want) || got.Variables[0] != want[0] || got.Variables[1] != want[1] {
		t.Fatalf("collection variables = %+v, want %+v", got.Variables, want)
	}
}

func TestBodyVariableHoverShowsValue(t *testing.T) {
	h := completionHarness(t)
	tab := h.App.Active()
	tab.Request.Body = model.Body{Mode: model.BodyJSON, Text: "{{token}}"}
	requestRepaint(h)
	h.click(h.App.S.Request.Body)
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label != h.App.S.Request.BodyText {
			continue
		}
		// Sweep the first line until the pointer lands on the placeholder.
		for x := hit.Bounds.X + 20; x < hit.Bounds.X+160 && !h.shows(h.App.S.Request.VarSaveTo); x += 8 {
			for y := hit.Bounds.Y + 8; y < hit.Bounds.Y+30; y += 8 {
				if err := h.D.Move(x, y); err != nil {
					t.Fatal(err)
				}
				h.pump()
				if err := h.D.Advance(varHoverOpenDelay + 20*time.Millisecond); err != nil {
					t.Fatal(err)
				}
				h.pump()
				if h.shows(h.App.S.Request.VarSaveTo) {
					return
				}
			}
		}
	}
	if !h.shows(h.App.S.Request.VarSaveTo) {
		t.Fatal("hovering a body variable did not open its card")
	}
}

func TestSearchGroupsRequestsByCollection(t *testing.T) {
	h := newHarness(t)
	for _, name := range []string{"Billing", "Accounts"} {
		col, err := h.Svc.Collections.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		r := model.NewRequest(name)
		r.Name = "List " + name
		if _, err := h.Svc.Collections.SaveRequest(col.ID, "", r); err != nil {
			t.Fatal(err)
		}
	}
	h.App.openSearch()
	h.App.search.query = "list "
	h.App.indexSearch()
	var got []string
	for _, row := range h.App.search.rows {
		if row.kind == searchRequest {
			got = append(got, row.name)
		}
	}
	want := []string{"Accounts", "List Accounts", "Billing", "List Billing"}
	if !slices.Equal(got, want) {
		t.Fatalf("request rows = %q, want %q", got, want)
	}
}
