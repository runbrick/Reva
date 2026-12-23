package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/store"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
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

func TestCompactWorkbenchMeasurement(t *testing.T) {
	svc := fake.New()
	settings := model.DefaultSettings()
	settings.Language, settings.Theme, settings.FontSize = "en", "light", "large"
	authMust(t, svc.Settings.Save(settings))
	collection := model.Collection{ID: "shop", Name: "Shop API", Version: model.SchemaVersion}
	var order model.Request
	for i, name := range []string{"Create order", "Get order", "List orders", "Update order", "Cancel order"} {
		req := model.NewRequest(fmt.Sprintf("order-%d", i))
		req.Name, req.URL = name, "https://api.example.test/orders"
		if i == 0 {
			req.Method, req.Body.Mode = model.MethodPost, model.BodyJSON
			req.Body.Text = "{\n"
			for n := 2; n < 30; n++ {
				if n > 2 {
					req.Body.Text += ",\n"
				}
				req.Body.Text += fmt.Sprintf("  \"item%02d\": %d", n, n)
			}
			req.Body.Text += "\n}"
			order = req
		}
		collection.Items = append(collection.Items, model.Item{ID: req.ID, Name: req.Name, Type: model.ItemRequest, Request: &req})
	}
	authMust(t, svc.Collections.Save(collection))
	h := newHarness(t, svc)
	h.App.OpenRequest(order, collection.ID)
	tab := h.App.Active()
	h.App.requestTab(tab).section = requestBody
	response := studioResponseFixture()
	response.StatusCode, response.Status = 201, "201 Created"
	tab.Response = &response
	studioResize(t, h, 960, 600)
	h.pump()
	s := h.App.S.Request
	editor := tabsHit(t, h, s.BodyText).Bounds
	url := tabsHit(t, h, s.URL).Bounds
	send := tabsHit(t, h, s.SendAccessible).Bounds
	var first, last, complete int
	var height float32
	for _, drawn := range h.D.Snapshot().Texts {
		if !drawn.HasClip || drawn.Bounds.X <= editor.X || drawn.Bounds.X >= editor.X+editor.Width ||
			drawn.ClipOf.Y <= editor.Y || drawn.ClipOf.Y+drawn.ClipOf.Height > editor.Y+editor.Height {
			continue
		}
		line := 0
		if drawn.Value == "{" {
			line = 1
		} else {
			fmt.Sscanf(drawn.Value, "  \"item%d\":", &line)
		}
		if line > 0 && drawn.Bounds.Y >= drawn.ClipOf.Y && drawn.Bounds.Y+drawn.Bounds.Height <= drawn.ClipOf.Y+drawn.ClipOf.Height {
			if complete == 0 {
				first = line
			}
			last, complete, height = line, complete+1, drawn.ClipOf.Height
		}
	}
	if height < 235 || complete < 9 || first != 1 || last != complete {
		t.Fatalf("writable editor %.0f, full lines %d–%d (%d), baseline 171 / 7", height, first, last, complete)
	}
	if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) != 0 {
		for _, hit := range h.D.Snapshot().Hits {
			if hit.Role == gfx.RoleTab || strings.HasPrefix(hit.Label, h.App.S.Compact().ResponseMore) {
				t.Logf("%s %+v", hit.Label, hit.Bounds)
			}
		}
		t.Fatalf("960×600 large font layout: %+v", problems)
	}
	t.Logf("sidebar %.0f, panes %.0f/%.0f, editor hit %+v, writable %.0f, full lines %d–%d (%d), URL %.0f, send %.0f",
		h.App.sideSplit.Pos, h.App.mainSplitH.Pos, h.App.mainSplitH.Span-h.App.mainSplitH.Pos-splitDividerThickness,
		editor, height, first, last, complete, url.Width, send.Width)
	if dir := os.Getenv("REVA_COMPACT_CAPTURE_DIR"); dir != "" {
		page := ui.NewPage(ui.PageConfig{View: h.App.Page, Theme: &h.App.theme})
		session, err := headless.Open(desktop.Configure(page, app.Config{Width: 960, Height: 600}), nil, headless.Options{Scale: 1})
		authMust(t, err)
		defer session.Close()
		authMust(t, session.Screenshot(filepath.Join(dir, os.Getenv("REVA_COMPACT_CAPTURE_NAME")+".png")))
	}
}

func compactHit(h *harness, label string, role gfx.Role) (gfx.Hit, bool) {
	for _, hit := range h.D.Snapshot().Hits {
		if hit.Role == role && hit.Label == label {
			return hit, true
		}
	}
	return gfx.Hit{}, false
}

func compactKeyTo(t *testing.T, h *harness, label string, role gfx.Role, key gfx.Key) {
	t.Helper()
	for range 120 {
		if hit, ok := compactHit(h, label, role); ok && h.D.Snapshot().Focused == hit.ID {
			return
		}
		authMust(t, h.D.Key(key, 0))
	}
	t.Fatalf("keyboard could not reach %q %v, hits %q", label, role, h.hitLabels())
}

func compactChoose(t *testing.T, h *harness, menu, label string) {
	t.Helper()
	compactKeyTo(t, h, menu, gfx.RoleButton, gfx.KeyTab)
	authMust(t, h.D.Key(gfx.KeyEnter, 0))
	compactKeyTo(t, h, label, gfx.RoleMenuItem, gfx.KeyDown)
	authMust(t, h.D.Key(gfx.KeyEnter, 0))
	h.pump()
}

func TestCompactWorkbenchActions(t *testing.T) {
	for _, variant := range []struct{ lang, mode string }{{"zh", "dark"}, {"en", "light"}} {
		t.Run(variant.lang, func(t *testing.T) {
			h := studioFixture(t, variant.lang, variant.mode)
			settings := h.Svc.Settings.Get()
			settings.FontSize = "large"
			h.App.ApplySettings(settings)
			studioResize(t, h, 960, 600)
			s := h.App.S
			tab := h.App.Active()
			h.click(s.Request.Headers)
			h.click(s.Request.BulkEdit)
			h.typeInto(s.Request.BulkContent, "X-Demo: enabled")
			h.click(s.Request.TableEdit)
			h.click(s.Request.Body)
			compactChoose(t, h, fmt.Sprintf(s.Compact().BodyType, s.Request.None), s.Request.Binary)
			if tab.Request.Body.Mode != model.BodyBinary {
				t.Fatal("could not select the last body mode")
			}
			if _, ok := compactHit(h, fmt.Sprintf(s.Compact().BodyType, s.Request.Binary), gfx.RoleButton); !ok {
				t.Fatal("type selector did not reflect binary mode")
			}
			compactChoose(t, h, s.Compact().RequestMore, s.Request.Settings)
			if !h.shows(s.Request.Timeout) {
				t.Fatal("request settings are unreachable")
			}
			if hit, ok := compactHit(h, s.Request.Settings, gfx.RoleTab); !ok || hit.ID != h.D.Snapshot().Focused {
				t.Fatal("selected menu item did not become a focused tab")
			}
			h.click(s.Request.Params)
			if !h.shows("12345") || len(tab.Request.Headers) != 1 || tab.Request.Headers[0].Value != "enabled" {
				t.Fatal("switching sections lost request edits")
			}
			response := studioResponseFixture()
			tab.Response = &response
			tab.Tests = []TestResult{{Name: "passed", Passed: true}, {Name: "failed"}}
			studioResize(t, h, 960, 600)
			moreFailure := s.Compact().ResponseMore + ", " + fmt.Sprintf(s.Compact().Failed, 1)
			compactChoose(t, h, moreFailure, s.Response.Trace)
			if h.App.response.views[tab.ID].section != responseTrace {
				t.Fatal("response trace is unreachable")
			}
			compactChoose(t, h, moreFailure, s.Response.Tests)
			if h.App.response.views[tab.ID].section != responseTests {
				t.Fatal("last response tab is unreachable")
			}
			if _, ok := compactHit(h, s.Response.Tests+", "+fmt.Sprintf(s.Compact().Failed, 1), gfx.RoleTab); !ok {
				t.Fatal("failure count did not follow the visible Tests tab")
			}
			if _, ok := compactHit(h, moreFailure, gfx.RoleButton); ok {
				t.Fatal("More repeated the visible test failure count")
			}
			responseClickTab(h, s.Response.Body)
			h.click(s.Response.Search)
			h.typeInto(s.Response.SearchHint, "success")
			filter := i18n.ResponseFilterFor(s.Lang)
			h.click(filter.Open)
			h.typeInto(filter.Query, "$.data.id")
			authMust(t, h.D.Key(gfx.KeyEscape, 0))
			tab.Request.Body = model.Body{Mode: model.BodyJSON, Text: "{\n  \"count\": 2\n}"}
			state := h.App.requestTab(tab)
			state.section = requestBody
			studioResize(t, h, 960, 600)
			h.click(s.P3.EditorFind)
			toolbar := tabsHit(t, h, s.Request.Format).Bounds
			divider := tabsHit(t, h, s.Shell.SplitLabel).Bounds
			for _, problem := range headless.CheckLayout(h.D.Snapshot()) {
				if problem.Bounds.Y >= toolbar.Y && problem.Bounds.X < divider.X {
					t.Errorf("narrow find/replace layout: %+v", problem)
				}
			}
			h.click(s.P3.EditorFind)
			picker := fmt.Sprintf(s.Compact().BodyType, "JSON")
			if variant.lang == "en" {
				compactChoose(t, h, picker, s.P3.EditorFoldAll)
				if !state.editorEnhance.Folded {
					t.Fatal("fold action in the body type menu did not fold")
				}
				compactChoose(t, h, picker, s.P3.EditorUnfoldAll)
				if state.editorEnhance.Folded {
					t.Fatal("unfold action in the body type menu did not unfold")
				}
			}
			studioResize(t, h, 1600, 900)
			for _, label := range []string{s.Request.Format, s.P3.EditorFoldAll, s.P3.EditorFind} {
				if _, ok := compactHit(h, label, gfx.RoleButton); !ok {
					t.Fatalf("wide toolbar did not restore %q", label)
				}
			}
			h.click(s.Request.BodyText)
			doc := state.jsonBody.native.Editor
			doc.MoveTo(4, false)
			handled, err := h.D.ShortcutChord(gfx.ModifierControl, '/')
			authMust(t, err)
			h.pump()
			draft, caret, selection := tab.Request.Body.Text, doc.Caret(), doc.Selection()
			if !handled || !strings.Contains(draft, "//") {
				t.Fatal("Ctrl+/ did not comment the JSON draft")
			}
			focused := h.D.Snapshot().Focused
			studioResize(t, h, 960, 600)
			studioResize(t, h, 1600, 900)
			if focused.IsZero() || focused != h.D.Snapshot().Focused || caret != doc.Caret() ||
				selection != doc.Selection() || tab.Request.Body.Text != draft {
				t.Fatalf("resize changed editor: focus %v → %v, caret %d → %d, selection %v → %v, draft %q → %q",
					focused, h.D.Snapshot().Focused, caret, doc.Caret(), selection, doc.Selection(), draft, tab.Request.Body.Text)
			}
			if !h.shows("1 / 1") {
				t.Fatal("response search did not survive resize")
			}
			settings.FontSize, settings.WorkbenchLayout = "medium", model.WorkbenchLayoutVertical
			h.App.ApplySettings(settings)
			h.pump()
			v := h.App.response.views[tab.ID]
			if v.section != responseBody || state.section != requestBody || v.filter.query != "$.data.id" ||
				v.query != "success" || tab.Request.Body.Text != draft {
				t.Fatal("changing font and orientation lost sections, draft or filters")
			}
		})
	}
}

func TestCompactWorkbenchSplitterThresholds(t *testing.T) {
	h := studioFixture(t, "en", "dark")
	settings := h.Svc.Settings.Get()
	settings.FontSize = "large"
	h.App.ApplySettings(settings)
	tab := h.App.Active()
	tab.Request.Body = model.Body{Mode: model.BodyJSON, Text: "{\n  \"count\": 2\n}"}
	h.App.requestTab(tab).section = requestBody
	response := studioResponseFixture()
	tab.Response = &response
	menuNames := h.App.S.Compact()
	for _, variant := range []struct {
		name, divider, menu string
		delta               float32
		right               bool
	}{
		{"sidebar/body", h.App.S.Shell.SidebarLabel, fmt.Sprintf(menuNames.BodyType, "JSON"), 380, false},
		{"middle/request", h.App.S.Shell.SplitLabel, menuNames.RequestMore, -310, false},
		{"middle/response", h.App.S.Shell.SplitLabel, menuNames.ResponseMore, 310, true},
	} {
		t.Run(variant.name, func(t *testing.T) {
			studioResize(t, h, 1440, 900)
			divider := tabsHit(t, h, variant.divider).Bounds
			x, y := divider.X+divider.Width/2, divider.Y+divider.Height/2
			authMust(t, h.D.Press(x, y, gfx.PointerButtonPrimary))
			width := func() float32 {
				split := h.App.mainSplitH
				if variant.right {
					return split.Span - split.Pos - splitDividerThickness
				}
				return split.Pos
			}
			var firstCompact, lastWide float32
			seen := false
			for step := range 51 {
				at := x + float32(step)*variant.delta/50
				authMust(t, h.D.Move(at, y))
				h.pump()
				_, compact := compactHit(h, variant.menu, gfx.RoleButton)
				if compact && !seen {
					firstCompact = width()
				}
				if !compact {
					if seen {
						t.Fatalf("menu reopened the wide layout during a continuous narrowing drag at %.0f", width())
					}
					lastWide = width()
				}
				seen = compact
			}
			if firstCompact == 0 || lastWide <= firstCompact {
				t.Fatalf("no threshold crossed, wide=%.0f compact=%.0f", lastWide, firstCompact)
			}
			for step := 50; step >= 0; step-- {
				authMust(t, h.D.Move(x+float32(step)*variant.delta/50, y))
				h.pump()
				_, compact := compactHit(h, variant.menu, gfx.RoleButton)
				if compact && !seen {
					t.Fatalf("menu returned during a continuous widening drag at %.0f", width())
				}
				seen = compact
			}
			authMust(t, h.D.Release(x, y, gfx.PointerButtonPrimary))
			if seen {
				t.Fatal("wide pane failed to restore one-click actions")
			}
			t.Logf("last wide pane %.0f px, first compact pane %.0f px", lastWide, firstCompact)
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
