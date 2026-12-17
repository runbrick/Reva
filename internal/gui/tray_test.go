package gui

import (
	"errors"
	"testing"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

type fakeTrayHost struct {
	windows     []*fakeTrayWindow
	items       []*fakeTrayStatusItem
	addErr      error
	quits       int
	postedCount int
}

type fakeTrayWindow struct {
	config app.Config
	closed func()
	hides  int
	shows  int
	done   bool
}

func (w *fakeTrayWindow) Close() {
	if !w.done {
		w.done = true
		if w.config.OnClosed != nil {
			w.config.OnClosed()
		}
		if w.closed != nil {
			w.closed()
		}
	}
}

func (w *fakeTrayWindow) Hide()                   { w.hides++ }
func (w *fakeTrayWindow) Show()                   { w.shows++ }
func (w *fakeTrayWindow) Frame() (gfx.Rect, bool) { return gfx.Rect{}, true }

type fakeTrayStatusItem struct {
	config    app.StatusItemConfig
	icon      app.StatusIcon
	tooltip   string
	removed   int
	refreshes int
}

func (i *fakeTrayStatusItem) SetIcon(icon app.StatusIcon) error { i.icon = icon; return nil }
func (i *fakeTrayStatusItem) SetTooltip(tooltip string)         { i.tooltip = tooltip }
func (i *fakeTrayStatusItem) Remove()                           { i.removed++ }
func (i *fakeTrayStatusItem) RefreshMenu()                      { i.refreshes++ }

func (h *fakeTrayHost) OpenWindow(config app.Config, _ *gfx.Canvas, closed func()) (app.WindowControl, error) {
	w := &fakeTrayWindow{config: config, closed: closed}
	h.windows = append(h.windows, w)
	return w, nil
}

func (h *fakeTrayHost) AddStatusItem(config app.StatusItemConfig) (app.StatusItemControl, error) {
	if h.addErr != nil {
		return nil, h.addErr
	}
	item := &fakeTrayStatusItem{config: config, icon: config.Icon, tooltip: config.Tooltip}
	h.items = append(h.items, item)
	return item, nil
}

func (h *fakeTrayHost) SetDockBadge(string) {}
func (h *fakeTrayHost) SetProgress(float32) {}
func (h *fakeTrayHost) Quit()               { h.quits++ }
func (h *fakeTrayHost) Post(fn func()) {
	h.postedCount++
	if fn != nil {
		fn()
	}
}

func useFakeTrayHost(t *testing.T, host *fakeTrayHost) {
	t.Helper()
	app.UseApplicationRunner(func(start func(app.Host) error) error { return start(host) })
	t.Cleanup(func() {
		app.UseApplicationRunner(nil)
		for _, w := range host.windows {
			w.Close()
		}
	})
}

func findMenuItem(items []app.MenuItem, id string) (app.MenuItem, bool) {
	for _, item := range items {
		if item.ID == id {
			return item, true
		}
	}
	return app.MenuItem{}, false
}

func TestTrayStatusIconDecodesAndDownscales(t *testing.T) {
	icon := appStatusIcon()
	if icon.Size != trayIconSize {
		t.Fatalf("status icon size = %d, want %d", icon.Size, trayIconSize)
	}
	if len(icon.RGBA) != trayIconSize*trayIconSize*4 {
		t.Fatalf("status icon RGBA bytes = %d, want %d", len(icon.RGBA), trayIconSize*trayIconSize*4)
	}
	if icon.Template {
		t.Fatal("colored Reva tray icon must not set Template=true")
	}
	// Outer corner (0, 0) of the rounded icon should be transparent; center should be opaque.
	if alpha := icon.RGBA[3]; alpha != 0 {
		t.Fatalf("corner pixel alpha = %d, want 0", alpha)
	}
	center := ((trayIconSize/2)*trayIconSize + (trayIconSize / 2)) * 4
	if alpha := icon.RGBA[center+3]; alpha != 255 {
		t.Fatalf("center pixel alpha = %d, want 255", alpha)
	}

	// Alpha-weighted downsampling must keep RGB clean when mixing transparent + opaque pixels.
	src := []byte{
		0, 0, 0, 0,
		0, 0, 0, 0,
		20, 80, 220, 255,
		20, 80, 220, 255,
	}
	got := downsampleNRGBA(src, 2, 1)
	if got[0] != 20 || got[1] != 80 || got[2] != 220 || got[3] != 128 {
		t.Fatalf("downsampleNRGBA = %v, want [20 80 220 128]", got)
	}
}

func TestTrayCloseDialogKeepsDraftsInBackgroundAndClickRestores(t *testing.T) {
	for _, platform := range []string{"windows", "linux", "darwin"} {
		t.Run(platform, func(t *testing.T) {
			host := &fakeTrayHost{}
			useFakeTrayHost(t, host)

			h := newHarness(t)
			a := h.App
			a.Platform = platform

			var win *app.Window
			if err := app.RunApplication(func(application *app.Application) error {
				var err error
				win, err = application.OpenWindow(a.Config(), nil)
				if err != nil {
					return err
				}
				return a.AttachTray(application, win)
			}); err != nil {
				t.Fatal(err)
			}

			if len(host.items) != 1 {
				t.Fatalf("status items = %d, want 1", len(host.items))
			}
			item := host.items[0]
			if item.tooltip != a.S.Tray.Tooltip {
				t.Fatalf("tooltip = %q, want %q", item.tooltip, a.S.Tray.Tooltip)
			}
			if item.icon.Size != trayIconSize {
				t.Fatalf("icon size = %d, want %d", item.icon.Size, trayIconSize)
			}

			if platform == "darwin" {
				if item.config.OnClick != nil {
					t.Fatal("macOS status item should leave OnClick nil so primary click opens the menu")
				}
			} else {
				if item.config.OnClick == nil {
					t.Fatalf("%s status item should register OnClick", platform)
				}
			}

			a.Active().Request.URL = "https://draft.example.test"
			a.Active().Dirty = true
			allowed := false
			host.windows[0].config.OnCloseRequest(func() { allowed = true })
			repaintTabs(t, h)
			if allowed || win.Hidden() || !h.shows(a.S.Titlebar.CloseWindowTitle) {
				t.Fatal("close request should show the confirmation before hiding or closing")
			}
			collectionsOption(h, a.S.Titlebar.CloseKeepRunning)
			h.pump()
			if allowed || a.windowClose.open || !a.Active().Dirty || a.Active().Request.URL != "https://draft.example.test" {
				t.Fatal("keeping Reva in the background should preserve the unsaved draft")
			}
			if !win.Hidden() || host.windows[0].hides != 1 {
				t.Fatalf("window hidden=%t hides=%d, want true / 1", win.Hidden(), host.windows[0].hides)
			}
			if item.refreshes == 0 {
				t.Fatal("hiding to tray did not refresh cached menus")
			}

			if platform != "darwin" {
				// Secondary click and PanelDismissed must not restore the window.
				item.config.OnClick(app.NewStatusClick(gfx.PointerButtonSecondary))
				item.config.OnClick(app.StatusClick{Button: gfx.PointerButtonPrimary, PanelDismissed: true})
				if !win.Hidden() {
					t.Fatal("non-primary or dismissed status click restored the window")
				}
				// Primary click restores the window.
				item.config.OnClick(app.NewStatusClick(gfx.PointerButtonPrimary))
				if win.Hidden() || host.windows[0].shows != 1 {
					t.Fatalf("primary tray click did not restore window: hidden=%t shows=%d", win.Hidden(), host.windows[0].shows)
				}
			}
		})
	}
}

func TestTrayMenuActionsLanguageSyncAndCleanup(t *testing.T) {
	host := &fakeTrayHost{}
	useFakeTrayHost(t, host)

	svc := fake.New()
	a := New(svc)
	a.Platform = "windows"

	var win *app.Window
	if err := app.RunApplication(func(application *app.Application) error {
		var err error
		win, err = application.OpenWindow(a.Config(), nil)
		if err != nil {
			return err
		}
		return a.AttachTray(application, win)
	}); err != nil {
		t.Fatal(err)
	}

	item := host.items[0]
	menu := item.config.Menu()
	hideEntry, ok := findMenuItem(menu, "hide")
	if !ok || hideEntry.Title != a.S.Tray.HideWindow || hideEntry.Disabled {
		t.Fatalf("initial hide item = %+v (ok=%t), want enabled %q", hideEntry, ok, a.S.Tray.HideWindow)
	}
	closeToTrayEntry, ok := findMenuItem(menu, "close-to-tray")
	if !ok || !closeToTrayEntry.Checked {
		t.Fatalf("initial close-to-tray item = %+v (ok=%t), want checked", closeToTrayEntry, ok)
	}

	// Hide via menu disables the Hide entry until restored.
	hideEntry.OnSelect()
	if !win.Hidden() {
		t.Fatal("Hide menu item did not hide window")
	}
	if updatedHide, _ := findMenuItem(item.config.Menu(), "hide"); !updatedHide.Disabled {
		t.Fatal("Hide menu item should be disabled while window is hidden")
	}

	// Show via menu restores the window.
	showEntry, ok := findMenuItem(item.config.Menu(), "show")
	if !ok {
		t.Fatal("missing show menu item")
	}
	showEntry.OnSelect()
	if win.Hidden() {
		t.Fatal("Show menu item did not restore window")
	}

	// Settings menu action switches to Settings and restores window.
	win.Hide()
	settingsEntry, ok := findMenuItem(item.config.Menu(), "settings")
	if !ok {
		t.Fatal("missing settings menu item")
	}
	settingsEntry.OnSelect()
	if a.Main != PageSettings || win.Hidden() {
		t.Fatalf("Settings menu item: Main=%v hidden=%t, want PageSettings / false", a.Main, win.Hidden())
	}

	// New request menu action opens a fresh tab on the workbench and restores window.
	win.Hide()
	tabsBefore := len(a.Tabs())
	newReqEntry, ok := findMenuItem(item.config.Menu(), "new-request")
	if !ok {
		t.Fatal("missing new-request menu item")
	}
	newReqEntry.OnSelect()
	if a.Main != PageWorkbench || a.Section != SectionAPIs || len(a.Tabs()) != tabsBefore+1 || win.Hidden() {
		t.Fatalf("New request menu item: Main=%v Section=%v tabs=%d (before %d) hidden=%t",
			a.Main, a.Section, len(a.Tabs()), tabsBefore, win.Hidden())
	}

	// Language switch updates menu labels and triggers RefreshMenu.
	refreshesBefore := item.refreshes
	s := svc.Settings.Get()
	s.Language = string(i18n.En)
	if err := svc.Settings.Save(s); err != nil {
		t.Fatal(err)
	}
	a.ApplySettings(s)
	if item.refreshes <= refreshesBefore {
		t.Fatal("ApplySettings did not refresh tray menu")
	}
	enQuit, ok := findMenuItem(item.config.Menu(), "quit")
	if !ok || enQuit.Title != "Quit Reva" {
		t.Fatalf("English quit item = %+v (ok=%t), want %q", enQuit, ok, "Quit Reva")
	}

	// Toggling Close to tray off persists DisableCloseToTray.
	toggleEntry, ok := findMenuItem(item.config.Menu(), "close-to-tray")
	if !ok {
		t.Fatal("missing close-to-tray menu item")
	}
	toggleEntry.OnSelect()
	if !svc.Settings.Get().DisableCloseToTray {
		t.Fatal("toggling close-to-tray off did not persist DisableCloseToTray")
	}
	if updatedToggle, _ := findMenuItem(item.config.Menu(), "close-to-tray"); updatedToggle.Checked {
		t.Fatal("close-to-tray menu item remained checked after disabling")
	}
	if a.canCloseToTray() {
		t.Fatal("closing to tray should be unavailable after disabling the option")
	}

	// Quit menu item asks the application to quit.
	enQuit.OnSelect()
	if host.quits != 1 {
		t.Fatalf("application quits = %d, want 1", host.quits)
	}

	// Closing the window removes the tray item cleanly.
	host.windows[0].Close()
	if item.removed != 1 {
		t.Fatalf("tray item removals on window close = %d, want 1", item.removed)
	}
}

func TestTrayUnavailableKeepsWindowClosable(t *testing.T) {
	host := &fakeTrayHost{addErr: app.ErrNoStatusArea}
	useFakeTrayHost(t, host)

	h := newHarness(t)
	a := h.App
	var attachErr error
	if err := app.RunApplication(func(application *app.Application) error {
		win, err := application.OpenWindow(a.Config(), nil)
		if err != nil {
			return err
		}
		attachErr = a.AttachTray(application, win)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(attachErr, app.ErrNoStatusArea) {
		t.Fatalf("AttachTray error = %v, want ErrNoStatusArea", attachErr)
	}
	allowed := false
	host.windows[0].config.OnCloseRequest(func() { allowed = true })
	repaintTabs(t, h)
	if allowed || !h.shows(a.S.Titlebar.CloseWindowTitle) || h.shows(a.S.Titlebar.CloseKeepRunning) {
		t.Fatal("without a tray, closing should prompt with only cancel and exit actions")
	}
	collectionsOption(h, a.S.Titlebar.CloseExit)
	h.pump()
	if !allowed {
		t.Fatal("window must stay closable when the desktop has no status area")
	}
}

func TestSettingsCloseToTrayDefaultAndSaves(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		t.Run(lang, func(t *testing.T) {
			t.Setenv(storage.EnvHome, t.TempDir())
			svc := fake.New()
			s := model.DefaultSettings()
			s.Language = lang
			if err := svc.Settings.Save(s); err != nil {
				t.Fatal(err)
			}
			h := newHarness(t, svc)
			if h.Svc.Settings.Get().DisableCloseToTray {
				t.Fatal("default settings disabled close-to-tray")
			}
			h.click(h.App.S.Settings.Title)
			settingsAssertChecked(t, h, h.App.S.Settings.CloseToTray, true)
			settingsAssertLayout(t, h)

			h.click(h.App.S.Settings.CloseToTray)
			if !h.Svc.Settings.Get().DisableCloseToTray {
				t.Fatal("disabling CloseToTray did not save DisableCloseToTray")
			}
			settingsAssertChecked(t, h, h.App.S.Settings.CloseToTray, false)

			h.click(h.App.S.Settings.CloseToTray)
			if h.Svc.Settings.Get().DisableCloseToTray {
				t.Fatal("re-enabling CloseToTray did not clear DisableCloseToTray")
			}
			settingsAssertChecked(t, h, h.App.S.Settings.CloseToTray, true)
		})
	}
}
