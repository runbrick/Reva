package gui

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"

	"github.com/runbrick/reva/internal/format"
	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/gui/themes"
	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/mcp"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
	"github.com/runbrick/reva/internal/update"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

const settingsVersion = update.Current

// settingsState holds the page's controls and folder-reveal effect.
type settingsState struct {
	initialized                bool
	section                    studioSettingsSection
	shortcuts                  shortcutEditor
	current                    model.Settings
	language                   i18n.Lang
	allowMultipleInstances     bool
	restorePages               bool
	closeToTray                bool
	followRedirects, verifyTLS bool
	timeout                    int
	dir                        string
	dirError                   error
	reveal                     *ui.EffectState[struct{}, string]
	check                      func(context.Context) (update.Release, error)
	checking                   *ui.EffectState[settingsUpdate, string]
	startupCheckEnabled        bool
	startupCheckStarted        bool
	latest                     settingsUpdate
	checkError                 error
	checked                    bool
	updateConfirm              bool
	install                    func(context.Context, func(update.InstallProgress)) error
	installing                 *ui.EffectState[struct{}, string]
	installMailbox             *updateProgressMailbox
	installWake                *ui.EffectState[struct{}, int]
	installProgress            update.InstallProgress
	installHasProgress         bool
	installProgressSeq         int
	installError               error
	quit                       func()
	restartFailed              bool
	sync                       syncState
	dataDir                    dataDirState
	previewFormat              string
	previewLang                i18n.Lang
	previewLabels              []string
	railSwitchFormat           string
	railSwitchLang             i18n.Lang
	railSwitchLabels           [railItemCount]string
	railVisible                [railItemCount]bool
	diagnostics                update.Diagnostics
	diagnosticsCached          update.Diagnostics
	diagVersionText            string
	diagPlatformText           string
	diagFrameworkText          string
	diagGoText                 string
	diagReport                 string
	aboutCopied                bool
}

type settingsUpdate struct {
	release update.Release
	offer   update.Offer
}

type updateProgressMailbox struct {
	mu      sync.Mutex
	ready   chan struct{}
	latest  update.InstallProgress
	pending bool
	closed  bool
}

func newUpdateProgressMailbox() *updateProgressMailbox {
	return &updateProgressMailbox{ready: make(chan struct{}, 1)}
}

func (m *updateProgressMailbox) publish(progress update.InstallProgress) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	m.latest = progress
	m.pending = true
	select {
	case m.ready <- struct{}{}:
	default:
	}
}

func (m *updateProgressMailbox) drain(closed bool) (update.InstallProgress, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = m.closed || closed
	progress, changed := m.latest, m.pending
	m.pending = false
	select {
	case <-m.ready:
	default:
	}
	return progress, changed
}

func (a *App) ConfigureUpdates(quit func(), restartFailed bool) {
	a.settings.quit, a.settings.restartFailed = quit, restartFailed
}

// EnableStartupUpdateCheck starts a single background release check on the
// first paint. Tests leave it off so headless runs never hit the network.
func (a *App) EnableStartupUpdateCheck() {
	a.settings.startupCheckEnabled = true
}

func (a *App) startUpdateCheck() {
	state := &a.settings
	if state.checking != nil {
		return
	}
	check := state.check
	if check == nil {
		check = update.Check
	}
	state.checked, state.checkError, state.latest = false, nil, settingsUpdate{}
	state.checking = ui.NewEffect[settingsUpdate, string](func(ctx context.Context) (settingsUpdate, error) {
		release, err := check(ctx)
		return settingsUpdate{release: release, offer: release.Offer()}, err
	})
}

func (a *App) hasAvailableUpdate() bool {
	state := &a.settings
	return state.checked && state.checkError == nil && update.Newer(settingsVersion, state.latest.release.Version)
}

func (a *App) canInstallUpdate() bool {
	state := &a.settings
	return state.quit != nil && (state.latest.offer.Available() || state.install != nil)
}

func (a *App) openUpdateDialog() {
	a.settings.updateConfirm = true
	a.settings.installError = nil
}

var settingsFontSizes = []string{themes.FontSizeSmall, themes.FontSizeMedium, themes.FontSizeLarge}
var settingsWorkbenchLayouts = []string{model.WorkbenchLayoutHorizontal, model.WorkbenchLayoutVertical}
var settingsFolderClickModes = []bool{true, false}
var settingsHistoryLimits = []int{50, 100, 200, 500, 1000}
var settingsTimeouts = []int{10, 30, 60, 120, 300, model.NoTimeout}

func (a *App) declareSettingsEffects() {
	state := &a.settings
	if state.startupCheckEnabled && !state.startupCheckStarted {
		state.startupCheckStarted = true
		a.startUpdateCheck()
	}
	if state.reveal != nil {
		ui.Effect(state.reveal, state.dir)
		if _, err, ok := state.reveal.Take(); ok {
			state.reveal = nil
			if err != nil {
				a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
			}
		}
	}
	if state.checking != nil {
		ui.Effect(state.checking, update.Feed)
		if release, err, ok := state.checking.Take(); ok {
			state.checking = nil
			state.latest, state.checkError, state.checked = release, err, true
		}
	}
	if state.installing != nil {
		ui.Effect(state.installing, state.latest.release.Version)
		if _, err, ok := state.installing.Take(); ok {
			if state.installMailbox != nil {
				if progress, changed := state.installMailbox.drain(true); changed {
					state.installProgress = progress
					state.installHasProgress = true
				}
			}
			state.installing, state.installError = nil, err
			if err != nil {
				state.updateConfirm = true
			}
			state.installMailbox, state.installWake = nil, nil
		} else if state.installWake != nil {
			if _, _, ok := state.installWake.Take(); ok {
				if progress, changed := state.installMailbox.drain(false); changed {
					state.installProgress = progress
					state.installHasProgress = true
				}
				state.installProgressSeq++
			}
			ui.Part("update-progress")
			ui.Effect(state.installWake, state.installProgressSeq)
		}
	}
	if state.restartFailed {
		state.restartFailed = false
		a.Toast(a.S.Settings.InstallFailed, a.S.Settings.UpdateRestored, ui.ToastError)
	}
	a.declareSync()
	a.declareDataDirEffects()
}

func (a *App) openSettings() { a.Main = PageSettings }

// settingsDialog declares the settings page's optional dialogs.
func (a *App) settingsDialog() {
	a.shortcutRecordingDialog()
	a.syncDialog()
	a.updateDialog()
	a.dataDirDialog()
}

func (a *App) updateDialog() {
	state, s, theme := &a.settings, &a.S.Settings, ui.PageTheme()
	busy := state.installing != nil
	canInstall := a.canInstallUpdate()
	ui.Modal(&state.updateConfirm, s.UpdateConfirm, ui.ModalSpec{Width: Space6 * 25, NoClose: busy}, func() {
		switch {
		case busy:
			a.updateInstallProgress()
		case state.installError != nil:
			ui.Wrap(s.InstallFailed + ": " + state.installError.Error()).Color(theme.Danger)
		default:
			if version := state.latest.release.Version; version != "" {
				ui.Row().FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
					ui.Text(s.UpdateAvailable + " v" + version).Bold().Color(theme.Success).Shrink(0)
					ui.Text(fmt.Sprintf(s.UpdateCurrentVersion, settingsVersion)).FontSize(theme.Metrics.FontSizeS).Muted().Grow(1).MinWidth(0).Ellipsis()
				})
			}
			ui.Key("update-notes")
			a.updateNotesBox(state.latest.release.Notes)
			if canInstall {
				ui.Wrap(s.RestartWarning).FillWidth().FontSize(theme.Metrics.FontSizeS).Muted()
			} else {
				ui.Wrap(s.UpdateManualOnly).FillWidth().FontSize(theme.Metrics.FontSizeS).Muted()
			}
		}
	}, func() {
		if busy {
			return
		}
		if ui.Button(s.Cancel).Outline().Clicked() {
			state.updateConfirm = false
		}
		if canInstall {
			if ui.Button(s.InstallUpdate).Icon(icons.Download).Clicked() {
				ui.After(func() {
					install := state.install
					if install == nil {
						install = state.latest.offer.InstallWithProgress
					}
					quit := state.quit
					mailbox := newUpdateProgressMailbox()
					state.updateConfirm = false
					state.installError = nil
					state.installProgress = update.InstallProgress{}
					state.installHasProgress = false
					state.installProgressSeq = 0
					state.installMailbox = mailbox
					state.installWake = ui.NewEffect[struct{}, int](func(ctx context.Context) (struct{}, error) {
						select {
						case <-ctx.Done():
							return struct{}{}, ctx.Err()
						case <-mailbox.ready:
							return struct{}{}, nil
						}
					})
					state.installing = ui.NewEffect[struct{}, string](func(ctx context.Context) (struct{}, error) {
						err := install(ctx, mailbox.publish)
						if err == nil {
							quit()
						}
						return struct{}{}, err
					})
				})
			}
		} else if state.latest.release.URL != "" {
			if ui.Button(s.OpenRelease).Icon(icons.ExternalLink).Clicked() {
				ui.After(func() {
					state.updateConfirm = false
					if err := app.OpenURL(state.latest.release.URL); err != nil {
						a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
					}
				})
			}
		}
	})
}

type updateInstallDisplay struct {
	stage       string
	detail      string
	fraction    float32
	determinate bool
}

func (a *App) updateInstallDisplay() updateInstallDisplay {
	state, s := &a.settings, &a.S.Settings
	view := updateInstallDisplay{stage: s.UpdateConnecting}
	if !state.installHasProgress {
		return view
	}
	progress := state.installProgress
	switch progress.Stage {
	case update.StageDownloading:
		view.stage = s.UpdateDownloading
		if progress.Total > 0 {
			view.determinate = true
			view.fraction = progress.Fraction()
			pct := int(view.fraction * 100)
			view.detail = fmt.Sprintf("%s / %s · %d%%", format.ByteSize(progress.Downloaded), format.ByteSize(progress.Total), pct)
		} else if progress.Downloaded > 0 {
			view.detail = format.ByteSize(progress.Downloaded)
		}
	case update.StagePreparing:
		view.stage = s.UpdatePreparing
		view.determinate = true
		view.fraction = 1
		view.detail = "100%"
	}
	return view
}

func (a *App) statusBarUpdateProgress() {
	theme, s := ui.PageTheme(), &a.S.Settings
	view := a.updateInstallDisplay()
	fontSize := min(theme.Metrics.FontSizeS, 11)
	ui.Key("sb-update-progress")
	ui.Row().Gap(Space2).Items(ui.Center).Shrink(0).Children(func() {
		ui.Icon(icons.Download).Size(12, 12).Color(theme.Primary).Shrink(0)
		ui.Text(view.stage).FontSize(fontSize).Muted().Shrink(0)
		bar := ui.Progress(view.fraction).Width(Space6 * 3).Height(4).Label(s.UpdateProgress)
		if !view.determinate {
			bar.Indeterminate()
		}
		if view.detail != "" {
			ui.Text(view.detail).FontSize(fontSize).Muted().Mono().Shrink(0)
		}
	})
}

func (a *App) updateInstallProgress() {
	s, theme := &a.S.Settings, ui.PageTheme()
	view := a.updateInstallDisplay()
	ui.Column().FillWidth().Gap(Space3).Children(func() {
		ui.Wrap(s.InstallingUpdate).FillWidth()
		ui.Column().FillWidth().Gap(Space2).Children(func() {
			ui.Row().FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
				if a.settings.installHasProgress && a.settings.installProgress.Stage == update.StagePreparing {
					ui.Spinner()
				}
				ui.Text(view.stage).FontSize(theme.Metrics.FontSizeS).Muted().Grow(1).MinWidth(0).Ellipsis()
				if view.detail != "" {
					ui.Text(view.detail).FontSize(theme.Metrics.FontSizeS).Muted().Mono().Shrink(0)
				}
			})
			bar := ui.Progress(view.fraction).FillWidth().Label(s.UpdateProgress)
			if !view.determinate {
				bar.Indeterminate()
			}
		})
	})
}

func (a *App) ensureSettingsInitialized() {
	state := &a.settings
	if state.initialized {
		return
	}
	state.dir, state.dirError = storage.Dir()
	state.restorePages = readPageSession(state.dir).Enabled
	state.dataDir.defaultDir, _ = storage.DefaultDir()
	a.loadSyncSettings()
	state.initialized = true
}

func (a *App) settingsPage() {
	state := &a.settings
	a.ensureSettingsInitialized()
	state.current = a.Svc.Settings.Get()
	mode := themes.Appearance(state.current.Theme)
	fontSize := themes.FontSize(state.current.FontSize)
	workbenchLayout := model.NormalizedWorkbenchLayout(state.current.WorkbenchLayout)
	state.language = i18n.Lang(state.current.Language)
	state.allowMultipleInstances = state.current.AllowMultipleInstances
	state.closeToTray = !state.current.DisableCloseToTray
	for id := range railItemCount {
		state.railVisible[id] = !id.hidden(state.current.HiddenRail)
	}
	if state.railSwitchFormat != a.S.Settings.ShowRailItem || state.railSwitchLang != a.S.Lang {
		state.railSwitchFormat = a.S.Settings.ShowRailItem
		state.railSwitchLang = a.S.Lang
		for id := range railItemCount {
			state.railSwitchLabels[id] = fmt.Sprintf(a.S.Settings.ShowRailItem, id.label(a.S))
		}
	}
	state.followRedirects, state.verifyTLS = !state.current.NoFollowRedirects, !state.current.InsecureTLS
	state.timeout = state.current.RequestTimeoutSec
	if state.timeout == 0 {
		state.timeout = 60
	}
	s := &a.S.Settings
	theme := ui.PageTheme()
	appearance := func() {
		settingsCard(s.Appearance, func() {
			settingsRow(s.Theme, s.ThemeDescription, func() {
				a.themeModeControl(mode)
			})
			ui.Divider()
			settingsRow(s.FontSize, s.FontSizeDescription, func() {
				if ui.Choice(&fontSize, settingsFontSizes, a.settingsFontSizeLabel).Changed() {
					state.current.FontSize = fontSize
					a.saveSettingsAfter(state.current)
				}
			})
			ui.Divider()
			settingsRow(s.WorkbenchLayout, s.WorkbenchLayoutDescription, func() {
				if ui.Choice(&workbenchLayout, settingsWorkbenchLayouts, a.settingsWorkbenchLayoutLabel).Changed() {
					state.current.WorkbenchLayout = workbenchLayout
					a.saveSettingsAfter(state.current)
				}
			})
			ui.Divider()
			settingsRow(s.FolderClickMode, "", func() {
				if ui.Choice(&state.current.SingleClickFolders, settingsFolderClickModes, a.settingsFolderClickLabel).Changed() {
					a.saveSettingsAfter(state.current)
				}
			})
			ui.Divider()
			settingsRow(s.Language, s.LanguageDescription, func() {
				if ui.Choice(&state.language, i18n.Langs, a.settingsLanguageLabel).Changed() {
					state.current.Language = string(state.language)
					a.saveSettingsAfter(state.current)
				}
			})
			ui.Divider()
			settingsRow(s.AllowMultipleInstances, s.AllowMultipleInstancesDescription, func() {
				if ui.Switch(&state.allowMultipleInstances, "").Label(s.AllowMultipleInstances).Changed() {
					state.current.AllowMultipleInstances = state.allowMultipleInstances
					a.saveSettingsAfter(state.current)
				}
			})
			ui.Divider()
			settingsRow(s.RestorePages, s.RestorePagesDescription, func() {
				if ui.Switch(&state.restorePages, "").Label(s.RestorePages).Changed() {
					ui.After(a.saveRestorePreference)
				}
			})
		})
	}
	requests := func() {
		settingsCard(s.Requests, func() {
			settingsRow(s.Timeout, s.TimeoutDescription, func() {
				if ui.Select(&state.timeout, settingsTimeouts, a.settingsTimeoutLabel).
					Label(s.Timeout).Width(Space6 * 6).Changed() {
					state.current.RequestTimeoutSec = state.timeout
					a.saveSettingsAfter(state.current)
				}
			})
			ui.Divider()
			settingsRow(s.FollowRedirects, s.FollowRedirectsDescription, func() {
				if ui.Switch(&state.followRedirects, "").Label(s.FollowRedirects).Changed() {
					state.current.NoFollowRedirects = !state.followRedirects
					a.saveSettingsAfter(state.current)
				}
			})
			ui.Divider()
			settingsRow(s.VerifyTLS, s.VerifyTLSDescription, func() {
				if ui.Switch(&state.verifyTLS, "").Label(s.VerifyTLS).Changed() {
					state.current.InsecureTLS = !state.verifyTLS
					a.saveSettingsAfter(state.current)
				}
			})
			ui.Divider()
			settingsRow(s.StripJSONComments, s.StripJSONCommentsDescription, func() {
				if ui.Switch(&state.current.StripJSONComments, "").Label(s.StripJSONComments).Changed() {
					a.saveSettingsAfter(state.current)
				}
			})
			if state.current.InsecureTLS {
				ui.Wrap(s.TLSWarning).FillWidth().FontSize(theme.Metrics.FontSizeS).Color(a.palette.Warning)
			}
			ui.Divider()
			settingsRow(s.ModuleURLs, s.ModuleURLsDescription, func() {
				enabled := !state.current.DisableModuleURLs
				if ui.Switch(&enabled, "").Label(s.ModuleURLs).Changed() {
					state.current.DisableModuleURLs = !enabled
					a.saveSettingsAfter(state.current)
				}
			})
		})
		settingsCard(s.History, func() {
			settingsRow(s.HistoryLimit, s.HistoryDescription, func() {
				if ui.Select(&state.current.HistoryLimit, settingsHistoryLimits, a.settingsHistoryLabel).
					Label(s.HistoryLimit).Width(Space6 * 6).Changed() {
					a.saveSettingsAfter(state.current)
				}
			})
		})
		a.p1RequestSettings()
	}
	data := func() {
		a.dataDirectoryCard()
		a.mcpSettingsCard()
		a.syncSettings()
	}
	about := func() {
		a.aboutSection()
	}
	a.studioSettingsPage(mode, appearance, requests, data, about)
}

func (a *App) traySettingsCard() {
	state, s := &a.settings, &a.S.Settings
	settingsCard(s.SystemTray, func() {
		settingsRow(s.CloseToTray, s.CloseToTrayDescription, func() {
			if ui.Switch(&state.closeToTray, "").Label(s.CloseToTray).Changed() {
				state.current.DisableCloseToTray = !state.closeToTray
				a.saveSettingsAfter(state.current)
			}
		})
	})
}

func (a *App) railVisibilitySettingsCard() {
	state, s, theme := &a.settings, &a.S.Settings, ui.PageTheme()
	ui.Column().FillWidth().PadX(Space4).PadY(Space3).Gap(Space1).
		Background(theme.Card).Border(1, theme.Border).Radius(theme.Metrics.RadiusSurface).Children(func() {
		ui.Row().FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
			ui.Text(s.NavigationRail).FontSize(theme.Metrics.FontSizeM).Bold().Grow(1).Ellipsis()
			if ui.Button(s.ResetRail).Small().Outline().Disabled(!state.current.HiddenRail.AnyHidden()).Clicked() {
				state.current.HiddenRail = model.RailHidden{}
				a.saveSettingsAfter(state.current)
			}
		})
		ui.Wrap(s.NavigationRailDescription).FillWidth().Muted().FontSize(theme.Metrics.FontSizeS)
		for rowStart := railItemID(0); rowStart < railItemCount; rowStart += 2 {
			ui.Row().FillWidth().Height(1).Background(a.palette.BorderSubtle)
			ui.KeyInt(int(rowStart))
			ui.Row().FillWidth().Gap(Space4).PadY(Space1).Items(ui.Center).Children(func() {
				a.railVisibilityToggleCell(rowStart)
				if next := rowStart + 1; next < railItemCount {
					a.railVisibilityToggleCell(next)
				} else {
					ui.Row().Basis(0).Grow(1).MinWidth(0)
				}
			})
		}
	})
}

func (a *App) railVisibilityToggleCell(id railItemID) {
	state, theme := &a.settings, ui.PageTheme()
	label := id.label(a.S)
	experimental := id.experimental()
	ui.Key(id.key())
	ui.Row().Basis(0).Grow(1).MinWidth(0).Gap(Space2).Items(ui.Center).Children(func() {
		ui.Key("label")
		info := ui.Row().Grow(1).MinWidth(0).Gap(Space2).Items(ui.Center)
		if experimental {
			info.Hit(keyID("info"), label).Tooltip(a.S.Settings.Experimental)
		}
		info.Children(func() {
			ui.Icon(id.icon()).Size(Space4, Space4).Color(theme.MutedForeground)
			ui.Text(label).MinWidth(0).Ellipsis()
			if experimental {
				ui.Key("badge")
				a.experimentalBadge()
			}
			ui.Spacer()
		})
		sw := ui.Switch(&state.railVisible[id], "").Label(state.railSwitchLabels[id])
		if experimental {
			sw.Tooltip(a.S.Settings.Experimental)
		}
		if sw.Changed() {
			id.setHidden(&state.current.HiddenRail, !state.railVisible[id])
			a.saveSettingsAfter(state.current)
		}
	})
}

func (a *App) experimentalBadge() {
	theme := ui.PageTheme()
	color := a.palette.Warning
	ui.Row().Shrink(0).Items(ui.Center).PadX(Space2).Radius(theme.Metrics.RadiusItem()).
		Background(color.WithAlpha(0.16)).Border(1, color.WithAlpha(0.45)).Children(func() {
		ui.Text(a.S.Settings.Experimental).FontSize(theme.Metrics.FontSizeS).Bold().Color(color)
	})
}

// settingsCard and settingsRow adapt Viva's settings-row recipe to grouped controls.
func settingsCard(title string, body func()) {
	theme := ui.PageTheme()
	ui.Column().FillWidth().PadX(Space4).PadY(Space2+2).
		Background(theme.Card).Border(1, theme.Border).Radius(theme.Metrics.RadiusSurface).Children(func() {
		ui.Text(title).FontSize(theme.Metrics.FontSizeM).Bold().MarginBottom(Space1)
		body()
	})
}

func settingsRow(title, description string, control func()) {
	ui.Row().FillWidth().Gap(Space4).PadY(Space1 + 2).Items(ui.Center).Children(func() {
		ui.Column().Grow(1).Gap(Space1).Children(func() {
			ui.Text(title)
			if description != "" {
				ui.Wrap(description).FillWidth().Muted().FontSize(ui.PageTheme().Metrics.FontSizeS)
			}
		})
		ui.Row().Shrink(0).Gap(Space2).Items(ui.Center).Children(control)
	})
}

// Save outside declaration so the following paint uses the new strings and theme.
func (a *App) saveSettingsAfter(s model.Settings) {
	ui.After(func() {
		a.saveSettings(s)
	})
}

func (a *App) saveSettings(s model.Settings) bool {
	if err := a.Svc.Settings.Save(s); err != nil {
		a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
		return false
	}
	a.ApplySettings(s)
	return true
}

func (a *App) settingsFontSizeLabel(size string) string {
	switch themes.FontSize(size) {
	case themes.FontSizeSmall:
		return a.S.Settings.FontSizeSmall
	case themes.FontSizeLarge:
		return a.S.Settings.FontSizeLarge
	default:
		return a.S.Settings.FontSizeMedium
	}
}

func (a *App) settingsFolderClickLabel(singleClick bool) string {
	if singleClick {
		return a.S.Settings.FolderSingleClick
	}
	return a.S.Settings.FolderDoubleClick
}

func (a *App) settingsLanguageLabel(lang i18n.Lang) string {
	if lang == i18n.En {
		return a.S.Settings.English
	}
	return a.S.Settings.Chinese
}

func (a *App) settingsHistoryLabel(limit int) string {
	switch limit {
	case 50:
		return "50"
	case 100:
		return "100"
	case 200:
		return "200"
	case 500:
		return "500"
	case 1000:
		return "1000"
	}
	return ""
}

func (a *App) settingsWorkbenchLayoutLabel(layout string) string {
	if layout == model.WorkbenchLayoutVertical {
		return a.S.Settings.LayoutVertical
	}
	return a.S.Settings.LayoutHorizontal
}

func (a *App) settingsTimeoutLabel(seconds int) string {
	switch seconds {
	case 10:
		return "10"
	case 30:
		return "30"
	case 60:
		return "60"
	case 120:
		return "120"
	case 300:
		return "300"
	case model.NoTimeout:
		return a.S.Settings.NoTimeout
	}
	return ""
}

func revealSettingsFolder(ctx context.Context, dir string) (struct{}, error) {
	if err := ctx.Err(); err != nil {
		return struct{}{}, err
	}
	path, err := filepath.Abs(dir)
	if err == nil {
		err = app.RevealPath(path)
	}
	return struct{}{}, err
}

// mcpSettingsCard renders the MCP Server client configuration card in Settings -> Data.
func (a *App) mcpSettingsCard() {
	theme, labels := ui.PageTheme(), a.S.MCP
	dir := a.settings.dir
	cfgJSON := mcp.ClientConfigJSON("reva-mcp", dir)
	studioCard(labels.Title, icons.SquareTerminal, func() {
		ui.Wrap(labels.Description).FillWidth().Muted().FontSize(theme.Metrics.FontSizeS)
		ui.Text(labels.ToolsLabel).FontSize(theme.Metrics.FontSizeS).Muted().Ellipsis()
		ui.Paragraph(cfgJSON, 8).Mono().FillWidth().Pad(Space2).
			FontSize(theme.Metrics.FontSizeS).Background(theme.Muted).Radius(theme.Metrics.RadiusControl)
		ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
			ui.Text(labels.StdioHint).FontSize(theme.Metrics.FontSizeS).Muted().Grow(1).Ellipsis()
			if ui.Button(labels.CopyConfig).Icon(icons.Copy).Outline().Clicked() {
				snippet := cfgJSON
				ui.After(func() {
					if err := app.SetClipboardText(snippet); err != nil {
						a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
						return
					}
					a.Toast(labels.Copied, labels.Title, ui.ToastSuccess)
				})
			}
		})
	})
}
