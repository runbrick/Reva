package gui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/store"
	"github.com/vivaui/viva/gfx"
)

func TestModuleSharedEnvironmentEditorAndSend(t *testing.T) {
	svc := fake.New()
	col, err := svc.Collections.Create("Shop")
	authMust(t, err)
	env := model.Environment{ID: "dev", Name: "Development"}
	addEnv(t, svc, col.ID, env)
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
	a.openEnvironment(col.ID, env.ID)
	requestRepaint(h)
	h.typeInto(a.S.Collections.BaseURL+" · Orders", "https://shop.test/v1/")
	requestRepaint(h)
	h.click(a.S.Env.Save)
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
	if a.Active().Dirty || a.env.current().dirty() {
		t.Fatalf("prefix=%v dirty=%v draft=%v edit=%+v", h.shows("https://shop.test/v2"), a.Active().Dirty, a.env.current().dirty(), a.requestTab(a.Active()).prefix)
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
	a.openEnvironment(col.ID, "")
	requestRepaint(h)
	h.click(a.S.Env.New)
	h.typeInto(a.S.Collections.BaseURL+" · Products", "https://products.test")
	h.click(a.S.Env.Save)
	authMust(t, h.Svc.Collections.RenameItem(col.ID, folder.ID, "Renamed"))
	stored, _ := h.Svc.Collections.Get(col.ID)
	if stored.Items[0].ID != folder.ID || stored.Items[0].ModuleID == "" || stored.EnvironmentScope.Prefix(stored.EnvironmentScope.Local[0].ID, stored.Items[0].ModuleID) != "https://products.test" {
		t.Fatal("conversion or rename lost settings")
	}

	dup := cloneCollectionForDuplicate(stored, "Copy")
	if dup.EnvironmentScope.Prefix(dup.EnvironmentScope.Local[0].ID, dup.Items[0].ModuleID) != "https://products.test" {
		t.Fatal("duplicate lost module prefix")
	}
}

// The module follows the folder: there is nothing to pick, and a plain folder
// shows no prefix for an empty address bar.
func TestModulePrefixFollowsFolder(t *testing.T) {
	h := newHarness(t)
	col, err := h.Svc.Collections.Create("Shop")
	authMust(t, err)
	a := h.App
	a.saveModule(collectionNode{collectionID: col.ID}, "Orders")
	col, _ = h.Svc.Collections.Get(col.ID)
	module := col.Items[0]
	col.EnvironmentScope = &model.CollectionEnvironmentScope{ActiveID: "dev",
		Local: []model.Environment{{Version: model.SchemaVersion, ID: "dev", Name: "Dev"}},
		ModuleURLs: []model.ModuleURL{
			{EnvironmentID: "dev", ModuleID: model.DefaultModule, URL: "https://shop.test"},
			{EnvironmentID: "dev", ModuleID: module.ModuleID, URL: "https://orders.test"},
		}}
	authMust(t, h.Svc.Collections.Save(col))
	for _, tc := range []struct{ parent, path, want string }{
		{"", "", ""},
		{"", "/health", "https://shop.test"},
		{module.ID, "/nested", "https://orders.test"},
	} {
		folder, err := h.Svc.Collections.AddFolder(col.ID, tc.parent, "Folder")
		authMust(t, err)
		req := model.NewRequest("")
		req.URL, req.Name = tc.path, "Lookup"
		req, err = h.Svc.Collections.SaveRequest(col.ID, folder.ID, req)
		authMust(t, err)
		a.OpenRequest(req, col.ID)
		requestRepaint(h)
		for _, label := range h.hitLabels() {
			if label == a.S.Collections.Module {
				t.Fatalf("%+v: a module can still be picked: %v", tc, h.hitLabels())
			}
		}
		shown := h.shows("https://shop.test") || h.shows("https://orders.test")
		if shown != (tc.want != "") || tc.want != "" && !h.shows(tc.want) {
			t.Fatalf("%+v: wrong prefix: %+v", tc, h.D.Snapshot().Labels)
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

func TestModuleContextMenuAndSettingsLabels(t *testing.T) {
	showsWrapped := func(h *harness, want string) bool {
		var b strings.Builder
		for _, l := range h.D.Snapshot().Labels {
			b.WriteString(l.Value)
		}
		return strings.Contains(strings.ReplaceAll(b.String(), " ", ""), strings.ReplaceAll(want, " ", ""))
	}
	rightClickRow := func(h *harness, name string) {
		t.Helper()
		for _, hit := range h.D.Snapshot().Hits {
			if hit.Label != name || hit.Expandable {
				continue
			}
			b := hit.Bounds
			authMust(t, h.D.ClickButton(b.X+b.Width/2, b.Y+b.Height/2, gfx.PointerButtonSecondary))
			return
		}
		t.Fatalf("no collection row %q; have %q", name, h.hitLabels())
	}

	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			t.Setenv("REVA_HOME", t.TempDir())
			h := newHarness(t)
			settings := h.Svc.Settings.Get()
			settings.Language = lang
			authMust(t, h.Svc.Settings.Save(settings))
			h.App.ApplySettings(settings)

			col, err := h.Svc.Collections.Create("Shop")
			authMust(t, err)
			if !h.App.saveModule(collectionNode{collectionID: col.ID}, "Orders") {
				t.Fatal("failed to create module")
			}
			col, _ = h.Svc.Collections.Get(col.ID)
			mod := col.Items[0]
			subFolder, err := h.Svc.Collections.AddFolder(col.ID, mod.ID, "Invoices")
			authMust(t, err)
			plainFolder, err := h.Svc.Collections.AddFolder(col.ID, "", "Plain")
			authMust(t, err)
			h.App.refreshCollections()
			requestRepaint(h)

			s := h.App.S.Collections

			// Module right-click shows "Module settings" / "模块设置", not "Folder settings".
			rightClickRow(h, mod.Name)
			hits := h.hitLabels()
			if !slices.Contains(hits, s.ModuleSettings) || slices.Contains(hits, s.FolderSettings) {
				t.Fatalf("module context menu should show %q and not %q; hits=%q", s.ModuleSettings, s.FolderSettings, hits)
			}
			collectionsOption(h, s.ModuleSettings)
			h.pump()

			modTab := h.App.Active()
			if modTab.Kind != collectionSettingsTabKind || modTab.TargetID != mod.ID {
				t.Fatalf("expected module settings tab for %q, got kind=%v target=%q", mod.ID, modTab.Kind, modTab.TargetID)
			}
			if got, want := h.App.collectionSettingsTitle(modTab), fmt.Sprintf(s.ModuleSettingsTitle, mod.Name); got != want {
				t.Fatalf("module settings title = %q, want %q", got, want)
			}
			if !showsWrapped(h, s.GuideModuleScope) {
				t.Fatalf("expected module overview guide %q", s.GuideModuleScope)
			}
			if segs, _ := h.App.resolveBreadcrumb(modTab); len(segs) != 2 || segs[1].tooltip != h.App.S.Breadcrumb.OpenModule {
				t.Fatalf("module breadcrumb tooltip = %+v, want %q", segs, h.App.S.Breadcrumb.OpenModule)
			}

			// Nested subfolder inside a module still shows "Folder settings".
			h.click(s.ExpandAll)
			rightClickRow(h, subFolder.Name)
			hits = h.hitLabels()
			if !slices.Contains(hits, s.FolderSettings) || slices.Contains(hits, s.ModuleSettings) {
				t.Fatalf("subfolder context menu should show %q and not %q; hits=%q", s.FolderSettings, s.ModuleSettings, hits)
			}
			collectionsOption(h, s.FolderSettings)
			h.pump()
			subTab := h.App.Active()
			if got, want := h.App.collectionSettingsTitle(subTab), fmt.Sprintf(s.FolderSettingsTitle, subFolder.Name); got != want {
				t.Fatalf("subfolder settings title = %q, want %q", got, want)
			}
			if !showsWrapped(h, s.GuideFolderScope) {
				t.Fatalf("expected folder overview guide %q", s.GuideFolderScope)
			}

			// Top-level plain folder shows "Folder settings".
			rightClickRow(h, plainFolder.Name)
			hits = h.hitLabels()
			if !slices.Contains(hits, s.FolderSettings) || slices.Contains(hits, s.ModuleSettings) {
				t.Fatalf("plain folder context menu should show %q and not %q; hits=%q", s.FolderSettings, s.ModuleSettings, hits)
			}
			authMust(t, h.D.Key(gfx.KeyEscape, 0))
			h.pump()

			// Disabling module URLs reverts module nodes back to folder settings labels.
			settings.DisableModuleURLs = true
			authMust(t, h.Svc.Settings.Save(settings))
			h.App.ApplySettings(settings)
			h.App.active = h.App.requestTabIndex(modTab.ID)
			requestRepaint(h)
			if got, want := h.App.collectionSettingsTitle(modTab), fmt.Sprintf(s.FolderSettingsTitle, mod.Name); got != want {
				t.Fatalf("disabled module settings title = %q, want %q", got, want)
			}
			if !showsWrapped(h, s.GuideFolderScope) {
				t.Fatalf("disabled module overview should fall back to %q", s.GuideFolderScope)
			}
			if segs, _ := h.App.resolveBreadcrumb(modTab); len(segs) != 2 || segs[1].tooltip != h.App.S.Breadcrumb.OpenFolder {
				t.Fatalf("disabled module breadcrumb tooltip = %+v, want %q", segs, h.App.S.Breadcrumb.OpenFolder)
			}
			rightClickRow(h, mod.Name)
			hits = h.hitLabels()
			if !slices.Contains(hits, s.FolderSettings) || slices.Contains(hits, s.ModuleSettings) {
				t.Fatalf("disabled module context menu should show %q and not %q; hits=%q", s.FolderSettings, s.ModuleSettings, hits)
			}
		})
	}
}
