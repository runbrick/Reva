package gui

import (
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/vivaui/viva/app"
)

func TestWindowCloseCleanAllowsImmediately(t *testing.T) {
	h := newHarness(t)
	allowed := false
	h.App.handleWindowCloseRequest(func() { allowed = true })
	if !allowed || h.App.windowClose.open {
		t.Fatalf("clean window close: allowed=%v open=%v, want true / false", allowed, h.App.windowClose.open)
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
	h.App.handleWindowCloseRequest(func() { allowed = true })
	repaintTabs(t, h)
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
	h.App.handleWindowCloseRequest(func() { allowed = true })
	repaintTabs(t, h)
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
	h.App.handleWindowCloseRequest(func() { allowed = true })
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
		h.App.handleWindowCloseRequest(func() { allowed = true })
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
		h.App.handleWindowCloseRequest(func() { allowed = true })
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
		h.App.handleWindowCloseRequest(func() { allowed = true })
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
