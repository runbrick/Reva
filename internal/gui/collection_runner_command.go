package gui

import (
	"runtime"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/runner"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

type collectionRunPreview struct {
	open, missingCollection, missingFolder, missingEnvironment bool
	options                                                    runner.ReplayOptions
	command                                                    string
}

func (p collectionRunPreview) blocked() bool {
	return p.command == "" || p.missingCollection || p.missingFolder || p.missingEnvironment
}

func (a *App) collectionReplayOptions() runner.ReplayOptions {
	s := &a.collections.runner
	dir, err := storage.ResolveDir()
	defaultDir, defaultErr := storage.DefaultDir()
	return runner.ReplayOptions{
		CollectionID: s.collectionID, FolderID: s.folderID, EnvironmentID: s.environmentID,
		CustomDataDir: err != nil || defaultErr != nil || !storage.SamePath(dir, defaultDir),
		HasDataFile:   s.dataFile != "", StopOnFailure: s.stopOnFailure, UseCookieSession: s.useCookieSession,
	}
}

func (a *App) previewCollectionRunCommand() {
	state := &a.collections.runner
	options := state.replay
	if state.report.Version == 0 {
		options = a.collectionReplayOptions()
	}
	state.preview = collectionRunPreview{
		open: true, options: options, command: options.Command(runtime.GOOS == "windows"),
	}
	a.checkCollectionRunCommandTargets()
}

func (a *App) checkCollectionRunCommandTargets() {
	state := &a.collections.runner
	preview := &state.preview
	options := preview.options
	collection, ok := a.Svc.Collections.Get(options.CollectionID)
	preview.missingCollection = !ok
	if !ok {
		return
	}
	if options.FolderID != "" {
		folder := model.FindItem(collection.Items, options.FolderID)
		preview.missingFolder = folder == nil || folder.Type != model.ItemFolder
	}
	if options.EnvironmentID != "" {
		preview.missingEnvironment = true
		for _, environment := range a.collectionEnvironmentList(collection) {
			if environment.ID == options.EnvironmentID {
				preview.missingEnvironment = false
				break
			}
		}
	}
	if state.report.Version == 0 {
		preview.missingFolder = preview.missingFolder || state.folderUnavailable
		preview.missingEnvironment = preview.missingEnvironment || state.environmentUnavailable
	}
}

func (a *App) copyCollectionRunCommand() {
	a.checkCollectionRunCommandTargets()
	p := a.collections.runner.preview
	if p.blocked() {
		return
	}
	labels := i18n.RunnerFor(a.S.Lang)
	if err := app.SetClipboardText(p.command); err != nil {
		a.Toast(labels.CommandCopyFailed, "", ui.ToastError)
		return
	}
	a.Toast(labels.CommandCopied, "", ui.ToastSuccess)
}

func (a *App) collectionRunnerCommandPreview() {
	p, labels := a.collections.runner.preview, i18n.RunnerFor(a.S.Lang)
	theme := ui.PageTheme()
	ui.Scroll().Fill().Scrollbars().Children(func() {
		ui.Column().FillWidth().Gap(Space3).Children(func() {
			title := labels.ShellCommand
			if runtime.GOOS == "windows" {
				title = labels.PowerShellCommand
			}
			ui.Text(title).Bold()
			ui.Wrap(p.command)
			if p.command == "" {
				ui.Wrap(labels.CommandInvalidID).Color(theme.Danger)
			}
			if p.missingCollection {
				ui.Wrap(a.S.Collections.RunMissingCollection).Color(theme.Danger)
			}
			if p.missingFolder {
				ui.Wrap(labels.MissingFolder).Color(theme.Danger)
			}
			if p.missingEnvironment {
				ui.Wrap(a.S.Collections.RunMissingEnvironment).Color(theme.Danger)
			}
			if p.options.CustomDataDir {
				ui.Wrap(labels.CommandDataDir).Muted()
			}
			if p.options.HasDataFile {
				ui.Wrap(labels.CommandDataFile).Muted()
			}
			ui.Wrap(labels.CommandSavedData).Muted()
		})
	})
}
