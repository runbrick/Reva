package gui

import (
	"slices"
	"strconv"
	"strings"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type collectionEnvironmentDraft struct {
	scope, saved *model.CollectionEnvironmentScope
	checks       map[string]*bool
	editedID     string
	table        kvTableState
}

func newCollectionEnvironmentDraft(scope *model.CollectionEnvironmentScope) collectionEnvironmentDraft {
	clone := scope.Clone()
	if clone == nil {
		clone = &model.CollectionEnvironmentScope{}
	}
	clone.ActiveID = ""
	return collectionEnvironmentDraft{scope: clone, saved: clone.Clone(), checks: make(map[string]*bool)}
}

func (d *collectionEnvironmentDraft) dirty() bool { return !d.scope.Equal(d.saved) }

func (d *collectionEnvironmentDraft) valid() bool {
	for _, env := range d.scope.Local {
		if strings.TrimSpace(env.Name) == "" {
			return false
		}
	}
	return true
}

func (a *App) applyCollectionEnvironmentDraft(col model.Collection, draft *collectionEnvironmentDraft) model.Collection {
	active, _ := a.activeEnvironment(col)
	col.EnvironmentScope = draft.scope.Clone()
	for index := range col.EnvironmentScope.Local {
		env := &col.EnvironmentScope.Local[index]
		env.Name = strings.TrimSpace(env.Name)
	}
	if _, ok := a.environmentFor(col, active.ID); ok {
		col.EnvironmentScope.ActiveID = active.ID
	}
	return col
}

func (a *App) collectionEnvironments(c ui.C, d *collectionEnvironmentDraft) {
	s, theme := a.S.Collections, c.Theme()
	envs := a.availableEnvironments(model.Collection{EnvironmentScope: d.scope})
	var shared []model.Environment
	for _, env := range envs {
		if _, local := d.scope.FindLocal(env.ID); !local {
			shared = append(shared, env)
		}
	}
	activeID := ""
	if tab := a.Active(); tab != nil && tab.CollectionID != "" {
		if col, ok := a.Svc.Collections.Get(tab.CollectionID); ok {
			if active, ok := a.activeEnvironment(col); ok {
				activeID = active.ID
			}
		}
	}

	// Card 1: Collection-only environments
	ui.Column(c.Key("local-envs")).FillWidth().Pad(Space4).Gap(Space3).
		Background(theme.Card).Border(1, theme.Border).Radius(theme.Metrics.RadiusSurface).Children(func() {
		ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
			ui.Icon(c, envScopeIcon(envScopeCollection)).Size(15, 15).Color(theme.Primary).Shrink(0)
			ui.Text(c, s.LocalEnvironments).Bold().FontSize(theme.Metrics.FontSizeM).Shrink(0)
			a.envScopeBadge(c, envScopeCollection, true)
			ui.Text(c, strconv.Itoa(len(d.scope.Local))).FontSize(11).Mono().Muted().
				Background(a.palette.Subtle).Border(1, theme.Border).Radius(gfx.RadiusFull).PadX(6).Shrink(0)
			ui.Spacer(c)
			if ui.Button(c, s.NewLocalEnvironment).Small().Outline().Icon(icons.Plus).Shrink(0).Clicked() {
				c.After(func() { d.addLocal(a.S.Env.NewEnvironment) })
			}
		})
		ui.Wrap(c, s.LocalEnvironmentsHelp).FontSize(theme.Metrics.FontSizeS).Muted().FillWidth()
		if len(d.scope.Local) == 0 {
			ui.Wrap(c, s.NoLocalEnvironments).FontSize(theme.Metrics.FontSizeS).Muted().FillWidth().PadY(Space1)
		}
		for index := range d.scope.Local {
			env := &d.scope.Local[index]
			ui.Column(c.Key("local:" + env.ID)).FillWidth().Gap(Space2).Children(func() {
				ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).PadX(Space2).PadY(Space1).
					Radius(theme.Metrics.RadiusControl).Background(a.palette.Subtle).Border(1, theme.Border).Children(func() {
					a.collectionEnvironmentCheckbox(c, d, *env, envs)
					ui.Spacer(c)
					if count := len(env.Variables); count > 0 {
						ui.Text(c, strconv.Itoa(count)).FontSize(10).Mono().Muted().
							Background(theme.Card).Border(1, theme.Border).Radius(gfx.RadiusFull).PadX(6).Shrink(0)
					}
					if env.ID == activeID {
						ui.Text(c, a.S.Env.Active).FontSize(10).Bold().Color(theme.Success).
							Background(theme.Success.WithAlpha(0.12)).Border(1, theme.Success.WithAlpha(0.28)).
							Radius(gfx.RadiusFull).PadX(Space2).Shrink(0)
					}
					edit, icon := a.S.Env.Edit, icons.Pencil
					if d.editedID == env.ID {
						edit, icon = a.S.Env.Close, icons.X
					}
					if ui.Button(c, edit).Small().Ghost().Icon(icon).IconOnly().Tooltip(edit).Shrink(0).Clicked() {
						c.After(func() { d.toggleEditor(env.ID) })
					}
				})
				if d.editedID == env.ID {
					a.collectionLocalEnvironmentEditor(c.Key("editor:"+env.ID), d, env)
				}
			})
		}
	})

	modulesEnabled := !a.Svc.Settings.Get().DisableModuleURLs
	// Card 2: Shared global environments
	ui.Column(c.Key("shared-envs")).FillWidth().Pad(Space4).Gap(Space3).
		Background(theme.Card).Border(1, theme.Border).Radius(theme.Metrics.RadiusSurface).Children(func() {
		ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
			ui.Icon(c, envScopeIcon(envScopeGlobal)).Size(15, 15).Color(theme.Success).Shrink(0)
			ui.Text(c, s.SharedEnvironments).Bold().FontSize(theme.Metrics.FontSizeM).Shrink(0)
			a.envScopeBadge(c, envScopeGlobal, true)
			ui.Text(c, strconv.Itoa(len(shared))).FontSize(11).Mono().Muted().
				Background(a.palette.Subtle).Border(1, theme.Border).Radius(gfx.RadiusFull).PadX(6).Shrink(0)
			ui.Spacer(c)
			if ui.Button(c, a.S.Env.Manage).Small().Ghost().Icon(icons.Globe).Shrink(0).Clicked() {
				c.After(a.openEnvironments)
			}
		})
		ui.Wrap(c, s.SharedEnvironmentsHelp).FontSize(theme.Metrics.FontSizeS).Muted().FillWidth()
		if len(shared) == 0 {
			ui.Wrap(c, s.NoSharedEnvironments).FontSize(theme.Metrics.FontSizeS).Muted().FillWidth().PadY(Space1)
		}
		for _, env := range shared {
			ui.Row(c.Key("shared:"+env.ID)).FillWidth().Items(ui.Center).Gap(Space2).PadX(Space2).PadY(Space1).
				Radius(theme.Metrics.RadiusControl).Background(a.palette.Subtle).Border(1, theme.Border).Children(func() {
				a.collectionEnvironmentCheckbox(c, d, env, envs)
				ui.Spacer(c)
				if count := len(env.Variables); count > 0 {
					ui.Text(c, strconv.Itoa(count)).FontSize(10).Mono().Muted().
						Background(theme.Card).Border(1, theme.Border).Radius(gfx.RadiusFull).PadX(6).Shrink(0)
				}
				if modulesEnabled && ui.Button(c.Key("editURLs:"+env.ID), s.EditURLs).Small().Outline().Clicked() {
					d.toggleEditor(env.ID)
				}
				if env.ID == activeID {
					ui.Text(c, a.S.Env.Active).FontSize(10).Bold().Color(theme.Success).
						Background(theme.Success.WithAlpha(0.12)).Border(1, theme.Success.WithAlpha(0.28)).
						Radius(gfx.RadiusFull).PadX(Space2).Shrink(0)
				}
			})
			if modulesEnabled && d.editedID == env.ID {
				a.moduleTable(c.Key("urls:"+env.ID), d, env)
			}
		}
	})
}

func (a *App) collectionEnvironmentCheckbox(c ui.C, d *collectionEnvironmentDraft, env model.Environment, envs []model.Environment) {
	checked := d.checks[env.ID]
	if checked == nil {
		checked = new(bool)
		d.checks[env.ID] = checked
	}
	*checked = d.scope.Shows(env.ID)
	name := env.Name
	if strings.TrimSpace(name) == "" {
		name = a.S.Env.NewEnvironment
	}
	if !ui.Checkbox(c, checked, name).Label(name).MinWidth(0).Changed() {
		return
	}
	if d.scope.VisibleIDs == nil {
		d.scope.VisibleIDs = make([]string, 0, len(envs))
		for _, candidate := range envs {
			if candidate.ID != "" {
				d.scope.VisibleIDs = append(d.scope.VisibleIDs, candidate.ID)
			}
		}
	}
	if *checked {
		d.scope.VisibleIDs = append(d.scope.VisibleIDs, env.ID)
	} else {
		d.scope.VisibleIDs = slices.DeleteFunc(d.scope.VisibleIDs, func(id string) bool { return id == env.ID })
	}
	slices.Sort(d.scope.VisibleIDs)
}

func (a *App) collectionLocalEnvironmentEditor(c ui.C, d *collectionEnvironmentDraft, env *model.Environment) {
	theme := c.Theme()
	ui.Column(c).FillWidth().Gap(Space2).Pad(Space3).
		Background(a.palette.Surface).Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).Children(func() {
		ui.Row(c).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
			ui.TextField(c, &env.Name, a.S.Env.Name, a.S.Env.NewEnvironment).Grow(1).MinWidth(0).Background(a.palette.InputBg)
			if ui.Button(c, a.S.Env.Delete).Small().Icon(icons.Trash2).IconOnly().Ghost().Tooltip(a.S.Env.Delete).Clicked() {
				c.After(func() { d.deleteLocal(env.ID) })
			}
		})
		if !a.Svc.Settings.Get().DisableModuleURLs {
			a.moduleTable(c, d, *env)
			ui.Text(c, a.S.Env.Variables).Bold()
		}
		a.kvTable(c, &d.table, &env.Variables)
	})
}

func (d *collectionEnvironmentDraft) addLocal(name string) {
	id := storage.NewID()
	d.scope.Local = append(d.scope.Local, model.Environment{Version: model.SchemaVersion, ID: id, Name: name})
	if d.scope.VisibleIDs != nil {
		d.scope.VisibleIDs = append(d.scope.VisibleIDs, id)
		slices.Sort(d.scope.VisibleIDs)
	}
	d.toggleEditor(id)
}

func (d *collectionEnvironmentDraft) toggleEditor(id string) {
	if d.editedID == id {
		id = ""
	}
	d.editedID, d.table = id, kvTableState{}
}

func (d *collectionEnvironmentDraft) deleteLocal(id string) {
	d.scope.ModuleURLs = slices.DeleteFunc(d.scope.ModuleURLs, func(row model.ModuleURL) bool { return row.EnvironmentID == id })
	d.scope.Local = slices.DeleteFunc(d.scope.Local, func(env model.Environment) bool { return env.ID == id })
	if len(d.scope.Local) == 0 {
		d.scope.Local = nil
	}
	d.scope.VisibleIDs = slices.DeleteFunc(d.scope.VisibleIDs, func(candidate string) bool { return candidate == id })
	delete(d.checks, id)
	d.toggleEditor(id)
}
