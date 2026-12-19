package gui

import (
	"slices"
	"strings"

	"github.com/runbrick/reva/internal/execution"
	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/vars"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func (a *App) moduleTable(c ui.C, d *collectionEnvironmentDraft, env model.Environment) {
	col, _ := a.tabCollection(a.Active())
	s := a.S.Collections
	ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
		ui.Text(c, s.Module).Width(Space6 * 6).Bold()
		ui.Text(c, s.BaseURL).Bold()
		ui.Spacer(c)
		if ui.Button(c, s.NewModule).Icon(icons.Plus).Small().Ghost().Clicked() {
			c.After(func() { a.collectionNameDialog(collectionModule, collectionNode{collectionID: col.ID}) })
		}
		for _, kv := range slices.Backward(env.Variables) {
			if kv.Key == "baseUrl" && !kv.Disabled && kv.Value != "" {
				hasDefault := d.scope.Prefix(env.ID, model.DefaultModule) != ""
				if ui.Button(c, s.ImportBase).Small().Outline().Disabled(hasDefault).Clicked() {
					d.setPrefix(env.ID, model.DefaultModule, kv.Value)
				}
				break
			}
		}
	})
	field := func(id, name string) {
		rc := c.Key("module:" + id)
		value := d.scope.Prefix(env.ID, id)
		ui.Row(rc).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
			ui.Text(rc, name).Width(Space6 * 6).Ellipsis()
			if ui.TextField(rc, &value, s.BaseURL+" · "+name, "https://").Grow(1).MinWidth(0).Background(a.palette.InputBg).Changed() {
				d.setPrefix(env.ID, id, value)
			}
		})
	}
	field(model.DefaultModule, s.DefaultModule)
	for _, item := range col.Items {
		if item.ModuleID != "" {
			field(item.ModuleID, item.Name)
		}
	}
}

func (d *collectionEnvironmentDraft) setPrefix(env, id, value string) {
	rows := d.scope.ModuleURLs
	i := slices.IndexFunc(rows, func(row model.ModuleURL) bool { return row.EnvironmentID == env && row.ModuleID == id })
	if i < 0 {
		if value != "" {
			d.scope.ModuleURLs = append(rows, model.ModuleURL{EnvironmentID: env, ModuleID: id, URL: value})
		}
	} else if value == "" {
		d.scope.ModuleURLs = slices.Delete(rows, i, i+1)
	} else {
		rows[i].URL = value
	}
}

func (a *App) sharedModuleLink(c ui.C, env string) {
	cols := a.Svc.Collections.List()
	ids := make([]string, 0, len(cols))
	for _, col := range cols {
		if _, local := col.EnvironmentScope.FindLocal(env); !local {
			ids = append(ids, col.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	selected := &a.env.moduleCollection
	if !slices.Contains(ids, *selected) {
		*selected = ids[0]
	}
	s := a.S.Collections
	ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
		ui.Text(c, s.ModuleCollection).Muted()
		ui.Select(c, selected, ids, func(id string) string {
			for _, col := range cols {
				if col.ID == id {
					return col.Name
				}
			}
			return ""
		}).Label(s.ModuleCollection).Grow(1).MinWidth(0)
		if ui.Button(c, s.EditURLs).Outline().Clicked() {
			c.After(func() {
				t := a.openCollectionSettings(collectionNode{collectionID: *selected}, collectionSettingsEnvironments)
				a.collections.settings[t.ID].environments.editedID = env
			})
		}
	})
}

func (a *App) requestModuleBar(c ui.C, t *Tab) {
	req := &t.Request
	if req.Method == model.MethodGRPC {
		return
	}
	path := execution.IsModulePath(req.URL)
	if !path && strings.TrimSpace(req.URL) != "" {
		return
	}
	col, _ := a.tabCollection(t)
	ids := []string{"", model.DefaultModule}
	for _, it := range col.Items {
		if it.ModuleID != "" {
			ids = append(ids, it.ModuleID)
		}
	}
	if !path && len(ids) == 2 && req.ModuleID == "" && (col.EnvironmentScope == nil || len(col.EnvironmentScope.ModuleURLs) == 0) {
		return
	}
	s := a.S.Collections
	name := func(id string) string {
		if id == model.DefaultModule {
			return s.DefaultModule
		}
		for _, it := range col.Items {
			if it.ModuleID == id {
				return it.Name
			}
		}
		return s.MissingModule
	}
	if !slices.Contains(ids, req.ModuleID) {
		ids = append(ids, req.ModuleID)
	}
	ui.Row(c).FillWidth().Gap(Space2).PadY(Space1).Items(ui.Center).Children(func() {
		if ui.Select(c, &req.ModuleID, ids, func(id string) string {
			if id == "" {
				return s.InheritedModule + name(col.RequestModule(model.Request{ID: req.ID}))
			}
			return name(id)
		}).Label(s.Module).Width(Space6 * 8).Changed() {
			t.Dirty = true
		}
		env, _ := a.activeEnvironment(col)
		if path {
			raw, err := execution.JoinModuleURL(col.ModulePrefix(*req, env.ID), req.URL)
			preview := vars.Expand(raw, a.VarsFor(t))
			if err != nil || !execution.ValidModuleURL(preview) {
				ui.Text(c, s.MissingURL).Color(c.Theme().Danger).Grow(1).Ellipsis()
			} else {
				ui.Text(c, s.PreviewURL+"  "+preview).Muted().Grow(1).Ellipsis()
				if ui.Button(c, a.S.Response.Copy+" · "+s.PreviewURL).Icon(icons.Copy).Small().IconOnly().Ghost().Tooltip(preview).Clicked() {
					if err := app.SetClipboardText(preview); err != nil {
						a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
					}
				}
			}
		} else {
			ui.Spacer(c)
		}
		if col.ID != "" && ui.Button(c, s.EditURLs).Small().Ghost().Clicked() {
			c.After(func() {
				tab := a.openCollectionSettings(collectionNode{collectionID: col.ID}, collectionSettingsEnvironments)
				a.collections.settings[tab.ID].environments.editedID = env.ID
			})
		}
	})
}
