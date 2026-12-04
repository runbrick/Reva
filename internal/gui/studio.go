package gui

import (
	"slices"
	"strconv"
	"strings"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/vars"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type railItemID int

const (
	railItemEnvironments railItemID = iota
	railItemHistory
	railItemMockServer
	railItemFunctional
	railItemWorkspace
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
	case railItemFunctional:
		return "functional"
	case railItemWorkspace:
		return "workspace"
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
	case railItemFunctional:
		return s.Functional.Title
	case railItemWorkspace:
		return s.Workspace.Title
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

func (id railItemID) icon() gfx.Icon {
	switch id {
	case railItemEnvironments:
		return icons.Layers
	case railItemHistory:
		return icons.History
	case railItemMockServer:
		return icons.Radio
	case railItemFunctional:
		return icons.Activity
	case railItemWorkspace:
		return icons.HardDrive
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
	case railItemMockServer, railItemFunctional, railItemWorkspace,
		railItemLoadTest, railItemCapture, railItemPlugins:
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
		return !h.ShowMockServer
	case railItemFunctional:
		return !h.ShowFunctional
	case railItemWorkspace:
		return !h.ShowWorkspace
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
		h.ShowMockServer = !hidden
	case railItemFunctional:
		h.ShowFunctional = !hidden
	case railItemWorkspace:
		h.ShowWorkspace = !hidden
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
	case railItemFunctional:
		return a.Main == PageFunctional
	case railItemWorkspace:
		return a.Main == PageWorkspace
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
	case railItemFunctional:
		a.Main = PageFunctional
	case railItemWorkspace:
		a.Main = PageWorkspace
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

var railCoreItems = [...]railItemID{railItemEnvironments, railItemHistory, railItemToolbox}
var railLabItems = [...]railItemID{railItemMockServer, railItemFunctional, railItemLoadTest, railItemCapture, railItemWorkspace, railItemPlugins}

func (a *App) studioRail(c ui.C) {
	theme := c.Theme()
	mockRunning, _ := a.hasRunningMockServer()
	hasVisibleLabs := false
	for _, id := range railLabItems {
		if !id.hidden(a.hiddenRail) {
			hasVisibleLabs = true
			break
		}
	}
	rail := ui.Column(c).Width(RailWidth).FillHeight().Shrink(0).Background(a.palette.Rail).PadY(Space2+2).
		Gap(Space1).Items(ui.Center).FocusGroup(ui.FocusVertical).
		Hit(ui.ID(c.Key("rail")), a.S.Shell.RailLabel)
	rail.Children(func() {
		ui.Text(c, a.S.Shell.RailCore).FontSize(9).Bold().Muted()
		a.studioRailButton(c.Key("requests"), a.S.Shell.APIs, a.S.Shell.APIs, icons.Send, a.Main == PageWorkbench && a.Section == SectionAPIs, false, false, func() { a.SelectSection(SectionAPIs) })
		for _, id := range railCoreItems {
			if id.hidden(a.hiddenRail) {
				continue
			}
			itemID := id
			label := itemID.label(a.S)
			a.studioRailButton(c.Key(itemID.key()), label, label, itemID.icon(), itemID.selected(a), false, false, func() { itemID.open(a) })
		}
		if hasVisibleLabs {
			ui.Row(c).Width(Space6).Height(1).Background(theme.Border).MarginY(Space1)
			ui.Text(c, a.S.Shell.RailLabs).FontSize(9).Bold().Muted()
			for _, id := range railLabItems {
				if id.hidden(a.hiddenRail) {
					continue
				}
				itemID := id
				label := itemID.label(a.S)
				tooltip := label + " (" + a.S.Settings.Experimental + ")"
				running := itemID == railItemMockServer && mockRunning
				a.studioRailButton(c.Key(itemID.key()), label, tooltip, itemID.icon(), itemID.selected(a), true, running, func() { itemID.open(a) })
			}
		}
		if ui.Shortcut(c, ui.Primary, ",") {
			c.After(a.openSettings)
		}
		ui.Spacer(c)
		ui.Row(c).Width(Space6).Height(1).Background(theme.Border).MarginY(Space1)
		a.studioRailButton(c.Key("settings"), a.S.Settings.Title, a.S.Settings.Title, icons.Settings, a.Main == PageSettings, false, false, a.openSettings)
		if a.showRailUpdateButton() {
			a.studioRailUpdateButton(c.Key("update"))
		}
		ui.Row(c).Size(40, 38).Center().Children(func() { a.titlebarThemeButton(c) })
	})
	ui.ContextMenu(c, rail, func(menu *ui.MenuItems) { a.studioRailContextMenu(c, menu) })
	ui.Divider(c).Vertical()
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

func (a *App) studioRailButton(c ui.C, label, tooltip string, icon gfx.Icon, selected, experimental, running bool, action func()) {
	theme := c.Theme()
	color := theme.MutedForeground
	hover := ui.Look{}.Background(theme.Hover)
	if selected {
		color = theme.Primary
		hover = ui.Look{}.Background(theme.Accent)
	}
	ui.Row(c).FillWidth().Height(38).Center().Children(func() {
		if selected {
			ui.Slot(c).Absolute().Left(0).Top(8).Bottom(8).Width(3).Radius(2).Background(theme.Primary)
		}
		button := ui.Row(c).Size(40, 38).Center().Radius(Space2).
			HitWith(ui.ID(c), label, gfx.HitOptions{Role: gfx.RoleButton, Selected: selected}).Tooltip(tooltip).
			Hover(hover).Focus(ui.Look{}.Ring(2, theme.Ring)).Transition()
		if selected {
			button.Background(a.palette.RailActive)
		}
		button.Children(func() {
			glyph := ui.Icon(c, icon).Size(18, 18).Color(color)
			if !selected {
				glyph.StateFrom(button).Hover(ui.Look{}.Color(theme.Foreground)).Focus(ui.Look{}.Color(theme.Foreground))
			}
			if running {
				ui.Slot(c).Size(6, 6).Radius(gfx.RadiusFull).Background(theme.Success).
					Absolute().Top(6).Right(7)
			} else if experimental {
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

func inspCard(c ui.C, title string, action, body func()) {
	theme := c.Theme()
	ui.Column(c).FillWidth().Shrink(0).PadX(Space3).PadY(Space2+2).Gap(Space2).Background(theme.Card).
		Border(1, theme.Border).Radius(Space2).Children(func() {
		ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
			ui.Text(c, title).FontSize(11).Bold().Muted().Grow(1).Ellipsis()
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

func (a *App) referencedRequestVars(tab *Tab) []string {
	var names []string
	collect := func(s string) {
		for _, name := range vars.Unresolved(s, nil) {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	req := tab.Request
	collect(req.URL)
	for _, p := range req.Params {
		if !p.Disabled {
			collect(p.Key)
			collect(p.Value)
		}
	}
	for _, h := range req.Headers {
		if !h.Disabled {
			collect(h.Key)
			collect(h.Value)
		}
	}
	switch req.Body.Mode {
	case model.BodyJSON, model.BodyRaw:
		collect(req.Body.Text)
		collect(req.Body.ContentType)
	case model.BodyURLEncoded:
		for _, kv := range req.Body.URLEncoded {
			if !kv.Disabled {
				collect(kv.Key)
				collect(kv.Value)
			}
		}
	case model.BodyFormData:
		for _, f := range req.Body.Form {
			if !f.Disabled {
				collect(f.Key)
				collect(f.Value)
			}
		}
	case model.BodyBinary:
		collect(req.Body.FilePath)
	}
	if cfg, _, err := a.effectiveAuth(tab); err == nil {
		switch cfg.Type {
		case model.AuthBearer:
			collect(cfg.Token)
		case model.AuthBasic:
			collect(cfg.Username)
			collect(cfg.Password)
		case model.AuthAPIKey:
			collect(cfg.Key)
			collect(cfg.Value)
		}
	}
	return names
}

func (a *App) studioRequestInspector(c ui.C, tab *Tab) {
	theme, labels := c.Theme(), a.S.Request
	ui.Divider(c).Vertical()
	ui.Scroll(c).Width(studioInspectorWidth).FillHeight().Shrink(0).Background(a.palette.Sidebar).Scrollbars().Children(func() {
		ui.Column(c).FillWidth().Pad(Space3).Gap(Space3).Children(func() {
			inspCard(c, labels.Details, func() {
				if ui.Button(c, labels.HideDetails).Small().Ghost().Icon(icons.X).IconOnly().Tooltip(labels.HideDetails).Shrink(0).Clicked() {
					current := a.Svc.Settings.Get()
					current.HideRequestInspector = true
					a.saveSettingsAfter(c, current)
				}
			}, func() {
				ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
					a.compactMethodBadge(c, tab.Request.Method)
					ui.Text(c, a.requestTabTitle(tab)).FontSize(theme.Metrics.FontSizeS).Bold().Grow(1).Ellipsis()
				})
				collection, foundCol := a.Svc.Collections.Get(tab.CollectionID)
				if foundCol {
					studioDetail(c, a.S.Collections.Collection, collection.Name)
				}
				if env, found := a.activeEnvironment(collection); found {
					studioDetail(c, a.S.Env.Title, env.Name)
				}
				studioDetail(c, labels.Params, strconv.Itoa(len(tab.Request.Params)))
				studioDetail(c, labels.Headers, strconv.Itoa(len(tab.Request.Headers)))
				if ui.Button(c, labels.Preview).Icon(icons.Eye).Small().Outline().FillWidth().Clicked() {
					c.After(func() { a.requestTab(tab).previewOpen = true })
				}
			})

			// Active Variables Resolution Card
			referenced := a.referencedRequestVars(tab)
			missing := a.UnresolvedVars()
			inspCard(c.Key("insp-vars"), a.S.Shell.InspectorVariables, func() {
				if len(referenced) == 0 {
					return
				}
				if len(missing) == 0 {
					ui.Text(c, a.S.Shell.InspectorAllResolved).FontSize(10).Bold().Color(theme.Success).
						Background(theme.Success.WithAlpha(0.14)).Radius(gfx.RadiusFull).PadX(Space2)
				} else {
					ui.Text(c, strconv.Itoa(len(missing))).FontSize(10).Bold().Color(a.palette.Warning).
						Background(a.palette.Warning.WithAlpha(0.14)).Radius(gfx.RadiusFull).PadX(Space2)
				}
			}, func() {
				if len(referenced) == 0 {
					ui.Text(c, a.S.Shell.InspectorNoVars).FontSize(theme.Metrics.FontSizeS).Muted()
					return
				}
				for i, name := range referenced {
					if i >= 6 {
						break
					}
					unresolved := slices.Contains(missing, name)
					pillBg, pillFg := a.palette.RailActive, theme.Primary
					if unresolved {
						pillBg, pillFg = a.palette.Warning.WithAlpha(0.14), a.palette.Warning
					}
					ui.Row(c.Key(name)).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
						ui.Text(c, "{{"+name+"}}").Mono().FontSize(11).Color(pillFg).
							Background(pillBg).Radius(Space1).PadX(Space1 + 2).Ellipsis()
						ui.Spacer(c)
						if unresolved {
							statusDot(c, a.palette.Warning)
						} else {
							statusDot(c, theme.Success)
						}
					})
				}
			})

			if response := a.response.views[tab.ID]; response != nil && response.source == tab.Response && !tab.Sending && tab.Err == "" {
				inspCard(c, a.S.Response.Title, nil, func() {
					statusColor := a.palette.StatusColor(theme, tab.Response.StatusCode)
					ui.Row(c).FillWidth().Items(ui.Center).Children(func() {
						ui.Row(c).Items(ui.Center).Gap(Space1).PadX(Space2).PadY(Space1 / 2).
							Radius(gfx.RadiusFull).Background(statusColor.WithAlpha(0.14)).Children(func() {
							statusDot(c, statusColor)
							ui.Text(c, tab.Response.Status).FontSize(theme.Metrics.FontSizeS).Bold().Color(statusColor).Ellipsis()
						})
					})
					studioDetail(c, a.S.Response.Duration, response.duration)
					studioDetail(c, a.S.Response.Size, response.size)
					if response.json && response.pretty != "" {
						ui.Paragraph(c, studioResponseExcerpt(response.pretty), 10).Mono().FillWidth().Pad(Space2).
							FontSize(theme.Metrics.FontSizeS).Background(a.palette.InputBg).
							Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl)
					}
				})
			}
		})
	})
}

func studioResponseExcerpt(value string) string {
	lines := 0
	for index, char := range value {
		if char == '\n' {
			lines++
		}
		if lines >= 8 || index >= 480 {
			return strings.TrimSpace(value[:index]) + "…"
		}
	}
	return value
}
