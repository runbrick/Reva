package gui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func collectionLayoutFixture(t *testing.T) (*harness, model.Collection) {
	t.Helper()
	svc := fake.New()
	col, err := svc.Collections.Create("Payments (2026)")
	authMust(t, err)
	request := func(id string, method model.Method, graphql bool) model.Item {
		r := model.NewRequest(id)
		r.Name, r.Method = id, method
		if graphql {
			initGraphQLBody(&r)
		}
		return model.Item{ID: id, Name: r.Name, Type: model.ItemRequest, Request: &r}
	}
	col.Items = []model.Item{
		request("root-http", model.MethodGet, false),
		{ID: "folder", Name: "Invoices", Type: model.ItemFolder, Items: []model.Item{
			request("graphql", model.MethodPost, true),
			request("http", model.MethodOptions, false),
			{ID: "nested", Name: "Events", Type: model.ItemFolder, Items: []model.Item{request("nested-ws", webSocketMethod, false)}},
			{ID: "empty", Name: "Empty folder", Type: model.ItemFolder},
		}},
		request("root-ws", webSocketMethod, false),
		{ID: "root-empty", Name: "Empty root folder", Type: model.ItemFolder},
	}
	col.Variables = []model.KV{{Key: "host", Value: "saved.test"}}
	col.Auth = model.Auth{Type: model.AuthBearer, Token: "{{host}}"}
	authMust(t, svc.Collections.Save(col))
	h := newHarness(t, svc)
	return h, col
}

func collectionLayoutText(t *testing.T, h *harness, text string, workbench bool) gfx.Rect {
	t.Helper()
	for _, label := range h.D.Snapshot().Texts {
		if (label.Value == text || len(label.Value) > 20 && strings.HasPrefix(text, label.Value)) && (!workbench || label.Bounds.X >= RailWidth+h.App.sideSplit.Pos) {
			return label.Bounds
		}
	}
	t.Fatalf("text %q missing", text)
	return gfx.Rect{}
}

func collectionLayoutHit(t *testing.T, h *harness, text string) gfx.Hit {
	t.Helper()
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == text && !hit.Container {
			return hit
		}
	}
	t.Fatalf("control %q missing", text)
	return gfx.Hit{}
}

func TestCollectionFolderActionsFollowHover(t *testing.T) {
	for _, appearance := range []string{"light", "dark"} {
		t.Run(appearance, func(t *testing.T) {
			t.Setenv("REVA_HOME", t.TempDir())
			h, _ := collectionLayoutFixture(t)
			settings := h.Svc.Settings.Get()
			settings.Theme = appearance
			h.App.ApplySettings(settings)
			collectionsPaint(h)
			s := h.App.S.Collections
			add := collectionLayoutHit(t, h, fmt.Sprintf(s.AddToFolder, "Invoices")).Bounds
			star := collectionLayoutHit(t, h, fmt.Sprintf(s.FavoriteFolder, "Invoices")).Bounds
			more := collectionLayoutHit(t, h, fmt.Sprintf(s.Actions, "Invoices")).Bounds
			other := collectionLayoutHit(t, h, fmt.Sprintf(s.Actions, "root-http")).Bounds
			checkIcon := func(bounds gfx.Rect, want bool) {
				t.Helper()
				for _, part := range h.D.Snapshot().Primitives {
					if part.Kind == app.TrianglePrimitive && part.Color.Alpha > 0 && !slices.ContainsFunc(part.Points[:], func(p gfx.Point) bool {
						return p.X < bounds.X || p.Y < bounds.Y || p.X > bounds.X+bounds.Width || p.Y > bounds.Y+bounds.Height
					}) {
						if !want {
							t.Fatalf("idle action icon painted at %+v", bounds)
						}
						return
					}
				}
				if want {
					t.Fatalf("hovered action icon missing at %+v", bounds)
				}
			}
			checkIcon(add, false)
			checkIcon(star, false)
			checkIcon(more, false)
			folder := collectionsRowHit(h, "Invoices").Bounds
			authMust(t, h.D.Move(folder.X+Space1, folder.Y+folder.Height/2))
			checkIcon(add, true)
			checkIcon(star, true)
			checkIcon(more, true)
			checkIcon(other, false)
			authMust(t, h.D.Move(star.X+star.Width/2, star.Y+star.Height/2))
			checkIcon(add, true)
			checkIcon(star, true)
			checkIcon(more, true)
			authMust(t, h.D.Move(other.X+other.Width/2, other.Y+other.Height/2))
			checkIcon(add, false)
			checkIcon(star, false)
			checkIcon(more, false)
			checkIcon(other, true)
			if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
				t.Fatalf("sidebar layout problems: %+v", problems)
			}
		})
	}
}

func TestCollectionFolderAddAndFavoriteTarget(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h, col := collectionLayoutFixture(t)
	s := h.App.S.Collections
	const folder = "Invoices"
	const child = "Receipts"
	h.click(fmt.Sprintf(s.AddToFolder, folder))
	collectionsOption(h, s.NewFolder)
	h.typeInto(s.Name, child)
	h.click(s.Create)
	stored, _ := h.Svc.Collections.Get(col.ID)
	if !slices.ContainsFunc(model.FindItem(stored.Items, "folder").Items, func(item model.Item) bool {
		return item.Type == model.ItemFolder && item.Name == child
	}) {
		t.Fatal("the folder's add menu created the child outside its target")
	}
	favorite, unfavorite := fmt.Sprintf(s.FavoriteFolder, folder), fmt.Sprintf(s.UnfavoriteFolder, folder)
	before := h.App.Active()
	h.click(favorite)
	collectionLayoutHit(t, h, unfavorite)
	if h.App.Active() != before || !collectionsRowHit(h, folder).Expanded {
		t.Fatal("favoriting the folder changed the active tab or collapsed the folder")
	}
	h = newHarness(t, h.Svc)
	h.click(unfavorite)
	collectionLayoutHit(t, newHarness(t, h.Svc), favorite)
}

func TestCollectionOverviewGearCountsReuseAndDisclosure(t *testing.T) {
	h, col := collectionLayoutFixture(t)
	s := h.App.S.Collections
	gear := fmt.Sprintf(s.SettingsFor, col.Name)
	h.click(gear)
	tab := h.App.Active()
	settingsAssertWorkbench(h)
	if tab.TargetID != "" || tab.CollectionID != col.ID || settingsDraft(h).section != collectionSettingsGeneral {
		t.Fatal("direct gear did not select collection overview")
	}
	collectionLayoutText(t, h, fmt.Sprintf(s.RequestCount, 3), true)
	collectionLayoutText(t, h, fmt.Sprintf(s.RequestCount, 2), true)
	collectionLayoutText(t, h, "5", false)
	collectionLayoutText(t, h, fmt.Sprintf(s.SidebarCount, 3), false)
	bareTitle := false
	for _, label := range h.D.Snapshot().Labels {
		if label.Bounds.Y >= TitlebarHeight && label.Bounds.Y < TitlebarHeight+TabBarHeight && label.Bounds.X > RailWidth+SidebarWidth {
			if label.Value == h.App.collectionSettingsTitle(tab) {
				t.Fatal("tab strip paints the long settings suffix")
			}
			if label.Value == col.Name {
				bareTitle = true
			}
		}
	}
	if !bareTitle {
		t.Fatal("tab strip did not paint the saved bare collection name")
	}
	// The name remains unmodified; parentheses belong to the name, not the count.
	if h.App.collectionSettingsName(tab) != "Payments (2026)" {
		t.Fatal("count changed saved collection name")
	}
	// The active collection is shown only in the sidebar header, never duplicated in the tree.
	for i, n := range h.App.collections.visible {
		if n.id == "" {
			t.Fatal("collection root row should not be duplicated inside the sidebar tree")
		}
		if n.parentID == "" && h.App.collections.node(i).Depth != 0 {
			t.Fatalf("top-level item %q rendered at depth %d, want 0", n.name, h.App.collections.node(i).Depth)
		}
	}
	if !collectionsRowHit(h, col.Name).Selected {
		t.Fatal("root overview target not highlighted in sidebar header")
	}
	beforeCollapse := len(h.App.collections.visible)
	folderRow := collectionsRowHit(h, "Invoices").Bounds
	authMust(t, h.D.DoubleClick(folderRow.X+collectionFolderIconSize/2, folderRow.Y+folderRow.Height/2))
	if len(h.App.collections.visible) >= beforeCollapse || h.App.Active() != tab {
		t.Fatal("double click did not collapse the folder independently of settings")
	}
	collectionsReplace(h, s.Name, "Retained draft")
	h.click(gear)
	if len(h.App.Tabs()) != 2 || h.App.Active() != tab || settingsDraft(h).name != "Retained draft" {
		t.Fatal("gear reopened a second tab, selected a request or reset its draft")
	}
	collectionsContext(h, col.Name, s.Authentication)
	if h.App.Active() != tab || settingsDraft(h).section != collectionSettingsAuthentication {
		t.Fatal("context shortcut did not route to retained settings tab")
	}
	h.click(gear)
	if settingsDraft(h).section != collectionSettingsGeneral || settingsDraft(h).name != "Retained draft" {
		t.Fatal("gear did not return retained draft to overview")
	}
	settingsAssertWorkbench(h)
}

func TestCollectionOverviewFolderActionsAndSavedExport(t *testing.T) {
	h, col := collectionLayoutFixture(t)
	var sends atomic.Int32
	h.Svc.Requests.(*fake.Requests).Fn = func(context.Context, model.Request) (model.Response, error) {
		sends.Add(1)
		return model.Response{}, nil
	}
	s := h.App.S.Collections
	h.click(fmt.Sprintf(s.Actions, "Invoices"))
	collectionsOption(h, s.FolderSettings)
	folderTab, folderDraft := h.App.Active(), settingsDraft(h)
	collectionLayoutText(t, h, fmt.Sprintf(s.RequestCount, 2), true)
	collectionLayoutText(t, h, fmt.Sprintf(s.RequestCount, 1), true)
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Label == s.Export || hit.Label == s.Variables || hit.Label == s.DeleteCollection {
			t.Fatal("folder offered collection-only configuration/export/delete")
		}
	}
	for _, action := range []string{s.NewRequest, s.NewWebSocket} {
		h.App.active = h.App.requestTabIndex(folderTab.ID)
		requestRepaint(h)
		h.click(action)
		created := h.App.Active()
		stored, _ := h.Svc.Collections.Get(col.ID)
		folder := model.FindItem(stored.Items, "folder")
		if created.Kind != requestTabKind || model.FindItem(folder.Items, created.Request.ID) == nil || created.CollectionID != col.ID {
			t.Fatal("overview action did not create a real request in the selected folder")
		}
		if (action == s.NewWebSocket) != isWebSocket(created.Request) || h.App.collections.settings[folderTab.ID] != folderDraft {
			t.Fatal("creation lost settings draft or chose wrong protocol")
		}
	}
	h.App.active = h.App.requestTabIndex(folderTab.ID)
	requestRepaint(h)
	h.click(s.NewFolder)
	if !h.App.collections.dialogOpen || h.App.collections.target.id != "folder" {
		t.Fatal("new-folder action ignored overview target")
	}
	collectionsOption(h, s.Name)
	authMust(t, h.D.Type("Created child"))
	h.click(s.Create)
	stored, _ := h.Svc.Collections.Get(col.ID)
	folder := model.FindItem(stored.Items, "folder")
	if len(folder.Items) != 7 || folder.Items[6].Name != "Created child" || folder.Items[6].Type != model.ItemFolder {
		t.Fatal("folder action did not persist inside the configured folder")
	}
	h.click(fmt.Sprintf(s.SettingsFor, col.Name))
	collectionsReplace(h, s.Name, "Unsaved export name")
	path := filepath.Join(t.TempDir(), "collection.json")
	authMust(t, h.D.QueueSaveFile(path, nil))
	h.click(s.Export)
	data, err := os.ReadFile(path)
	authMust(t, err)
	var exported model.Collection
	authMust(t, json.Unmarshal(data, &exported))
	stored, _ = h.Svc.Collections.Get(col.ID)
	if !reflect.DeepEqual(exported, stored) || exported.Name != col.Name || !h.App.Active().Dirty {
		t.Fatal("native export did not use the saved collection or persisted the draft")
	}
	if sends.Load() != 0 || len(h.Svc.History.List()) != 0 {
		t.Fatal("overview actions executed requests")
	}
	if h.App.Active().Kind != collectionSettingsTabKind || h.App.collections.dialogOpen || h.App.collections.saveOpen {
		t.Fatal("export changed configuration target or left a dialog open")
	}
}

func TestCollectionOverviewDeleteCollectionMatchesContextMenu(t *testing.T) {
	h, col := collectionLayoutFixture(t)
	s := h.App.S.Collections
	h.click(fmt.Sprintf(s.SettingsFor, col.Name))
	tab := h.App.Active()
	collectionsReplace(h, s.Name, "Unsaved renamed draft")
	if !tab.Dirty {
		t.Fatal("expected dirty name draft")
	}

	// Scroll to ensure the delete button is clickable at default window size.
	authMust(t, h.D.Resize(1440, 900))
	h.click(s.DeleteCollection)
	if !h.App.collections.dialogOpen || h.App.collections.dialog != collectionDelete {
		t.Fatal("delete collection button did not open the delete confirmation dialog")
	}
	if h.App.collections.target.collectionID != col.ID || h.App.collections.target.id != "" || h.App.collections.target.name != col.Name || !h.App.collections.target.branch {
		t.Fatalf("delete target did not match collection node: %+v", h.App.collections.target)
	}
	if !h.shows(s.DeleteTitle) || !h.shows(fmt.Sprintf(s.DeletePrompt, col.Name)) {
		t.Fatal("delete dialog did not show confirmation title and saved collection name")
	}
	if _, ok := h.Svc.Collections.Get(col.ID); !ok {
		t.Fatal("collection deleted before confirmation")
	}

	// Cancelling preserves both the collection and the unsaved draft.
	h.click(s.Cancel)
	h.pump()
	if h.App.collections.dialogOpen {
		t.Fatal("cancel did not close delete dialog")
	}
	if _, ok := h.Svc.Collections.Get(col.ID); !ok || settingsDraft(h).name != "Unsaved renamed draft" {
		t.Fatal("cancel removed collection or lost draft")
	}

	// Confirming deletes the collection identically to right-click Delete and closes its open tabs.
	h.click(s.DeleteCollection)
	collectionsOption(h, s.Delete)
	h.pump()
	if h.App.collections.dialogOpen {
		t.Fatal("confirm did not close delete dialog")
	}
	if _, ok := h.Svc.Collections.Get(col.ID); ok || len(h.Svc.Collections.List()) != 0 {
		t.Fatal("confirming overview delete did not remove collection")
	}
	if !workspaceSidebarShows(h, s.WorkspaceEmpty) {
		t.Fatal("sidebar did not reflect deleted collection")
	}
	for _, openTab := range h.App.Tabs() {
		if openTab.CollectionID == col.ID {
			t.Fatalf("tab for deleted collection remained open: %+v", openTab)
		}
	}
	if h.shows(s.SettingsMissing) {
		t.Fatal("deleted collection settings tab was not closed")
	}
}

func TestDeleteCollectionClosesAllOpenTabsForCollection(t *testing.T) {
	h, doomed := collectionLayoutFixture(t)
	s := h.App.S.Collections

	// Create a second collection that must stay intact.
	kept, err := h.Svc.Collections.Create("Kept")
	authMust(t, err)
	keptReq := model.NewRequest("")
	keptReq.Name, keptReq.URL = "Keep Me", "https://kept.example.test"
	keptReq, err = h.Svc.Collections.SaveRequest(kept.ID, "", keptReq)
	authMust(t, err)

	// Open an unsaved tab, a request from the kept collection, and multiple tabs
	// from the doomed collection (requests, folder settings, collection settings).
	unsavedTab := h.App.Active()
	unsavedTab.Request.Name, unsavedTab.Request.URL = "Scratch", "https://scratch.example.test"
	unsavedTab.Dirty = true
	h.App.OpenRequest(keptReq, kept.ID)

	doomedCol, _ := h.Svc.Collections.Get(doomed.ID)
	folderID := doomedCol.Items[1].ID
	doomedReq1 := *doomedCol.Items[0].Request
	doomedReq2 := *doomedCol.Items[1].Items[1].Request

	h.App.OpenRequest(doomedReq1, doomed.ID)
	h.App.Active().Dirty = true
	h.App.OpenRequest(doomedReq2, doomed.ID)
	h.App.openCollectionSettings(collectionNode{collectionID: doomed.ID, id: folderID}, collectionSettingsGeneral)
	h.App.openCollectionSettings(collectionNode{collectionID: doomed.ID}, collectionSettingsGeneral)
	h.pump()

	if len(h.App.Tabs()) != 6 {
		t.Fatalf("open tabs = %d, want 6", len(h.App.Tabs()))
	}

	// Delete the doomed collection from its overview page.
	authMust(t, h.D.Resize(1440, 900))
	h.click(s.DeleteCollection)
	collectionsOption(h, s.Delete)
	h.pump()

	if _, ok := h.Svc.Collections.Get(doomed.ID); ok {
		t.Fatal("doomed collection was not deleted")
	}
	if len(h.App.Tabs()) != 2 {
		t.Fatalf("remaining tabs = %d, want 2 (unsaved + kept collection request)", len(h.App.Tabs()))
	}
	for _, tab := range h.App.Tabs() {
		if tab.CollectionID == doomed.ID {
			t.Fatalf("deleted collection tab remained open: %+v", tab)
		}
	}
	if h.shows(s.SettingsMissing) {
		t.Fatal("stale missing-collection banner is still visible")
	}
	// Reopen history must not restore deleted collection tabs.
	h.App.reopenRequestTab()
	for _, tab := range h.App.Tabs() {
		if tab.CollectionID == doomed.ID {
			t.Fatalf("reopen restored deleted collection tab: %+v", tab)
		}
	}

	// Deleting the last collection when only its tabs are open leaves one fresh empty tab.
	for i := len(h.App.Tabs()) - 1; i >= 0; i-- {
		if h.App.Tabs()[i].CollectionID != kept.ID {
			h.App.CloseTab(i)
		}
	}
	authMust(t, h.D.Resize(1440, 900))
	h.click(fmt.Sprintf(s.SettingsFor, kept.Name))
	h.click(s.DeleteCollection)
	collectionsOption(h, s.Delete)
	h.pump()

	if len(h.App.Tabs()) != 1 {
		t.Fatalf("tabs after deleting all collections = %d, want 1 fresh tab", len(h.App.Tabs()))
	}
	fresh := h.App.Active()
	if fresh.Kind != requestTabKind || fresh.CollectionID != "" || fresh.Dirty {
		t.Fatalf("expected clean empty request tab, got %+v", fresh)
	}
}

func TestCollectionDuplicateFoldersHaveDistinctActions(t *testing.T) {
	h, col := collectionLayoutFixture(t)
	_, err := h.Svc.Collections.AddFolder(col.ID, "", "Invoices")
	authMust(t, err)
	requestRepaint(h)
	seen := make(map[string]bool)
	for _, n := range h.App.collections.visible {
		if n.branch && n.name == "Invoices" {
			for _, label := range []string{n.add, n.favorite, n.actions} {
				if seen[label] || !strings.Contains(label, n.name) {
					t.Fatalf("action name %q is ambiguous or omits the folder name", label)
				}
				seen[label] = true
				collectionLayoutHit(t, h, label)
			}
		}
	}
	if len(seen) != 6 {
		t.Fatalf("expected three actions each for two Invoices folders, got %v", seen)
	}
}

func TestCollectionOverviewResponsiveGeometry(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		for _, mode := range []string{"light", "dark"} {
			for _, size := range [][2]int{{960, 600}, {1440, 900}, {1800, 1000}} {
				t.Run(fmt.Sprintf("%s/%s/%dx%d", lang, mode, size[0], size[1]), func(t *testing.T) {
					h, col := collectionLayoutFixture(t)
					settings := h.Svc.Settings.Get()
					settings.Language, settings.Theme = lang, mode
					h.App.ApplySettings(settings)
					tab := h.App.openCollectionSettings(collectionNode{collectionID: col.ID}, collectionSettingsGeneral)
					d := settingsDraft(h)
					d.name = "A retained draft with a long display name"
					authMust(t, h.D.Resize(size[0], size[1]))
					authMust(t, h.D.Resize(size[0], size[1]))
					s := h.App.S.Collections
					snapshot := h.D.Snapshot()
					api := collectionLayoutText(t, h, s.APISection, true)
					nav := collectionLayoutHit(t, h, s.General)
					name := collectionLayoutHit(t, h, s.Name)
					save := collectionLayoutHit(t, h, s.Save)
					discard := collectionLayoutHit(t, h, s.DiscardReload)
					if save.Bounds.Y != discard.Bounds.Y || save.Bounds.Y > nav.Bounds.Y || name.Bounds.Y > nav.Bounds.Y || name.Bounds.Width < Space6 {
						t.Fatal("name/save/discard do not share a usable compact heading")
					}
					for _, hit := range []gfx.Hit{name, save, discard, nav, collectionLayoutHit(t, h, s.Variables), collectionLayoutHit(t, h, s.Authentication)} {
						b := hit.Bounds
						if b.X < RailWidth+220 || b.X+b.Width > float32(size[0])+1 || b.Y+b.Height > float32(size[1]) || b.Width <= 0 {
							t.Fatalf("heading/navigation clipped: %q %+v", hit.Label, b)
						}
					}
					if nav.Role != gfx.RoleTab || !nav.Selected {
						t.Fatal("overview is not an active tab")
					}
					underline := false
					for _, p := range snapshot.Primitives {
						if p.Color == h.App.theme.Primary && p.Bounds.Height == Space1/2 && p.Bounds.X == nav.Bounds.X && p.Bounds.Width == nav.Bounds.Width && p.Bounds.Y == nav.Bounds.Y+nav.Bounds.Height-Space1/2 {
							underline = true
						}
					}
					if !underline || api.Y < nav.Bounds.Y+nav.Bounds.Height || api.Y > nav.Bounds.Y+nav.Bounds.Height+Space6 {
						t.Fatalf("underline missing or body has a vertical gap: nav %+v API %+v", nav.Bounds, api)
					}
					if size[0] >= 1440 {
						guide := collectionLayoutText(t, h, s.GuideSection, true)
						if api.Y != guide.Y || guide.X <= api.X+Space6 || guide.X >= float32(size[0])-Space6 {
							t.Fatalf("API and guide are not simultaneous columns: %+v %+v", api, guide)
						}
						intro := collectionLayoutText(t, h, s.GuideIntro, true)
						if intro.Width < 300 || intro.Width < api.Width-Space1 || intro.Width > api.Width+Space1 {
							t.Fatalf("unbalanced columns: guide %+v", intro)
						}
					} else {
						authMust(t, h.D.Scroll(gfx.ScrollEvent{X: api.X + Space6, Y: float32(size[1]) - Space6, DeltaY: 500, Precise: true}))
						guide := collectionLayoutText(t, h, s.GuideSection, true)
						if guide.X != api.X {
							t.Fatalf("narrow overview did not stack: %+v %+v", api, guide)
						}
						authMust(t, h.D.Scroll(gfx.ScrollEvent{X: api.X + Space6, Y: float32(size[1]) - Space6, DeltaY: 2000, Precise: true}))
						if !h.shows(s.GuideEditingTitle) {
							t.Fatal("stacked guide cannot be reached by scrolling")
						}
					}
					settingsAssertWorkbench(h)
					if h.App.Active() != tab || d.name != "A retained draft with a long display name" {
						t.Fatal("resize changed target or lost name draft")
					}
				})
			}
		}
	}
}

func TestCollectionOverviewSidebarResizeAndIndependentScroll(t *testing.T) {
	h, col := collectionLayoutFixture(t)
	settings := h.Svc.Settings.Get()
	settings.Language = "en"
	h.App.ApplySettings(settings)
	h.App.openCollectionSettings(collectionNode{collectionID: col.ID}, collectionSettingsGeneral)
	authMust(t, h.D.Resize(1440, 600))
	s := h.App.S.Collections
	api := collectionLayoutText(t, h, s.APISection, true)
	guide := collectionLayoutText(t, h, s.GuideSection, true)
	authMust(t, h.D.Scroll(gfx.ScrollEvent{X: guide.X + Space6, Y: 500, DeltaY: 2000, Precise: true}))
	if got := collectionLayoutText(t, h, s.APISection, true); got.Y != api.Y || !h.shows(s.GuideEditingTitle) {
		t.Fatal("scrolling the guide moved the API column or failed to reveal its last section")
	}
	h.App.sideSplit.Pos = 650
	authMust(t, h.D.Resize(1440, 600))
	authMust(t, h.D.Resize(1440, 600))
	api = collectionLayoutText(t, h, s.APISection, true)
	authMust(t, h.D.Scroll(gfx.ScrollEvent{X: api.X + Space6, Y: 500, DeltaY: 500, Precise: true}))
	guide = collectionLayoutText(t, h, s.GuideSection, true)
	if api.X != guide.X {
		t.Fatal("overview did not stack when the resized sidebar reduced available workbench width")
	}
}

func TestCollectionSidebarRequestAlignment(t *testing.T) {
	for _, fontSize := range []string{"small", "medium", "large"} {
		for _, mode := range []string{"light", "dark"} {
			t.Run(mode+"/"+fontSize, func(t *testing.T) {
				h, _ := collectionLayoutFixture(t)
				settings := h.Svc.Settings.Get()
				settings.Theme, settings.FontSize = mode, fontSize
				h.App.ApplySettings(settings)
				authMust(t, h.D.Resize(1280, 800))
				authMust(t, h.D.Resize(1280, 800))
				snap := h.D.Snapshot()

				sidebarText := func(value string) gfx.Rect {
					t.Helper()
					for _, txt := range snap.Texts {
						if txt.Value == value && txt.Bounds.X >= RailWidth && txt.Bounds.X < RailWidth+h.App.sideSplit.Pos {
							return txt.Bounds
						}
					}
					t.Fatalf("sidebar text %q missing", value)
					return gfx.Rect{}
				}
				rootGet := sidebarText("GET")
				wantRootBadgeX := collectionsRowHit(h, "Invoices").Bounds.X
				if rootGet.X < wantRootBadgeX-1 || rootGet.X > wantRootBadgeX+1 {
					t.Fatalf("top-level GET badge X=%.1f, want %.1f (aligned with top-level folder icon)", rootGet.X, wantRootBadgeX)
				}

				childPost := sidebarText("POST")
				wantChildBadgeX := collectionsRowHit(h, "Events").Bounds.X
				if childPost.X < wantChildBadgeX-1 || childPost.X > wantChildBadgeX+1 {
					t.Fatalf("child POST badge X=%.1f, want %.1f (aligned with child folder icon)", childPost.X, wantChildBadgeX)
				}
				if childPost.X <= rootGet.X {
					t.Fatalf("child request X=%.1f should be indented past top-level request X=%.1f", childPost.X, rootGet.X)
				}

				childOptions := sidebarText("OPTIONS")
				childHTTP := sidebarText("http")
				if childOptions.X+childOptions.Width >= childHTTP.X {
					t.Fatalf("OPTIONS badge %+v overlaps or touches label %+v", childOptions, childHTTP)
				}

				if problems := headless.CheckLayout(snap); len(problems) > 0 {
					t.Fatalf("sidebar layout problems: %+v", problems)
				}
			})
		}
	}
}

func TestCollectionSidebarHierarchyGuides(t *testing.T) {
	for _, mode := range []string{"light", "dark"} {
		t.Run(mode, func(t *testing.T) {
			h, _ := collectionLayoutFixture(t)
			settings := h.Svc.Settings.Get()
			settings.Theme = mode
			h.App.ApplySettings(settings)
			authMust(t, h.D.Resize(1280, 800))

			outer := collectionsRowHit(h, "Invoices")
			inner := collectionsRowHit(h, "Events")
			for i, n := range h.App.collections.visible {
				if n.branch {
					for _, hit := range h.D.Snapshot().Hits {
						if hit.ID == h.App.collections.tree.DisclosureID(i) {
							t.Fatalf("separate disclosure remains for %q", n.name)
						}
					}
				}
			}
			x := func(hit gfx.Hit) float32 { return hit.Bounds.X + collectionFolderIconSize/2 }
			check := func(name string, column float32, want bool) {
				t.Helper()
				row := collectionsRowHit(h, name).Bounds
				found := false
				for _, p := range h.D.Snapshot().Primitives {
					if p.Bounds == (gfx.Rect{X: column, Y: row.Y, Width: 1, Height: row.Height}) && p.Color == h.App.theme.Border {
						found = true
						break
					}
				}
				if found != want {
					t.Errorf("guide at X=%g on %q: visible=%t, want %t", column, name, found, want)
				}
			}
			check("Invoices", x(outer), false)
			check("graphql", x(outer), true)
			check("Events", x(outer), true)
			check("Events", x(inner), false)
			check("nested-ws", x(outer), true)
			check("nested-ws", x(inner), true)
			check("Empty folder", x(outer), true)
			check("Empty folder", x(inner), false)
			check("root-ws", x(outer), false)

			authMust(t, h.D.DoubleClick(x(inner), inner.Bounds.Y+inner.Bounds.Height/2))
			h.pump()
			if h.shows("nested-ws") {
				t.Fatal("collapsed folder still shows its nested request")
			}
			check("Empty folder", x(outer), true)
			check("Empty folder", x(inner), false)

			h.typeInto(h.App.S.Collections.WorkspaceFilter, "nested-ws")
			check("nested-ws", x(outer), true)
			check("nested-ws", x(inner), true)
		})
	}
}

func TestCollectionSidebarRowSpacing(t *testing.T) {
	h, _ := collectionLayoutFixture(t)
	authMust(t, h.D.Resize(1280, 800))

	cases := []struct {
		fontSize string
		want     float32
	}{
		{"medium", 28},
		{"small", 24},
		{"large", 30},
	}
	for _, tc := range cases {
		settings := h.Svc.Settings.Get()
		settings.FontSize = tc.fontSize
		h.App.ApplySettings(settings)
		collectionsPaint(h)
		collectionsPaint(h)

		if got := h.App.collections.tree.RowHeight; got != tc.want {
			t.Fatalf("font=%s: tree.RowHeight = %.1f, want %.1f", tc.fontSize, got, tc.want)
		}
		if h.App.collections.tree.RowHeight >= h.App.theme.Metrics.ControlHeight {
			t.Fatalf("font=%s: tree.RowHeight %.1f should be denser than ControlHeight %.1f", tc.fontSize, h.App.collections.tree.RowHeight, h.App.theme.Metrics.ControlHeight)
		}

		snap := h.D.Snapshot()
		rowRect := func(name string) gfx.Rect {
			t.Helper()
			for i, n := range h.App.collections.visible {
				if n.name != name {
					continue
				}
				id := h.App.collections.tree.RowID(i)
				for _, hit := range snap.Hits {
					if hit.ID == id {
						return hit.Bounds
					}
				}
			}
			t.Fatalf("font=%s: sidebar row %q missing", tc.fontSize, name)
			return gfx.Rect{}
		}
		r0 := rowRect("root-http")
		r1 := rowRect("Invoices")
		r2 := rowRect("graphql")
		if r0.Height != tc.want || r1.Height != tc.want || r2.Height != tc.want {
			t.Fatalf("font=%s: row heights = [%.1f, %.1f, %.1f], want %.1f", tc.fontSize, r0.Height, r1.Height, r2.Height, tc.want)
		}
		if step := r1.Y - r0.Y; step < tc.want-0.5 || step > tc.want+0.5 {
			t.Fatalf("font=%s: vertical step between row 0 and 1 = %.1f, want %.1f", tc.fontSize, step, tc.want)
		}
		if step := r2.Y - r1.Y; step < tc.want-0.5 || step > tc.want+0.5 {
			t.Fatalf("font=%s: vertical step between row 1 and 2 = %.1f, want %.1f", tc.fontSize, step, tc.want)
		}
		if problems := headless.CheckLayout(snap); len(problems) > 0 {
			t.Fatalf("font=%s: sidebar layout problems: %+v", tc.fontSize, problems)
		}
	}
}

// Optional review artifacts use Viva's real offscreen renderer, never a window.
// Run with REVA_COLLECTION_CAPTURE_DIR pointing outside the repository.
func TestCollectionOverviewHeadlessCapture(t *testing.T) {
	dir := os.Getenv("REVA_COLLECTION_CAPTURE_DIR")
	if dir == "" {
		t.Skip("set REVA_COLLECTION_CAPTURE_DIR to capture the real headless page")
	}
	authMust(t, os.MkdirAll(dir, 0700))
	for _, variant := range []struct {
		lang, theme   string
		width, height int
	}{{"zh", "light", 1800, 1000}, {"en", "dark", 1440, 900}, {"en", "light", 960, 600}} {
		h, col := collectionLayoutFixture(t)
		settings := h.Svc.Settings.Get()
		settings.Language, settings.Theme = variant.lang, variant.theme
		h.App.ApplySettings(settings)
		h.App.openCollectionSettings(collectionNode{collectionID: col.ID}, collectionSettingsGeneral)
		page := ui.NewPage(ui.PageConfig{View: h.App.Page, Theme: &h.App.theme})
		session, err := headless.Open(desktop.Configure(page, app.Config{Width: variant.width, Height: variant.height}), nil, headless.Options{Scale: 1})
		authMust(t, err)
		path := filepath.Join(dir, fmt.Sprintf("collection-%s-%s-%dx%d.png", variant.lang, variant.theme, variant.width, variant.height))
		err = session.Screenshot(path)
		session.Close()
		authMust(t, err)
		t.Log(path)
	}
}
