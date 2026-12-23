package gui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
)

func breadcrumbRegionHit(t *testing.T, h *harness) gfx.Hit {
	t.Helper()
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == h.App.S.Breadcrumb.Region {
			return hit
		}
	}
	t.Fatalf("breadcrumb region %q not found; have %q", h.App.S.Breadcrumb.Region, h.hitLabels())
	return gfx.Hit{}
}

func breadcrumbHitInBar(t *testing.T, h *harness, label string) gfx.Hit {
	t.Helper()
	region := breadcrumbRegionHit(t, h).Bounds
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == label && !hit.Container &&
			hit.Bounds.X >= region.X-1 && hit.Bounds.X+hit.Bounds.Width <= region.X+region.Width+1 &&
			hit.Bounds.Y >= region.Y-1 && hit.Bounds.Y+hit.Bounds.Height <= region.Y+region.Height+1 {
			return hit
		}
	}
	t.Fatalf("breadcrumb control %q not found inside %+v; have %q", label, region, h.hitLabels())
	return gfx.Hit{}
}

func clickHit(t *testing.T, h *harness, hit gfx.Hit) {
	t.Helper()
	b := hit.Bounds
	if err := h.D.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
		t.Fatal(err)
	}
	h.pump()
}

func TestBreadcrumbEnvironmentPickerBesideSave(t *testing.T) {
	h := newHarness(t)
	env := model.Environment{ID: "dev", Name: "Development"}
	if err := h.Svc.Environments.Save(env); err != nil {
		t.Fatal(err)
	}
	h.pump()

	label := h.App.S.Env.SelectEnvironment
	picker := breadcrumbHitInBar(t, h, label)
	save := breadcrumbHitInBar(t, h, h.App.S.Breadcrumb.Save)
	if gap := save.Bounds.X - picker.Bounds.X - picker.Bounds.Width; gap < 0 || gap > Space2 {
		t.Fatalf("environment picker is not beside Save: picker=%+v save=%+v", picker.Bounds, save.Bounds)
	}
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == label && hit.Bounds.Y < TitlebarHeight {
			t.Fatal("environment picker is still present in the titlebar")
		}
	}
	clickHit(t, h, picker)
	collectionsOption(h, env.Name)
	if h.Svc.Settings.Get().ActiveEnvID != env.ID || !h.shows(env.Name) {
		t.Fatal("choosing an environment from the breadcrumb did not update the selection")
	}
}

func TestBreadcrumbPathsAndNavigation(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	col, err := svc.Collections.Create("协议化打包")
	if err != nil {
		t.Fatal(err)
	}
	reqRoot := model.NewRequest("req-root")
	reqRoot.Name = "u_web&F3"
	reqRoot.URL = "https://example.test/api/pack"

	reqNested := model.NewRequest("req-nested")
	reqNested.Name = "get-detail"
	reqNested.URL = "https://example.test/api/v1/detail"

	col.Items = []model.Item{
		{ID: reqRoot.ID, Name: reqRoot.Name, Type: model.ItemRequest, Request: &reqRoot},
		{ID: "f-v1", Name: "v1", Type: model.ItemFolder, Items: []model.Item{
			{ID: "f-users", Name: "users", Type: model.ItemFolder, Items: []model.Item{
				{ID: reqNested.ID, Name: reqNested.Name, Type: model.ItemRequest, Request: &reqNested},
			}},
		}},
	}
	if err := svc.Collections.Save(col); err != nil {
		t.Fatal(err)
	}

	h := newHarness(t, svc)

	// 1. Default unsaved new tab shows Unsaved / New tab.
	segs, saved := h.App.resolveBreadcrumb(h.App.Active())
	if saved || len(segs) != 2 || segs[0].label != h.App.draftSaveLabel(h.App.Active()) || segs[1].label != h.App.S.Tabs.Title {
		t.Fatalf("unsaved breadcrumb = %+v (saved=%v)", segs, saved)
	}
	// Clicking "Unsaved" opens the Save Request dialog.
	clickHit(t, h, breadcrumbHitInBar(t, h, h.App.draftSaveLabel(h.App.Active())))
	if !h.App.collections.saveOpen {
		t.Fatal("clicking unsaved breadcrumb segment did not open save dialog")
	}
	h.App.collections.saveOpen = false
	collectionsPaint(h)

	// 2. Opening a root-level saved request shows Collection / Request.
	h.App.OpenRequest(reqRoot, col.ID)
	collectionsPaint(h)
	segs, saved = h.App.resolveBreadcrumb(h.App.Active())
	if !saved || breadcrumbPathText(segs) != "协议化打包 / u_web&F3" {
		t.Fatalf("root request breadcrumb = %q (saved=%v)", breadcrumbPathText(segs), saved)
	}
	if saveHit := breadcrumbHitInBar(t, h, h.App.S.Breadcrumb.Save); !saveHit.Disabled {
		t.Fatal("clean saved request should disable breadcrumb save button")
	}

	// 3. Opening a nested request shows Collection / v1 / users / get-detail.
	h.App.OpenRequest(reqNested, col.ID)
	collectionsPaint(h)
	segs, saved = h.App.resolveBreadcrumb(h.App.Active())
	if !saved || breadcrumbPathText(segs) != "协议化打包 / v1 / users / get-detail" {
		t.Fatalf("nested request breadcrumb = %q (saved=%v)", breadcrumbPathText(segs), saved)
	}

	// 4. Clicking folder ancestor "v1" opens its folder settings tab and reveals it in sidebar.
	clickHit(t, h, breadcrumbHitInBar(t, h, "v1"))
	active := h.App.Active()
	if active.Kind != collectionSettingsTabKind || active.CollectionID != col.ID || active.TargetID != "f-v1" {
		t.Fatalf("clicking folder breadcrumb opened kind=%v col=%q target=%q", active.Kind, active.CollectionID, active.TargetID)
	}
	if !collectionsRowHit(h, "v1").Expanded {
		t.Fatal("clicking folder breadcrumb did not expand folder in sidebar")
	}
	segs, saved = h.App.resolveBreadcrumb(active)
	if !saved || breadcrumbPathText(segs) != "协议化打包 / v1" {
		t.Fatalf("folder settings breadcrumb = %q (saved=%v)", breadcrumbPathText(segs), saved)
	}

	// 5. Clicking collection ancestor opens collection overview tab.
	clickHit(t, h, breadcrumbHitInBar(t, h, "协议化打包"))
	active = h.App.Active()
	if active.Kind != collectionSettingsTabKind || active.CollectionID != col.ID || active.TargetID != "" {
		t.Fatalf("clicking collection breadcrumb opened kind=%v col=%q target=%q", active.Kind, active.CollectionID, active.TargetID)
	}
	segs, saved = h.App.resolveBreadcrumb(active)
	if !saved || breadcrumbPathText(segs) != "协议化打包" {
		t.Fatalf("collection settings breadcrumb = %q (saved=%v)", breadcrumbPathText(segs), saved)
	}
}

func TestBreadcrumbDeepPathCollapseMenu(t *testing.T) {
	svc := fake.New()
	col, err := svc.Collections.Create("RootCol")
	if err != nil {
		t.Fatal(err)
	}
	deepReq := model.NewRequest("r-deep")
	deepReq.Name = "LeafRequest"
	col.Items = []model.Item{
		{ID: "f1", Name: "Level1", Type: model.ItemFolder, Items: []model.Item{
			{ID: "f2", Name: "Level2", Type: model.ItemFolder, Items: []model.Item{
				{ID: "f3", Name: "Level3", Type: model.ItemFolder, Items: []model.Item{
					{ID: "f4", Name: "Level4", Type: model.ItemFolder, Items: []model.Item{
						{ID: deepReq.ID, Name: deepReq.Name, Type: model.ItemRequest, Request: &deepReq},
					}},
				}},
			}},
		}},
	}
	if err := svc.Collections.Save(col); err != nil {
		t.Fatal(err)
	}

	h := newHarness(t, svc)
	h.App.OpenRequest(deepReq, col.ID)
	collectionsPaint(h)

	// Path has 6 segments: RootCol / Level1 / Level2 / Level3 / Level4 / LeafRequest.
	// With MaxVisible=4, Level1 and Level2 collapse into the ellipsis button.
	breadcrumbHitInBar(t, h, "RootCol")
	breadcrumbHitInBar(t, h, "Level3")
	breadcrumbHitInBar(t, h, "Level4")
	breadcrumbHitInBar(t, h, "LeafRequest")

	ellipsis := breadcrumbHitInBar(t, h, h.App.S.Breadcrumb.MoreSegments)
	clickHit(t, h, ellipsis)
	if !h.shows("Level1") || !h.shows("Level2") {
		t.Fatal("collapsed breadcrumb menu did not list hidden folders")
	}
	collectionsOption(h, "Level2")
	h.pump()
	active := h.App.Active()
	if active.Kind != collectionSettingsTabKind || active.TargetID != "f2" {
		t.Fatalf("choosing hidden folder Level2 opened kind=%v target=%q", active.Kind, active.TargetID)
	}
}

func TestBreadcrumbInlineRenameAndEscape(t *testing.T) {
	svc := fake.New()
	col, err := svc.Collections.Create("API")
	if err != nil {
		t.Fatal(err)
	}
	req := model.NewRequest("r1")
	req.Name = "OldName"
	req.URL = "https://example.test/old"
	if _, err := svc.Collections.SaveRequest(col.ID, "", req); err != nil {
		t.Fatal(err)
	}

	h := newHarness(t, svc)
	h.App.OpenRequest(req, col.ID)
	collectionsPaint(h)

	// Click current request segment to enter inline rename mode, then cancel with Escape.
	clickHit(t, h, breadcrumbHitInBar(t, h, "OldName"))
	if h.App.breadcrumb.editingTabID != h.App.Active().ID {
		t.Fatal("clicking current request segment did not start inline rename")
	}
	if err := h.D.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	h.pump()
	if h.App.breadcrumb.editingTabID != 0 {
		t.Fatal("Escape did not cancel inline rename")
	}

	// Cancel button also exits inline rename without modifying the name.
	clickHit(t, h, breadcrumbHitInBar(t, h, "OldName"))
	clickHit(t, h, breadcrumbHitInBar(t, h, h.App.S.Breadcrumb.CancelRename))
	if h.App.breadcrumb.editingTabID != 0 || h.App.Active().Request.Name != "OldName" {
		t.Fatal("cancel button did not exit inline rename cleanly")
	}

	// Start rename again, replace name, and submit with Enter.
	clickHit(t, h, breadcrumbHitInBar(t, h, "OldName"))
	collectionsReplace(h, h.App.S.Breadcrumb.Rename, "NewName")
	if err := h.D.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	h.pump()

	if h.App.Active().Request.Name != "NewName" {
		t.Fatalf("active request name = %q, want NewName", h.App.Active().Request.Name)
	}
	updatedCol, _ := svc.Collections.Get(col.ID)
	if item := model.FindItem(updatedCol.Items, req.ID); item == nil || item.Name != "NewName" {
		t.Fatalf("persisted item = %+v, want NewName", item)
	}

	// Unsaved request rename updates tab name and marks dirty.
	unsaved := h.App.NewTab()
	collectionsPaint(h)
	clickHit(t, h, breadcrumbHitInBar(t, h, h.App.S.Tabs.Title))
	collectionsReplace(h, h.App.S.Breadcrumb.Rename, "DraftReq")
	clickHit(t, h, breadcrumbHitInBar(t, h, h.App.S.Breadcrumb.ConfirmRename))
	if unsaved.Request.Name != "DraftReq" || !unsaved.Dirty {
		t.Fatalf("unsaved rename got name=%q dirty=%v", unsaved.Request.Name, unsaved.Dirty)
	}
}

func TestBreadcrumbSaveLocateAndCopyPath(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	col, err := svc.Collections.Create("Orders")
	if err != nil {
		t.Fatal(err)
	}
	req := model.NewRequest("r-order")
	req.Name = "CreateOrder"
	req.URL = "https://example.test/orders"
	col.Items = []model.Item{
		{ID: "f-ops", Name: "Operations", Type: model.ItemFolder, Items: []model.Item{
			{ID: req.ID, Name: req.Name, Type: model.ItemRequest, Request: &req},
		}},
	}
	if err := svc.Collections.Save(col); err != nil {
		t.Fatal(err)
	}

	h := newHarness(t, svc)
	h.App.OpenRequest(req, col.ID)
	h.App.Active().Request.URL = "https://example.test/orders/v2"
	h.App.Active().Dirty = true
	collectionsPaint(h)

	// Save button in breadcrumb bar is enabled when dirty and saves in place.
	saveBtn := breadcrumbHitInBar(t, h, h.App.S.Breadcrumb.Save)
	if saveBtn.Disabled {
		t.Fatal("dirty request should enable breadcrumb save button")
	}
	clickHit(t, h, saveBtn)
	if h.App.Active().Dirty {
		t.Fatal("breadcrumb save button did not persist dirty request")
	}

	// Hide the collapsed folder with a filter, then use More -> Locate in sidebar.
	h.App.collections.filter = "nonexistent"
	h.App.collections.flattenVisible()
	collectionsPaint(h)
	if collectionsTreeHasItem(h, req.ID) {
		t.Fatal("expected request to be hidden before locate")
	}
	clickHit(t, h, breadcrumbHitInBar(t, h, h.App.S.Breadcrumb.More))
	collectionsOption(h, h.App.S.Breadcrumb.Locate)
	h.pump()
	if !collectionsTreeHasItem(h, req.ID) || h.App.collections.filter != "" {
		t.Fatal("locate in sidebar did not expand folder and reveal request")
	}

	// More -> Copy path copies formatted breadcrumb trail to clipboard.
	clickHit(t, h, breadcrumbHitInBar(t, h, h.App.S.Breadcrumb.More))
	collectionsOption(h, h.App.S.Breadcrumb.CopyPath)
	h.pump()
	clip, err := app.ClipboardText()
	if err != nil {
		t.Fatal(err)
	}
	if clip != "Orders / Operations / CreateOrder" {
		t.Fatalf("clipboard path = %q, want %q", clip, "Orders / Operations / CreateOrder")
	}
}

func TestBreadcrumbCopiesExpandedURL(t *testing.T) {
	svc := fake.New()
	env := model.Environment{
		ID:        "dev",
		Name:      "Development",
		Variables: []model.KV{{Key: "baseUrl", Value: "http://127.0.0.1:8787"}},
	}
	if err := svc.Environments.Save(env); err != nil {
		t.Fatal(err)
	}
	settings := svc.Settings.Get()
	settings.ActiveEnvID = env.ID
	if err := svc.Settings.Save(settings); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, svc)
	tab := h.App.Active()
	const rawURL = "{{baseUrl}}/auth/login?source={{source}}"
	tab.Request.URL = rawURL
	collectionsPaint(h)
	clickHit(t, h, breadcrumbHitInBar(t, h, h.App.S.Breadcrumb.More))
	collectionsOption(h, h.App.S.Tabs.CopyURL)
	if got, want := h.D.Clipboard(), "http://127.0.0.1:8787/auth/login?source={{source}}"; got != want {
		t.Fatalf("clipboard URL = %q, want %q", got, want)
	}
	if tab.Request.URL != rawURL || tab.Dirty {
		t.Fatal("copying the URL changed the draft")
	}
}

func TestBreadcrumbLayoutCleanThemesLanguagesAndLongNames(t *testing.T) {
	longCol := strings.Repeat("协议化打包集合", 4)
	longFolder := strings.Repeat("NestedFolderSegment", 3)
	longReq := strings.Repeat("very_long_request_endpoint_name", 2)

	for _, lang := range []string{"zh", "en"} {
		for _, mode := range []string{"light", "dark"} {
			for _, size := range [][2]int{{960, 600}, {1280, 800}, {1440, 900}} {
				t.Run(fmt.Sprintf("%s/%s/%dx%d", lang, mode, size[0], size[1]), func(t *testing.T) {
					svc := fake.New()
					col, err := svc.Collections.Create(longCol)
					if err != nil {
						t.Fatal(err)
					}
					req := model.NewRequest("r-long")
					req.Name = longReq
					req.URL = "https://example.test/long"
					col.Items = []model.Item{
						{ID: "f1", Name: longFolder, Type: model.ItemFolder, Items: []model.Item{
							{ID: req.ID, Name: req.Name, Type: model.ItemRequest, Request: &req},
						}},
					}
					env := model.Environment{ID: "dev", Name: strings.Repeat("Development", 8)}
					if err := svc.Environments.Save(env); err != nil {
						t.Fatal(err)
					}
					col.EnvironmentScope = &model.CollectionEnvironmentScope{ActiveID: env.ID}
					if err := svc.Collections.Save(col); err != nil {
						t.Fatal(err)
					}
					settings := model.DefaultSettings()
					settings.Language, settings.Theme = lang, mode
					if err := svc.Settings.Save(settings); err != nil {
						t.Fatal(err)
					}
					h := newHarness(t, svc)
					h.App.OpenRequest(req, col.ID)
					if err := h.D.Resize(size[0], size[1]); err != nil {
						t.Fatal(err)
					}
					if err := h.D.Resize(size[0], size[1]); err != nil {
						t.Fatal(err)
					}

					region := breadcrumbRegionHit(t, h).Bounds
					if region.Y < TitlebarHeight+TabBarHeight-1 || region.Height <= 0 {
						t.Fatalf("breadcrumb bar positioned unexpectedly: %+v", region)
					}
					if region.X+region.Width > float32(size[0])+1 {
						t.Fatalf("breadcrumb bar exceeds window width: %+v", region)
					}
					for _, problem := range headless.CheckLayout(h.D.Snapshot()) {
						inBreadcrumb := problem.Bounds.Y >= region.Y-1 && problem.Bounds.Y <= region.Y+region.Height+1
						if inBreadcrumb || size[0] >= 1280 {
							t.Fatalf("layout problem with long breadcrumb (%s/%s/%dx%d): %+v", lang, mode, size[0], size[1], problem)
						}
					}
				})
			}
		}
	}
}
