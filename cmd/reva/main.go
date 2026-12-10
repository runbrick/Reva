// Command reva is a local, account-free API client.
package main

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/runbrick/reva/internal/gui"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/singleinstance"
	"github.com/runbrick/reva/internal/storage"
	"github.com/runbrick/reva/internal/update"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func init() {
	// AppKit requires the process main thread when running app.RunApplication on macOS.
	runtime.LockOSThread()
}

func allowMultipleInstances(dir string) bool {
	var settings model.Settings
	if err := storage.ReadJSON(filepath.Join(dir, "settings.json"), &settings); err != nil {
		return false
	}
	return settings.AllowMultipleInstances
}

func startDesktopApp(application *app.Application, newApp func() *gui.App, lock *singleinstance.Lock, updateFailed bool) error {
	a := newApp()
	a.ConfigureUpdates(application.Quit, updateFailed)
	win, err := application.OpenWindow(a.Config(), &gfx.Canvas{})
	if err != nil {
		return err
	}
	if err := a.AttachTray(application, win); err != nil {
		log.Printf("system tray unavailable: %v", err)
	}
	lock.OnActivate(func() {
		application.Post(func() {
			if !win.Closed() {
				win.Show()
			}
		})
	})
	return nil
}

func main() {
	var updateFailed bool
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case update.ApplyCommand:
			if err := update.RunHelper(os.Args[2:]); err != nil {
				log.Fatal(err)
			}
			return
		case update.RestartCommand:
			updateFailed = update.FinishRestart(os.Args[2:])
		}
	}
	dir, err := storage.Dir()
	if err != nil {
		log.Fatal(err)
	}
	lock, err := singleinstance.Acquire(dir, allowMultipleInstances(dir))
	if errors.Is(err, singleinstance.ErrAlreadyRunning) {
		return
	}
	if err != nil {
		log.Printf("single instance lock unavailable: %v", err)
	}
	defer func() { _ = lock.Close() }()

	svc, err := servicesForDir(dir)
	if err != nil {
		log.Fatal(err)
	}
	newApp := func() *gui.App {
		a := gui.New(svc)
		a.EnableStartupUpdateCheck()
		a.SeedClipboardWatcher()
		if err := a.InitializeCollectionWorkspace(a.S.Collections.WorkspaceDefaultName); err != nil {
			a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
		}
		return a
	}
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		if err := app.RunCanvas(newApp().Config(), &gfx.Canvas{}); err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := app.RunApplication(func(application *app.Application) error {
		return startDesktopApp(application, newApp, lock, updateFailed)
	}); err != nil {
		log.Fatal(err)
	}
}
