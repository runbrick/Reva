package gui

import (
	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type railItemID int

const (
	railItemEnvironments railItemID = iota
	railItemHistory
	railItemMockServer
	railItemToolbox
	railItemCollections
	railItemLoadTest
	railItemCapture
	railItemPlugins
	railItemCount
)

func (id railItemID) key() string {
	switch id {
	case railItemEnvironments:
		return "environments"
	case railItemHistory:
		return "history"
	case railItemMockServer:
		return "mockserver"
	case railItemToolbox:
		return "toolbox"
	case railItemCollections:
		return "collections"
	case railItemLoadTest:
		return "loadtest"
	case railItemCapture:
		return "capture"
	case railItemPlugins:
		return "plugins"
	default:
		return ""
	}
}

func (id railItemID) label(s *i18n.Strings) string {
	switch id {
	case railItemEnvironments:
		return s.Shell.Environments
	case railItemHistory:
		return s.Shell.History
	case railItemMockServer:
		return s.MockServer.Title
	case railItemToolbox:
		return s.Toolbox.Title
	case railItemCollections:
		return s.Collections.ManageEntry
	case railItemLoadTest:
		return s.P3.LoadTestTitle
	case railItemCapture:
		return s.P3.CaptureTitle
	case railItemPlugins:
		return s.P3.PluginsTitle
	default:
		return ""
	}
}

func (id railItemID) icon() gfx.Icon {
	switch id {
	case railItemEnvironments:
		return icons.Layers
	case railItemHistory:
		return icons.History
	case railItemMockServer:
		return icons.Radio
	case railItemToolbox:
		return icons.Package
	case railItemCollections:
		return icons.FolderOpen
	case railItemLoadTest:
		return icons.Activity
	case railItemCapture:
		return icons.Radio
	case railItemPlugins:
		return icons.Rocket
	default:
		return icons.Settings
	}
}

func (id railItemID) experimental() bool {
	switch id {
	case railItemLoadTest, railItemCapture, railItemPlugins:
		return true
	default:
		return false
	}
}

func (id railItemID) hidden(h model.RailHidden) bool {
	switch id {
	case railItemEnvironments:
		return h.Environments
	case railItemHistory:
		return h.History
	case railItemMockServer:
		return h.MockServer
	case railItemToolbox:
		return h.Toolbox
	case railItemCollections:
		return h.Collections
	case railItemLoadTest:
		return !h.ShowLoadTest
	case railItemCapture:
		return !h.ShowCapture
	case railItemPlugins:
		return !h.ShowPlugins
	default:
		return false
	}
}

func (id railItemID) setHidden(h *model.RailHidden, hidden bool) {
	switch id {
	case railItemEnvironments:
		h.Environments = hidden
	case railItemHistory:
		h.History = hidden
	case railItemMockServer:
		h.MockServer = hidden
	case railItemToolbox:
		h.Toolbox = hidden
	case railItemCollections:
		h.Collections = hidden
	case railItemLoadTest:
		h.ShowLoadTest = !hidden
	case railItemCapture:
		h.ShowCapture = !hidden
	case railItemPlugins:
		h.ShowPlugins = !hidden
	}
}

func (id railItemID) selected(a *App) bool {
	switch id {
	case railItemEnvironments:
		return a.Main == PageWorkbench && a.Section == SectionEnvironments
	case railItemHistory:
		return a.Main == PageHistory
	case railItemMockServer:
		return a.Main == PageMockServer
	case railItemToolbox:
		return a.Main == PageToolbox
	case railItemCollections:
		return a.Main == PageCollections
	case railItemLoadTest:
		return a.Main == PageLoadTest
	case railItemCapture:
		return a.Main == PageCapture
	case railItemPlugins:
		return a.Main == PagePlugins
	default:
		return false
	}
}

func (id railItemID) open(a *App) {
	switch id {
	case railItemEnvironments:
		a.openEnvironments()
	case railItemHistory:
		a.Main = PageHistory
	case railItemMockServer:
		a.Main = PageMockServer
	case railItemToolbox:
		a.Main = PageToolbox
	case railItemCollections:
		a.openCollectionsManager()
	case railItemLoadTest:
		a.Main = PageLoadTest
	case railItemCapture:
		a.Main = PageCapture
	case railItemPlugins:
		a.Main = PagePlugins
	}
}

func (a *App) ensureVisibleMain() {
	for id := range railItemCount {
		if id.hidden(a.hiddenRail) && id.selected(a) {
			a.SelectSection(SectionAPIs)
			return
		}
	}
}

func (a *App) setRailItemHidden(id railItemID, hidden bool) {
	current := a.Svc.Settings.Get()
	id.setHidden(&current.HiddenRail, hidden)
	a.saveSettingsAfter(current)
}

func (a *App) resetRailVisibility() {
	current := a.Svc.Settings.Get()
	current.HiddenRail = model.RailHidden{}
	a.saveSettingsAfter(current)
}

func (a *App) studioRailContextMenu(menu *ui.MenuItems) {
	for id := range railItemCount {
		visible := !id.hidden(a.hiddenRail)
		item := menu.Item(id.label(a.S))
		if visible {
			item.Icon(icons.Check)
		}
		if item.Clicked() {
			a.setRailItemHidden(id, visible)
		}
	}
	menu.Separator()
	if menu.Item(a.S.Settings.ResetRail).Disabled(!a.hiddenRail.AnyHidden()).Clicked() {
		a.resetRailVisibility()
	}
	if menu.Item(a.S.Settings.CustomizeRail).Icon(icons.Settings).Clicked() {
		ui.After(func() {
			a.settings.section = studioAppearance
			a.openSettings()
		})
	}
}

var railCoreItems = [...]railItemID{railItemEnvironments, railItemHistory, railItemMockServer, railItemToolbox, railItemCollections}
var railLabItems = [...]railItemID{railItemLoadTest, railItemCapture, railItemPlugins}

func (a *App) studioRail() {
	theme := ui.PageTheme()
	mockRunning, _ := a.hasRunningMockServer()
	hasVisibleLabs := false
	for _, id := range railLabItems {
		hasVisibleLabs = hasVisibleLabs || !id.hidden(a.hiddenRail)
	}
	rail := ui.Column().Width(RailWidth).FillHeight().Shrink(0).Background(a.palette.Rail).PadY(Space2).
		Gap(Space1).Items(ui.Center).FocusGroup(ui.FocusVertical).
		Hit(keyID("rail"), a.S.Shell.RailLabel)
	rail.Children(func() {
		ui.Key("requests")
		a.studioRailButton(railButton{
			label: a.S.Shell.APIs, icon: icons.Send,
			selected: a.Main == PageWorkbench && a.Section == SectionAPIs,
		}, func() { a.SelectSection(SectionAPIs) })
		a.studioRailItems(railCoreItems[:], mockRunning)
		if hasVisibleLabs {
			ui.Row().Width(Space6).Height(1).Background(theme.Border).MarginY(Space1)
			a.studioRailItems(railLabItems[:], mockRunning)
		}
		if ui.Shortcut(ui.Primary, ",") {
			ui.After(a.openSettings)
		}
		ui.Spacer()
		ui.Row().Width(Space6).Height(1).Background(theme.Border).MarginY(Space1)
		ui.Key("sync")
		a.studioRailSyncButton()
		ui.Key("settings")
		a.studioRailButton(railButton{
			label: a.S.Settings.Title, icon: icons.Settings, selected: a.Main == PageSettings,
		}, a.openSettings)
		if a.showRailUpdateButton() {
			ui.Key("update")
			a.studioRailUpdateButton()
		}
		ui.Row().Size(40, 38).Center().Children(func() { a.titlebarThemeButton() })
	})
	ui.ContextMenu(rail, func(menu *ui.MenuItems) { a.studioRailContextMenu(menu) })
	ui.Divider().Vertical()
}

func (a *App) studioRailSyncButton() {
	theme := ui.PageTheme()
	running := a.settings.sync.running
	label := a.S.Settings.SyncNow
	tooltip := label
	if running {
		tooltip = a.S.Settings.Working
	}
	ui.Row().FillWidth().Height(38).Center().Children(func() {
		button := ui.Row().Size(40, 38).Center().Radius(theme.Metrics.RadiusControl).
			HitWith(ui.ID(), label, gfx.HitOptions{Role: gfx.RoleButton, Disabled: running}).Tooltip(tooltip).
			Hover(ui.Look{}.Background(theme.Hover)).
			Pressed(ui.Look{}.Background(theme.Muted)).
			Focus(ui.Look{}.Ring(2, theme.Ring)).Transition()
		button.Children(func() {
			if running {
				ui.Spinner()
				return
			}
			ui.Icon(icons.RefreshCw).Size(18, 18).Color(theme.MutedForeground).
				StateFrom(button).Hover(ui.Look{}.Color(theme.Foreground)).Focus(ui.Look{}.Color(theme.Foreground))
		})
		if !running && button.Clicked() {
			ui.After(a.triggerRailSync)
		}
		ui.ContextMenu(button, func(menu *ui.MenuItems) { a.studioRailContextMenu(menu) })
	})
}

func (a *App) studioRailUpdateButton() {
	theme := ui.PageTheme()
	label := a.S.Settings.DownloadUpdate
	tooltip := label
	if version := a.settings.latest.release.Version; version != "" {
		tooltip = a.S.Settings.UpdateAvailable + " v" + version
	}
	button := ui.Row().Size(40, 38).Center().Radius(theme.Metrics.RadiusControl).
		Background(a.palette.RailActive).
		HitWith(ui.ID(), label, gfx.HitOptions{Role: gfx.RoleButton}).Tooltip(tooltip).
		Hover(ui.Look{}.Background(theme.Accent)).
		Pressed(ui.Look{}.Background(theme.Muted)).
		Focus(ui.Look{}.Ring(2, theme.Ring)).Transition()
	button.Children(func() {
		ui.Icon(icons.Download).Size(18, 18).Color(theme.Primary)
	})
	if button.Clicked() {
		ui.After(a.openUpdateDialog)
	}
}

type railButton struct {
	label                           string
	icon                            gfx.Icon
	selected, experimental, running bool
}

func (a *App) studioRailItems(ids []railItemID, mockRunning bool) {
	for _, id := range ids {
		if id.hidden(a.hiddenRail) {
			continue
		}
		ui.Key(id.key())
		a.studioRailButton(railButton{
			label: id.label(a.S), icon: id.icon(),
			selected: id.selected(a), experimental: id.experimental(),
			running: id == railItemMockServer && mockRunning,
		}, func() { id.open(a) })
	}
}

func (a *App) studioRailButton(item railButton, action func()) {
	tooltip := item.label
	if item.experimental {
		tooltip += " (" + a.S.Settings.Experimental + ")"
	}
	theme := ui.PageTheme()
	color := theme.MutedForeground
	hover := ui.Look{}.Background(theme.Hover)
	if item.selected {
		color = theme.Primary
		hover = ui.Look{}.Background(theme.Card)
	}
	width, height := Space6+Space4, Space6+Space3
	ui.Row().FillWidth().Height(height).Center().Children(func() {
		button := ui.Column().Size(width, height).Center().Gap(Space1).Radius(theme.Metrics.RadiusControl).
			HitWith(ui.ID(), item.label, gfx.HitOptions{Role: gfx.RoleButton, Selected: item.selected}).Tooltip(tooltip).
			Hover(hover).Focus(ui.Look{}.Ring(2, theme.Ring)).Transition()
		if item.selected {
			button.Background(theme.Card).Radius(theme.Metrics.RadiusSurface)
		}
		button.Children(func() {
			if item.selected {
				ui.Row().Absolute().Left(0).Width(Space1 / 2).Height(Space4).Top((height - Space4) / 2).Radius(Space1).Background(theme.Primary)
			}
			glyph := ui.Icon(item.icon).Size(20, 20).Color(color)
			if !item.selected {
				glyph.StateFrom(button).Hover(ui.Look{}.Color(theme.Foreground)).Focus(ui.Look{}.Color(theme.Foreground))
			}
			if item.running {
				ui.Slot().Size(6, 6).Radius(gfx.RadiusFull).Background(theme.Success).
					Absolute().Top(6).Right(7)
			} else if item.experimental {
				ui.Slot().Size(5, 5).Radius(gfx.RadiusFull).Background(a.palette.Warning).
					Absolute().Top(6).Right(7)
			}
		})
		if button.Clicked() {
			ui.After(action)
		}
		ui.ContextMenu(button, func(menu *ui.MenuItems) { a.studioRailContextMenu(menu) })
	})
}

func studioCard(title string, icon gfx.Icon, body func()) {
	studioCardWithAction(title, icon, nil, body)
}

func studioCardWithAction(title string, icon gfx.Icon, action, body func()) {
	theme := ui.PageTheme()
	ui.Column().FillWidth().Shrink(0).PadX(Space4).PadY(Space3).Gap(Space3).Background(theme.Card).
		Border(1, theme.Border).Radius(theme.Metrics.RadiusSurface).Children(func() {
		ui.Row().FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
			ui.Icon(icon).Size(Space4, Space4).Color(theme.MutedForeground)
			ui.Text(title).FontSize(theme.Metrics.FontSizeM).Bold().Grow(1).Ellipsis()
			if action != nil {
				action()
			}
		})
		body()
	})
}

func studioDetail(label, value string) {
	theme := ui.PageTheme()
	ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
		ui.Text(label).Width(Space6 * 3).Shrink(0).FontSize(theme.Metrics.FontSizeS).Muted().Ellipsis()
		ui.Text(value).FontSize(theme.Metrics.FontSizeS).Grow(1).MinWidth(0).Ellipsis()
	})
}

func labeledField(label string, body func()) {
	ui.Column().FillWidth().Gap(Space1).Children(func() {
		ui.Text(label).FontSize(ui.PageTheme().Metrics.FontSizeS).Muted()
		body()
	})
}

func labeledFieldGrow(label string, grow float32, body func()) {
	ui.Column().Grow(grow).MinWidth(0).Gap(Space1).Children(func() {
		ui.Text(label).FontSize(ui.PageTheme().Metrics.FontSizeS).Muted().Ellipsis()
		body()
	})
}

func labeledFieldWidth(label string, width float32, body func()) {
	ui.Column().Width(width).Shrink(0).Gap(Space1).Children(func() {
		ui.Text(label).FontSize(ui.PageTheme().Metrics.FontSizeS).Muted().Ellipsis()
		body()
	})
}
