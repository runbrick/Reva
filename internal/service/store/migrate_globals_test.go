package store_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/store"
	"github.com/runbrick/reva/internal/vars"
)

const oldGlobals = `{"version":1,"variables":[{"key":"host","value":"global"},{"key":"token","value":"t"}]}`

func writeGlobals(t *testing.T, dir, content string) {
	t.Helper()
	must(t, os.WriteFile(filepath.Join(dir, "globals.json"), []byte(content), 0o600))
}

func assertVariable(t *testing.T, col model.Collection, key, want string) {
	t.Helper()
	if got, _ := vars.Lookup(col.Variables, key); got != want {
		t.Fatalf("%s: %s = %q, want %q (%+v)", col.ID, key, got, want, col.Variables)
	}
}

func assertKept(t *testing.T, dir, content string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, "globals.json")); !os.IsNotExist(err) {
		t.Fatalf("globals.json remains: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "globals.json.migrated"))
	if err != nil || string(data) != content {
		t.Fatalf("original globals were not kept: %q %v", data, err)
	}
}

func TestOpenMigratesGlobalVariables(t *testing.T) {
	dir := oldDataDir(t, []model.Collection{
		{Version: model.SchemaVersion, ID: "own", Name: "Own", Variables: []model.KV{{Key: "host", Value: "own"}}},
		{Version: model.SchemaVersion, ID: "plain", Name: "Plain"},
	}, nil, "")
	writeGlobals(t, dir, oldGlobals)

	for range 2 { // the migration itself, then a reopen
		s := openStore(t, dir)
		own, _ := s.Collections().Get("own")
		plain, _ := s.Collections().Get("plain")
		assertVariable(t, own, "host", "own")
		assertVariable(t, own, "token", "t")
		assertVariable(t, plain, "host", "global")
		if len(own.Variables) != 2 || len(plain.Variables) != 2 {
			t.Fatalf("variables = %+v / %+v", own.Variables, plain.Variables)
		}
		assertKept(t, dir, oldGlobals)
	}
}

func TestOpenReportsAndKeepsCorruptGlobals(t *testing.T) {
	dir := oldDataDir(t, []model.Collection{{Version: model.SchemaVersion, ID: "col", Name: "Col"}}, nil, "")
	writeGlobals(t, dir, "{broken")
	s, err := store.Open(dir)
	must(t, err)
	if errs := s.LoadErrors(); len(errs) != 1 || !strings.Contains(errs[0].Error(), "globals.json") {
		t.Fatalf("load errors = %v", errs)
	}
	if col, _ := s.Collections().Get("col"); len(col.Variables) != 0 {
		t.Fatalf("corrupt globals changed the collection: %+v", col.Variables)
	}
	data, err := os.ReadFile(filepath.Join(dir, "globals.json"))
	if err != nil || string(data) != "{broken" {
		t.Fatalf("corrupt file was not preserved: %q %v", data, err)
	}
}

func TestOpenMigratesEnvironmentsAndGlobalsTogether(t *testing.T) {
	dir := oldDataDir(t, nil, []model.Environment{oldEnv("dev")}, "dev")
	writeGlobals(t, dir, oldGlobals)
	openStore(t, dir)
	got := openStore(t, dir).Collections().List()
	if len(got) != 1 || got[0].ID != model.MigratedCollectionID {
		t.Fatalf("collections = %+v", got)
	}
	assertVariable(t, got[0], "token", "t")
	if scope := got[0].EnvironmentScope; scope == nil || scope.ActiveID != "dev" || len(scope.Local) != 1 {
		t.Fatalf("environments = %+v", scope)
	}
	assertKept(t, dir, oldGlobals)
}
