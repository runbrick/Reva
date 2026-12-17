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

func (id railItemID) caption(s *i18n.Strings) string {
	switch id {
	case railItemEnvironments:
		return s.Shell.RailEnv
	case railItemMockServer:
		return s.Shell.RailMock
	case railItemCapture:
		return s.Shell.RailCapture
	}
	return id.label(s)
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

func (a *App) setRailItemHidden(c ui.C, id railItemID, hidden bool) {
	current := a.Svc.Settings.Get()
	id.setHidden(&current.HiddenRail, hidden)
	a.saveSettingsAfter(c, current)
}

func (a *App) resetRailVisibility(c ui.C) {
	current := a.Svc.Settings.Get()
	current.HiddenRail = model.RailHidden{}
	a.saveSettingsAfter(c, current)
}

func (a *App) studioRailContextMenu(c ui.C, menu *ui.MenuItems) {
	for id := range railItemCount {
		visible := !id.hidden(a.hiddenRail)
		item := menu.Item(id.label(a.S))
		if visible {
			item.Icon(icons.Check)
		}
		if item.Clicked() {
			a.setRailItemHidden(c, id, visible)
		}
	}
	menu.Separator()
	if menu.Item(a.S.Settings.ResetRail).Disabled(!a.hiddenRail.AnyHidden()).Clicked() {
		a.resetRailVisibility(c)
	}
	if menu.Item(a.S.Settings.CustomizeRail).Icon(icons.Settings).Clicked() {
		c.After(func() {
			a.settings.section = studioAppearance
			a.openSettings()
		})
	}
}

var railCoreItems = [...]railItemID{railItemEnvironments, railItemHistory, railItemMockServer, railItemToolbox}
var railLabItems = [...]railItemID{railItemLoadTest, railItemCapture, railItemPlugins}

func (a *App) studioRail(c ui.C) {
	theme := c.Theme()
	mockRunning, _ := a.hasRunningMockServer()
	// Reserve the bottom actions first. In short windows with optional tools
	// enabled, keep the same targets and tooltips in an icon-only rail.
	visible := 1 // APIs
	hasVisibleLabs := false
	for id := range railItemCount {
		if !id.hidden(a.hiddenRail) {
			visible++
			hasVisibleLabs = hasVisibleLabs || id.experimental()
		}
	}
	reserved := Space6 * 7
	if hasVisibleLabs {
		reserved += Space6 * 3
	}
	showUpdate := a.showRailUpdateButton()
	if showUpdate {
		reserved += Space6 * 2
	}
	captions := c.Bounds().Height-TitlebarHeight-StatusBarHeight >= reserved+float32(visible)*(railButtonHeight+Space1)
	rail := ui.Column(c).Width(RailWidth).FillHeight().Shrink(0).Background(a.palette.Rail).PadY(Space2).
		Gap(Space1).Items(ui.Center).FocusGroup(ui.FocusVertical).
		Hit(ui.ID(c.Key("rail")), a.S.Shell.RailLabel)
	rail.Children(func() {
		if hasVisibleLabs && captions {
			ui.Text(c, a.S.Shell.RailCore).FontSize(theme.Metrics.FontSizeS - 1).Bold().Muted()
		}
		a.studioRailButton(c.Key("requests"), railButton{
			label: a.S.Shell.APIs, icon: icons.Send, showCaption: captions,
			selected: a.Main == PageWorkbench && a.Section == SectionAPIs,
		}, func() { a.SelectSection(SectionAPIs) })
		a.studioRailItems(c, railCoreItems[:], captions, mockRunning)
		if hasVisibleLabs {
			ui.Row(c).Width(Space6).Height(1).Background(theme.Border).MarginY(Space1)
			if captions {
				ui.Text(c, a.S.Shell.RailLabs).FontSize(theme.Metrics.FontSizeS - 1).Bold().Muted()
			}
			a.studioRailItems(c, railLabItems[:], captions, mockRunning)
		}
		if ui.Shortcut(c, ui.Primary, ",") {
			c.After(a.openSettings)
		}
		ui.Spacer(c)
		ui.Row(c).Width(Space6).Height(1).Background(theme.Border).MarginY(Space1)
		a.studioRailSyncButton(c.Key("sync"))
		a.studioRailButton(c.Key("settings"), railButton{
			label: a.S.Settings.Title, icon: icons.Settings, selected: a.Main == PageSettings,
		}, a.openSettings)
		if showUpdate {
			a.studioRailUpdateButton(c.Key("update"))
		}
		ui.Row(c).Size(40, 38).Center().Children(func() { a.titlebarThemeButton(c) })
	})
	ui.ContextMenu(c, rail, func(menu *ui.MenuItems) { a.studioRailContextMenu(c, menu) })
	ui.Divider(c).Vertical()
}

func (a *App) studioRailSyncButton(c ui.C) {
	theme := c.Theme()
	running := a.settings.sync.running
	label := a.S.Settings.SyncNow
	tooltip := label
	if running {
		tooltip = a.S.Settings.Working
	}
	ui.Row(c).FillWidth().Height(38).Center().Children(func() {
		button := ui.Row(c).Size(40, 38).Center().Radius(Space2).
			HitWith(ui.ID(c), label, gfx.HitOptions{Role: gfx.RoleButton, Disabled: running}).Tooltip(tooltip).
			Hover(ui.Look{}.Background(theme.Hover)).
			Pressed(ui.Look{}.Background(theme.Muted)).
			Focus(ui.Look{}.Ring(2, theme.Ring)).Transition()
		button.Children(func() {
			if running {
				ui.Spinner(c)
				return
			}
			ui.Icon(c, icons.RefreshCw).Size(18, 18).Color(theme.MutedForeground).
				StateFrom(button).Hover(ui.Look{}.Color(theme.Foreground)).Focus(ui.Look{}.Color(theme.Foreground))
		})
		if !running && button.Clicked() {
			c.After(a.triggerRailSync)
		}
		ui.ContextMenu(c, button, func(menu *ui.MenuItems) { a.studioRailContextMenu(c, menu) })
	})
}

func (a *App) studioRailUpdateButton(c ui.C) {
	theme := c.Theme()
	label := a.S.Settings.DownloadUpdate
	tooltip := label
	if version := a.settings.latest.release.Version; version != "" {
		tooltip = a.S.Settings.UpdateAvailable + " v" + version
	}
	button := ui.Row(c).Size(40, 38).Center().Radius(Space2).
		Background(a.palette.RailActive).
		HitWith(ui.ID(c), label, gfx.HitOptions{Role: gfx.RoleButton}).Tooltip(tooltip).
		Hover(ui.Look{}.Background(theme.Accent)).
		Pressed(ui.Look{}.Background(theme.Muted)).
		Focus(ui.Look{}.Ring(2, theme.Ring)).Transition()
	button.Children(func() {
		ui.Icon(c, icons.Download).Size(18, 18).Color(theme.Primary)
	})
	if button.Clicked() {
		c.After(a.openUpdateDialog)
	}
}

const railButtonHeight = Space6*2 + Space1

type railButton struct {
	label, caption                               string
	icon                                         gfx.Icon
	showCaption, selected, experimental, running bool
}

func (a *App) studioRailItems(c ui.C, ids []railItemID, captions, mockRunning bool) {
	for _, id := range ids {
		if id.hidden(a.hiddenRail) {
			continue
		}
		a.studioRailButton(c.Key(id.key()), railButton{
			label: id.label(a.S), caption: id.caption(a.S), icon: id.icon(),
			selected: id.selected(a), showCaption: captions, experimental: id.experimental(),
			running: id == railItemMockServer && mockRunning,
		}, func() { id.open(a) })
	}
}

func (a *App) studioRailButton(c ui.C, item railButton, action func()) {
	tooltip := item.label
	if item.experimental {
		tooltip += " (" + a.S.Settings.Experimental + ")"
	}
	theme := c.Theme()
	color := theme.MutedForeground
	hover := ui.Look{}.Background(theme.Hover)
	if item.selected {
		color = theme.Primary
		hover = ui.Look{}.Background(theme.Accent)
	}
	width, height := Space6+Space4, Space6+Space3
	if item.showCaption {
		width, height = RailWidth-Space3, railButtonHeight
	}
	ui.Row(c).FillWidth().Height(height).Center().Children(func() {
		if item.selected {
			ui.Slot(c).Absolute().Left(0).Top(Space2).Bottom(Space2).Width(3).Radius(2).Background(theme.Primary)
		}
		button := ui.Column(c).Size(width, height).Center().Gap(Space1).Radius(theme.Metrics.RadiusControl).
			HitWith(ui.ID(c), item.label, gfx.HitOptions{Role: gfx.RoleButton, Selected: item.selected}).Tooltip(tooltip).
			Hover(hover).Focus(ui.Look{}.Ring(2, theme.Ring)).Transition()
		if item.selected {
			button.Background(a.palette.RailActive)
		}
		button.Children(func() {
			glyph := ui.Icon(c, item.icon).Size(20, 20).Color(color)
			if item.showCaption {
				caption := item.caption
				if caption == "" {
					caption = item.label
				}
				text := ui.Text(c, caption).FontSize(min(theme.Metrics.FontSizeS, 12)).Color(color)
				if item.selected {
					text.Bold()
				} else {
					text.StateFrom(button).Hover(ui.Look{}.Color(theme.Foreground)).Focus(ui.Look{}.Color(theme.Foreground))
				}
			}
			if !item.selected {
				glyph.StateFrom(button).Hover(ui.Look{}.Color(theme.Foreground)).Focus(ui.Look{}.Color(theme.Foreground))
			}
			if item.running {
				ui.Slot(c).Size(6, 6).Radius(gfx.RadiusFull).Background(theme.Success).
					Absolute().Top(6).Right(7)
			} else if item.experimental {
				ui.Slot(c).Size(5, 5).Radius(gfx.RadiusFull).Background(a.palette.Warning).
					Absolute().Top(6).Right(7)
			}
		})
		if button.Clicked() {
			c.After(action)
		}
		ui.ContextMenu(c, button, func(menu *ui.MenuItems) { a.studioRailContextMenu(c, menu) })
	})
}

func studioCard(c ui.C, title string, icon gfx.Icon, body func()) {
	studioCardWithAction(c, title, icon, nil, body)
}

func studioCardWithAction(c ui.C, title string, icon gfx.Icon, action, body func()) {
	theme := c.Theme()
	ui.Column(c).FillWidth().Shrink(0).PadX(Space4).PadY(Space3).Gap(Space3).Background(theme.Card).
		Border(1, theme.Border).Radius(theme.Metrics.RadiusSurface).Children(func() {
		ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
			ui.Icon(c, icon).Size(15, 15).Color(theme.Primary)
			ui.Text(c, title).FontSize(theme.Metrics.FontSizeM).Bold().Grow(1).Ellipsis()
			if action != nil {
				action()
			}
		})
		body()
	})
}

func studioDetail(c ui.C, label, value string) {
	theme := c.Theme()
	ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
		ui.Text(c, label).Width(Space6 * 3).Shrink(0).FontSize(theme.Metrics.FontSizeS).Muted().Ellipsis()
		ui.Text(c, value).FontSize(theme.Metrics.FontSizeS).Grow(1).MinWidth(0).Ellipsis()
	})
}

func labeledField(c ui.C, label string, body func()) {
	ui.Column(c).FillWidth().Gap(Space1).Children(func() {
		ui.Text(c, label).FontSize(c.Theme().Metrics.FontSizeS).Muted()
		body()
	})
}

func labeledFieldGrow(c ui.C, label string, grow float32, body func()) {
	ui.Column(c).Grow(grow).MinWidth(0).Gap(Space1).Children(func() {
		ui.Text(c, label).FontSize(c.Theme().Metrics.FontSizeS).Muted().Ellipsis()
		body()
	})
}

func labeledFieldWidth(c ui.C, label string, width float32, body func()) {
	ui.Column(c).Width(width).Shrink(0).Gap(Space1).Children(func() {
		ui.Text(c, label).FontSize(c.Theme().Metrics.FontSizeS).Muted().Ellipsis()
		body()
	})
}
