// Package gui is Reva's user interface, written with Viva.
//
// The App owns the window layout and the send pipeline. Every feature lives
// in its own file and owns its own state struct and draw functions:
//
//	request.go      request editor (method, URL, params, headers, body, auth)
//	response.go     response viewer (status, time, size, headers, body)
//	history.go      history sidebar pane
//	collections.go  collections sidebar pane and "save request" dialog
//	env.go          environment selector, editor and Vars()
//	importer.go     import (Postman / curl) button and dialog
//	settings.go     settings button and dialog (theme, language, history limit)
//	tabs.go         request tab bar and OpenRequest
//	scripts.go      pre-request / test script hooks
//
// A feature PR edits its own file(s) and does not change app.go; if it needs
// a new hook from the shell, it says so in its PR description.
package gui

import (
	"context"
	"net/http"
	"runtime"
	"time"
	"weak"

	"github.com/runbrick/reva/internal/execution"
	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/gui/themes"
	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/mtls"
	"github.com/runbrick/reva/internal/service"
	"github.com/runbrick/reva/internal/service/request"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type tabKind uint8

const (
	requestTabKind tabKind = iota
	collectionSettingsTabKind
)

// Tab is a request with its latest result, or a collection/folder configuration.
type Tab struct {
	ID       int
	Kind     tabKind
	TargetID string // folder ID for configuration; empty means collection root
	Request  model.Request
	Response *model.Response
	// Err is the transport error of the last send, if any.
	Err     string
	Sending bool
	// CollectionID is the collection the request was opened from or saved
	// to; empty for an unsaved request.
	CollectionID string
	// Dirty is set by editors when the request changes after load/save.
	Dirty bool
	// Tests are the results of the last test script run (scripts.go).
	Tests []TestResult

	job             *sendJob
	send            *ui.EffectState[sendResult, sendKey]
	sse             *sseState
	failedRedirects *model.Response
	failedTrace     *model.RequestTrace
	diagnostics     responseDiagnosticsState
	responseContext tabResponseContext
}

// TestResult is one assertion reported by a test script.
type TestResult struct {
	Name   string
	Passed bool
	Error  string
}

type sendJob struct {
	req           model.Request
	vars          []model.KV
	plan          *execution.Plan
	cookieSession *request.CookieSession
	persistentJar http.CookieJar
	certs         []mtls.CertEntry
	responseEnv   responseEnvironment
}

type sendKey struct {
	job    *sendJob
	stream *sseMailbox
}

type sendResult struct {
	job    *sendJob
	result execution.Result
}

// Section is what the left rail selects: the list shown in the sidebar.
type Section int

const (
	SectionAPIs         Section = iota // collections tree, the default
	SectionEnvironments                // environment list and editor
	SectionSettings                    // settings page
)

// Sections lists the rail items in display order.
var Sections = []Section{SectionAPIs, SectionEnvironments, SectionSettings}

// MainPage is what the titlebar navigation selects: the main area's content.
type MainPage int

const (
	PageWorkbench   MainPage = iota // sidebar + request tabs + editor + response
	PageHistory                     // full-width history
	PageSettings                    // full-width settings
	PageToolbox                     // local developer tools
	PageMockServer                  // built-in self-hosted mock server
	PageLoadTest                    // JMeter-style load test workbench
	PageCapture                     // local HTTP proxy capture
	PagePlugins                     // plugin extension manager
	PageCollections                 // batch collection management
)

// Pages lists the titlebar navigation items in display order.
var Pages = []MainPage{PageWorkbench, PageHistory, PageSettings, PageToolbox, PageMockServer, PageLoadTest, PageCapture, PagePlugins, PageCollections}

// App is the whole application's UI state.
type App struct {
	Svc service.Services
	// S is the active string table; replace it to switch language.
	S               *i18n.Strings
	theme           ui.Theme
	palette         Palette
	themeMode       string
	lightTheme      string
	darkTheme       string
	activeThemeID   string
	fontSize        string
	workbenchLayout string
	hiddenRail      model.RailHidden
	themeSynced     bool
	syncedDark      bool
	// Platform is the OS the window runs on ("darwin", "windows", "linux");
	// tests set it to check each platform's titlebar.
	Platform string

	tabs   []*Tab
	active int
	nextID int

	// Section is the rail selection, Main the titlebar selection. Feature
	// code may set them (e.g. a settings shortcut sets Main = PageSettings).
	Section Section
	Main    MainPage

	sideSplit      ui.SplitterState
	mainSplit      ui.SplitterState
	mainSplitH     ui.SplitterState
	sideSplitPane  splitPane
	mainSplitPane  splitPane
	mainSplitHPane splitPane
	toaster        ui.Toaster

	// Feature state, one struct per feature file.
	request     requestState
	response    responseState
	history     historyState
	collections collectionsState
	env         envState
	importer    importerState
	settings    settingsState
	tabBarState tabsState
	breadcrumb  breadcrumbState
	scripts     scriptsState
	titlebar    titlebarState
	tray        trayState
	windowClose windowCloseState
	search      searchState
	websocket   websocketState
	grpc        grpcState
	toolbox     toolboxState
	p1          p1State
	mockserver  mockserverState
	loadtest    loadtestState
	capture     captureState
	plugins     pluginsState
	statusBar   statusBarState

	collectionWorkspace collectionWorkspaceState
	collectionManage    collectionManageState
}

// New builds a workbench with an editable request.
func New(svc service.Services) *App {
	a := NewDesktop(svc)
	a.NewTab()
	return a
}

// NewDesktop applies stored settings and leaves the workbench empty until
// the user opens a request or collection settings.
func NewDesktop(svc service.Services) *App {
	a := &App{Svc: svc, Platform: runtime.GOOS}
	a.sideSplit = ui.SplitterState{Pos: SidebarWidth}
	a.mainSplit = ui.SplitterState{Ratio: 0.5}
	a.mainSplitH = ui.SplitterState{Ratio: 0.5}
	a.ApplySettings(svc.Settings.Get())
	return a
}

// ApplySettings switches language, theme, and font size to those in s.
// Theme "system" follows the OS appearance (re-read every paint by syncTheme).
func (a *App) ApplySettings(s model.Settings) {
	a.S = i18n.For(i18n.Lang(s.Language))
	a.themeMode = themes.Appearance(s.Theme)
	a.lightTheme = themes.LightPreset(s.LightTheme, s.Theme)
	a.darkTheme = themes.DarkPreset(s.DarkTheme, s.Theme)
	a.fontSize = themes.FontSize(s.FontSize)
	a.workbenchLayout = model.NormalizedWorkbenchLayout(s.WorkbenchLayout)
	a.hiddenRail = s.HiddenRail
	a.ensureVisibleMain()
	a.syncTheme()
	a.syncTray()
}

// Dark reports whether the App currently paints with a dark theme.
func (a *App) Dark() bool {
	return themes.IsDark(a.themeMode, app.SystemAppearance() == app.AppearanceDark)
}

func (a *App) syncTheme() {
	systemDark := app.SystemAppearance() == app.AppearanceDark
	presetID, theme, palette, dark := themes.ResolveForSettings(a.themeMode, a.lightTheme, a.darkTheme, systemDark)
	a.activeThemeID = presetID
	a.syncedDark = dark
	a.themeSynced = true
	a.theme = themes.ApplyFontSize(theme, a.fontSize)
	a.palette = palette
	if dark {
		app.SetNativeAppearance(app.AppearanceDark)
	} else {
		app.SetNativeAppearance(app.AppearanceLight)
	}
}

// Config returns the window configuration for the App's page: a custom
// titlebar the app paints itself (titlebar.go), on every platform.
func (a *App) Config() app.Config {
	page := ui.NewPage(ui.PageConfig{View: a.Page, Theme: &a.theme})
	return desktop.Configure(page, a.configureTrayWindow(a.configureClipboardWatch(a.windowConfig(app.Config{
		Title: a.S.Common.AppName, Width: 1440, Height: 900, MinWidth: 960, MinHeight: 600,
	}))))
}

// Active returns the tab being edited, or nil on the empty startup page.
func (a *App) Active() *Tab {
	if len(a.tabs) == 0 {
		return nil
	}
	return a.tabs[a.active]
}

// Tabs returns the open tabs.
func (a *App) Tabs() []*Tab { return a.tabs }

// NewTab opens an empty request in a new tab and makes it active.
func (a *App) NewTab() *Tab {
	a.nextID++
	t := &Tab{ID: a.nextID, Request: model.NewRequest(storage.NewID())}
	t.send = ui.NewEffectKeyed(a.run)
	a.tabs = append(a.tabs, t)
	a.active = len(a.tabs) - 1
	return t
}

// CloseTab closes tab i, keeping at least one tab open.
func (a *App) CloseTab(i int) {
	if i < 0 || i >= len(a.tabs) {
		return
	}
	delete(a.collections.settings, a.tabs[i].ID)
	a.tabs = append(a.tabs[:i:i], a.tabs[i+1:]...)
	if len(a.tabs) == 0 {
		a.NewTab()
	}
	if a.active >= len(a.tabs) || a.active > i {
		a.active = max(0, a.active-1)
	}
}

// Send starts sending t's request with the current variables. The result
// arrives on a later paint; Cancel stops it.
func (a *App) Send(t *Tab) {
	if t == nil || t.Kind != requestTabKind {
		return
	}
	if t.Request.Method == model.MethodGRPC {
		a.invokeGRPC(t, a.grpcTab(t))
		return
	}
	col, _ := a.Svc.Collections.Get(t.CollectionID)
	settings := a.Svc.Settings.Get()
	p1 := a.ensureP1()
	scope := col
	if t.CollectionID == "" {
		scope, _ = a.tabCollection(t)
	}
	env, _ := a.activeEnvironment(scope)
	plan, err := execution.New(execution.Input{
		EnvironmentID: env.ID,
		URLScope:      &scope,
		Request:       t.Request,
		Collection:    col,
		Variables:     a.scopedVarsFor(t),
		Globals:       p1.globals.Enabled(),
		CookieJar:     p1.cookies,
		ModuleDir:     a.p1ModuleDir(),
		Settings:      settings,
	})
	if err != nil {
		t.resetResponseDiagnostics()
		a.authFailure(t, true)
		return
	}
	// Preserve immediate feedback and the previous response for script-free
	// invalid auth. Scripts can change auth variables, so those validate in Run.
	if !plan.HasPreScript() && plan.ValidateAuth() != nil {
		t.resetResponseDiagnostics()
		a.authFailure(t, false)
		return
	}
	if t.sse != nil {
		t.sse.release()
		if t.sse.status != 0 {
			delete(a.response.views, t.ID)
		}
		t.sse = nil
	}
	var persistentJar http.CookieJar
	if settings.PersistentCookies {
		persistentJar = p1.cookies
	}
	t.job = &sendJob{
		req:           plan.Request(),
		vars:          plan.Variables(),
		plan:          plan,
		cookieSession: a.manualCookieSessionFor(t),
		persistentJar: persistentJar,
		certs:         p1.certs.List(),
		responseEnv:   responseEnvironment{id: env.ID, name: env.Name, known: true},
	}
	t.Sending, t.Err, t.Response, t.Tests = true, "", nil, nil
	t.resetResponseDiagnostics()
	a.resetScripts(t)
}

// Cancel stops t's request in flight.
func (a *App) Cancel(t *Tab) {
	if t.Request.Method == model.MethodGRPC {
		if state := a.grpc.tabs[t.ID]; state != nil && state.job != nil {
			state.job = nil
			state.err = context.Canceled
		}
		return
	}
	if t.Sending {
		if t.sse != nil {
			t.sse.release()
			t.sse.disconnected = true
		}
		t.Sending = false
		t.Err = context.Canceled.Error()
		t.diagnostics.failure = responseFailureCanceled
	}
}

// Toast shows a short message.
func (a *App) Toast(title, description string, kind ui.ToastKind) {
	a.toaster.Show(title, description, kind)
}

func (a *App) run(ctx context.Context, key sendKey) (sendResult, error) {
	ctx = request.WithCookieSession(ctx, key.job.cookieSession)
	ctx = request.WithPersistentCookieJar(ctx, key.job.persistentJar)
	ctx = request.WithClientCerts(ctx, key.job.certs)
	if key.stream != nil {
		if sender, ok := a.Svc.Requests.(sseSender); ok {
			adapter := &ssePlanSender{sender: sender, raw: a.Svc.Requests, stream: key.stream}
			result := key.job.plan.Run(ctx, adapter)
			if result.Response == nil {
				result.Response = adapter.partial
			}
			return sendResult{job: key.job, result: result}, nil
		}
	}
	return sendResult{job: key.job, result: key.job.plan.Run(ctx, a.Svc.Requests)}, nil
}

// declareSends declares each sending tab's effect and applies results.
func (a *App) declareSends() {
	a.pruneResponseViews()
	for _, t := range a.tabs {
		if !t.Sending {
			continue
		}
		ui.KeyInt(t.ID)
		key := sendKey{job: t.job, stream: a.declareSSE(t)}
		ui.Effect(t.send, key)
		res, _, ok := t.send.Take()
		if !ok || res.job != t.job {
			continue
		}
		t.Sending = false
		r := res.result
		if t.sse != nil {
			t.sse.finish(r.Err)
			if t.sse.status == 0 {
				t.sse = nil
			}
		}
		a.applyScripts(t, r)
		t.diagnostics.record(r)
		entry := model.HistoryEntry{At: time.Now(), Request: r.HistoryRequest}
		if r.Err != nil {
			t.Err = r.Err.Error()
			if len(r.FailedRedirects) != 0 {
				t.failedRedirects = &model.Response{Redirects: r.FailedRedirects}
				t.Err = i18n.ResponseRedirectsFor(a.S.Lang).RequestFailed
			}
			if r.FailedTrace != nil && len(r.FailedTrace.Hops) > 0 {
				t.failedTrace = r.FailedTrace
			}
			if r.Err == execution.ErrModuleURL {
				t.Err = a.moduleErrorMessage()
			} else if r.Stage == execution.StageValidation {
				a.authFailure(t, false)
			}
			entry.Error = t.Err
			if res.job.cookieSession != nil && r.TransportStarted {
				entry.Error = a.S.Request.CookieSessionHistoryError
			}
		} else if r.Pre.Err != nil {
			t.Err = a.S.Scripts.PreScriptError
		}
		if r.Response != nil && (r.Err == nil || t.sse != nil) {
			t.Response = r.Response
			t.responseContext.origin = responseOrigin{response: weak.Make(r.Response), env: res.job.responseEnv}
			entry.StatusCode, entry.Duration = r.Response.StatusCode, r.Response.Duration
		}
		if !r.TransportStarted {
			continue
		}
		a.recordNetworkEvent(res.job, r)
		if err := a.saveHistoryResult(t, entry); err != nil {
			a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
		}
	}
}

// Page declares the whole window:
//
//	+----------------------------------------------------------------+
//	| titlebar: window controls, logo, page nav, search, env, user   |  titlebar.go
//	+------+-----------------+---------------------------------------+
//	| rail | sidebar (list)  | main: tabs / request / response       |
//	|      |                 |   or the History / Settings page      |
//	+------+-----------------+---------------------------------------+
func (a *App) Page() {
	if a.themeMode == "system" && (!a.themeSynced || a.Dark() != a.syncedDark) {
		a.syncTheme()
	}
	a.declareSends()
	ui.Key("request-downloads")
	a.requestDownloads()
	a.declareWebSockets()
	ui.Key("grpc")
	a.declareGRPC()
	a.declareCollectionRunner()
	a.declareToolbox()
	a.declareMockServer()
	a.declareLoadTest()
	a.declarePlugins()
	height := ui.PageBounds().Height - TitlebarHeight - StatusBarHeight
	ui.Column().Fill().Background(a.palette.Surface).Children(func() {
		a.titlebarStrip()
		ui.Row().FillWidth().Height(max(0, height)).Shrink(0).Children(func() {
			a.studioRail()
			switch a.Main {
			case PageHistory:
				ui.Column().Grow(1).FillHeight().Children(func() { a.historyPage() })
			case PageSettings:
				ui.Column().Grow(1).FillHeight().Children(func() { a.settingsPage() })
			case PageToolbox:
				a.toolboxPage()
			case PageMockServer:
				a.mockServerPage()
			case PageLoadTest:
				a.loadtestPage()
			case PageCapture:
				a.capturePage()
			case PagePlugins:
				a.pluginsPage()
			case PageCollections:
				a.collectionsManagePage()
			default:
				ui.Key("workbench-sidebar-split")
				a.sideSplitPane.declare(&a.sideSplit, false, 220, 640).
					Basis(0).Grow(1).MinWidth(0).FillHeight().Children(func() {
					ui.Column().Fill().Background(a.palette.Sidebar).Children(func() {
						a.sidebar()
					})
					a.sideSplitPane.divider(a.S.Shell.SidebarLabel)
					a.workbench()
				})
			}
		})
		a.statusBarStrip()
	})
	a.dialogs()
	a.searchPalette()
	ui.Toasts(&a.toaster)
}

// SelectSection shows section s: the Settings item opens the Settings page,
// the others the workbench with that section's list in the sidebar.
func (a *App) SelectSection(s Section) {
	if s == SectionSettings {
		a.Main = PageSettings
		return
	}
	a.Section, a.Main = s, PageWorkbench
}

func (a *App) sectionLabel(s Section) string {
	switch s {
	case SectionEnvironments:
		return a.S.Shell.Environments
	case SectionSettings:
		return a.S.Shell.Settings
	}
	return a.S.Shell.APIs
}

// sidebar shows the selected section's list.
func (a *App) sidebar() {
	ui.Column().Fill().Children(func() {
		switch a.Section {
		case SectionEnvironments:
			a.envSidebar()
		default:
			a.collectionsPane()
		}
	})
}

// workbench is the tab bar over the request editor and the response. While
// the Environments section is selected, the env PR's editor may take the
// whole area instead.
func (a *App) workbench() {
	if a.Section == SectionEnvironments && a.envReady() {
		ui.Column().Grow(1).FillHeight().Background(a.palette.Surface).Children(func() { a.envMain() })
		return
	}
	ui.Column().Grow(1).FillHeight().Background(a.palette.Surface).Children(func() {
		if len(a.tabs) == 0 {
			if ui.Shortcut(ui.Primary, "t") {
				ui.After(a.newCollectionTab)
			}
			theme := ui.PageTheme()
			ui.Column().Fill().Center().Children(func() {
				ui.Row().Size(Space6*4, Space6*4).Radius(Space6).
					Background(theme.Primary.WithAlpha(0.08)).Center().Children(func() {
					ui.Icon(icons.Reva).Size(Space4*4, Space4*4).Color(theme.Primary)
				})
			})
			return
		}
		a.tabBar()
		t := a.Active()
		saveBtn, saved := a.breadcrumbBar(t)
		switch {
		case t.Kind == collectionSettingsTabKind:
			ui.KeyInt(t.ID)
			a.collectionSettingsPane(t)
		case isWebSocket(t.Request):
			ui.KeyInt(t.ID)
			a.websocketPane(t)
		case t.Request.Method == model.MethodGRPC:
			ui.KeyInt(t.ID)
			a.grpcPane(t)
		default:
			ui.Row().FillWidth().Basis(0).Grow(1).MinHeight(0).Children(func() {
				ui.Column().Basis(0).Grow(1).MinWidth(0).FillHeight().Children(func() { a.httpWorkbench(t) })
			})
		}
		a.syncBreadcrumbSave(t, saveBtn, saved)
	})
}

func (a *App) httpWorkbench(t *Tab) {
	s, pastedCurl := a.prepareRequestTab(t)
	ui.Column().FillWidth().PadX(Space4).PadTop(Space3).PadBottom(Space2).Background(ui.PageTheme().Card).Shrink(0).Children(func() {
		ui.KeyInt(t.ID)
		a.requestURLBar(t, s, pastedCurl)
	})
	vertical := a.workbenchLayout == model.WorkbenchLayoutVertical
	pane, state, key, minimum := &a.mainSplitHPane, &a.mainSplitH, "workbench-horizontal", float32(240)
	if vertical {
		pane, state, key, minimum = &a.mainSplitPane, &a.mainSplit, "workbench-vertical", 160
	}
	ui.Key(key)
	pane.declare(state, vertical, minimum, minimum).
		FillWidth().Basis(0).Grow(1).MinHeight(0).Background(ui.PageTheme().Card).Children(func() {
		ui.Column().Clip().Children(func() {
			ui.KeyInt(t.ID)
			a.requestBodyPane(t, s)
		})
		pane.divider(a.S.Shell.SplitLabel)
		ui.Column().Clip().Children(func() {
			a.responseContentPane(t)
		})
	})
	if ui.Shortcut(ui.Primary, "enter") && !t.Sending && !s.graphQLError {
		a.Send(t)
	}
	if ui.Shortcut(ui.Primary, "s") {
		ui.After(func() { a.RequestSave(t) })
	}
}

func (a *App) responseContentPane(t *Tab) {
	if t.Response == nil && !t.Sending && t.diagnostics.failure == responseFailureNone && (len(t.Tests) > 0 || len(a.scriptTab(t).logs) > 0) {
		ui.KeyInt(t.ID)
		a.scriptFailurePane(t)
	} else {
		ui.KeyInt(t.ID)
		a.responsePane(t)
	}
}

// dialogs declares every feature's modal dialogs; each returns at once when closed.
func (a *App) dialogs() {
	a.collectionsDialogs()
	a.envDialog()
	a.importDialog()
	a.settingsDialog()
	a.p1Dialogs()
	a.collectionRunnerDialog()
	a.windowCloseDialog()
}
