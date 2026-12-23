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

func (a *App) moduleTable(d *collectionEnvironmentDraft, env model.Environment) {
	col, _ := a.tabCollection(a.Active())
	s := a.S.Collections
	ui.Row().FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
		ui.Text(s.Module).Width(Space6 * 6).Bold()
		ui.Text(s.BaseURL).Bold()
		ui.Spacer()
		if ui.Button(s.NewModule).Icon(icons.Plus).Small().Ghost().Clicked() {
			ui.After(func() { a.collectionNameDialog(collectionModule, collectionNode{collectionID: col.ID}) })
		}
		for _, kv := range slices.Backward(env.Variables) {
			if kv.Key == "baseUrl" && !kv.Disabled && kv.Value != "" {
				hasDefault := d.scope.Prefix(env.ID, model.DefaultModule) != ""
				if ui.Button(s.ImportBase).Small().Outline().Disabled(hasDefault).Clicked() {
					setPrefix(d.scope, env.ID, model.DefaultModule, kv.Value)
				}
				break
			}
		}
	})
	field := func(id, name string) {
		ui.Key("module:" + id)
		value := d.scope.Prefix(env.ID, id)
		ui.Row().FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
			ui.Text(name).Width(Space6 * 6).Ellipsis()
			if ui.TextField(&value, s.BaseURL+" · "+name, "https://").Grow(1).MinWidth(0).Background(a.palette.InputBg).Changed() {
				setPrefix(d.scope, env.ID, id, value)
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

func setPrefix(scope *model.CollectionEnvironmentScope, env, id, value string) {
	rows := scope.ModuleURLs
	i := slices.IndexFunc(rows, func(row model.ModuleURL) bool { return row.EnvironmentID == env && row.ModuleID == id })
	if i < 0 {
		if value != "" {
			scope.ModuleURLs = append(rows, model.ModuleURL{EnvironmentID: env, ModuleID: id, URL: value})
		}
	} else if value == "" {
		scope.ModuleURLs = slices.Delete(rows, i, i+1)
	} else {
		rows[i].URL = value
	}
}

func (a *App) sharedModuleLink(env string) {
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
	ui.Row().FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
		ui.Text(s.ModuleCollection).Muted()
		ui.Select(selected, ids, func(id string) string {
			for _, col := range cols {
				if col.ID == id {
					return col.Name
				}
			}
			return ""
		}).Label(s.ModuleCollection).Grow(1).MinWidth(0)
		if ui.Button(s.EditURLs).Outline().Clicked() {
			ui.After(func() {
				t := a.openCollectionSettings(collectionNode{collectionID: *selected}, collectionSettingsEnvironments)
				a.collections.settings[t.ID].environments.editedID = env
			})
		}
	})
}

type prefixEditor struct {
	open                    bool
	collection, env, module string
	title, value, err       string
}

// A plain folder is not a module. Root requests and drafts can select a
// module, and nested folders inherit their top-level module.
func showModulePicker(col model.Collection, requestID string) bool {
	for _, item := range col.Items {
		if item.Type == model.ItemFolder && model.FindItem(item.Items, requestID) != nil {
			return item.ModuleID != ""
		}
	}
	return true
}

func (a *App) moduleName(col model.Collection, id string) string {
	if id == model.DefaultModule {
		return a.S.Collections.DefaultModule
	}
	for _, item := range col.Items {
		if item.ModuleID == id {
			return item.Name
		}
	}
	return a.S.Collections.MissingModule
}

func (a *App) requestModulePrefix(t *Tab, edit *prefixEditor, height float32, compact bool) bool {
	if a.Svc.Settings.Get().DisableModuleURLs {
		edit.open = false
		return false
	}
	req := &t.Request
	path := execution.IsModulePath(req.URL)
	if req.Method == model.MethodGRPC || (!path && strings.TrimSpace(req.URL) != "") {
		return false
	}
	col, ok := a.tabCollection(t)
	if !ok {
		return false
	}
	picker := showModulePicker(col, req.ID)
	if !picker && !path {
		return false
	}
	ids := []string{"", model.DefaultModule}
	for _, item := range col.Items {
		if item.ModuleID != "" {
			ids = append(ids, item.ModuleID)
		}
	}
	if len(ids) == 2 && req.ModuleID == "" && (col.EnvironmentScope == nil || len(col.EnvironmentScope.ModuleURLs) == 0) && !path {
		return false
	}
	s := a.S.Collections
	name := func(id string) string { return a.moduleName(col, id) }
	pickerWidth, prefixMax := float32(Space6*6), float32(Space6*14)
	if compact {
		pickerWidth, prefixMax = Space6*3, Space6*3
	}
	theme := ui.PageTheme()
	available := ids
	if picker {
		if !slices.Contains(ids, req.ModuleID) {
			ids = append(ids, req.ModuleID)
		}
		if ui.Select(&req.ModuleID, ids, func(id string) string {
			if id == "" {
				return s.InheritedModule + name(col.RequestModule(model.Request{ID: req.ID}))
			}
			return name(id)
		}).Label(s.Module).Width(pickerWidth).MinWidth(Space6*3).Height(height).Border(0, theme.Border).Background(a.palette.InputBg).Changed() {
			t.Dirty = true
		}
		ui.Divider().Vertical().Height(height - Space3)
	}
	env, active := a.activeEnvironment(col)
	id := col.RequestModule(*req)
	prefix := col.ModulePrefix(*req, env.ID)
	label := strings.TrimRight(prefix, "/")
	if label == "" {
		label = s.EditURLs
	}
	ui.Key("prefix")
	btn := ui.ButtonBase(s.EditURLs + " · " + name(id)).
		Height(height).MinWidth(Space6 * 3).MaxWidth(prefixMax).PadX(Space2).Items(ui.Center).
		Tooltip(label).Hover(ui.Look{}.Background(theme.Hover)).Focus(ui.Look{}.Ring(2, theme.Ring))
	btn.Children(func() { ui.Text(label).Color(theme.Primary).Ellipsis() })
	if btn.Clicked() {
		if !active || !slices.Contains(available, id) {
			ui.After(func() { a.openCollectionSettings(collectionNode{collectionID: col.ID}, collectionSettingsEnvironments) })
		} else {
			*edit = prefixEditor{open: true, collection: col.ID, env: env.ID, module: id, title: env.Name + " · " + name(id), value: prefix}
		}
	}
	return true
}

func (a *App) prefixDialog(t *Tab, e *prefixEditor) {
	if !e.open {
		return
	}
	s := a.S.Collections
	ui.Modal(&e.open, s.EditURLs+" · "+e.title, ui.ModalSpec{}, func() {
		ui.Column().FillWidth().Gap(Space2).Children(func() {
			ui.Wrap(s.PrefixHelp).Muted().FillWidth()
			if ui.TextField(&e.value, s.BaseURL, "https://").FillWidth().AutoFocus().Changed() {
				e.err = ""
			}
			if e.err != "" {
				ui.Wrap(e.err).FillWidth().Color(ui.PageTheme().Danger)
			}
			if execution.IsModulePath(t.Request.URL) {
				raw, err := execution.JoinModuleURL(e.value, t.Request.URL)
				preview := vars.Expand(raw, a.VarsFor(t))
				if err == nil && execution.ValidModuleURL(preview) {
					ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
						ui.Text(preview).Muted().Grow(1).Ellipsis()
						if ui.Button(a.S.Response.Copy + " · " + s.PreviewURL).Icon(icons.Copy).Small().IconOnly().Ghost().Tooltip(preview).Clicked() {
							if err := app.SetClipboardText(preview); err != nil {
								a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
							}
						}
					})
				}
			}
		})
	}, func() {
		if ui.Button(s.Cancel).Outline().Clicked() {
			e.open = false
		}
		if ui.Button(s.Save).Label(s.Save + " · " + s.BaseURL).Clicked() {
			ui.After(func() { a.savePrefix(t, e) })
		}
	})
}

func (a *App) savePrefix(t *Tab, e *prefixEditor) {
	s := a.S.Collections
	value := strings.TrimSpace(e.value)
	expanded := vars.Expand(value, a.VarsFor(t))
	if value != "" && (!execution.ValidModuleURL(expanded) || strings.ContainsAny(expanded, "?#")) {
		e.err = s.MissingURL
		return
	}
	col, ok := a.Svc.Collections.Get(e.collection)
	if !ok {
		e.err = s.SettingsSaveFailed
		return
	}
	var pending *collectionEnvironmentDraft
	for _, tab := range a.tabs {
		if tab.Kind == collectionSettingsTabKind && tab.CollectionID == col.ID && tab.TargetID == "" {
			pending = &a.collections.settings[tab.ID].environments
			if pending.scope.Prefix(e.env, e.module) != pending.saved.Prefix(e.env, e.module) {
				e.err = s.PrefixConflict
				return
			}
			break
		}
	}
	col.EnvironmentScope = col.EnvironmentScope.Clone()
	if col.EnvironmentScope == nil {
		col.EnvironmentScope = &model.CollectionEnvironmentScope{ActiveID: e.env}
	}
	setPrefix(col.EnvironmentScope, e.env, e.module, value)
	if err := a.Svc.Collections.Save(col); err != nil {
		e.err = s.SettingsSaveFailed
		return
	}
	if pending != nil {
		setPrefix(pending.scope, e.env, e.module, value)
		setPrefix(pending.saved, e.env, e.module, value)
	}
	e.open = false
}

func (a *App) moduleErrorMessage() string {
	if a.Svc.Settings.Get().DisableModuleURLs {
		return a.S.Settings.ModuleURLsDisabled
	}
	return a.S.Collections.MissingURL
}
