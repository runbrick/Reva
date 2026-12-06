package gui

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const globalsSidebarID = "__reva_globals__"

type globalsUIState struct {
	loaded    bool
	variables []model.KV
	saved     []model.KV
	table     kvTableState
	err       string
}

func (a *App) globalVariables() []model.KV {
	return a.ensureP1().globals.Enabled()
}

func (a *App) syncGlobalsDraft() *globalsUIState {
	p := a.ensureP1()
	g := &p.globalsUI
	if !g.loaded {
		list := p.globals.List()
		g.variables = slices.Clone(list)
		g.saved = slices.Clone(list)
		g.loaded = true
	}
	return g
}

func (g *globalsUIState) dirty() bool {
	return !slices.Equal(g.variables, g.saved)
}

func (a *App) envGlobalsSidebarRow(c ui.C) {
	g := a.syncGlobalsDraft()
	theme := c.Theme()
	selected := a.env.selected == globalsSidebarID
	row := ui.ButtonBase(c.Key("globals-row"), a.S.P1.GlobalsTitle).FillWidth().Height(theme.Metrics.ControlHeight).
		PadX(Space2).Gap(Space2).Justify(ui.Start).Radius(theme.Metrics.RadiusControl).
		Hover(ui.Look{}.Background(theme.Hover)).Focus(ui.Look{}.Ring(Space1/2, theme.Ring))
	if selected {
		row.Background(a.palette.RailActive)
	}
	row.Children(func() {
		ui.Icon(c, icons.Globe).Size(14, 14).Color(theme.Primary).Shrink(0)
		label := ui.Text(c, a.S.P1.GlobalsTitle).FontSize(theme.Metrics.FontSizeS).Grow(1).MinWidth(0).Ellipsis()
		if selected {
			label.Bold()
		}
		if g.dirty() {
			ui.Text(c, a.S.Env.UnsavedMark).Color(a.palette.Warning).Shrink(0)
		}
		if count := len(g.variables); count > 0 {
			ui.Text(c, strconv.Itoa(count)).FontSize(10).Mono().Muted().
				Background(a.palette.Subtle).Radius(gfx.RadiusFull).PadX(5).Shrink(0)
		}
	})
	if row.Clicked() {
		a.env.selected, a.env.rename, a.env.err = globalsSidebarID, false, ""
	}
	ui.Divider(c)
}

func (a *App) envGlobalsMain(c ui.C) {
	g := a.syncGlobalsDraft()
	theme := c.Theme()
	g.table.syncBulk(&g.variables)
	g.table.sync(g.variables)
	ui.Column(c.Key("globals-editor")).Fill().Children(func() {
		a.envEditorHeader(c, envHeaderSpec{
			icon:      icons.Globe,
			title:     a.S.P1.GlobalsTitle,
			isGlobals: true,
			dirty:     g.dirty(),
			onDiscard: func() {
				g.variables = slices.Clone(g.saved)
				g.table = kvTableState{}
				g.err = ""
			},
			onSave: a.saveGlobals,
		})
		ui.Row(c).FillWidth().Basis(0).Grow(1).MinHeight(0).Pad(Space4).Gap(Space4).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).FillHeight().Gap(Space3).Children(func() {
				a.envPrecedenceBar(c, true)
				ui.Column(c).FillWidth().Basis(0).Grow(1).MinHeight(0).Pad(Space4).Gap(Space3).
					Background(theme.Card).Border(1, theme.Border).Radius(theme.Metrics.RadiusSurface).Children(func() {
					ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
						ui.Text(c, a.S.P1.GlobalsTitle).FontSize(theme.Metrics.FontSizeM).Bold().Ellipsis()
						ui.Text(c, strconv.Itoa(len(g.variables))).FontSize(11).Mono().Muted().
							Background(a.palette.Subtle).Border(1, theme.Border).Radius(gfx.RadiusFull).PadX(6).Shrink(0)
					})
					ui.Wrap(c, a.S.P1.GlobalsDescription).Muted().FontSize(theme.Metrics.FontSizeS).FillWidth()
					ui.Wrap(c, a.S.P1.GlobalsPrecedence).Muted().FontSize(theme.Metrics.FontSizeS).FillWidth()
					ui.Scroll(c).FillWidth().Basis(0).Grow(1).MinHeight(0).Gap(Space3).Children(func() {
						a.kvTableWithLabels(c, &g.table, &g.variables, "", a.S.Env.Key, a.S.Env.Value, a.S.Env.Description, a.S.Env.AddRow)
					})
				})
				if g.err != "" {
					ui.Wrap(c, g.err).Color(theme.Danger)
				}
				if ui.Shortcut(c, ui.Primary, "s") {
					c.After(a.saveGlobals)
				}
			})
			if a.studioInspectorFits(c) {
				enabled := envEnabledCount(g.variables)
				ui.Column(c).Width(studioInspectorWidth).Shrink(0).Children(func() {
					studioCard(c, a.S.Env.Details, icons.Info, func() {
						studioDetail(c, a.S.Env.Scope, a.S.Env.ScopeGlobalsTag)
						studioDetail(c, a.S.Env.Variables, strconv.Itoa(len(g.variables)))
						studioDetail(c, a.S.Env.EnabledVariables, fmt.Sprintf("%d / %d", enabled, len(g.variables)))
					})
				})
			}
		})
	})
}

func (a *App) saveGlobals() {
	p := a.ensureP1()
	g := &p.globalsUI
	g.table.sync(g.variables)
	if err := p.globals.Save(g.variables); err != nil {
		g.err = err.Error()
		a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
		return
	}
	g.saved = slices.Clone(g.variables)
	g.err = ""
	a.Toast(a.S.P1.GlobalsSaved, "", ui.ToastSuccess)
}
