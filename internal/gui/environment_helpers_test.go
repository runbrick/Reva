package gui

import (
	"slices"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service"
	"github.com/runbrick/reva/internal/storage"
)

// Environments belong to collections. These helpers let tests of other
// features set one up without spelling out the collection scope each time.

// envCollection returns the collection a tab without one uses, creating it when
// there is none.
func envCollection(t testing.TB, svc service.Services) model.Collection {
	t.Helper()
	if col, ok := svc.Collections.Get(svc.Settings.Get().WorkspaceCollectionID); ok {
		return col
	}
	if cols := svc.Collections.List(); len(cols) > 0 {
		return cols[0]
	}
	col, err := svc.Collections.Create("Workspace")
	if err != nil {
		t.Fatal(err)
	}
	return col
}

// addEnv adds env to a collection, or replaces the one with the same ID. An
// empty collectionID means envCollection. It does not change the selection.
func addEnv(t testing.TB, svc service.Services, collectionID string, env model.Environment) model.Environment {
	t.Helper()
	if collectionID == "" {
		collectionID = envCollection(t, svc).ID
	}
	col, ok := svc.Collections.Get(collectionID)
	if !ok {
		t.Fatalf("no collection %q", collectionID)
	}
	if env.ID == "" {
		env.ID = storage.NewID()
	}
	env.Version = model.SchemaVersion
	scope := col.EnvironmentScope.Clone()
	if scope == nil {
		scope = &model.CollectionEnvironmentScope{}
	}
	if i := slices.IndexFunc(scope.Local, func(e model.Environment) bool { return e.ID == env.ID }); i >= 0 {
		scope.Local[i] = env
	} else {
		scope.Local = append(scope.Local, env)
	}
	col.EnvironmentScope = scope
	if err := svc.Collections.Save(col); err != nil {
		t.Fatal(err)
	}
	return env
}

// useEnv makes id the active environment of a collection ("" is envCollection).
func useEnv(t testing.TB, svc service.Services, collectionID, id string) {
	t.Helper()
	if collectionID == "" {
		collectionID = envCollection(t, svc).ID
	}
	col, ok := svc.Collections.Get(collectionID)
	if !ok {
		t.Fatalf("no collection %q", collectionID)
	}
	scope := col.EnvironmentScope.Clone()
	if scope == nil {
		scope = &model.CollectionEnvironmentScope{}
	}
	scope.ActiveID = id
	col.EnvironmentScope = scope
	if err := svc.Collections.Save(col); err != nil {
		t.Fatal(err)
	}
}

// allEnvs lists the environments of every collection.
func allEnvs(svc service.Services) []model.Environment {
	var out []model.Environment
	for _, col := range svc.Collections.List() {
		if col.EnvironmentScope != nil {
			out = append(out, col.EnvironmentScope.Local...)
		}
	}
	return out
}

func findEnv(svc service.Services, id string) (model.Environment, bool) {
	for _, env := range allEnvs(svc) {
		if env.ID == id {
			return env, true
		}
	}
	return model.Environment{}, false
}

// showsWrapped is shows for text that may be broken over several lines, as a
// tooltip is.
func showsWrapped(h *harness, text string) bool {
	var painted strings.Builder
	for _, label := range h.D.Snapshot().Labels {
		painted.WriteString(strings.Join(strings.Fields(label.Value), ""))
	}
	return strings.Contains(painted.String(), strings.Join(strings.Fields(text), ""))
}

// activeEnvID is the selection of a collection ("" is the only collection, or
// the workspace one).
func activeEnvID(t testing.TB, svc service.Services, collectionID string) string {
	t.Helper()
	if collectionID == "" {
		collectionID = envCollection(t, svc).ID
	}
	col, _ := svc.Collections.Get(collectionID)
	if col.EnvironmentScope == nil {
		return ""
	}
	return col.EnvironmentScope.ActiveID
}
