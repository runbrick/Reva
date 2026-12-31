package gui

import (
	"slices"
	"testing"

	"github.com/runbrick/reva/internal/model"
)

func TestCollectionSettingsEnvironmentsTabOpensThePage(t *testing.T) {
	h := newHarness(t)
	envCreateCollection(t, h.Svc, "Alpha")
	owner := envCreateCollection(t, h.Svc, "Owner", model.Environment{ID: "dev", Name: "Owner sandbox"})
	h.App.openCollectionSettings(collectionNode{collectionID: owner.ID}, collectionSettingsEnvironments)
	requestRepaint(h)
	if h.App.Active().Dirty {
		t.Fatal("opening the tab marked settings as edited")
	}
	h.click(h.App.S.Env.Manage)
	if h.App.Section != SectionEnvironments || h.App.env.collectionID != owner.ID || !h.shows("Owner sandbox") {
		t.Fatal("button did not open the collection's environments")
	}
}

func TestCollectionEnvironmentStaysInItsCollection(t *testing.T) {
	h := newHarness(t)
	owner := envCreateCollection(t, h.Svc, "Owner", model.Environment{ID: "private", Name: "Private", Variables: []model.KV{{Key: "scope", Value: "owner-only"}}})
	other := envCreateCollection(t, h.Svc, "Other")
	h.App.OpenRequest(model.NewRequest("mine"), owner.ID)
	requestRepaint(h)
	if got := h.App.Vars(); len(got) != 1 || got[0].Value != "owner-only" {
		t.Fatalf("private environment was not applied: %+v", got)
	}
	h.App.OpenRequest(model.NewRequest("theirs"), other.ID)
	requestRepaint(h)
	h.click(h.App.S.Env.SelectEnvironment)
	if len(h.App.Vars()) != 0 || slices.Contains(h.hitLabels(), "Private") {
		t.Fatal("another collection saw the environment")
	}
	h.click(h.App.S.Env.SelectEnvironment)
	h.App.openCollectionRunner(other.ID)
	if slices.Contains(h.App.collections.runner.environmentIDs, "private") {
		t.Fatal("different collection's runner offered a private environment")
	}
	h.App.dismissCollectionRunner()
	h.App.openCollectionRunner(owner.ID)
	if !slices.Contains(h.App.collections.runner.environmentIDs, "private") {
		t.Fatal("owning collection's runner omitted its environment")
	}
}

func TestWorkspaceCollectionSwitchUpdatesEnvironmentPickerAndVars(t *testing.T) {
	h := newHarness(t)
	first := envCreateCollection(t, h.Svc, "Alpha", model.Environment{ID: "alpha-env", Name: "Alpha Env", Variables: []model.KV{{Key: "baseUrl", Value: "https://alpha.example.test"}}})
	second := envCreateCollection(t, h.Svc, "Beta", model.Environment{ID: "beta-env", Name: "Beta Env", Variables: []model.KV{{Key: "baseUrl", Value: "https://beta.example.test"}}})

	// A tab without a collection follows workspace collection switches.
	for _, tc := range []struct {
		col                model.Collection
		id, name, url, not string
	}{
		{first, "alpha-env", "Alpha Env", "https://alpha.example.test", "Beta Env"},
		{second, "beta-env", "Beta Env", "https://beta.example.test", "Alpha Env"},
	} {
		h.App.focusWorkspaceCollection(tc.col.ID)
		requestRepaint(h)
		if h.App.Active().CollectionID != "" {
			t.Fatalf("expected standalone tab, got CollectionID %q", h.App.Active().CollectionID)
		}
		if h.App.env.activeID != tc.id || !h.shows(tc.name) {
			t.Fatalf("picker did not show %q: activeID=%q", tc.name, h.App.env.activeID)
		}
		if got := h.App.resolveVarInfo(h.App.Active(), "baseUrl"); got.Value != tc.url {
			t.Fatalf("variable = %+v", got)
		}
		h.click(h.App.S.Env.SelectEnvironment)
		if !h.shows(tc.name) || h.shows(tc.not) {
			t.Fatal("picker did not list only the current collection's environments")
		}
		h.click(h.App.S.Env.SelectEnvironment)
	}
}

func TestImportEnvironmentNeedsACollection(t *testing.T) {
	h := newHarness(t)
	openImportForTest(h)
	importTypeInto(h, `{"version":1,"name":"Orphan","variables":[]}`)
	reviewImportForTest(h)
	if !h.shows(h.App.S.Import.EnvironmentDestination) {
		t.Fatal("import did not explain that a collection is needed")
	}
	if h.App.importer.preview != nil {
		h.click(h.App.S.Import.Submit)
	}
	if !h.App.importer.open || len(h.Svc.Collections.List()) != 0 {
		t.Fatal("environment without a destination was imported")
	}
}

func TestImportEnvironmentIntoCurrentCollection(t *testing.T) {
	h := newHarness(t)
	envCreateCollection(t, h.Svc, "Alpha")
	target := envCreateCollection(t, h.Svc, "Beta")
	h.App.OpenRequest(model.NewRequest("mine"), target.ID)
	requestRepaint(h)
	for i, name := range []string{"Imported first", "Imported second"} {
		openImportForTest(h)
		importTypeInto(h, `{"version":1,"name":"`+name+`","variables":[{"key":"host","value":"x"}]}`)
		reviewImportForTest(h)
		h.click(h.App.S.Import.Submit)
		scope := envStored(t, h.Svc, target.ID)
		if h.App.importer.open || len(scope.Local) != i+1 || scope.Local[i].Name != name || scope.ActiveID != scope.Local[0].ID {
			t.Fatalf("import %d: %q %+v", i, h.App.importer.err, scope)
		}
	}
	if len(allEnvs(h.Svc)) != 2 {
		t.Fatal("environment reached another collection")
	}
}
