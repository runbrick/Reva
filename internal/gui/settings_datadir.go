package gui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/service/store"
	"github.com/runbrick/reva/internal/singleinstance"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

type dataDirMode uint8

const (
	dataDirModeMigrate dataDirMode = iota
	dataDirModeSwitch
)

var dataDirModes = []dataDirMode{dataDirModeMigrate, dataDirModeSwitch}

// DataDirLockPrepare acquires a single-instance lock for targetDir before
// files are written, returning commit and rollback callbacks.
type DataDirLockPrepare func(targetDir string) (commit func(), rollback func(), err error)

type dataDirState struct {
	defaultDir    string
	open          bool
	target        string
	mode          dataDirMode
	removeOld     bool
	errorText     string
	inspectedPath string
	inspected     storage.DirStatus
	running       bool
	job           *dataDirJob
	effect        *ui.EffectState[dataDirResult, *dataDirJob]
	prepareLock   DataDirLockPrepare
}

type dataDirJob struct {
	srcDir      string
	dstDir      string
	mode        dataDirMode
	removeOld   bool
	prepareLock DataDirLockPrepare
}

type dataDirResult struct {
	dir        string
	mode       dataDirMode
	store      *store.Store
	cleanupErr error
}

// ConfigureDataDirLock registers a two-phase single-instance lock switcher used
// by the desktop executable when the user moves or switches the data directory.
func (a *App) ConfigureDataDirLock(prepare DataDirLockPrepare) {
	a.settings.dataDir.prepareLock = prepare
}

func (a *App) dataDirectoryCard() {
	state, s, theme := &a.settings, &a.S.Settings, ui.PageTheme()
	dd := &state.dataDir
	envOverridden := storage.IsEnvOverridden()
	customActive := !envOverridden && state.dirError == nil && dd.defaultDir != "" &&
		!storage.SamePath(state.dir, dd.defaultDir)

	settingsCard(s.Data, func() {
		directory := state.dir
		if state.dirError != nil {
			directory = state.dirError.Error()
		}
		ui.Row().FillWidth().Gap(Space4).PadY(Space1 + 2).Items(ui.Center).Children(func() {
			ui.Column().Grow(1).MinWidth(0).Gap(Space1).Children(func() {
				ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
					ui.Text(s.DataDirectory).Shrink(0)
					if customActive {
						ui.Text(s.DataDirCustomBadge).FontSize(10).Bold().Color(theme.Primary).
							Background(a.palette.RailActive).Border(1, theme.Primary.WithAlpha(0.32)).
							Radius(theme.Metrics.RadiusItem()).PadX(Space2).Shrink(0)
					}
				})
				if directory != "" {
					ui.Wrap(directory).FillWidth().Muted().FontSize(theme.Metrics.FontSizeS)
				}
				if envOverridden {
					ui.Wrap(s.DataDirEnvOverride).FillWidth().Muted().FontSize(theme.Metrics.FontSizeS)
				}
			})
			ui.Row().Shrink(0).Gap(Space2).Items(ui.Center).Children(func() {
				if !envOverridden {
					changeDisabled := dd.running || state.sync.running
					if ui.Button(s.ChangeFolder).Icon(icons.Folder).Outline().Disabled(changeDisabled).Clicked() {
						a.openDataDirDialog()
					}
				}
				if state.dirError == nil && ui.Button(s.OpenFolder).Outline().Disabled(state.reveal != nil || dd.running).Clicked() {
					ui.After(func() { state.reveal = ui.NewEffectKeyed[struct{}, string](revealSettingsFolder) })
				}
			})
		})
	})
}

func (a *App) openDataDirDialog() {
	dd := &a.settings.dataDir
	dd.open = true
	dd.target = ""
	dd.mode = dataDirModeMigrate
	if a.settings.dirError != nil {
		// When the current directory is unavailable, default to switching so the user can recover cleanly.
		dd.mode = dataDirModeSwitch
	}
	dd.removeOld = false
	dd.errorText = ""
	dd.inspectedPath = ""
	dd.inspected = storage.DirStatus{}
}

func (a *App) inspectDataDirTarget() {
	dd := &a.settings.dataDir
	trimmed := strings.TrimSpace(dd.target)
	if trimmed == dd.inspectedPath {
		return
	}
	dd.inspectedPath = trimmed
	if trimmed == "" || !filepath.IsAbs(trimmed) {
		dd.inspected = storage.DirStatus{}
		return
	}
	dd.inspected = storage.InspectDir(trimmed)
}

func (a *App) dataDirModeLabel(mode dataDirMode) string {
	if mode == dataDirModeSwitch {
		return a.S.Settings.DataDirModeSwitch
	}
	return a.S.Settings.DataDirModeMigrate
}

func (a *App) dataDirDialog() {
	dd := &a.settings.dataDir
	if !dd.open {
		return
	}
	s, theme := &a.S.Settings, ui.PageTheme()
	a.inspectDataDirTarget()

	busy := dd.running
	canUseDefault := dd.defaultDir != "" && (a.settings.dirError != nil || !storage.SamePath(a.settings.dir, dd.defaultDir))

	ui.Modal(&dd.open, s.DataDirDialogTitle, ui.ModalSpec{Width: 560, NoClose: busy}, func() {
		ui.Column().FillWidth().Gap(Space3).Children(func() {
			if busy {
				statusText := s.DataDirMigrating
				if dd.job != nil && dd.job.mode == dataDirModeSwitch {
					statusText = s.DataDirSwitching
				}
				ui.Row().FillWidth().Gap(Space2).Items(ui.Center).PadY(Space2).Children(func() {
					ui.Spinner()
					ui.Wrap(statusText).Grow(1).MinWidth(0)
				})
				return
			}

			labeledField(s.DataDirCurrent, func() {
				current := a.settings.dir
				if a.settings.dirError != nil {
					current = a.settings.dirError.Error()
				}
				ui.Column().FillWidth().PadX(Space2).PadY(Space2).
					Background(theme.Muted).Radius(theme.Metrics.RadiusControl).Children(func() {
					ui.Wrap(current).FillWidth().Mono().FontSize(theme.Metrics.FontSizeS).Muted()
				})
			})

			labeledField(s.DataDirTarget, func() {
				ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
					ui.TextField(&dd.target, s.DataDirTarget, s.DataDirTargetPlaceholder).Grow(1).MinWidth(0)
					if ui.Button(s.DataDirBrowse).Icon(icons.FolderOpen).Outline().Clicked() {
						ui.After(func() { a.browseDataDirTarget() })
					}
				})
				if canUseDefault {
					ui.Row().FillWidth().Gap(Space2).Items(ui.Center).MarginTop(Space1).Children(func() {
						ui.Text(dd.defaultDir).FontSize(theme.Metrics.FontSizeS).Muted().Grow(1).MinWidth(0).Ellipsis()
						if ui.Button(s.DataDirUseDefault).Small().Outline().Clicked() {
							dd.target = dd.defaultDir
							dd.errorText = ""
							dd.inspectedPath = ""
						}
					})
				}
			})

			labeledField(s.DataDirMode, func() {
				ui.Column().FillWidth().Gap(Space2).Children(func() {
					if a.settings.dirError == nil {
						if ui.Choice(&dd.mode, dataDirModes, a.dataDirModeLabel).Changed() {
							dd.errorText = ""
						}
					} else {
						dd.mode = dataDirModeSwitch
					}
					modeDesc := s.DataDirModeMigrateDesc
					if dd.mode == dataDirModeSwitch {
						modeDesc = s.DataDirModeSwitchDesc
					}
					ui.Wrap(modeDesc).FillWidth().FontSize(theme.Metrics.FontSizeS).Muted()
					if dd.mode == dataDirModeMigrate {
						ui.Checkbox(&dd.removeOld, s.DataDirRemoveOld)
					}
				})
			})

			if trimmed := strings.TrimSpace(dd.target); trimmed != "" && filepath.IsAbs(trimmed) && !dd.inspected.IsFile {
				if dd.mode == dataDirModeMigrate && dd.inspected.HasRevaData {
					ui.Wrap(s.DataDirWarnOverwrite).FillWidth().FontSize(theme.Metrics.FontSizeS).Color(a.palette.Warning)
				} else if dd.mode == dataDirModeSwitch {
					if dd.inspected.HasRevaData {
						ui.Wrap(s.DataDirHintExisting).FillWidth().FontSize(theme.Metrics.FontSizeS).Color(theme.Primary)
					} else {
						ui.Wrap(s.DataDirHintEmpty).FillWidth().FontSize(theme.Metrics.FontSizeS).Muted()
					}
				}
			}

			if dd.errorText != "" {
				ui.Wrap(dd.errorText).FillWidth().FontSize(theme.Metrics.FontSizeS).Color(theme.Danger)
			}
		})
	}, func() {
		if busy {
			return
		}
		if ui.Button(s.Cancel).Outline().Clicked() {
			dd.open = false
			dd.errorText = ""
		}
		applyLabel := s.DataDirApplyMigrate
		if dd.mode == dataDirModeSwitch {
			applyLabel = s.DataDirApplySwitch
		}
		if ui.Button(applyLabel).Disabled(strings.TrimSpace(dd.target) == "").Clicked() {
			ui.After(func() { a.startDataDirChange() })
		}
	})
}

func (a *App) browseDataDirTarget() {
	dd := &a.settings.dataDir
	initial := strings.TrimSpace(dd.target)
	if initial == "" && a.settings.dirError == nil {
		initial = a.settings.dir
	}
	chosen, err := app.OpenDirectory(app.OpenDirectoryOptions{
		Title:            a.S.Settings.DataDirDialogTitle,
		InitialDirectory: initial,
	})
	if errors.Is(err, app.ErrCanceled) {
		return
	}
	if err != nil {
		dd.errorText = err.Error()
		return
	}
	if strings.TrimSpace(chosen) == "" {
		return
	}
	dd.target = filepath.Clean(chosen)
	dd.errorText = ""
	dd.inspectedPath = ""
}

func (a *App) startDataDirChange() {
	dd := &a.settings.dataDir
	if dd.running {
		return
	}
	srcDir := ""
	if a.settings.dirError == nil {
		srcDir = a.settings.dir
	}
	dstDir, err := storage.ValidateDataDirChange(srcDir, dd.target)
	if err != nil {
		dd.errorText = a.dataDirErrorMessage(err)
		return
	}
	mode := dd.mode
	if srcDir == "" {
		mode = dataDirModeSwitch
	}
	dd.errorText = ""
	dd.running = true
	dd.job = &dataDirJob{
		srcDir:      srcDir,
		dstDir:      dstDir,
		mode:        mode,
		removeOld:   mode == dataDirModeMigrate && dd.removeOld,
		prepareLock: dd.prepareLock,
	}
	dd.effect = ui.NewEffectKeyed(runDataDirJob)
}

func runDataDirJob(ctx context.Context, job *dataDirJob) (dataDirResult, error) {
	if err := ctx.Err(); err != nil {
		return dataDirResult{}, err
	}
	var commitLock, rollbackLock func()
	if job.prepareLock != nil {
		var err error
		commitLock, rollbackLock, err = job.prepareLock(job.dstDir)
		if err != nil {
			return dataDirResult{}, err
		}
	}
	committed := false
	defer func() {
		if !committed && rollbackLock != nil {
			rollbackLock()
		}
	}()

	if job.mode == dataDirModeMigrate {
		if err := storage.MigrateData(job.srcDir, job.dstDir); err != nil {
			return dataDirResult{}, err
		}
	} else {
		if err := storage.EnsureWritableDir(job.dstDir); err != nil {
			return dataDirResult{}, err
		}
	}
	opened, err := store.Open(job.dstDir)
	if err != nil {
		return dataDirResult{}, err
	}
	if err := storage.SetCustomDir(job.dstDir); err != nil {
		return dataDirResult{}, err
	}
	if commitLock != nil {
		commitLock()
	}
	committed = true

	var cleanupErr error
	if job.mode == dataDirModeMigrate && job.removeOld && job.srcDir != "" {
		cleanupErr = storage.RemoveOldData(job.srcDir)
	}
	return dataDirResult{
		dir:        job.dstDir,
		mode:       job.mode,
		store:      opened,
		cleanupErr: cleanupErr,
	}, nil
}

func (a *App) declareDataDirEffects() {
	dd := &a.settings.dataDir
	if !dd.running || dd.effect == nil {
		return
	}
	ui.Part("data-dir-change")
	ui.Effect(dd.effect, dd.job)
	if result, err, ok := dd.effect.Take(); ok {
		dd.running = false
		dd.effect = nil
		dd.job = nil
		if err != nil {
			dd.errorText = a.dataDirErrorMessage(err)
			return
		}
		a.finishDataDirChange(result)
	}
}

func (a *App) finishDataDirChange(result dataDirResult) {
	dd := &a.settings.dataDir
	if result.store != nil {
		a.Svc.History = result.store.History()
		a.Svc.Collections = result.store.Collections()
		a.Svc.Environments = result.store.Environments()
		a.Svc.Settings = result.store.Settings()
	}
	a.settings.dir = result.dir
	a.settings.restorePages = readPageSession(result.dir).Enabled
	a.settings.dirError = nil
	if defaultDir, err := storage.DefaultDir(); err == nil {
		dd.defaultDir = defaultDir
	}

	// Reload auxiliary disk-backed feature stores lazily on next access.
	a.p1.initialized = false
	a.p1.globals = nil
	a.p1.certs = nil
	a.p1.cookies = nil
	a.p1.globalsUI = globalsUIState{}
	a.p1.mtlsUI = mtlsUIState{}
	a.p1.cookiesUI = cookieManagerState{}

	if a.mockserver.mgr != nil {
		a.mockserver.mgr.StopAll()
	}
	a.mockserver.loaded = false
	a.mockserver.dir = ""
	a.mockserver.store = nil
	a.mockserver.servers = nil
	a.mockserver.selectedID = ""
	a.mockserver.logs = nil

	a.loadtest.loaded = false
	a.loadtest.plans = nil
	a.loadtest.selected = 0
	a.loadtest.syncedPlanID = ""
	a.loadtest.report = nil

	a.plugins.registry = nil
	a.plugins.selectedID = ""

	a.breadcrumb.route = nil
	a.breadcrumb.revision = 0
	a.collections.keys = nil
	a.collections.all = nil
	a.collections.visible = nil
	a.collections.filtered = nil
	a.collections.ready = false
	a.collections.workspaceID = ""
	a.collections.settings = nil
	a.collections.runner.open = false
	a.collections.runner.presets = collectionRunnerPresets{}
	a.collectionWorkspace.selectedID = ""

	a.env.drafts = nil
	a.env.selected = ""

	a.history.index = nil
	a.history.keys = nil
	a.history.entries = nil
	a.history.revision = 0
	a.history.ready = false
	a.history.rows = nil

	a.settings.sync = syncState{}
	a.loadSyncSettings()

	if result.mode == dataDirModeSwitch {
		a.tabs = nil
		a.active = 0
		a.NewTab()
	} else {
		// Keep open request tabs during migration; drop any collection settings
		// tabs whose collection no longer exists.
		kept := a.tabs[:0]
		for _, tab := range a.tabs {
			if tab.Kind == collectionSettingsTabKind {
				if _, ok := a.Svc.Collections.Get(tab.CollectionID); !ok {
					continue
				}
			}
			kept = append(kept, tab)
		}
		a.tabs = kept
		if len(a.tabs) == 0 {
			a.active = 0
			a.NewTab()
		} else if a.active >= len(a.tabs) {
			a.active = len(a.tabs) - 1
		}
	}

	a.ApplySettings(a.Svc.Settings.Get())

	dd.open = false
	dd.target = ""
	dd.errorText = ""
	dd.inspectedPath = ""
	dd.inspected = storage.DirStatus{}

	if result.cleanupErr != nil {
		a.Toast(a.S.Settings.DataDirCleanupWarning, result.cleanupErr.Error(), ui.ToastError)
		return
	}
	a.Toast(a.S.Settings.DataDirUpdated, result.dir, ui.ToastSuccess)
}

func (a *App) dataDirErrorMessage(err error) string {
	s := &a.S.Settings
	switch {
	case errors.Is(err, storage.ErrEnvOverride):
		return s.DataDirEnvOverride
	case errors.Is(err, storage.ErrEmptyPath):
		return s.DataDirErrEmpty
	case errors.Is(err, storage.ErrNotAbsolute):
		return s.DataDirErrNotAbsolute
	case errors.Is(err, storage.ErrSameDir):
		return s.DataDirErrSame
	case errors.Is(err, storage.ErrNestedDir):
		return s.DataDirErrNested
	case errors.Is(err, storage.ErrParentDir):
		return s.DataDirErrParent
	case errors.Is(err, storage.ErrNotDirectory):
		return s.DataDirErrNotDirectory
	case errors.Is(err, singleinstance.ErrAlreadyRunning):
		return s.DataDirErrInUse
	default:
		return err.Error()
	}
}
