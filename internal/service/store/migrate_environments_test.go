package store_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/store"
	"github.com/runbrick/reva/internal/storage"
)

// oldDataDir writes a data directory as versions with global environments did.
func oldDataDir(t *testing.T, cols []model.Collection, envs []model.Environment, activeID string) string {
	t.Helper()
	dir := t.TempDir()
	settings := model.DefaultSettings()
	settings.ActiveEnvID, settings.Language = activeID, "en"
	must(t, storage.WriteJSON(filepath.Join(dir, "settings.json"), settings))
	for _, col := range cols {
		must(t, storage.WriteJSON(filepath.Join(dir, "collections", col.ID+".json"), col))
	}
	for _, env := range envs {
		must(t, storage.WriteJSON(filepath.Join(dir, "environments", env.ID+".json"), env))
	}
	return dir
}

func oldEnv(id string) model.Environment {
	return model.Environment{Version: model.SchemaVersion, ID: id, Name: id, Variables: []model.KV{{Key: "host", Value: id}}}
}

func TestOpenMigratesGlobalEnvironments(t *testing.T) {
	dir := oldDataDir(t, []model.Collection{
		{Version: model.SchemaVersion, ID: "plain", Name: "Plain"},
		{Version: model.SchemaVersion, ID: "limited", Name: "Limited", EnvironmentScope: &model.CollectionEnvironmentScope{VisibleIDs: []string{"dev"}}},
	}, []model.Environment{oldEnv("dev"), oldEnv("prod")}, "prod")
	original, err := os.ReadFile(filepath.Join(dir, "environments", "dev.json"))
	must(t, err)

	for range 2 { // the migration itself, then a reopen
		s := openStore(t, dir)
		plain, _ := s.Collections().Get("plain")
		if scope := plain.EnvironmentScope; scope == nil || len(scope.Local) != 2 || scope.ActiveID != "prod" || scope.Local[0].Variables[0].Value != "dev" {
			t.Fatalf("plain collection = %+v", scope)
		}
		limited, _ := s.Collections().Get("limited")
		if scope := limited.EnvironmentScope; len(scope.Local) != 1 || scope.Local[0].ID != "dev" || scope.ActiveID != "" {
			t.Fatalf("limited collection = %+v", scope)
		}
		if _, err := os.Stat(filepath.Join(dir, "environments")); !os.IsNotExist(err) {
			t.Fatalf("old environments directory remains: %v", err)
		}
		kept, err := os.ReadFile(filepath.Join(dir, "environments.migrated", "dev.json"))
		if err != nil || string(kept) != string(original) {
			t.Fatalf("original environment file was not kept: %v", err)
		}
	}
}

func TestOpenMigratesEnvironmentsWithoutCollections(t *testing.T) {
	dir := oldDataDir(t, nil, []model.Environment{oldEnv("dev")}, "dev")
	openStore(t, dir)
	got := openStore(t, dir).Collections().List()
	if len(got) != 1 || got[0].ID != model.MigratedCollectionID || got[0].Name != "Migrated environments" || got[0].EnvironmentScope.ActiveID != "dev" {
		t.Fatalf("migration collection = %+v", got)
	}
}

func TestOpenReportsAndKeepsCorruptEnvironment(t *testing.T) {
	dir := oldDataDir(t, []model.Collection{{Version: model.SchemaVersion, ID: "col", Name: "Col"}}, []model.Environment{oldEnv("dev")}, "")
	must(t, os.WriteFile(filepath.Join(dir, "environments", "bad.json"), []byte("{broken"), 0o600))
	s, err := store.Open(dir)
	must(t, err)
	if errs := s.LoadErrors(); len(errs) != 1 || !strings.Contains(errs[0].Error(), "bad.json") {
		t.Fatalf("load errors = %v", errs)
	}
	col, _ := s.Collections().Get("col")
	if col.EnvironmentScope == nil || len(col.EnvironmentScope.Local) != 1 || col.EnvironmentScope.Local[0].ID != "dev" {
		t.Fatalf("healthy environment was not migrated: %+v", col.EnvironmentScope)
	}
	data, err := os.ReadFile(filepath.Join(dir, "environments.migrated", "bad.json"))
	if err != nil || string(data) != "{broken" {
		t.Fatalf("corrupt file was not preserved: %q %v", data, err)
	}
}
