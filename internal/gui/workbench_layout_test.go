package gui

import (
	"fmt"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/store"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/headless"
)

func TestWorkbenchLayoutDefaultHorizontalAndSettingsToggle(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv(storage.EnvHome, dir)
			local, err := store.Open(dir)
			authMust(t, err)
			svc := fake.New()
			svc.Settings = local.Settings()
			s := svc.Settings.Get()
			s.Language = lang
			authMust(t, svc.Settings.Save(s))

			h := newHarness(t, svc)
			h.App.Active().Response = &model.Response{StatusCode: 200, Status: "200 OK", Body: []byte(`{"ok":true}`)}
			collectionsPaint(h)
			collectionsPaint(h)

			// 1. Default layout is horizontal (side-by-side): request section tabs on the left,
			// response tabs on the right, and URL bar spanning above both.
			if h.App.workbenchLayout != model.WorkbenchLayoutHorizontal {
				t.Fatalf("default workbenchLayout = %q, want %q", h.App.workbenchLayout, model.WorkbenchLayoutHorizontal)
			}
			urlHit := tabsHit(t, h, h.App.S.Request.URL).Bounds
			reqTab := tabsHit(t, h, h.App.S.Request.Params).Bounds
			respTab := tabsHit(t, h, h.App.S.Response.Body).Bounds
			if urlHit.Y >= reqTab.Y || urlHit.Y >= respTab.Y {
				t.Fatalf("URL bar should sit above request/response panes: url=%+v req=%+v resp=%+v", urlHit, reqTab, respTab)
			}
			if respTab.X <= reqTab.X+reqTab.Width {
				t.Fatalf("horizontal layout should place response right of request: req=%+v resp=%+v", reqTab, respTab)
			}
			if respTab.Y < reqTab.Y-2 || respTab.Y > reqTab.Y+60 {
				t.Fatalf("horizontal layout request and response headers should sit side by side: req=%+v resp=%+v", reqTab, respTab)
			}

			// 2. Switch to vertical (stacked) layout in Settings and verify persistence + geometry.
			h.click(h.App.S.Settings.Title)
			h.click(h.App.S.Settings.LayoutVertical)
			h.pump()
			if got := svc.Settings.Get().WorkbenchLayout; got != model.WorkbenchLayoutVertical {
				t.Fatalf("persisted layout = %q, want %q", got, model.WorkbenchLayoutVertical)
			}
			if h.App.workbenchLayout != model.WorkbenchLayoutVertical {
				t.Fatalf("live layout = %q, want %q", h.App.workbenchLayout, model.WorkbenchLayoutVertical)
			}

			// Return to workbench and confirm stacked (top-bottom) geometry.
			h.click(h.App.S.Shell.APIs)
			collectionsPaint(h)
			collectionsPaint(h)
			reqTab = tabsHit(t, h, h.App.S.Request.Params).Bounds
			respTab = tabsHit(t, h, h.App.S.Response.Body).Bounds
			if respTab.Y <= reqTab.Y+reqTab.Height {
				t.Fatalf("vertical layout should place response below request: req=%+v resp=%+v", reqTab, respTab)
			}
			if diff := reqTab.X - respTab.X; diff < -20 || diff > 20 {
				t.Fatalf("vertical layout request and response should align horizontally: req=%+v resp=%+v", reqTab, respTab)
			}

			// 3. Restarted app remembers vertical layout, and switching back to horizontal works.
			reopened, err := store.Open(dir)
			authMust(t, err)
			svc2 := fake.New()
			svc2.Settings = reopened.Settings()
			h2 := newHarness(t, svc2)
			if h2.App.workbenchLayout != model.WorkbenchLayoutVertical {
				t.Fatalf("restarted layout = %q, want %q", h2.App.workbenchLayout, model.WorkbenchLayoutVertical)
			}
			h2.click(h2.App.S.Settings.Title)
			h2.click(h2.App.S.Settings.LayoutHorizontal)
			h2.pump()
			if got := svc2.Settings.Get().WorkbenchLayout; got != model.WorkbenchLayoutHorizontal || h2.App.workbenchLayout != model.WorkbenchLayoutHorizontal {
				t.Fatalf("switching back to horizontal failed: stored=%q live=%q", got, h2.App.workbenchLayout)
			}
		})
	}
}

func TestWorkbenchBothLayoutsCleanAcrossThemesAndLanguages(t *testing.T) {
	for _, layout := range []string{model.WorkbenchLayoutHorizontal, model.WorkbenchLayoutVertical} {
		for _, lang := range []string{"zh", "en"} {
			for _, theme := range []string{"light", "dark"} {
				t.Run(fmt.Sprintf("%s/%s/%s", layout, lang, theme), func(t *testing.T) {
					svc := fake.New()
					s := model.DefaultSettings()
					s.WorkbenchLayout, s.Language, s.Theme = layout, lang, theme
					authMust(t, svc.Settings.Save(s))
					h := newHarness(t, svc)
					h.App.Active().Response = &model.Response{
						StatusCode: 200,
						Status:     "200 OK",
						Headers:    []model.KV{{Key: "Content-Type", Value: "application/json"}},
						Body:       []byte(`{"status":"ok","items":[1,2,3]}`),
					}
					collectionsPaint(h)
					collectionsPaint(h)
					if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
						t.Fatalf("layout problems (%s/%s/%s): %+v", layout, lang, theme, problems)
					}
				})
			}
		}
	}
}

func TestRequestBodyTabDotAndJSONToolbar(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			svc := fake.New()
			s := model.DefaultSettings()
			s.Language = lang
			authMust(t, svc.Settings.Save(s))

			h := newHarness(t, svc)
			tab := h.App.Active()

			hasBodyDot := func() bool {
				bodyHit := tabsHit(t, h, h.App.S.Request.Body).Bounds
				for _, p := range h.D.Snapshot().Primitives {
					if p.Color == h.App.palette.Warning &&
						p.Bounds.X >= bodyHit.X && p.Bounds.X+p.Bounds.Width <= bodyHit.X+bodyHit.Width &&
						p.Bounds.Y >= bodyHit.Y && p.Bounds.Y+p.Bounds.Height <= bodyHit.Y+bodyHit.Height {
						return true
					}
				}
				return false
			}

			// Empty body: no dot.
			collectionsPaint(h)
			if hasBodyDot() {
				t.Fatal("empty body should not show indicator dot")
			}

			// FormData with 2 enabled fields: shows dot, NOT numeric count "2".
			tab.Request.Body = model.Body{
				Mode: model.BodyFormData,
				Form: []model.FormField{
					{Key: "a", Value: "1"},
					{Key: "b", Value: "2"},
				},
			}
			collectionsPaint(h)
			if !hasBodyDot() {
				t.Fatal("populated form-data body should show indicator dot")
			}
			for _, hit := range h.D.Snapshot().Hits {
				if hit.Label == h.App.S.Request.Body+" 2" {
					t.Fatalf("body tab should not display numeric count badge: %q", hit.Label)
				}
			}

			// JSON body: shows dot, and Format / Fold / Find share one compact toolbar row.
			tab.Request.Body = model.Body{
				Mode: model.BodyJSON,
				Text: "{\n  \"name\": \"test\",\n  \"count\": 2\n}",
			}
			h.App.requestTab(tab).section = requestBody
			collectionsPaint(h)
			collectionsPaint(h)
			if !hasBodyDot() {
				t.Fatal("populated JSON body should show indicator dot")
			}
			formatHit := tabsHit(t, h, h.App.S.Request.Format).Bounds
			foldHit := tabsHit(t, h, h.App.S.P3.EditorFoldAll).Bounds
			findHit := tabsHit(t, h, h.App.S.P3.EditorFind).Bounds
			if diff := formatHit.Y - foldHit.Y; diff < -1 || diff > 1 {
				t.Fatalf("Format and Fold should align on one row: format=%+v fold=%+v", formatHit, foldHit)
			}
			if diff := foldHit.Y - findHit.Y; diff < -1 || diff > 1 {
				t.Fatalf("Fold and Find should align on one row: fold=%+v find=%+v", foldHit, findHit)
			}
			if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
				t.Fatalf("JSON body toolbar layout problems (%s): %+v", lang, problems)
			}

			// Clicking Find opens the find/replace panel cleanly.
			h.click(h.App.S.P3.EditorFind)
			h.pump()
			if !h.App.requestTab(tab).editorEnhance.FindOpen {
				t.Fatal("clicking Find did not open find/replace bar")
			}
			if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
				t.Fatalf("JSON body find panel layout problems (%s): %+v", lang, problems)
			}
		})
	}
}

func TestCompactWorkbenchActions(t *testing.T) {
	for _, variant := range []struct{ lang, mode string }{{"zh", "light"}, {"en", "dark"}} {
		t.Run(variant.lang, func(t *testing.T) {
			h := studioFixture(t, variant.lang, variant.mode)
			studioResize(t, h, 960, 600)
			s := h.App.S
			tab := h.App.Active()
			h.click(s.Request.Headers)
			h.click(s.Request.BulkEdit)
			h.typeInto(s.Request.BulkContent, "X-Demo: enabled")
			h.click(s.Request.TableEdit)
			h.click(s.Request.Body)
			h.click(s.Request.Binary)
			if tab.Request.Body.Mode != model.BodyBinary {
				t.Fatal("could not select the last body mode")
			}
			h.click(s.Request.Settings)
			if !h.shows(s.Request.Timeout) {
				t.Fatal("request settings are unreachable")
			}
			h.click(s.Request.Params)
			if !h.shows("12345") || len(tab.Request.Headers) != 1 || tab.Request.Headers[0].Value != "enabled" {
				t.Fatal("switching sections lost request edits")
			}
			response := studioResponseFixture()
			tab.Response = &response
			studioResize(t, h, 960, 600)
			responseClickTab(h, s.Response.Tests)
			if h.App.response.views[tab.ID].section != responseTests {
				t.Fatal("last response tab is unreachable")
			}
			responseClickTab(h, s.Response.Body)
			h.click(s.Response.Search)
			h.typeInto(s.Response.SearchHint, "success")
			studioResize(t, h, 1440, 900)
			if !h.shows("1 / 1") {
				t.Fatal("response search did not survive resize")
			}
		})
	}
}

func TestCollectionEmptyAndFilteredActions(t *testing.T) {
	svc := fake.New()
	authMust(t, svc.Collections.Save(model.Collection{ID: "demo", Name: "Demo", Version: model.SchemaVersion}))
	h := newHarness(t, svc)
	s := h.App.S.Collections
	if !h.shows(s.WorkspaceStart) {
		t.Fatal("missing guidance for empty collection")
	}
	h.typeInto(s.WorkspaceFilter, "absent")
	if !h.shows(s.WorkspaceNoMatches) || h.shows(s.WorkspaceImport) {
		t.Fatal("filtered results are indistinguishable from an empty collection")
	}
	h.click(s.ClearFilter)
	h.click(s.WorkspaceImport)
	if !h.App.importer.open || h.App.importer.collectionID != "demo" {
		t.Fatal("import did not open for the current collection")
	}
}

func TestCompactRailKeepsOptionalTools(t *testing.T) {
	h := newHarness(t)
	settings := h.Svc.Settings.Get()
	settings.Language = "en"
	settings.HiddenRail = model.RailHidden{ShowLoadTest: true, ShowCapture: true, ShowPlugins: true}
	h.App.ApplySettings(settings)
	for _, height := range []int{900, 600} {
		studioResize(t, h, 960, height)
		for id := range railItemCount {
			if !railShowsItem(h, id.label(h.App.S)) {
				t.Errorf("missing rail control %v at height %d", id, height)
			}
		}
		for _, issue := range headless.CheckLayout(h.D.Snapshot()) {
			if issue.Bounds.X < RailWidth && issue.Bounds.Y >= TitlebarHeight {
				t.Errorf("rail layout at height %d: %+v", height, issue)
			}
		}
	}
	h.click(h.App.S.P3.PluginsTitle)
	if h.App.Main != PagePlugins {
		t.Fatal("last optional tool is unreachable")
	}
}

func TestWorkbenchCompactLayout(t *testing.T) {
	svc := fake.New()
	authMust(t, svc.Collections.Save(model.Collection{ID: "demo", Name: "Demo", Version: model.SchemaVersion}))
	h := newHarness(t, svc)
	h.App.Active().Response = &model.Response{StatusCode: 200, Status: "200 OK", Body: []byte("{}")}
	s := h.App.S
	for _, size := range [][2]int{{960, 600}, {1600, 950}} {
		studioResize(t, h, size[0], size[1])
		filter := tabsHit(t, h, s.Collections.WorkspaceFilter).Bounds
		run := tabsHit(t, h, s.Collections.RunCollection).Bounds
		if filter.Y < run.Y+run.Height || filter.Y+filter.Height > float32(size[1])-StatusBarHeight {
			t.Fatalf("filter must sit between sidebar actions and status bar: %+v %+v", filter, run)
		}
		save := tabsHit(t, h, s.Breadcrumb.Save).Bounds
		url := tabsHit(t, h, s.Request.URL).Bounds
		if save.Y+save.Height > url.Y {
			t.Fatalf("save must sit above URL: %+v %+v", save, url)
		}
		left := tabsHit(t, h, s.Request.Params).Bounds
		right := tabsHit(t, h, s.Response.Body).Bounds
		if diff := right.Y - left.Y; diff < -1 || diff > 1 {
			t.Fatalf("pane tabs misaligned: %+v %+v", left, right)
		}
	}
}

func TestURLBarProxyShortcut(t *testing.T) {
	h := newHarness(t)
	for _, width := range []int{960, 1600} {
		studioResize(t, h, width, 700)
		s := h.App.S
		method := tabsHit(t, h, s.Request.Method).Bounds
		url := tabsHit(t, h, s.Request.URL).Bounds
		proxy := tabsHit(t, h, s.P1.ProxySection).Bounds
		send := tabsHit(t, h, s.Request.SendAccessible).Bounds
		if method.X+method.Width > url.X || url.X+url.Width > proxy.X+1 || proxy.X+proxy.Width > send.X || method.Height != url.Height || proxy.Height != url.Height {
			t.Fatalf("misaligned address bar: method=%v URL=%v proxy=%v send=%v", method, url, proxy, send)
		}
	}
	h.click(h.App.S.P1.ProxySection)
	if h.App.Main != PageSettings || h.App.settings.section != studioRequests {
		t.Fatal("proxy shortcut did not open request settings")
	}
}

func TestLoginURLBarKeepsRoomForVariables(t *testing.T) {
	h := newHarness(t)
	h.App.Active().Request.URL = "{{baseUrl}}/auth/login"
	h.App.Active().Request.Method = model.MethodPost
	for _, lang := range []string{"zh", "en"} {
		settings := h.Svc.Settings.Get()
		settings.Language = lang
		h.App.ApplySettings(settings)
		studioResize(t, h, 960, 600)
		labels := h.App.S.Request
		url := tabsHit(t, h, labels.URL).Bounds
		send := tabsHit(t, h, labels.SendAccessible).Bounds
		if url.Width < 2*send.Width {
			t.Fatalf("%s: URL field too narrow: %+v send=%+v", lang, url, send)
		}
		h.click(labels.Method)
		h.click("PUT")
		if r := h.App.Active().Request; r.Method != "PUT" || r.URL != "{{baseUrl}}/auth/login" {
			t.Fatalf("method change lost URL: %s %s", r.Method, r.URL)
		}
	}
}
