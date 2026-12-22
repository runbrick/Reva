package gui

import (
	"fmt"
	"slices"

	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/ui"
)

type varDefinitionState struct {
	name, value, err string
	focused, list    bool
}

type varDestination uint8

const (
	varDestinationEnvironment varDestination = iota
	varDestinationCollection
	varDestinationGlobal
)

func (a *App) varDefinitionForm(t *Tab, s *varFieldState) {
	d := &s.definition
	labels := a.S.Request
	col, _ := a.tabCollection(t)
	env, hasEnv := a.activeScopedEnvironment(col)
	ui.TextField(&d.value, labels.VarDefineValue, labels.VarDefineValue).FillWidth()
	ui.Text(labels.VarAddTo).Muted()

	add := func(label string, destination varDestination) {
		if ui.Button(label).Small().Outline().FillWidth().Clicked() {
			name, value := d.name, d.value
			ui.After(func() {
				d.err = a.defineURLVariable(t, destination, name, value)
				if d.err == "" {
					a.Toast(labels.VarSaved, "", ui.ToastSuccess)
				}
			})
		}
	}
	if hasEnv {
		add(fmt.Sprintf(labels.VarScopeEnv, env.env.Name), varDestinationEnvironment)
	} else {
		ui.Row().Gap(Space2).Children(func() {
			if ui.Button(labels.VarChooseEnv).Small().Ghost().Clicked() {
				s.cardOpen = false
				a.env.picker = true
			}
			if ui.Button(labels.VarCreateEnv).Small().Ghost().Clicked() {
				s.cardOpen = false
				ui.After(func() {
					a.openEnvironments()
					a.createEnvironment()
				})
			}
		})
	}
	if col.ID != "" {
		add(fmt.Sprintf(labels.VarScopeCollection, col.Name), varDestinationCollection)
	} else {
		ui.Text(labels.VarNoCollection).Muted()
	}
	add(labels.VarScopeGlobal, varDestinationGlobal)
	if d.err != "" {
		ui.Wrap(d.err).Color(ui.PageTheme().Danger).FillWidth()
	}
}

func (a *App) varURLList(t *Tab, s *varFieldState) {
	d := &s.definition
	if ui.Button(a.S.Request.VarURLVariables).Small().Ghost().Clicked() {
		d.list = !d.list
	}
	if !d.list {
		return
	}
	seen := make(map[string]bool)
	ui.Scroll().FillWidth().Height(Space6 * 3).Gap(Space1).Children(func() {
		for _, token := range s.parsed {
			if seen[token.Name] {
				continue
			}
			seen[token.Name] = true
			info := a.resolveVarInfo(t, token.Name)
			ui.Key(token.Name)
			ui.Row().FillWidth().Gap(Space2).Children(func() {
				ui.Text("{{" + token.Name + "}}").Mono().Grow(1).MinWidth(0).Ellipsis()
				ui.Text(info.Scope).Muted().Shrink(0)
			})
		}
	})
}

// Define a missing variable against the same scopes used when sending the URL.
func (a *App) defineURLVariable(t *Tab, destination varDestination, name, value string) string {
	labels := a.S.Request
	if a.varTokenStatus(t, name) != varStatusUnresolved {
		return labels.VarSaveFailed
	}
	col, _ := a.tabCollection(t)
	var settings *collectionSettingsDraft
	for _, tab := range a.tabs {
		if tab.Kind == collectionSettingsTabKind && tab.CollectionID == col.ID && tab.TargetID == "" {
			a.syncCollectionSettingsDirty(tab)
			settings = a.collections.settings[tab.ID]
			break
		}
	}
	switch destination {
	case varDestinationGlobal:
		p := a.ensureP1()
		draft := &p.globalsUI
		draft.table.syncBulk(&draft.variables)
		draft.table.sync(draft.variables)
		if draft.dirty() {
			return labels.VarSaveConflict
		}
		if err := p.globals.Save(defineMissingKV(p.globals.List(), name, value)); err != nil {
			return labels.VarSaveFailed
		}
		*draft = globalsUIState{}
	case varDestinationCollection:
		if col.ID == "" {
			return labels.VarSaveFailed
		}
		if settings != nil && !slices.Equal(settings.variables, settings.savedVariables) {
			return labels.VarSaveConflict
		}
		col.Variables = defineMissingKV(col.Variables, name, value)
		if err := a.Svc.Collections.Save(col); err != nil {
			return labels.VarSaveFailed
		}
		if settings != nil {
			settings.variables, settings.savedVariables = slices.Clone(col.Variables), slices.Clone(col.Variables)
			settings.table = kvTableState{}
		}
	case varDestinationEnvironment:
		scoped, ok := a.activeScopedEnvironment(col)
		if !ok {
			return labels.VarSaveFailed
		}
		env := scoped.env
		env.Variables = defineMissingKV(env.Variables, name, value)
		if scoped.scope == envScopeGlobal {
			draft := a.env.draft(env.ID)
			if draft != nil {
				draft.name = draft.nameField.Text()
				draft.table.syncBulk(&draft.variables)
				draft.table.sync(draft.variables)
				if draft.dirty() {
					return labels.VarSaveConflict
				}
			}
			if err := a.Svc.Environments.Save(env); err != nil {
				return labels.VarSaveFailed
			}
			if draft != nil {
				*draft = *newEnvDraft(env)
			}
			break
		}
		if settings != nil && settings.environments.dirty() {
			return labels.VarSaveConflict
		}
		col.EnvironmentScope = col.EnvironmentScope.Clone()
		for i := range col.EnvironmentScope.Local {
			if col.EnvironmentScope.Local[i].ID == env.ID {
				col.EnvironmentScope.Local[i] = env
				break
			}
		}
		if err := a.Svc.Collections.Save(col); err != nil {
			return labels.VarSaveFailed
		}
		if settings != nil {
			settings.environments = newCollectionEnvironmentDraft(col.EnvironmentScope)
		}
	}
	return ""
}

func defineMissingKV(list []model.KV, name, value string) []model.KV {
	list = slices.Clone(list)
	for i := len(list) - 1; i >= 0; i-- {
		if list[i].Key == name {
			list[i].Value = value
			list[i].Disabled = false
			return list
		}
	}
	return append(list, model.KV{Key: name, Value: value})
}
