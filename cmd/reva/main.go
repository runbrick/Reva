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
	"github.com/runbrick/reva/internal/workspace"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func allowMultipleInstances(dir string) bool {
	var settings model.Settings
	if err := storage.ReadJSON(filepath.Join(dir, "settings.json"), &settings); err != nil {
		return false
	}
	return settings.AllowMultipleInstances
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

	activeDir := dir
	if reg, rerr := workspace.OpenRegistry(dir); rerr == nil {
		if wsPath := reg.Active().Path; wsPath != "" {
			activeDir = wsPath
		}
	}
	svc, err := servicesForDir(activeDir)
	if err != nil {
		log.Fatal(err)
	}
	newApp := func() *gui.App {
		a := gui.New(svc)
		a.InitWorkspaceDir(dir, activeDir)
		a.EnableStartupUpdateCheck()
		if err := a.InitializeCollectionWorkspace(a.S.Collections.WorkspaceDefaultName); err != nil {
			a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
		}
		return a
	}
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		if err := app.RunCanvas(newApp().Config(), &gfx.Canvas{}); err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := app.RunApplication(func(application *app.Application) error {
		a := newApp()
		a.ConfigureUpdates(application.Quit, updateFailed)
		win, err := application.OpenWindow(a.Config(), &gfx.Canvas{})
		if err != nil {
			return err
		}
		lock.OnActivate(func() {
			application.Post(func() {
				if !win.Closed() {
					win.Show()
				}
			})
		})
		return nil
	}); err != nil {
		log.Fatal(err)
	}
}
