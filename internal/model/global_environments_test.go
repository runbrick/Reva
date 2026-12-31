package model

import (
	"encoding/json"
	"testing"
)

func globalEnvs() []Environment {
	return []Environment{
		{Version: SchemaVersion, ID: "prod", Name: "Prod", Variables: []KV{{Key: "host", Value: "prod"}}},
		{Version: SchemaVersion, ID: "dev", Name: "Dev", Variables: []KV{{Key: "host", Value: "dev"}}},
	}
}

func localIDs(col Collection) string {
	ids := ""
	for _, env := range col.EnvironmentScope.Local {
		ids += env.ID + " "
	}
	return ids
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestMoveGlobalEnvironmentsHonorsVisibilityAndSelection(t *testing.T) {
	own := Environment{ID: "own", Name: "Own"}
	cols := []Collection{
		{ID: "untouched"},
		{ID: "show-all", EnvironmentScope: &CollectionEnvironmentScope{Local: []Environment{own}, ActiveID: "own"}},
		{ID: "only-dev", EnvironmentScope: &CollectionEnvironmentScope{VisibleIDs: []string{"dev"}, ActiveID: "prod"}},
		{ID: "none", EnvironmentScope: &CollectionEnvironmentScope{VisibleIDs: []string{}}},
		{ID: "no-selection", EnvironmentScope: &CollectionEnvironmentScope{}},
	}
	got := MoveGlobalEnvironments(cols, globalEnvs(), "prod", "unused")
	want := []struct{ local, active string }{
		{"dev prod ", "prod"},    // never chose: adopts the application-wide selection
		{"own dev prod ", "own"}, // keeps its own environment and choice
		{"dev ", ""},             // a hidden selection is dropped
		{"", ""},                 // showed none
		{"dev prod ", ""},        // had chosen "no environment"
	}
	if len(got) != len(want) {
		t.Fatalf("collections = %d", len(got))
	}
	for i, w := range want {
		if ids, active := localIDs(got[i]), got[i].EnvironmentScope.ActiveID; ids != w.local || active != w.active {
			t.Errorf("%s: local %q active %q, want %q %q", got[i].ID, ids, active, w.local, w.active)
		}
	}
}

func TestMoveGlobalEnvironmentsWithoutCollections(t *testing.T) {
	got := MoveGlobalEnvironments(nil, globalEnvs(), "dev", "Migrated")
	if len(got) != 1 || got[0].ID != MigratedCollectionID || got[0].Name != "Migrated" || got[0].Version != SchemaVersion ||
		localIDs(got[0]) != "dev prod " || got[0].EnvironmentScope.ActiveID != "dev" {
		t.Fatalf("migration collection = %+v", got)
	}
	if got := MoveGlobalEnvironments(nil, nil, "dev", "Migrated"); len(got) != 0 {
		t.Fatalf("nothing to migrate created %+v", got)
	}
}

func TestMoveGlobalEnvironmentsLeavesInputAloneAndIsIdempotent(t *testing.T) {
	cols := []Collection{
		{ID: "a"},
		{ID: "b", EnvironmentScope: &CollectionEnvironmentScope{VisibleIDs: []string{"dev"}, Local: []Environment{{ID: "own"}}}},
		{ID: "c", EnvironmentScope: &CollectionEnvironmentScope{VisibleIDs: []string{}}},
	}
	envs := globalEnvs()
	beforeCols, beforeEnvs := asJSON(t, cols), asJSON(t, envs)
	once := MoveGlobalEnvironments(cols, envs, "dev", "unused")
	// A retry after a partly written migration must not reveal hidden ones.
	twice := MoveGlobalEnvironments(once, envs, "dev", "unused")
	if asJSON(t, once) != asJSON(t, twice) {
		t.Fatalf("second migration changed data:\n%s\n%s", asJSON(t, once), asJSON(t, twice))
	}
	once[0].EnvironmentScope.Local[0].Variables[0].Value = "edited"
	if asJSON(t, cols) != beforeCols || asJSON(t, envs) != beforeEnvs {
		t.Fatal("migration mutated or aliased its input")
	}
	if once[1].EnvironmentScope.Local[1].Variables[0].Value != "dev" {
		t.Fatal("collections share variable rows")
	}
}
