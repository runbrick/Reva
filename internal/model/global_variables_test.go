package model

import "testing"

func TestMoveGlobalVariablesPrecedenceAndDisabledRows(t *testing.T) {
	cols := []Collection{
		{ID: "a", Variables: []KV{
			{Key: "host", Value: "own"},
			{Key: "off", Value: "own-off", Disabled: true},
			{Key: "kept", Value: "kept-off", Disabled: true},
		}},
		{ID: "b"},
	}
	globals := []KV{
		{Key: "host", Value: "global"},
		{Key: "off", Value: "global-on"},
		{Key: "kept", Value: "global-off", Disabled: true},
		{Key: "new-off", Value: "n", Disabled: true},
		{Key: "", Value: "blank"},
	}
	before, beforeGlobals := asJSON(t, cols), asJSON(t, globals)
	got := MoveGlobalVariables(cols, globals, "unused")

	// The collection's enabled value wins; an enabled global still applies
	// where the collection only had a disabled row.
	wantA := []KV{cols[0].Variables[0], cols[0].Variables[1], cols[0].Variables[2], globals[1], globals[3]}
	if asJSON(t, got[0].Variables) != asJSON(t, wantA) {
		t.Fatalf("collection a = %+v", got[0].Variables)
	}
	wantB := globals[:4]
	if asJSON(t, got[1].Variables) != asJSON(t, wantB) {
		t.Fatalf("collection b = %+v", got[1].Variables)
	}
	// A retry after a partly written migration adds nothing.
	if again := MoveGlobalVariables(got, globals, "unused"); asJSON(t, again) != asJSON(t, got) {
		t.Fatalf("second migration changed data: %+v", again)
	}
	got[0].Variables[0].Value = "edited"
	got[1].Variables[0].Value = "edited"
	if asJSON(t, cols) != before || asJSON(t, globals) != beforeGlobals {
		t.Fatal("migration mutated or aliased its input")
	}
}

func TestMoveGlobalVariablesWithoutCollections(t *testing.T) {
	got := MoveGlobalVariables(nil, []KV{{Key: "host", Value: "global"}}, "Migrated")
	if len(got) != 1 || got[0].ID != MigratedCollectionID || got[0].Name != "Migrated" || got[0].Version != SchemaVersion ||
		len(got[0].Variables) != 1 || got[0].Variables[0].Value != "global" {
		t.Fatalf("migration collection = %+v", got)
	}
	if got := MoveGlobalVariables(nil, nil, "Migrated"); len(got) != 0 {
		t.Fatalf("nothing to migrate created %+v", got)
	}
}
