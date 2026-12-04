package gui

import (
	"slices"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/model"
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
		ui.Icon(c, icons.Globe).Size(Space4, Space4).Color(theme.Primary)
		ui.Text(c, a.S.P1.GlobalsTitle).Grow(1).Ellipsis()
		if g.dirty() {
			ui.Text(c, a.S.Env.UnsavedMark).Color(a.palette.Warning)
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
	ui.Column(c.Key("globals-editor")).Fill().Pad(Space4).Gap(Space3).Children(func() {
		g.table.syncBulk(&g.variables)
		g.table.sync(g.variables)
		ui.Row(c).FillWidth().Items(ui.Center).Gap(Space3).Children(func() {
			ui.Row(c).Size(Space6*2, Space6*2).Center().Radius(theme.Metrics.RadiusSurface).Background(theme.Accent).Children(func() {
				ui.Icon(c, icons.Globe).Size(Space6, Space6).Color(theme.AccentForeground)
			})
			ui.Column(c).Grow(1).Gap(Space1).Children(func() {
				ui.Text(c, a.S.P1.GlobalsTitle).FontSize(theme.Metrics.FontSizeL).Bold().Ellipsis()
				ui.Wrap(c, a.S.P1.GlobalsDescription).Muted().FontSize(theme.Metrics.FontSizeS).FillWidth()
			})
		})
		ui.Row(c).FillWidth().Gap(Space3).Items(ui.Center).Children(func() {
			ui.Text(c, a.S.P1.GlobalsPrecedence).Muted().FontSize(theme.Metrics.FontSizeS).Ellipsis()
			if g.dirty() {
				ui.Text(c, a.S.Env.Unsaved).FontSize(theme.Metrics.FontSizeS).Color(a.palette.Warning).Ellipsis()
			}
			ui.Spacer(c)
			if ui.Button(c, a.S.Env.Discard).Outline().Disabled(!g.dirty()).Clicked() {
				c.After(func() {
					g.variables = slices.Clone(g.saved)
					g.table = kvTableState{}
					g.err = ""
				})
			}
			if ui.Button(c, a.S.Env.Save).Icon(icons.Check).Shrink(0).Disabled(!g.dirty()).Clicked() {
				c.After(a.saveGlobals)
			}
		})
		ui.Divider(c)
		ui.Scroll(c).FillWidth().Grow(1).Gap(Space3).Children(func() {
			a.kvTableWithLabels(c, &g.table, &g.variables, "", a.S.Env.Key, a.S.Env.Value, a.S.Env.Description, a.S.Env.AddRow)
		})
		if g.err != "" {
			ui.Wrap(c, g.err).Color(theme.Danger)
		}
		if ui.Shortcut(c, ui.Primary, "s") {
			c.After(a.saveGlobals)
		}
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
