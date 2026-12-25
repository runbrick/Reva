package store_test

import (
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/outline"
)

func TestOutlineAndRequestIsolation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("REVA_HOME", dir)
	svc := openStore(t, dir).Collections()
	col, err := svc.Create("api")
	must(t, err)
	folder, err := svc.AddFolder(col.ID, "", "folder")
	must(t, err)
	req, err := svc.SaveRequest(col.ID, folder.ID, model.Request{Name: "old", Method: model.MethodPost, Headers: []model.KV{{Key: "Test", Value: "original"}}})
	must(t, err)
	src := svc.(interface {
		Outline() []outline.Collection
		Request(string, string) (model.Request, bool)
	})
	old := src.Outline()[0]
	got, ok := src.Request(col.ID, req.ID)
	if !ok {
		t.Fatal("request missing")
	}
	got.Headers[0].Value = "changed"
	must(t, svc.RenameItem(col.ID, req.ID, "new"))
	fresh, ok := src.Request(col.ID, req.ID)
	if !ok || fresh.Name != "new" || fresh.Headers[0].Value != "original" {
		t.Fatal("request aliases store")
	}
	if node := old.Items.At(0).Items.At(0); node.Name != "old" || node.Method != model.MethodPost {
		t.Fatal("published snapshot mutated")
	}
	if _, ok := src.Request(col.ID, folder.ID); ok {
		t.Fatal("folder returned as request")
	}
}
