package store_test

import (
	"github.com/runbrick/reva/internal/model"
	"testing"
)

func TestScopeIsolationAndFailedSaveRevision(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("REVA_HOME", dir)
	svc := openStore(t, dir).Collections()
	col, err := svc.Create("scope")
	must(t, err)
	col.Variables = []model.KV{{Key: "a", Value: "original"}}
	col.Items = []model.Item{{ID: "folder", Name: "folder", Type: model.ItemFolder}}
	must(t, svc.Save(col))
	reader := svc.(interface {
		Revision() uint64
		Scope(string) (model.Collection, bool)
	})
	revision := reader.Revision()
	scope, ok := reader.Scope(col.ID)
	if !ok || scope.Items != nil {
		t.Fatal("scope should exclude the request tree")
	}
	scope.Variables[0].Value = "changed"
	scope.EnvironmentScope.ActiveID = "changed"
	col.Name = ""
	if svc.Save(col) == nil || revision != reader.Revision() {
		t.Fatal("failed save published a new revision")
	}
	got, _ := svc.Get(col.ID)
	if got.Variables[0].Value != "original" || got.EnvironmentScope.ActiveID != "" || len(got.Items) != 1 {
		t.Fatal("scope aliases the stored collection")
	}
}
