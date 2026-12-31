package gui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
	"github.com/runbrick/reva/internal/vars"
	"github.com/vivaui/viva/ui"
)

// envState owns the environment picker, the environment page and its drafts.
// Environments belong to one collection; IDs are only unique within it.
type envState struct {
	picker       bool
	filter       string
	activeID     string
	collectionID string // collection shown on the environment page
	drafts       []*envDraft
	selected     string
	rename       bool
	deleteOpen   bool
	deleteID     string
	err          string
}

type envDraft struct {
	collectionID, id, name string
	nameField              ui.Field
	variables              []model.KV
	saved                  model.Environment
	// urls holds only this environment's module URLs.
	urls      model.CollectionEnvironmentScope
	savedURLs []model.ModuleURL
	table     kvTableState
	menu      bool
}

// Vars returns send variables in order of increasing precedence. Disabled
// environment variables never shadow collection variables.
func (a *App) Vars() []model.KV {
	return a.VarsFor(a.Active())
}

// VarsFor uses the passed tab's collection, including when another tab is active.
// Pre-request script variables are appended by prepareSend at send start.
func (a *App) VarsFor(t *Tab) []model.KV {
	out := a.globalVariables()
	return append(out, a.scopedVarsFor(t)...)
}

// tabCollection returns t's collection, falling back to the active workspace
// collection when t is an unsaved standalone tab so switching collections keeps
// the environment picker and variable resolution aligned with the workspace.
func (a *App) tabCollection(t *Tab) (model.Collection, bool) {
	if t != nil && t.CollectionID != "" {
		if col, ok := a.Svc.Collections.Get(t.CollectionID); ok {
			return col, true
		}
	}
	if id := a.workspaceCollectionID(); id != "" {
		return a.Svc.Collections.Get(id)
	}
	return model.Collection{}, false
}

// collectionScope reads a collection's variables and environments. The result
// may omit Items.
func (a *App) collectionScope(id string) (model.Collection, bool) {
	if reader, ok := a.Svc.Collections.(interface {
		Scope(string) (model.Collection, bool)
	}); ok {
		return reader.Scope(id)
	}
	return a.Svc.Collections.Get(id)
}

// tabScope mirrors tabCollection for consumers that only need environment
// settings and variables. The result may omit Items.
func (a *App) tabScope(t *Tab) (model.Collection, bool) {
	if t != nil && t.CollectionID != "" {
		if col, ok := a.collectionScope(t.CollectionID); ok {
			return col, true
		}
	}
	if id := a.workspaceCollectionID(); id != "" {
		return a.collectionScope(id)
	}
	return model.Collection{}, false
}

// scopedVarsFor returns collection + active environment variables without globals,
// so execution.Plan can layer globals underneath and honor pm.globals.set/unset.
func (a *App) scopedVarsFor(t *Tab) []model.KV {
	col, _ := a.tabScope(t)
	out := append([]model.KV(nil), col.Variables...)
	if env, ok := a.activeEnvironment(col); ok {
		for _, kv := range env.Variables {
			if !kv.Disabled {
				out = append(out, kv)
			}
		}
	}
	return out
}

func (a *App) environmentCollection() model.Collection {
	col, _ := a.tabScope(a.Active())
	return col
}

func (a *App) environmentFor(col model.Collection, id string) (model.Environment, bool) {
	return col.EnvironmentScope.FindLocal(id)
}

func (a *App) activeEnvironment(col model.Collection) (model.Environment, bool) {
	if col.EnvironmentScope == nil {
		return model.Environment{}, false
	}
	return a.environmentFor(col, col.EnvironmentScope.ActiveID)
}

func (a *App) collectionEnvironmentList(col model.Collection) []model.Environment {
	if col.EnvironmentScope == nil {
		return nil
	}
	return col.EnvironmentScope.Local
}

// UnresolvedVars lists distinct missing names in URL then enabled-header order.
func (a *App) UnresolvedVars() []string {
	if a.Active() == nil {
		return nil
	}
	req, vs := &a.Active().Request, a.Vars()
	out := vars.Unresolved(req.URL, vs)
	for _, h := range req.Headers {
		if h.Disabled {
			continue
		}
		for _, name := range vars.Unresolved(h.Value, vs) {
			if !slices.Contains(out, name) {
				out = append(out, name)
			}
		}
	}
	if cfg, _, err := a.effectiveAuth(a.Active()); err == nil && !isWebSocket(*req) && req.Method != model.MethodGRPC {
		var fields [2]string
		switch cfg.Type {
		case model.AuthBearer:
			fields[0] = cfg.Token
		case model.AuthBasic:
			fields = [2]string{cfg.Username, cfg.Password}
		case model.AuthAPIKey:
			fields = [2]string{cfg.Key, cfg.Value}
		}
		for _, field := range fields {
			for _, name := range vars.Unresolved(field, vs) {
				if !slices.Contains(out, name) {
					out = append(out, name)
				}
			}
		}
	}
	return out
}

const environmentPickerMaxWidth = Space6 * 8

// envSelector switches the active environment of the current collection.
func (a *App) envSelector() {
	s, theme := &a.env, ui.PageTheme()
	col := a.environmentCollection()
	active, hasActive := a.activeEnvironment(col)
	s.activeID = active.ID
	name := a.S.Env.NoEnvironment
	if hasActive {
		name = active.Name
	}
	trigger := ui.ButtonBase(a.S.Env.SelectEnvironment).Height(tabActionSize).MaxWidth(environmentPickerMaxWidth).
		PadX(Space2).Gap(Space1+2).Radius(theme.Metrics.RadiusControl).
		Border(1, theme.Border).Background(theme.Card).Tooltip(name).
		Hover(ui.Look{}.Background(theme.Hover).Border(a.palette.BorderStrong)).
		Focus(ui.Look{}.Ring(2, theme.Ring)).Transition().Children(func() {
		if hasActive {
			ui.Icon(icons.Layers).Size(13, 13).Color(theme.Primary).Shrink(0)
		} else {
			statusDot(theme.MutedForeground)
		}
		ui.Text(name).FontSize(theme.Metrics.FontSizeS).MinWidth(0).Ellipsis()
		ui.Icon(icons.ChevronDown).Size(12, 12).Color(theme.MutedForeground).Shrink(0)
	})
	if trigger.Clicked() {
		s.picker = !s.picker
	}
	ui.Menu(trigger, &s.picker, func(menu *ui.MenuItems) {
		menu.WidthRange(Space6*8, Space6*15)
		if menu.Item(a.S.Env.NoEnvironment).Chosen(s.activeID == "").Clicked() {
			ui.After(func() { a.selectEnvironment(col.ID, "") })
		}
		if envs := a.collectionEnvironmentList(col); len(envs) > 0 {
			menu.Separator()
			for _, env := range envs {
				if menu.Item(env.Name).Icon(icons.Layers).Chosen(env.ID == s.activeID).Clicked() {
					ui.After(func() { a.selectEnvironment(col.ID, env.ID) })
				}
			}
		}
		menu.Separator()
		if hasActive && menu.Item(a.S.Env.EditCurrent).Icon(icons.Pencil).Clicked() {
			ui.After(func() { a.openEnvironment(col.ID, active.ID) })
		}
		if menu.Item(a.S.Env.Manage).Icon(icons.Settings).Clicked() {
			ui.After(a.openEnvironments)
		}
	})
	missing := a.UnresolvedVars()
	if len(missing) > 0 {
		label := fmt.Sprintf(a.S.Env.Unresolved, len(missing))
		ui.Row().Size(Space2, Space2).Radius(Space1).Background(a.palette.Warning).
			Hit(ui.ID(), label).Tooltip(a.S.Env.UnresolvedTip + strings.Join(missing, ", "))
	}
}

func (a *App) setActiveEnvironment(id string) {
	a.selectEnvironment(a.environmentCollection().ID, id)
}

func (a *App) selectEnvironment(collectionID, id string) {
	col, ok := a.Svc.Collections.Get(collectionID)
	if !ok {
		return
	}
	if id != "" {
		if _, ok := a.environmentFor(col, id); !ok {
			return
		}
	}
	col.EnvironmentScope = col.EnvironmentScope.Clone()
	if col.EnvironmentScope == nil {
		col.EnvironmentScope = &model.CollectionEnvironmentScope{}
	}
	col.EnvironmentScope.ActiveID = id
	if err := a.Svc.Collections.Save(col); err != nil {
		a.Toast(a.S.Env.Error, "", ui.ToastError)
	}
}

func environmentURLs(scope *model.CollectionEnvironmentScope, id string) []model.ModuleURL {
	var out []model.ModuleURL
	if scope != nil {
		for _, row := range scope.ModuleURLs {
			if row.EnvironmentID == id {
				out = append(out, row)
			}
		}
	}
	return out
}

func newEnvDraft(col model.Collection, env model.Environment) *envDraft {
	env.Variables = slices.Clone(env.Variables)
	d := &envDraft{collectionID: col.ID, id: env.ID, name: env.Name, variables: slices.Clone(env.Variables), saved: env}
	d.savedURLs = environmentURLs(col.EnvironmentScope, env.ID)
	d.urls.ModuleURLs = slices.Clone(d.savedURLs)
	d.nameField.SetText(env.Name)
	return d
}

func (d *envDraft) dirty() bool {
	return d.name != d.saved.Name || !slices.Equal(d.variables, d.saved.Variables) || !slices.Equal(d.urls.ModuleURLs, d.savedURLs)
}

// refresh brings visible edits into the draft before it is read.
func (d *envDraft) refresh() {
	d.name = d.nameField.Text()
	d.table.syncBulk(&d.variables)
	d.table.sync(d.variables)
}

func (d *envDraft) environment() model.Environment {
	env := d.saved
	env.Version, env.ID, env.Name = model.SchemaVersion, d.id, strings.TrimSpace(d.name)
	env.Variables = slices.Clone(d.variables)
	return env
}

func (s *envState) draft(collectionID, id string) *envDraft {
	for _, d := range s.drafts {
		if d.collectionID == collectionID && d.id == id {
			return d
		}
	}
	return nil
}

func (s *envState) current() *envDraft {
	return s.draft(s.collectionID, s.selected)
}

// syncEnvironments keeps unsaved drafts when the user changes section, row or
// collection, and follows outside changes to drafts that have no edits.
func (a *App) syncEnvironments() {
	s := &a.env
	if _, ok := a.collectionScope(s.collectionID); !ok {
		col, found := a.tabScope(a.Active())
		if !found {
			if cols := a.Svc.Collections.List(); len(cols) > 0 {
				col = cols[0]
			}
		}
		s.collectionID = col.ID
		if s.selected != globalsSidebarID {
			s.selected = ""
		}
	}
	s.drafts = slices.DeleteFunc(s.drafts, func(d *envDraft) bool {
		col, ok := a.collectionScope(d.collectionID)
		if !ok {
			return true
		}
		env, ok := a.environmentFor(col, d.id)
		if !ok {
			return true
		}
		d.name = d.nameField.Text()
		if !d.dirty() && (env.Name != d.saved.Name || !slices.Equal(env.Variables, d.saved.Variables) ||
			!slices.Equal(environmentURLs(col.EnvironmentScope, d.id), d.savedURLs)) {
			menu := d.menu
			*d = *newEnvDraft(col, env)
			d.menu = menu
		}
		return false
	})
	col, _ := a.collectionScope(s.collectionID)
	envs := a.collectionEnvironmentList(col)
	for _, env := range envs {
		if s.draft(col.ID, env.ID) == nil {
			s.drafts = append(s.drafts, newEnvDraft(col, env))
		}
	}
	if s.selected != globalsSidebarID && s.current() == nil {
		s.selected = ""
		if env, ok := a.activeEnvironment(col); ok {
			s.selected = env.ID
		} else if len(envs) > 0 {
			s.selected = envs[0].ID
		}
	}
}

// openEnvironments shows the environments of the collection being worked on.
func (a *App) openEnvironments() {
	col := a.environmentCollection()
	active, _ := a.activeEnvironment(col)
	a.openEnvironment(col.ID, active.ID)
}

// openEnvironment shows one collection's environments, selecting id if given.
func (a *App) openEnvironment(collectionID, id string) {
	a.SelectSection(SectionEnvironments)
	s := &a.env
	if collectionID != "" {
		s.collectionID = collectionID
	}
	s.selected, s.rename, s.err, s.filter = id, false, "", ""
	a.syncEnvironments()
}

// addEnvironment stores env in the page's collection. The first environment of
// a collection becomes its active one.
func (a *App) addEnvironment(env model.Environment, urls []model.ModuleURL) {
	s := &a.env
	col, ok := a.Svc.Collections.Get(s.collectionID)
	if !ok {
		return
	}
	col.EnvironmentScope = col.EnvironmentScope.Clone()
	if col.EnvironmentScope == nil {
		col.EnvironmentScope = &model.CollectionEnvironmentScope{}
	}
	if len(col.EnvironmentScope.Local) == 0 {
		col.EnvironmentScope.ActiveID = env.ID
	}
	col.EnvironmentScope.Local = append(col.EnvironmentScope.Local, env)
	for _, row := range urls {
		row.EnvironmentID = env.ID
		col.EnvironmentScope.ModuleURLs = append(col.EnvironmentScope.ModuleURLs, row)
	}
	if err := a.Svc.Collections.Save(col); err != nil {
		a.envError(err)
		return
	}
	s.drafts = append(s.drafts, newEnvDraft(col, env))
	s.selected, s.rename, s.err, s.filter = env.ID, true, "", ""
}

func (a *App) createEnvironment() {
	a.syncEnvironments()
	a.addEnvironment(model.Environment{Version: model.SchemaVersion, ID: storage.NewID(), Name: a.S.Env.NewEnvironment}, nil)
}

func (a *App) envError(err error) {
	a.env.err = a.S.Env.Error + ": " + err.Error()
	a.Toast(a.S.Env.Error, err.Error(), ui.ToastError)
}

func (a *App) envSidebar() {
	a.syncEnvironments()
	s, theme := &a.env, ui.PageTheme()
	cols := a.Svc.Collections.List()
	ids := make([]string, 0, len(cols))
	names := make(map[string]string, len(cols))
	for _, col := range cols {
		ids = append(ids, col.ID)
		names[col.ID] = col.Name
	}
	col, _ := a.collectionScope(s.collectionID)
	envs := a.collectionEnvironmentList(col)
	ui.Column().Fill().Children(func() {
		ui.Column().FillWidth().PadX(Space3).PadTop(Space2 + 2).PadBottom(Space2).Gap(Space2).Children(func() {
			ui.Row().FillWidth().Items(ui.Center).Gap(Space1).Children(func() {
				ui.Text(a.S.Env.Title).Bold().Grow(1).FontSize(theme.Metrics.FontSizeS)
				add := ui.Button(a.S.Env.New).Icon(icons.Plus).IconOnly().Ghost().Size(28, 28).Tooltip(a.S.Env.New).Disabled(col.ID == "")
				if add.Clicked() {
					ui.After(a.createEnvironment)
				}
			})
			if len(ids) > 0 {
				picked := s.collectionID
				if ui.Select(&picked, ids, func(id string) string { return names[id] }).Label(a.S.Env.Collection).FillWidth().Clip().Changed() {
					ui.After(func() {
						col, _ := a.collectionScope(picked)
						active, _ := a.activeEnvironment(col)
						a.openEnvironment(picked, active.ID)
					})
				}
			}
			ui.TextField(&s.filter, a.S.Env.Filter, a.S.Env.Filter).Icon(icons.Search).FillWidth().Height(30).Background(a.palette.InputBg)
		})
		ui.Row().FillWidth().Height(1).Background(a.palette.BorderSubtle)
		ui.Column().FillWidth().Grow(1).MinHeight(0).PadX(Space2).PadY(Space2).Gap(Space1).Children(func() {
			active, _ := a.activeEnvironment(col)
			query := strings.ToLower(strings.TrimSpace(s.filter))
			ui.Scroll().FillWidth().Grow(1).Gap(Space1).Children(func() {
				found := false
				for _, env := range envs {
					if query != "" && !strings.Contains(strings.ToLower(env.Name), query) {
						continue
					}
					draft := s.draft(col.ID, env.ID)
					if draft == nil {
						continue
					}
					found = true
					a.envSidebarRow(env, draft, active.ID == env.ID)
				}
				if len(envs) == 0 {
					ui.Wrap(a.S.Env.NoEnvironments).FontSize(theme.Metrics.FontSizeS).Muted().FillWidth().PadX(Space2).PadY(Space2)
				} else if query != "" && !found {
					ui.Text(a.S.Env.NoMatches).FontSize(theme.Metrics.FontSizeS).Muted().PadX(Space2).PadY(Space2)
				}
			})
			ui.Divider()
			a.envGlobalsSidebarRow()
		})
	})
}

func (a *App) envSidebarRow(env model.Environment, draft *envDraft, active bool) {
	s, theme := &a.env, ui.PageTheme()
	ui.Key(env.ID)
	ui.Row().FillWidth().Gap(Space1).Items(ui.Center).Children(func() {
		row := ui.ButtonBase(env.Name).Grow(1).MinWidth(0).Height(theme.Metrics.ControlHeight).
			PadX(Space2).Gap(Space2).Justify(ui.Start).Radius(theme.Metrics.RadiusControl).
			Hover(ui.Look{}.Background(theme.Hover)).Focus(ui.Look{}.Ring(Space1/2, theme.Ring))
		if s.selected == env.ID {
			row.Background(a.palette.RailActive)
		}
		row.Children(func() {
			dotColor := theme.MutedForeground
			if active {
				dotColor = theme.Success
			}
			statusDot(dotColor)
			label := ui.Text(env.Name).FontSize(theme.Metrics.FontSizeS).Grow(1).MinWidth(0).Ellipsis()
			if s.selected == env.ID {
				label.Bold()
			}
			if draft.dirty() {
				ui.Text(a.S.Env.UnsavedMark).Color(a.palette.Warning).Shrink(0)
			}
			if count := len(draft.variables); count > 0 {
				ui.Text(strconv.Itoa(count)).FontSize(10).Mono().Muted().
					Background(a.palette.Subtle).Radius(theme.Metrics.RadiusItem()).PadX(5).Shrink(0)
			}
			if active {
				ui.Icon(icons.Check).Size(14, 14).Color(theme.Success).Shrink(0)
			}
		})
		if row.Clicked() {
			s.selected, s.rename, s.err = env.ID, false, ""
		}
		more := ui.Button(a.S.Env.Actions).Icon(icons.Ellipsis).IconOnly().Ghost().Size(28, 28).Tooltip(a.S.Env.Actions)
		if more.Clicked() {
			draft.menu = !draft.menu
		}
		actions := func(menu *ui.MenuItems) { a.envActions(menu, draft) }
		ui.Menu(more, &draft.menu, actions)
		ui.ContextMenu(row, actions)
	})
}

func (a *App) envActions(menu *ui.MenuItems, d *envDraft) {
	s := &a.env
	if menu.Item(a.S.Env.Rename).Clicked() {
		s.selected, s.rename, s.err = d.id, true, ""
	}
	if menu.Item(a.S.Env.Duplicate).Clicked() {
		ui.After(func() {
			d.refresh()
			env := d.environment()
			env.ID, env.Name = storage.NewID(), fmt.Sprintf(a.S.Env.CopyName, env.Name)
			a.addEnvironment(env, d.urls.ModuleURLs)
		})
	}
	menu.Separator()
	if menu.Item(a.S.Env.Delete).Destructive().Clicked() {
		s.deleteID, s.deleteOpen, s.err = d.id, true, ""
	}
}

// envDialog contains only the destructive-action confirmation; editing is a page.
func (a *App) envDialog() {
	s := &a.env
	if !s.deleteOpen {
		return
	}
	col, _ := a.collectionScope(s.collectionID)
	env, ok := a.environmentFor(col, s.deleteID)
	if !ok {
		s.deleteOpen = false
		return
	}
	ui.Modal(&s.deleteOpen, a.S.Env.Delete, ui.ModalSpec{}, func() {
		ui.Wrap(fmt.Sprintf(a.S.Env.DeleteConfirm, env.Name))
		if s.err != "" {
			ui.Wrap(s.err).Color(ui.PageTheme().Danger)
		}
	}, func() {
		if ui.Button(a.S.Env.Cancel).Outline().Clicked() {
			s.deleteOpen = false
		}
		if ui.Button(a.S.Env.Delete).Danger().Clicked() {
			ui.After(func() { a.deleteEnvironment(col.ID, env.ID) })
		}
	})
}

func (a *App) deleteEnvironment(collectionID, id string) {
	col, ok := a.Svc.Collections.Get(collectionID)
	if !ok || col.EnvironmentScope == nil {
		return
	}
	scope := col.EnvironmentScope.Clone()
	scope.Local = slices.DeleteFunc(scope.Local, func(env model.Environment) bool { return env.ID == id })
	scope.ModuleURLs = slices.DeleteFunc(scope.ModuleURLs, func(row model.ModuleURL) bool { return row.EnvironmentID == id })
	if scope.ActiveID == id {
		scope.ActiveID = ""
	}
	col.EnvironmentScope = scope
	if err := a.Svc.Collections.Save(col); err != nil {
		a.envError(err)
		return
	}
	a.env.deleteOpen, a.env.err = false, ""
	a.syncEnvironments()
}

func (a *App) envReady() bool { return true }

type envHeaderSpec struct {
	title, tip string
	active     bool
	dirty      bool
	onDiscard  func()
	onSave     func()
}

func (a *App) envEditorHeader(spec envHeaderSpec) {
	theme := ui.PageTheme()
	ui.Row().FillWidth().PadX(Space4).PadY(Space3).Items(ui.Center).Gap(Space2).
		Background(a.palette.Sidebar).Children(func() {
		ui.Row().Absolute().Left(0).Right(0).Bottom(0).Height(1).Background(theme.Border)
		ui.Text(spec.title).FontSize(theme.Metrics.FontSizeL - 2).Bold().MinWidth(0).Ellipsis()
		ui.Button(a.S.Env.Precedence).Icon(icons.Info).IconOnly().Ghost().Size(28, 28).Tooltip(spec.tip).Shrink(0)
		if spec.active {
			ui.Text(a.S.Env.Active).FontSize(11).Bold().Color(theme.Success).
				PadX(Space2).Radius(theme.Metrics.RadiusItem()).Background(theme.Success.WithAlpha(0.12)).
				Border(1, theme.Success.WithAlpha(0.28)).Shrink(0)
		}
		if spec.dirty {
			ui.Text(a.S.Env.Unsaved).FontSize(theme.Metrics.FontSizeS).Color(a.palette.Warning).Shrink(0)
		}
		ui.Spacer()
		if ui.Button(a.S.Env.Discard).Small().Outline().Shrink(0).Disabled(!spec.dirty).Clicked() {
			ui.After(spec.onDiscard)
		}
		if ui.Button(a.S.Env.Save).Small().Icon(icons.Check).Shrink(0).Disabled(!spec.dirty).Clicked() {
			ui.After(spec.onSave)
		}
	})
}

func (a *App) envMain() {
	a.syncEnvironments()
	if a.env.selected == globalsSidebarID {
		a.envGlobalsMain()
		return
	}
	s, theme := &a.env, ui.PageTheme()
	d := s.current()
	if d == nil {
		ui.Column().Fill().Center().Gap(Space4).Pad(Space4).Children(func() {
			ui.Icon(icons.Layers).Size(Space6*2, Space6*2).Color(theme.MutedForeground)
			if s.collectionID == "" {
				ui.Wrap(a.S.Env.NoCollections).Muted()
				if ui.Button(a.S.Env.GoToCollections).Clicked() {
					ui.After(func() { a.SelectSection(SectionAPIs) })
				}
			} else {
				ui.Wrap(a.S.Env.Empty).Muted()
				if ui.Button(a.S.Env.New).Icon(icons.Plus).Clicked() {
					ui.After(a.createEnvironment)
				}
			}
			if s.err != "" {
				ui.Wrap(s.err).Color(theme.Danger)
			}
		})
		return
	}
	// Synchronize fields before dirty indicators and shortcut save see the draft.
	d.refresh()
	col, _ := a.collectionScope(d.collectionID)
	active, _ := a.activeEnvironment(col)
	title := strings.TrimSpace(d.name)
	if title == "" {
		title = a.S.Env.NewEnvironment
	}
	ui.Key(d.collectionID + "/" + d.id)
	ui.Column().Fill().Children(func() {
		a.envEditorHeader(envHeaderSpec{
			title:  title,
			tip:    a.S.Env.PrecedenceTip,
			active: active.ID == d.id,
			dirty:  d.dirty(),
			onDiscard: func() {
				if col, ok := a.collectionScope(d.collectionID); ok {
					if env, ok := a.environmentFor(col, d.id); ok {
						*d = *newEnvDraft(col, env)
					}
				}
				s.err, s.rename = "", false
			},
			onSave: a.saveEnvironments,
		})
		ui.Scroll().FillWidth().Basis(0).Grow(1).MinHeight(0).Pad(Space4).Gap(Space3).Children(func() {
			labeledField(a.S.Env.Name, func() {
				name := ui.TextField(&d.nameField, a.S.Env.Name, a.S.Env.NewEnvironment).FillWidth().Background(a.palette.InputBg)
				if s.rename {
					name.AutoFocus()
				}
			})
			if !a.Svc.Settings.Get().DisableModuleURLs {
				a.moduleTable(&d.urls, d.collectionID, d.environment())
			}
			ui.Text(a.S.Env.Variables).Bold()
			a.kvTableWithLabels(&d.table, &d.variables, "", a.S.Env.Key, a.S.Env.Value, a.S.Env.Description, a.S.Env.AddRow)
		})
		if s.err != "" {
			ui.Wrap(s.err).Color(theme.Danger).PadX(Space4)
		}
		if a.shortcut(shortcutSave) {
			ui.After(a.saveEnvironments)
		}
	})
}

func (a *App) saveEnvironments() {
	if d := a.env.current(); d != nil {
		a.saveEnvironment(d)
	}
}

// saveEnvironment writes one draft into its collection as it is stored now.
func (a *App) saveEnvironment(d *envDraft) bool {
	s := &a.env
	d.refresh()
	if strings.TrimSpace(d.name) == "" {
		s.collectionID, s.selected, s.rename, s.err = d.collectionID, d.id, true, a.S.Env.NameRequired
		return false
	}
	col, ok := a.Svc.Collections.Get(d.collectionID)
	if !ok || col.EnvironmentScope == nil {
		return false
	}
	scope := col.EnvironmentScope.Clone()
	i := slices.IndexFunc(scope.Local, func(env model.Environment) bool { return env.ID == d.id })
	if i < 0 {
		return false
	}
	env := d.environment()
	scope.Local[i] = env
	if !slices.Equal(d.urls.ModuleURLs, d.savedURLs) {
		scope.ModuleURLs = slices.DeleteFunc(scope.ModuleURLs, func(row model.ModuleURL) bool { return row.EnvironmentID == d.id })
		scope.ModuleURLs = append(scope.ModuleURLs, d.urls.ModuleURLs...)
	}
	col.EnvironmentScope = scope
	if err := a.Svc.Collections.Save(col); err != nil {
		a.envError(err)
		return false
	}
	d.name, d.saved, s.err, s.rename = env.Name, env, "", false
	d.savedURLs = slices.Clone(d.urls.ModuleURLs)
	d.nameField.SetText(env.Name)
	return true
}
