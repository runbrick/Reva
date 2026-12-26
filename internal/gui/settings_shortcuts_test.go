package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/store"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func newShortcutHarness(t *testing.T, svc service.Services) *harness {
	t.Helper()
	a := New(svc)
	d, err := app.NewDriver(a.Config(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return &harness{t: t, App: a, Svc: svc, D: d}
}

func openShortcutSettings(h *harness) {
	h.t.Helper()
	h.click(h.App.S.Settings.Title)
	h.click(h.App.S.Shortcuts.Title)
}

func editShortcut(h *harness, action shortcutAction) {
	h.t.Helper()
	h.click(fmt.Sprintf(h.App.S.Shortcuts.Edit, h.App.shortcutLabels()[action]))
	if !h.App.settings.shortcuts.open {
		h.t.Fatalf("recorder did not open for %s", h.App.shortcutLabels()[action])
	}
}

func pressShortcut(h *harness, modifiers gfx.Modifiers, key rune) bool {
	h.t.Helper()
	handled, err := h.D.ShortcutChord(modifiers, key)
	if err != nil {
		h.t.Fatal(err)
	}
	return handled
}

func TestShortcutSettingsCaptureSaveAndReset(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newShortcutHarness(t, fake.New())
	openShortcutSettings(h)
	s := &h.App.S.Shortcuts
	editShortcut(h, shortcutSearch)
	if !pressShortcut(h, ui.Primary, 'k') || h.App.search.open {
		t.Fatal("recording let the original search action run")
	}
	if !pressShortcut(h, ui.Primary, ',') ||
		!h.shows(fmt.Sprintf(s.Conflict, s.Settings)) {
		t.Fatal("recording did not intercept the existing settings shortcut and show its conflict")
	}
	if !pressShortcut(h, ui.Primary, 'c') || !h.shows(s.Invalid) {
		t.Fatal("standard copy chord was not rejected")
	}
	pressShortcut(h, ui.Primary|ui.Shift, 'l')
	authMust(t, h.D.Key(gfx.KeyEnter, 0))
	if !h.shows(s.Invalid) {
		t.Fatal("unmodified Enter was not rejected")
	}
	if !pressShortcut(h, ui.Primary|ui.Shift, 'l') {
		t.Fatal("shortcut recorder did not handle the chord")
	}
	authMust(t, h.D.Key(gfx.KeyEscape, 0))
	if h.App.settings.shortcuts.open || h.App.settings.shortcuts.draft.Search.Key != "" {
		t.Fatal("Escape did not cancel recording")
	}
	editShortcut(h, shortcutSearch)
	pressShortcut(h, ui.Primary|ui.Shift, 'l')
	h.click(s.Use)
	if bindings := h.Svc.Settings.Get().Shortcuts; bindings.Search.Key != "" {
		t.Fatal("recording applied before Save")
	}
	pressShortcut(h, ui.Primary, 'k')
	if !h.App.search.open {
		t.Fatal("default search no longer works while an edit is pending")
	}
	authMust(t, h.D.Key(gfx.KeyEscape, 0))
	h.click(h.App.S.Common.Save)
	if key := h.Svc.Settings.Get().Shortcuts.Search.Key; key != "l" {
		t.Fatalf("saved key = %q", key)
	}
	if pressShortcut(h, ui.Primary, 'k') || h.App.search.open {
		t.Fatal("old search shortcut is still registered")
	}
	if !h.shows(h.App.shortcutFor(shortcutSearch).label) || !pressShortcut(h, ui.Primary|ui.Shift, 'l') || !h.App.search.open {
		t.Fatal("search hint or new search shortcut did not update")
	}
	authMust(t, h.D.Key(gfx.KeyEscape, 0))
	h.click(fmt.Sprintf(s.ResetAction, s.Search))
	h.click(h.App.S.Common.Save)
	if h.Svc.Settings.Get().Shortcuts != (model.ShortcutSettings{}) ||
		!pressShortcut(h, ui.Primary, 'k') || !h.App.search.open {
		t.Fatal("restoring one shortcut did not restore its persisted default")
	}
}

func TestCustomRequestShortcutsRespectEditorFocus(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	settings := svc.Settings.Get()
	settings.Shortcuts = model.ShortcutSettings{
		Send: model.ShortcutBinding{Key: "g", Primary: true, Shift: true},
		Save: model.ShortcutBinding{Key: "u", Primary: true, Shift: true},
		Find: model.ShortcutBinding{Key: "l", Primary: true, Shift: true},
	}
	authMust(t, svc.Settings.Save(settings))
	h := newShortcutHarness(t, svc)
	tab := h.App.Active()
	tab.Request.URL = "https://example.test/search"
	tab.Request.PreScript = "const value = 42"
	calls := requestCapture(h)
	h.click(h.App.S.Request.Scripts)
	h.click(h.App.S.Scripts.PreRequest)
	state := h.App.scriptTab(tab)
	focusScriptEditor(t, h, h.App.S.Scripts.PreRequest)
	if pressShortcut(h, ui.Primary, 'f') || state.preFind.FindOpen {
		t.Fatal("old Find shortcut is still registered")
	}
	if !pressShortcut(h, ui.Primary|ui.Shift, 'l') || !state.preFind.FindOpen {
		t.Fatal("new Find shortcut did not act in the focused editor")
	}
	authMust(t, h.D.Key(gfx.KeyEscape, 0))
	focusScriptEditor(t, h, h.App.S.Scripts.PreRequest)
	h.D.SetClipboard("")
	pressShortcut(h, ui.Primary, 'a')
	pressShortcut(h, ui.Primary, 'c')
	if copied := h.D.Clipboard(); copied != tab.Request.PreScript {
		t.Fatalf("editor select/copy = %q", copied)
	}
	h.click(h.App.S.Request.URL)
	if pressShortcut(h, ui.Primary|ui.Shift, 'l') || state.preFind.FindOpen {
		t.Fatal("Find escaped the editor's focus scope")
	}
	authMust(t, h.D.Key(gfx.KeyEnter, ui.Primary))
	if tab.Sending || len(calls) != 0 {
		t.Fatal("old Send shortcut still sends")
	}
	if !h.shows(h.App.shortcutFor(shortcutSend).label) || !pressShortcut(h, ui.Primary|ui.Shift, 'g') {
		t.Fatal("new Send shortcut or its response hint is missing")
	}
	h.waitFor("custom Send", func() bool { return tab.Response != nil })
	if len(calls) != 1 {
		t.Fatalf("send count = %d", len(calls))
	}
	<-calls
	authMust(t, h.D.Key(gfx.KeyEnter, 0))
	h.waitFor("plain Enter still submits the URL", func() bool { return len(calls) == 1 })
	if pressShortcut(h, ui.Primary, 's') {
		t.Fatal("old Save shortcut is still registered")
	}
	if !pressShortcut(h, ui.Primary|ui.Shift, 'u') || !h.App.collections.saveOpen {
		t.Fatal("new Save shortcut did not open the request save dialog")
	}
}

func TestShortcutSettingsReloadAndDiscard(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("REVA_HOME", dir)
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"version":1,"language":"en","theme":"dark","historyLimit":100}`), 0600); err != nil {
		t.Fatal(err)
	}
	services := func() service.Services {
		st, err := store.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		svc := fake.New()
		svc.Settings = st.Settings()
		return svc
	}
	h := newShortcutHarness(t, services())
	if !pressShortcut(h, ui.Primary, ',') || h.App.Main != PageSettings {
		t.Fatal("legacy settings lost the default Settings shortcut")
	}
	h.click(h.App.S.Shortcuts.Title)
	editShortcut(h, shortcutSettings)
	pressShortcut(h, ui.Primary|ui.Shift, 'p')
	h.click(h.App.S.Shortcuts.Use)
	h.click(h.App.S.Shortcuts.Discard)
	if h.App.settings.shortcuts.draft != (model.ShortcutSettings{}) {
		t.Fatal("Discard kept the shortcut draft")
	}
	editShortcut(h, shortcutSettings)
	pressShortcut(h, ui.Primary|ui.Shift, 'p')
	h.click(h.App.S.Shortcuts.Use)
	h.click(h.App.S.Settings.Appearance)
	h.click(h.App.S.Shortcuts.Title)
	if h.App.settings.shortcuts.draft != (model.ShortcutSettings{}) {
		t.Fatal("leaving the section kept an unsaved shortcut draft")
	}
	editShortcut(h, shortcutNextTab)
	authMust(t, h.D.Key(gfx.KeyF7, ui.Primary))
	h.click(h.App.S.Shortcuts.Use)
	editShortcut(h, shortcutSettings)
	pressShortcut(h, ui.Primary|ui.Shift, 'p')
	h.click(h.App.S.Shortcuts.Use)
	if !pressShortcut(h, ui.Primary, 's') {
		t.Fatal("Save shortcut did not save the shortcut draft")
	}

	restarted := newShortcutHarness(t, services())
	got := restarted.Svc.Settings.Get()
	if got.Shortcuts.Settings.Key != "p" || got.Shortcuts.NextTab.Key != "f7" || got.HistoryLimit != 100 ||
		got.Language != "en" || got.Theme != "dark" {
		t.Fatalf("reloaded preferences = %+v", got)
	}
	first := restarted.App.Active()
	pressShortcut(restarted, ui.Primary, 't')
	second := restarted.App.Active()
	authMust(t, restarted.D.Key(gfx.KeyTab, ui.Ctrl))
	if first == second || restarted.App.Active() != second {
		t.Fatal("old Next tab shortcut still switches tabs")
	}
	authMust(t, restarted.D.Key(gfx.KeyF7, ui.Primary))
	if restarted.App.Active() != first {
		t.Fatal("new named-key shortcut did not switch tabs")
	}
	if pressShortcut(restarted, ui.Primary, ',') ||
		!pressShortcut(restarted, ui.Primary|ui.Shift, 'p') || restarted.App.Main != PageSettings {
		t.Fatal("reloaded Settings shortcut did not replace the default")
	}
	restarted.click(restarted.App.S.Shortcuts.Title)
	restarted.click(restarted.App.S.Shortcuts.ResetAll)
	restarted.click(restarted.App.S.Common.Save)
	if got := services().Settings.Get().Shortcuts; got != (model.ShortcutSettings{}) {
		t.Fatalf("restoring all shortcuts did not persist: %+v", got)
	}
}

func TestShortcutSettingsNarrowLayout(t *testing.T) {
	for _, tc := range []struct{ theme, language string }{{"light", "zh"}, {"dark", "en"}} {
		t.Run(tc.theme, func(t *testing.T) {
			t.Setenv("REVA_HOME", t.TempDir())
			svc := fake.New()
			settings := svc.Settings.Get()
			settings.Language, settings.Theme = tc.language, tc.theme
			authMust(t, svc.Settings.Save(settings))
			h := newShortcutHarness(t, svc)
			authMust(t, h.D.Resize(720, 600))
			openShortcutSettings(h)
			for _, recording := range []bool{false, true} {
				if recording {
					editShortcut(h, shortcutSend)
					pressShortcut(h, ui.Primary, 's')
				}
				if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
					t.Fatalf("recording %v layout issues: %+v", recording, problems)
				}
			}
		})
	}
}

func TestShortcutPlatformsAndInvalidOverrides(t *testing.T) {
	for _, mac := range []bool{false, true} {
		table := resolveShortcuts(model.ShortcutSettings{
			Send:     model.ShortcutBinding{Key: "w", Primary: true},
			Save:     model.ShortcutBinding{Key: "mouse_back", Primary: true},
			CloseTab: model.ShortcutBinding{Key: "a", Primary: true},
			Search:   model.ShortcutBinding{Key: "s", Primary: true},
			Find:     model.ShortcutBinding{Key: "l", Primary: true, Shift: true},
		}, mac)
		prefix := "Ctrl "
		if mac {
			prefix = "⌘ "
		}
		if table[shortcutSend].key != "enter" || table[shortcutCloseTab].key != "w" ||
			table[shortcutSave].key != "s" || table[shortcutSearch].key != "k" ||
			!strings.HasPrefix(table[shortcutFind].label, prefix) ||
			table[shortcutNextTab].chord.Modifiers != gfx.ModifierControl {
			t.Fatalf("mac=%t: %+v", mac, table)
		}
	}
}

func BenchmarkShortcutSettingsPaint(b *testing.B) {
	b.Setenv("REVA_HOME", b.TempDir())
	a := New(fake.New())
	a.openSettings()
	a.settings.section = studioShortcuts
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme})
	canvas := &gfx.Canvas{}
	canvas.SetMeasurer(func(value string, size, weight float32) float32 {
		return float32(len(value)) * size / 2
	})
	paint := func() {
		canvas.Reset()
		canvas.BeginFrame()
		page.Draw(canvas, ui.Rect{Width: 960, Height: 600}, a.settingsPage)
		canvas.EndFrame()
	}
	for range 10 {
		paint()
	}
	b.ReportAllocs()
	for b.Loop() {
		paint()
	}
}
