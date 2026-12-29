package gui

import (
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
)

func TestWindowCloseConfirmsDirtyExitWithoutTray(t *testing.T) {
	h := newHarness(t)
	h.App.Active().Dirty = true
	config := h.App.Config()
	allowed := 0
	requestClose := func() {
		config.OnCloseRequest(func() { allowed++ })
		repaintTabs(t, h)
	}
	labels := h.App.S.Titlebar
	requestClose()
	if allowed != 0 || !h.shows(labels.CloseWindowTitle) || !h.shows(labels.CloseUnsavedChanges) {
		t.Fatalf("dirty close should prompt before exiting: allowed=%d", allowed)
	}
	if h.shows(labels.CloseKeepRunning) {
		t.Fatal("background action appeared without a tray")
	}
	collectionsOption(h, labels.CloseCancel)
	h.pump()
	if allowed != 0 || h.App.windowClose.open {
		t.Fatal("cancel should dismiss the dialog and keep the window open")
	}
	requestClose()
	if err := h.D.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if allowed != 0 || h.App.windowClose.open {
		t.Fatal("Escape should dismiss the dialog and keep the window open")
	}
	requestClose()
	collectionsOption(h, labels.CloseExit)
	collectionsOption(h, labels.CloseDiscardExit)
	h.pump()
	if allowed != 1 || h.App.windowClose.open {
		t.Fatalf("Quit Reva: allowed=%d open=%t, want 1 / false", allowed, h.App.windowClose.open)
	}
}

func TestWindowCloseDialogLayoutAcrossThemesAndLanguages(t *testing.T) {
	for _, lang := range []string{"zh", "en"} {
		for _, theme := range []string{"light", "dark"} {
			t.Run(lang+"/"+theme, func(t *testing.T) {
				svc := fake.New()
				settings := svc.Settings.Get()
				settings.Language, settings.Theme = lang, theme
				if err := svc.Settings.Save(settings); err != nil {
					t.Fatal(err)
				}
				h := newHarness(t, svc)
				host := &fakeTrayHost{}
				useFakeTrayHost(t, host)
				if err := app.RunApplication(func(application *app.Application) error {
					win, err := application.OpenWindow(h.App.Config(), nil)
					if err != nil {
						return err
					}
					return h.App.AttachTray(application, win)
				}); err != nil {
					t.Fatal(err)
				}
				h.App.Active().Dirty = true
				host.windows[0].config.OnCloseRequest(func() { t.Error("close was not confirmed") })
				if err := h.D.Resize(960, 600); err != nil {
					t.Fatal(err)
				}
				if !h.shows(h.App.S.Titlebar.CloseWindowTitle) || !h.shows(h.App.S.Titlebar.CloseKeepRunning) {
					t.Fatal("close dialog is missing the title or background action")
				}
				snapshot := h.D.Snapshot()
				// Check the modal layer, independent of the workbench behind the scrim.
				for _, hit := range snapshot.Hits {
					if hit.Label != h.App.S.Titlebar.CloseKeepRunning {
						continue
					}
					dialog := app.Snapshot{Width: snapshot.Width, Height: snapshot.Height}
					for i, label := range snapshot.Texts {
						if label.Layer == hit.Layer {
							dialog.Texts = append(dialog.Texts, label)
							dialog.TextWidths = append(dialog.TextWidths, snapshot.TextWidths[i])
						}
					}
					for _, control := range snapshot.Hits {
						if control.Layer == hit.Layer {
							dialog.Hits = append(dialog.Hits, control)
						}
					}
					if problems := headless.CheckLayout(dialog); len(problems) != 0 {
						t.Fatalf("close dialog layout: %+v", problems)
					}
					return
				}
				t.Fatal("background action is missing from the control tree")
			})
		}
	}
}

func TestWindowClosePromptsAndSavesAllUnsavedChanges(t *testing.T) {
	h := newHarness(t)
	col, err := h.Svc.Collections.Create("Orders")
	if err != nil {
		t.Fatal(err)
	}
	req := model.NewRequest("")
	req.Name, req.URL = "Get Order", "https://api.example.test/orders/1"
	req, err = h.Svc.Collections.SaveRequest(col.ID, "", req)
	if err != nil {
		t.Fatal(err)
	}
	env, err := h.Svc.Environments.Create("Prod")
	if err != nil {
		t.Fatal(err)
	}
	env.Variables = []model.KV{{Key: "host", Value: "old.example.test"}}
	if err := h.Svc.Environments.Save(env); err != nil {
		t.Fatal(err)
	}

	// Create unsaved changes in request, collection settings, and environment draft.
	h.App.OpenRequest(req, col.ID)
	reqTab := h.App.Active()
	reqTab.Request.URL = "https://api.example.test/orders/2"
	reqTab.Dirty = true

	settingsTab := h.App.openCollectionSettings(collectionNode{collectionID: col.ID}, collectionSettingsGeneral)
	h.App.collections.settings[settingsTab.ID].name = "Orders V2"

	h.App.syncEnvironments()
	h.App.env.drafts[0].variables[0].Value = "new.example.test"

	allowed := false
	requestClose := func() {
		h.App.handleWindowCloseRequest(func() { allowed = true })
		repaintTabs(t, h)
		if allowed || !h.shows(h.App.S.Titlebar.CloseUnsavedChanges) {
			t.Fatal("window close should explain that there are unsaved changes")
		}
		collectionsOption(h, h.App.S.Titlebar.CloseExit)
		h.pump()
	}
	requestClose()
	if allowed || !h.App.windowClose.open || !h.shows(h.App.S.Titlebar.CloseConfirmTitle) {
		t.Fatalf("expected unsaved close modal: allowed=%v open=%v", allowed, h.App.windowClose.open)
	}

	// Cancel keeps window open and preserves all unsaved drafts.
	collectionsOption(h, h.App.S.Titlebar.CloseCancel)
	h.pump()
	if allowed || h.App.windowClose.open || !reqTab.Dirty {
		t.Fatal("cancel should dismiss modal and preserve dirty state")
	}

	// Save & Exit saves request, collection settings, and environment, then allows close.
	requestClose()
	collectionsOption(h, h.App.S.Titlebar.CloseSaveExit)
	h.pump()

	if !allowed {
		t.Fatal("Save & Exit did not call allow after saving all unsaved changes")
	}
	storedCol, ok := h.Svc.Collections.Get(col.ID)
	if !ok || storedCol.Name != "Orders V2" || storedCol.Items[0].Request.URL != "https://api.example.test/orders/2" {
		t.Fatalf("collection changes were not saved: %#v", storedCol)
	}
	storedEnv, ok := h.Svc.Environments.Get(env.ID)
	if !ok || storedEnv.Variables[0].Value != "new.example.test" {
		t.Fatalf("environment changes were not saved: %#v", storedEnv)
	}
}

func TestWindowCloseDiscardAndExitSkipsSaving(t *testing.T) {
	h := newHarness(t)
	col, err := h.Svc.Collections.Create("API")
	if err != nil {
		t.Fatal(err)
	}
	req := model.NewRequest("")
	req.Name, req.URL = "Ping", "https://api.example.test/v1"
	req, err = h.Svc.Collections.SaveRequest(col.ID, "", req)
	if err != nil {
		t.Fatal(err)
	}
	h.App.OpenRequest(req, col.ID)
	h.App.Active().Request.URL = "https://api.example.test/unsaved"
	h.App.Active().Dirty = true

	allowed := false
	h.App.handleQuitRequest(func() { allowed = true })
	repaintTabs(t, h)
	collectionsOption(h, h.App.S.Titlebar.CloseDiscardExit)
	h.pump()

	if !allowed {
		t.Fatal("Discard & Exit did not allow window close")
	}
	stored, _ := h.Svc.Collections.Get(col.ID)
	if stored.Items[0].Request.URL != "https://api.example.test/v1" {
		t.Fatalf("Discard & Exit mutated saved request: %#v", stored.Items[0].Request)
	}
}

func TestWindowCloseSaveAndExitForUnsavedNewTabAndFailure(t *testing.T) {
	t.Run("unsaved new tab opens Save Request then exits on save", func(t *testing.T) {
		h := newHarness(t)
		col, err := h.Svc.Collections.Create("Scratchpad")
		if err != nil {
			t.Fatal(err)
		}
		tab := h.App.Active()
		tab.Request.Name, tab.Request.URL, tab.Dirty = "New Call", "https://new.example.test", true

		allowed := false
		h.App.handleQuitRequest(func() { allowed = true })
		repaintTabs(t, h)
		collectionsOption(h, h.App.S.Titlebar.CloseSaveExit)
		h.pump()
		if allowed || !h.App.collections.saveOpen {
			t.Fatalf("expected Save Request dialog before exit: allowed=%v saveOpen=%v", allowed, h.App.collections.saveOpen)
		}

		// Cancelling Save Request aborts exit.
		collectionsOption(h, h.App.S.Collections.Cancel)
		h.pump()
		if allowed || h.App.windowClose.allow != nil || !tab.Dirty {
			t.Fatal("cancelling Save Request did not abort exit cleanly")
		}

		// Confirming Save Request saves to collection and finishes exit.
		h.App.handleQuitRequest(func() { allowed = true })
		repaintTabs(t, h)
		collectionsOption(h, h.App.S.Titlebar.CloseSaveExit)
		h.pump()
		collectionsOption(h, h.App.S.Collections.Save)
		h.pump()

		if !allowed {
			t.Fatal("completing Save Request did not allow window close")
		}
		stored, _ := h.Svc.Collections.Get(col.ID)
		if len(stored.Items) != 1 || stored.Items[0].Request.URL != "https://new.example.test" {
			t.Fatalf("unsaved request was not persisted: %#v", stored)
		}
	})

	t.Run("save failure aborts exit and keeps dirty tab", func(t *testing.T) {
		h := newHarness(t)
		col, err := h.Svc.Collections.Create("API")
		if err != nil {
			t.Fatal(err)
		}
		req := model.NewRequest("")
		req.Name, req.URL = "Broken Save", "https://api.example.test/old"
		req, err = h.Svc.Collections.SaveRequest(col.ID, "", req)
		if err != nil {
			t.Fatal(err)
		}
		h.App.OpenRequest(req, col.ID)
		h.App.Active().Request.URL = "https://api.example.test/new"
		h.App.Active().Dirty = true
		h.App.Svc.Collections = tabFailingSaveRequest{CollectionService: h.Svc.Collections}

		allowed := false
		h.App.handleQuitRequest(func() { allowed = true })
		repaintTabs(t, h)
		collectionsOption(h, h.App.S.Titlebar.CloseSaveExit)
		h.pump()
		if allowed || !h.App.Active().Dirty {
			t.Fatal("failed save allowed exit or cleared dirty state")
		}
	})
}

func TestTrayQuitPromptsWhenUnsavedChangesExist(t *testing.T) {
	host := &fakeTrayHost{}
	useFakeTrayHost(t, host)

	a := New(fake.New())
	a.Platform = "windows"
	a.Active().Request.URL = "https://unsaved.example.test"
	a.Active().Dirty = true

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

	win.Hide()
	quitItem, ok := findMenuItem(host.items[0].config.Menu(), "quit")
	if !ok {
		t.Fatal("missing quit menu item")
	}
	quitItem.OnSelect()
	if host.quits != 0 {
		t.Fatalf("tray quit exited immediately with unsaved changes: quits=%d", host.quits)
	}
	if win.Hidden() || !a.windowClose.open {
		t.Fatalf("tray quit did not restore window and open confirm dialog: hidden=%v open=%v", win.Hidden(), a.windowClose.open)
	}

	a.discardAndExit()
	if host.quits != 1 {
		t.Fatalf("discardAndExit did not invoke application.Quit: quits=%d", host.quits)
	}
}

func TestWindowCloseRequestSkipsDialogWhenRequestsAreClean(t *testing.T) {
	h := newHarness(t)
	called := false
	h.App.handleWindowCloseRequest(func() { called = true })
	if !called {
		t.Fatal("clean close request did not call the window close callback")
	}
	if h.App.windowClose.open {
		t.Fatal("clean close request opened a confirmation dialog")
	}
}

func TestWindowCloseRequestKeepsTrayActionWhenRequestsAreClean(t *testing.T) {
	host := &fakeTrayHost{}
	useFakeTrayHost(t, host)
	h := newHarness(t)
	a := h.App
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
	a.handleWindowCloseRequest(func() { t.Fatal("clean close with tray should show actions") })
	repaintTabs(t, h)
	if !a.windowClose.open || !h.shows(a.S.Titlebar.CloseKeepRunning) {
		t.Fatal("clean close with tray skipped the keep-running action")
	}
	collectionsOption(h, a.S.Titlebar.CloseKeepRunning)
	h.pump()
	if !win.Hidden() || a.windowClose.open {
		t.Fatal("keep-running action did not hide the clean window")
	}
}

func TestWindowCloseRequestOpensDialogForDirtyRequest(t *testing.T) {
	h := newHarness(t)
	h.App.Active().Dirty = true
	called := false
	h.App.handleWindowCloseRequest(func() { called = true })
	if called {
		t.Fatal("dirty close request called the window close callback before confirmation")
	}
	if !h.App.windowClose.open || !h.App.windowClose.chooseAction {
		t.Fatal("dirty close request did not open the confirmation dialog")
	}
}
