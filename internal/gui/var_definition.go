package gui

import (
	"fmt"
	"slices"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/ui"
)

type varDefinitionState struct {
	name, value, err string
	target           varTarget
	initial          model.KV
	focused, list    bool
	selectOpen       bool
}

type varDestination uint8

const (
	varDestinationEnvironment varDestination = iota + 1
	varDestinationCollection
	varDestinationGlobal
)

type varTarget struct {
	scope varDestination
	id    string
}

func (a *App) varEnvironmentLabel(env scopedEnvironment) string {
	format := a.S.Request.VarScopeGlobalEnv
	if env.scope == envScopeCollection {
		format = a.S.Request.VarScopeCollectionEnv
	}
	return fmt.Sprintf(format, env.env.Name)
}

func (a *App) varDefinitionForm(t *Tab, s *varFieldState, info varInfo) {
	a.varDefinitionFields(t, &s.definition, info)
	theme, labels := ui.PageTheme(), a.S.Request
	col, _ := a.tabCollection(t)
	_, hasEnv := a.activeScopedEnvironment(col)
	if !hasEnv {
		ui.Divider()
		ui.Row().FillWidth().Gap(Space1).Items(ui.Center).Children(func() {
			ui.Text(a.S.Env.NoEnvironment).FontSize(theme.Metrics.FontSizeS).Muted().Grow(1).MinWidth(0).Ellipsis()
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
}

func (a *App) varDefinitionFields(t *Tab, d *varDefinitionState, info varInfo) {
	theme, labels := ui.PageTheme(), a.S.Request
	col, _ := a.tabCollection(t)
	env, hasEnv := a.activeScopedEnvironment(col)
	var available [3]varTarget
	choices := available[:0]
	if hasEnv {
		choices = append(choices, varTarget{scope: varDestinationEnvironment, id: env.env.ID})
	}
	if col.ID != "" {
		choices = append(choices, varTarget{scope: varDestinationCollection, id: col.ID})
	}
	choices = append(choices, varTarget{scope: varDestinationGlobal})

	load := func(target varTarget) {
		var rows []model.KV
		switch target.scope {
		case varDestinationEnvironment:
			rows = env.env.Variables
		case varDestinationCollection:
			rows = col.Variables
		case varDestinationGlobal:
			rows = a.ensureP1().globals.List()
		}
		d.initial = model.KV{}
		if i := editableVariableIndex(rows, info.Name); i >= 0 {
			d.initial = rows[i]
		}
		d.target, d.value, d.err = target, d.initial.Value, ""
	}

	if !slices.Contains(choices, d.target) {
		target := info.Target
		if !slices.Contains(choices, target) {
			target = choices[0]
		}
		load(target)
	}

	ui.Text(labels.VarEditValue).FontSize(theme.Metrics.FontSizeS).Muted()
	value := ui.TextField(&d.value, labels.VarEditValue, labels.VarValuePlaceholder).FillWidth()
	if value.Changed() {
		d.err = ""
	}
	ui.Text(labels.VarSaveTo).FontSize(theme.Metrics.FontSizeS).Muted()
	ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
		target := d.target
		scope := ui.Select(&d.target, choices, func(target varTarget) string {
			switch target.scope {
			case varDestinationEnvironment:
				return a.varEnvironmentLabel(env)
			case varDestinationCollection:
				return fmt.Sprintf(labels.VarScopeCollection, col.Name)
			default:
				return labels.VarScopeGlobal
			}
		}).Label(labels.VarSaveTo).Grow(1).MinWidth(0).ListMaxWidth(Space6 * 14)
		_, d.selectOpen = scope.Popup()
		if d.target != target {
			load(d.target)
			ui.Canvas().RequestFrame()
		}
		changed := d.initial.Key == "" || d.initial.Disabled || d.value != d.initial.Value
		save := ui.Button(labels.VarSave).Primary().Shrink(0).Disabled(!changed)
		if changed && (save.Clicked() || value.Submitted()) {
			target := d.target
			edit := varValueEdit{name: info.Name, value: d.value, initial: d.initial}
			ui.After(func() {
				d.err = a.saveRequestVariable(t, target, edit)
				if d.err == "" {
					d.initial.Key, d.initial.Value, d.initial.Disabled = edit.name, edit.value, false
					a.Toast(labels.VarSaved, "", ui.ToastSuccess)
				}
			})
		}
	})

	if d.err != "" {
		ui.Wrap(d.err).FontSize(theme.Metrics.FontSizeS).Color(theme.Danger).FillWidth()
	}
}

func (a *App) varFieldList(t *Tab, s *varFieldState) {
	theme := ui.PageTheme()
	seen := make(map[string]bool)
	ui.Scroll().FillWidth().Height(Space6 * 3).Gap(Space1).Children(func() {
		for _, token := range s.parsed {
			if seen[token.Name] {
				continue
			}
			seen[token.Name] = true
			info := a.resolveVarInfo(t, token.Name)
			ui.Key(token.Name)
			ui.Row().FillWidth().Gap(Space2).PadX(Space2).PadY(Space1).Items(ui.Center).
				Background(theme.Muted).Radius(theme.Metrics.RadiusControl).Children(func() {
				ui.Text("{{" + token.Name + "}}").Mono().Grow(1).MinWidth(0).Ellipsis()
				ui.Text(info.Scope).FontSize(theme.Metrics.FontSizeS).Muted().MaxWidth(Space6 * 6).Ellipsis()
			})
		}
	})
}

func (a *App) varFieldListButton(s *varFieldState) {
	label := a.S.Request.VarFieldVariables
	if ui.Button(label).Icon(icons.Braces).IconOnly().Ghost().Size(Space6, Space6).Tooltip(label).Shrink(0).Clicked() {
		s.definition.list = !s.definition.list
	}
}

type varValueEdit struct {
	name, value string
	initial     model.KV
}

// Save against the same scopes used at send time, while preserving editor drafts
// and any changes to this variable since its value was loaded in the card.
func (a *App) saveRequestVariable(t *Tab, target varTarget, edit varValueEdit) string {
	labels := a.S.Request
	col, _ := a.tabCollection(t)
	var settings *collectionSettingsDraft
	for _, tab := range a.tabs {
		if tab.Kind == collectionSettingsTabKind && tab.CollectionID == col.ID && tab.TargetID == "" {
			a.syncCollectionSettingsDirty(tab)
			settings = a.collections.settings[tab.ID]
			break
		}
	}
	switch target.scope {
	case varDestinationGlobal:
		p := a.ensureP1()
		draft := &p.globalsUI
		draft.table.syncBulk(&draft.variables)
		draft.table.sync(draft.variables)
		if draft.dirty() {
			return labels.VarSaveConflict
		}
		rows, ok := edit.apply(p.globals.List())
		if !ok {
			return labels.VarValueChanged
		}
		if err := p.globals.Save(rows); err != nil {
			return labels.VarSaveFailed
		}
		*draft = globalsUIState{}
	case varDestinationCollection:
		if col.ID == "" || target.id != col.ID {
			return labels.VarSaveFailed
		}
		if settings != nil && !slices.Equal(settings.variables, settings.savedVariables) {
			return labels.VarSaveConflict
		}
		rows, ok := edit.apply(col.Variables)
		if !ok {
			return labels.VarValueChanged
		}
		col.Variables = rows
		if err := a.Svc.Collections.Save(col); err != nil {
			return labels.VarSaveFailed
		}
		if settings != nil {
			settings.variables, settings.savedVariables = slices.Clone(rows), slices.Clone(rows)
			settings.table = kvTableState{}
		}
	case varDestinationEnvironment:
		scoped, ok := a.activeScopedEnvironment(col)
		if !ok || target.id != scoped.env.ID {
			return labels.VarSaveFailed
		}
		env := scoped.env
		rows, ok := edit.apply(env.Variables)
		if !ok {
			return labels.VarValueChanged
		}
		env.Variables = rows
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
	default:
		return labels.VarSaveFailed
	}
	return ""
}

func editableVariableIndex(rows []model.KV, name string) int {
	disabled := -1
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].Key != name {
			continue
		}
		if !rows[i].Disabled {
			return i
		}
		if disabled < 0 {
			disabled = i
		}
	}
	return disabled
}

func (edit varValueEdit) apply(rows []model.KV) ([]model.KV, bool) {
	if i := editableVariableIndex(rows, edit.name); i >= 0 {
		if rows[i] != edit.initial {
			return nil, false
		}
		rows = slices.Clone(rows)
		rows[i].Value, rows[i].Disabled = edit.value, false
		return rows, true
	}
	if edit.initial.Key != "" {
		return nil, false
	}
	return append(slices.Clone(rows), model.KV{Key: edit.name, Value: edit.value}), true
}
