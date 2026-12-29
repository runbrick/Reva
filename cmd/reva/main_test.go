package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/gui"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/singleinstance"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

type testDesktopHost struct {
	windows []*testDesktopWindow
	items   []*testDesktopStatusItem
	addErr  error
	quits   int
}

type testDesktopWindow struct {
	config app.Config
	closed func()
	hides  int
	shows  int
	done   bool
}

func (w *testDesktopWindow) Close() {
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

func (w *testDesktopWindow) Hide()                   { w.hides++ }
func (w *testDesktopWindow) Show()                   { w.shows++ }
func (w *testDesktopWindow) Frame() (gfx.Rect, bool) { return gfx.Rect{}, true }

type testDesktopStatusItem struct {
	config  app.StatusItemConfig
	removed int
}

func (i *testDesktopStatusItem) SetIcon(app.StatusIcon) error { return nil }
func (i *testDesktopStatusItem) SetTooltip(string)            {}
func (i *testDesktopStatusItem) Remove()                      { i.removed++ }

func (h *testDesktopHost) OpenWindow(config app.Config, _ *gfx.Canvas, closed func()) (app.WindowControl, error) {
	w := &testDesktopWindow{config: config, closed: closed}
	h.windows = append(h.windows, w)
	return w, nil
}

func (h *testDesktopHost) AddStatusItem(config app.StatusItemConfig) (app.StatusItemControl, error) {
	if h.addErr != nil {
		return nil, h.addErr
	}
	item := &testDesktopStatusItem{config: config}
	h.items = append(h.items, item)
	return item, nil
}

func (h *testDesktopHost) SetDockBadge(string) {}
func (h *testDesktopHost) SetProgress(float32) {}
func (h *testDesktopHost) Quit()               { h.quits++ }
func (h *testDesktopHost) Post(fn func()) {
	if fn != nil {
		fn()
	}
}

func TestStartDesktopAppAttachesTrayAndHandlesFallback(t *testing.T) {
	t.Run("attaches tray and hides clean window", func(t *testing.T) {
		host := &testDesktopHost{}
		app.UseApplicationRunner(func(start func(app.Host) error) error { return start(host) })
		t.Cleanup(func() {
			app.UseApplicationRunner(nil)
			for _, w := range host.windows {
				w.Close()
			}
		})

		dir := t.TempDir()
		lock, err := singleinstance.Acquire(dir, false)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = lock.Close() })

		if err := app.RunApplication(func(application *app.Application) error {
			return startDesktopApp(application, func() *gui.App { return gui.New(fake.New()) }, lock, false)
		}); err != nil {
			t.Fatal(err)
		}

		if len(host.windows) != 1 || len(host.items) != 1 {
			t.Fatalf("windows=%d statusItems=%d, want 1 / 1", len(host.windows), len(host.items))
		}
		allowed := false
		host.windows[0].config.OnCloseRequest(func() { allowed = true })
		if allowed || host.windows[0].hides != 1 {
			t.Fatalf("close request: allowed=%t hides=%d, want false / 1 for a clean app with tray", allowed, host.windows[0].hides)
		}
	})

	t.Run("continues without tray when status area is unavailable", func(t *testing.T) {
		host := &testDesktopHost{addErr: app.ErrNoStatusArea}
		app.UseApplicationRunner(func(start func(app.Host) error) error { return start(host) })
		t.Cleanup(func() {
			app.UseApplicationRunner(nil)
			for _, w := range host.windows {
				w.Close()
			}
		})

		if err := app.RunApplication(func(application *app.Application) error {
			return startDesktopApp(application, func() *gui.App { return gui.New(fake.New()) }, nil, false)
		}); err != nil {
			t.Fatal(err)
		}

		if len(host.windows) != 1 || len(host.items) != 0 {
			t.Fatalf("windows=%d statusItems=%d, want 1 / 0", len(host.windows), len(host.items))
		}
		allowed := false
		host.windows[0].config.OnCloseRequest(func() { allowed = true })
		if !allowed || host.windows[0].hides != 0 {
			t.Fatal("clean window should close directly when the status area is unavailable")
		}
	})
}

func TestAllowMultipleInstancesSetting(t *testing.T) {
	dir := t.TempDir()
	if allowMultipleInstances(dir) {
		t.Fatal("missing settings.json should default to false")
	}

	s := model.DefaultSettings()
	if err := storage.WriteJSON(filepath.Join(dir, "settings.json"), s); err != nil {
		t.Fatal(err)
	}
	if allowMultipleInstances(dir) {
		t.Fatal("default settings.json should disallow multiple instances")
	}

	s.AllowMultipleInstances = true
	if err := storage.WriteJSON(filepath.Join(dir, "settings.json"), s); err != nil {
		t.Fatal(err)
	}
	if !allowMultipleInstances(dir) {
		t.Fatal("settings.json with allowMultipleInstances=true should return true")
	}

	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte("{bad json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if allowMultipleInstances(dir) {
		t.Fatal("malformed settings.json should fall back to false")
	}
}

func TestInstanceLockPrepareSwitch(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()
	dirBusy := t.TempDir()

	initial, err := singleinstance.Acquire(dirA, false)
	if err != nil {
		t.Fatal(err)
	}
	locks := &instanceLock{lock: initial}
	t.Cleanup(func() { _ = locks.Close() })

	activated := make(chan struct{}, 2)
	locks.SetOnActivate(func() { activated <- struct{}{} })

	// Target held by another instance must be rejected before changing state.
	other, err := singleinstance.Acquire(dirBusy, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = other.Close() })
	if _, _, err := locks.PrepareSwitch(dirBusy); err != singleinstance.ErrAlreadyRunning {
		t.Fatalf("PrepareSwitch(busy) err = %v, want ErrAlreadyRunning", err)
	}

	// Rollback releases dirB and keeps dirA locked.
	_, rollback, err := locks.PrepareSwitch(dirB)
	if err != nil {
		t.Fatalf("PrepareSwitch(dirB) err = %v", err)
	}
	rollback()
	probeB, err := singleinstance.Acquire(dirB, false)
	if err != nil {
		t.Fatalf("expected dirB unlocked after rollback, got %v", err)
	}
	_ = probeB.Close()

	// Commit switches ownership to dirB and releases dirA.
	commit, _, err := locks.PrepareSwitch(dirB)
	if err != nil {
		t.Fatalf("PrepareSwitch(dirB) err = %v", err)
	}
	commit()

	probeA, err := singleinstance.Acquire(dirA, false)
	if err != nil {
		t.Fatalf("expected dirA unlocked after commit, got %v", err)
	}
	_ = probeA.Close()

	if _, err := singleinstance.Acquire(dirB, false); err != singleinstance.ErrAlreadyRunning {
		t.Fatalf("expected dirB locked after commit, got %v", err)
	}
	select {
	case <-activated:
	case <-time.After(2 * time.Second):
		t.Fatal("expected OnActivate callback to fire on switched lock")
	}
}
