package gui

import (
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/store"
)

func TestModuleSharedEnvironmentEditorAndSend(t *testing.T) {
	svc := fake.New()
	col, err := svc.Collections.Create("Shop")
	authMust(t, err)
	env := model.Environment{ID: "dev", Name: "Development"}
	authMust(t, svc.Environments.Save(env))
	h := newHarness(t, svc)
	a := h.App
	if !a.saveModule(collectionNode{collectionID: col.ID}, "Orders") {
		t.Fatal("module")
	}
	col, _ = svc.Collections.Get(col.ID)
	req := model.NewRequest("r")
	req.Name = "Lookup"
	req.URL = "/orders?id=7"
	req, err = svc.Collections.SaveRequest(col.ID, col.Items[0].ID, req)
	authMust(t, err)
	a.selectEnvironment(col.ID, env.ID)
	tab := a.openCollectionSettings(collectionNode{collectionID: col.ID}, collectionSettingsEnvironments)
	requestRepaint(h)
	h.click(a.S.Collections.EditURLs)
	h.typeInto(a.S.Collections.BaseURL+" · Orders", "https://shop.test/v1/")
	requestRepaint(h)
	a.saveCollectionSettings(tab)
	a.OpenRequest(req, col.ID)
	requestRepaint(h)
	if !h.shows("https://shop.test/v1") {
		t.Fatalf("prefix missing %v", h.hitLabels())
	}
	h.click(a.S.Collections.EditURLs)
	envReplaceField(h, a.S.Collections.BaseURL, "https://shop.test/v2")
	h.click(a.S.Collections.Save + " · " + a.S.Collections.BaseURL)
	requestRepaint(h)
	var prefixX, prefixY, pathX, pathY float32
	for _, l := range h.D.Snapshot().Labels {
		switch l.Value {
		case "https://shop.test/v2":
			prefixX, prefixY = l.Bounds.X, l.Bounds.Y
		case req.URL:
			pathX, pathY = l.Bounds.X, l.Bounds.Y
		}
	}
	if prefixX == 0 || prefixX >= pathX || prefixY != pathY {
		t.Fatalf("prefix (%v,%v) must precede path (%v,%v)", prefixX, prefixY, pathX, pathY)
	}
	want := "https://shop.test/v2/orders?id=7"
	if a.Active().Dirty || tab.Dirty {
		t.Fatalf("prefix=%v dirty=%v tab=%v edit=%+v", h.shows("https://shop.test/v2"), a.Active().Dirty, tab.Dirty, a.requestTab(a.Active()).prefix)
	}
	command, err := a.requestCURLFor(a.Active())
	if err != nil || !strings.Contains(command, want) {
		t.Fatalf("curl %q %v", command, err)
	}
	h.click(a.S.Request.SendAccessible)
	h.waitFor("module response", func() bool { return !a.Active().Sending })
	if a.Active().Response == nil || a.Active().Response.URL != want || a.Active().Request.URL != req.URL {
		t.Fatalf("send %v %v", a.Active().Response, a.Active().Err)
	}
}

func TestModuleConvertAndLocalPrefix(t *testing.T) {
	h := newHarness(t)
	col, err := h.Svc.Collections.Create("Shop")
	authMust(t, err)
	folder, err := h.Svc.Collections.AddFolder(col.ID, "", "Products")
	authMust(t, err)
	a := h.App
	if !a.saveModule(collectionNode{collectionID: col.ID, id: folder.ID}, "") {
		t.Fatal("convert")
	}
	a.openCollectionSettings(collectionNode{collectionID: col.ID}, collectionSettingsEnvironments)
	requestRepaint(h)
	h.click(a.S.Collections.NewLocalEnvironment)
	h.typeInto(a.S.Collections.BaseURL+" · Products", "https://products.test")
	h.click(a.S.Collections.Save)
	authMust(t, h.Svc.Collections.RenameItem(col.ID, folder.ID, "Renamed"))
	stored, _ := h.Svc.Collections.Get(col.ID)
	if stored.Items[0].ID != folder.ID || stored.Items[0].ModuleID == "" || stored.ModulePrefix(model.Request{ModuleID: stored.Items[0].ModuleID}, stored.EnvironmentScope.Local[0].ID) != "https://products.test" {
		t.Fatal("conversion or rename lost settings")
	}

	dup := cloneCollectionForDuplicate(stored, "Copy")
	if dup.ModulePrefix(model.Request{ModuleID: dup.Items[0].ModuleID}, dup.EnvironmentScope.Local[0].ID) != "https://products.test" {
		t.Fatal("duplicate lost module prefix")
	}
}

func TestModulePickerFolderVisibility(t *testing.T) {
	h := newHarness(t)
	col, err := h.Svc.Collections.Create("Shop")
	authMust(t, err)
	a := h.App
	a.saveModule(collectionNode{collectionID: col.ID}, "Orders")
	col, _ = h.Svc.Collections.Get(col.ID)
	for _, tc := range []struct {
		parent, path string
		picker       bool
	}{
		{"", "", false}, {"", "/health", false}, {col.Items[0].ID, "/nested", true},
	} {
		folder, err := h.Svc.Collections.AddFolder(col.ID, tc.parent, "Folder")
		authMust(t, err)
		req := model.NewRequest("")
		req.URL = tc.path
		req.Name = "Lookup"
		req, err = h.Svc.Collections.SaveRequest(col.ID, folder.ID, req)
		authMust(t, err)
		a.OpenRequest(req, col.ID)
		requestRepaint(h)
		found := false
		for _, label := range h.hitLabels() {
			if label == a.S.Collections.Module {
				found = true
			}
		}
		if found != tc.picker {
			t.Fatalf("%+v: %v", tc, h.hitLabels())
		}
	}
}

func TestModuleSettingPersistsAndRestoresPrefix(t *testing.T) {
	svc, dir := importRegressionServices(t)
	svc.Requests = &fake.Requests{}
	col, err := svc.Collections.Create("Shop")
	authMust(t, err)
	col.EnvironmentScope = &model.CollectionEnvironmentScope{ActiveID: "dev", Local: []model.Environment{{Version: model.SchemaVersion, ID: "dev", Name: "Dev"}}, ModuleURLs: []model.ModuleURL{{EnvironmentID: "dev", ModuleID: model.DefaultModule, URL: "https://shop.test"}}}
	authMust(t, svc.Collections.Save(col))
	h := newHarness(t, svc)
	a := h.App
	req := model.NewRequest("r")
	req.URL = "/orders"
	a.OpenRequest(req, col.ID)
	requestRepaint(h)
	labels := a.S.Settings
	for _, enabled := range []bool{true, false} {
		if h.shows("https://shop.test") != enabled {
			t.Fatalf("prefix visibility should be %v", enabled)
		}
		h.click(labels.Title)
		h.click(labels.Requests)
		settingsAssertChecked(t, h, labels.ModuleURLs, enabled)
		h.click(labels.ModuleURLs)
		settingsAssertChecked(t, h, labels.ModuleURLs, !enabled)
		reopened, err := store.Open(dir)
		authMust(t, err)
		if reopened.Settings().Get().DisableModuleURLs != enabled {
			t.Fatal("setting did not persist")
		}
		h.click(a.S.Shell.APIs)
		if enabled {
			if _, err := a.requestCURLFor(a.Active()); err == nil {
				t.Fatal("disabled prefix used for curl")
			}
			h.click(a.S.Request.SendAccessible)
			h.waitFor("blocked request", func() bool { return !a.Active().Sending })
			if a.Active().Err != labels.ModuleURLsDisabled || a.Active().Response != nil {
				t.Fatalf("disabled send: %v", a.Active().Err)
			}
		}
	}
	command, err := a.requestCURLFor(a.Active())
	if err != nil || !strings.Contains(command, "https://shop.test/orders") {
		t.Fatalf("prefix not restored: %s %v", command, err)
	}
}
