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
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type envScope uint8

const (
	envScopeGlobal envScope = iota
	envScopeCollection
)

type scopedEnvironment struct {
	env   model.Environment
	scope envScope
}

// envState owns the titlebar picker, sidebar menus and independent editor drafts.
type envState struct {
	moduleCollection string
	picker           bool
	filter           string
	activeID         string
	drafts           []*envDraft
	selected         string
	rename           bool
	deleteOpen       bool
	deleteID         string
	err              string
}

type envDraft struct {
	id, name  string
	variables []model.KV
	saved     model.Environment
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

// scopedVarsFor returns collection + active environment variables without globals,
// so execution.Plan can layer globals underneath and honor pm.globals.set/unset.
func (a *App) scopedVarsFor(t *Tab) []model.KV {
	col, _ := a.tabCollection(t)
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
	if a.Main == PageWorkbench && a.Section != SectionEnvironments {
		col, _ := a.tabCollection(a.Active())
		return col
	}
	return model.Collection{}
}

func (a *App) resolveEnvironment(col model.Collection, id string) (scopedEnvironment, bool) {
	if id == "" || !col.EnvironmentScope.Shows(id) {
		return scopedEnvironment{}, false
	}
	if env, ok := col.EnvironmentScope.FindLocal(id); ok {
		return scopedEnvironment{env: env, scope: envScopeCollection}, true
	}
	if env, ok := a.Svc.Environments.Get(id); ok {
		return scopedEnvironment{env: env, scope: envScopeGlobal}, true
	}
	return scopedEnvironment{}, false
}

func (a *App) environmentFor(col model.Collection, id string) (model.Environment, bool) {
	scoped, ok := a.resolveEnvironment(col, id)
	return scoped.env, ok
}

func (a *App) activeScopedEnvironment(col model.Collection) (scopedEnvironment, bool) {
	if col.EnvironmentScope != nil {
		return a.resolveEnvironment(col, col.EnvironmentScope.ActiveID)
	}
	return a.resolveEnvironment(col, a.Svc.Settings.Get().ActiveEnvID)
}

func (a *App) activeEnvironment(col model.Collection) (model.Environment, bool) {
	scoped, ok := a.activeScopedEnvironment(col)
	return scoped.env, ok
}

func (a *App) availableEnvironments(col model.Collection) []model.Environment {
	envs := a.Svc.Environments.List()
	if scope := col.EnvironmentScope; scope != nil {
		envs = slices.DeleteFunc(slices.Clone(envs), func(env model.Environment) bool {
			_, local := scope.FindLocal(env.ID)
			return local
		})
		envs = append(envs, scope.Local...)
	}
	return envs
}

func (a *App) visibleEnvironments(col model.Collection) []model.Environment {
	local, global := a.partitionVisibleEnvironments(col)
	out := make([]model.Environment, 0, len(local)+len(global))
	out = append(out, local...)
	out = append(out, global...)
	return out
}

// partitionVisibleEnvironments splits environments visible in col into
// collection-only environments and shared global environments.
func (a *App) partitionVisibleEnvironments(col model.Collection) (local, global []model.Environment) {
	scope := col.EnvironmentScope
	if scope != nil {
		for _, env := range scope.Local {
			if scope.Shows(env.ID) {
				local = append(local, env)
			}
		}
	}
	for _, env := range a.Svc.Environments.List() {
		if scope != nil {
			if _, isLocal := scope.FindLocal(env.ID); isLocal {
				continue
			}
		}
		if scope.Shows(env.ID) {
			global = append(global, env)
		}
	}
	return local, global
}

func (a *App) envScopeLabel(scope envScope) string {
	if scope == envScopeCollection {
		return a.S.Env.ScopeCollection
	}
	return a.S.Env.ScopeGlobal
}

func (a *App) envScopeShortLabel(scope envScope) string {
	if scope == envScopeCollection {
		return a.S.Env.ScopeCollectionShort
	}
	return a.S.Env.ScopeGlobalShort
}

func envScopeIcon(scope envScope) gfx.Icon {
	if scope == envScopeCollection {
		return icons.Layers
	}
	return icons.Globe
}

func (a *App) envScopeColors(theme *ui.Theme, scope envScope) (fg, bg, border ui.Color) {
	if scope == envScopeCollection {
		return theme.Primary, a.palette.RailActive, theme.Primary.WithAlpha(0.28)
	}
	return theme.Success, theme.Success.WithAlpha(0.12), theme.Success.WithAlpha(0.28)
}

func (a *App) envScopeBadge(c ui.C, scope envScope, compact bool) {
	theme := c.Theme()
	fg, bg, border := a.envScopeColors(theme, scope)
	text := a.envScopeLabel(scope)
	fontSize := min(theme.Metrics.FontSizeS, 11)
	padX := Space2
	if compact {
		text = a.envScopeShortLabel(scope)
		fontSize = 10
		padX = Space1 + 1
	}
	ui.Text(c, text).FontSize(fontSize).Bold().Color(fg).Background(bg).
		Border(1, border).Radius(gfx.RadiusFull).PadX(padX).Shrink(0)
}

func envEnabledCount(list []model.KV) int {
	n := 0
	for _, kv := range list {
		if !kv.Disabled && strings.TrimSpace(kv.Key) != "" {
			n++
		}
	}
	return n
}

// UnresolvedVars lists distinct missing names in URL then enabled-header order.
func (a *App) UnresolvedVars() []string {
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

// envSelector is a compact titlebar menu that separates collection and global environments.
func (a *App) envSelector(c ui.C) {
	s, theme := &a.env, c.Theme()
	col := a.environmentCollection()
	active, hasActive := a.activeScopedEnvironment(col)
	s.activeID = active.env.ID
	name, tooltip := a.S.Env.NoEnvironment, a.S.Env.NoEnvironment
	if hasActive {
		name = active.env.Name
		tooltip = a.envScopeLabel(active.scope) + " · " + name
	}
	trigger := ui.ButtonBase(c, a.S.Env.SelectEnvironment).Height(30).MaxWidth(Space6*8).
		PadX(Space2).Gap(Space1+2).Radius(theme.Metrics.RadiusControl).
		Border(1, theme.Border).Background(theme.Card).Tooltip(tooltip).
		Hover(ui.Look{}.Background(theme.Hover).Border(a.palette.BorderStrong)).
		Focus(ui.Look{}.Ring(2, theme.Ring)).Transition().Children(func() {
		if hasActive {
			fg, _, _ := a.envScopeColors(theme, active.scope)
			ui.Icon(c, envScopeIcon(active.scope)).Size(13, 13).Color(fg).Shrink(0)
			a.envScopeBadge(c, active.scope, true)
		} else {
			statusDot(c, theme.MutedForeground)
		}
		ui.Text(c, name).FontSize(theme.Metrics.FontSizeS).MinWidth(0).Ellipsis()
		ui.Icon(c, icons.ChevronDown).Size(12, 12).Color(theme.MutedForeground).Shrink(0)
	})
	if trigger.Clicked() {
		s.picker = !s.picker
	}
	ui.Menu(c, trigger, &s.picker, func(menu *ui.MenuItems) {
		menu.WidthRange(Space6*8, Space6*15)
		if menu.Item(a.S.Env.NoEnvironment).Chosen(s.activeID == "").Clicked() {
			c.After(func() { a.selectEnvironment(col.ID, "") })
		}
		localEnvs, globalEnvs := a.partitionVisibleEnvironments(col)
		if len(localEnvs) > 0 {
			menu.Separator()
			menu.Label(a.S.Env.ScopeCollection)
			for _, env := range localEnvs {
				if menu.Item(env.Name).Icon(envScopeIcon(envScopeCollection)).Chosen(env.ID == s.activeID).Clicked() {
					c.After(func() { a.selectEnvironment(col.ID, env.ID) })
				}
			}
		}
		if len(globalEnvs) > 0 {
			menu.Separator()
			menu.Label(a.S.Env.ScopeGlobal)
			for _, env := range globalEnvs {
				if menu.Item(env.Name).Icon(envScopeIcon(envScopeGlobal)).Chosen(env.ID == s.activeID).Clicked() {
					c.After(func() { a.selectEnvironment(col.ID, env.ID) })
				}
			}
		}
		menu.Separator()
		if col.ID != "" && menu.Item(a.S.Collections.Environments).Icon(envScopeIcon(envScopeCollection)).Clicked() {
			c.After(func() { a.openCollectionSettings(collectionNode{collectionID: col.ID}, collectionSettingsEnvironments) })
		}
		if menu.Item(a.S.Env.Manage).Icon(envScopeIcon(envScopeGlobal)).Clicked() {
			c.After(a.openEnvironments)
		}
	})
	missing := a.UnresolvedVars()
	if len(missing) > 0 {
		label := fmt.Sprintf(a.S.Env.Unresolved, len(missing))
		ui.Row(c).Size(Space2, Space2).Radius(Space1).Background(a.palette.Warning).
			Hit(ui.ID(c), label).Tooltip(a.S.Env.UnresolvedTip + strings.Join(missing, ", "))
	}
}

func (a *App) setActiveEnvironment(id string) {
	a.selectEnvironment(a.environmentCollection().ID, id)
}

func (a *App) selectEnvironment(collectionID, id string) {
	if collectionID != "" {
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
		return
	}
	settings := a.Svc.Settings.Get()
	settings.ActiveEnvID = id
	if err := a.Svc.Settings.Save(settings); err != nil {
		a.Toast(a.S.Env.Error, err.Error(), ui.ToastError)
	}
}

func newEnvDraft(env model.Environment) *envDraft {
	env.Variables = slices.Clone(env.Variables)
	return &envDraft{id: env.ID, name: env.Name, variables: slices.Clone(env.Variables), saved: env}
}

func (d *envDraft) dirty() bool {
	return d.name != d.saved.Name || !slices.Equal(d.variables, d.saved.Variables)
}

func (d *envDraft) environment() model.Environment {
	env := d.saved
	env.Version, env.ID, env.Name = model.SchemaVersion, d.id, strings.TrimSpace(d.name)
	env.Variables = slices.Clone(d.variables)
	return env
}

func (s *envState) draft(id string) *envDraft {
	for _, d := range s.drafts {
		if d.id == id {
			return d
		}
	}
	return nil
}

func (s *envState) current() *envDraft {
	return s.draft(s.selected)
}

// syncEnvironments keeps unsaved drafts when the user changes section or row.
func (a *App) syncEnvironments() {
	s := &a.env
	envs := a.Svc.Environments.List()
	s.drafts = slices.DeleteFunc(s.drafts, func(d *envDraft) bool {
		return !slices.ContainsFunc(envs, func(e model.Environment) bool { return e.ID == d.id })
	})
	for _, env := range envs {
		if s.draft(env.ID) == nil {
			s.drafts = append(s.drafts, newEnvDraft(env))
		}
	}
	if s.selected != globalsSidebarID && s.current() == nil {
		s.selected = a.Svc.Settings.Get().ActiveEnvID
		if s.current() == nil && len(envs) > 0 {
			s.selected = envs[0].ID
		}
	}
}

func (a *App) openEnvironments() {
	a.SelectSection(SectionEnvironments)
	a.syncEnvironments()
}

func (a *App) createEnvironment() {
	env, err := a.Svc.Environments.Create(a.S.Env.NewEnvironment)
	if err != nil {
		a.envError(err)
		return
	}
	a.env.drafts = append(a.env.drafts, newEnvDraft(env))
	a.env.selected, a.env.rename, a.env.err = env.ID, true, ""
}

func (a *App) envError(err error) {
	a.env.err = a.S.Env.Error + ": " + err.Error()
	a.Toast(a.S.Env.Error, err.Error(), ui.ToastError)
}

func (a *App) envSidebar(c ui.C) {
	a.syncEnvironments()
	s, theme := &a.env, c.Theme()
	envs := a.Svc.Environments.List()
	ui.Column(c).Fill().Children(func() {
		ui.Column(c).FillWidth().PadX(Space3).PadTop(Space2 + 2).PadBottom(Space2).Gap(Space2).Children(func() {
			ui.Row(c).FillWidth().Items(ui.Center).Gap(Space1).Children(func() {
				ui.Text(c, a.S.Env.Title).Bold().Grow(1).FontSize(theme.Metrics.FontSizeS)
				add := ui.Button(c, a.S.Env.New).Icon(icons.Plus).IconOnly().Ghost().Size(28, 28).Tooltip(a.S.Env.New)
				if add.Clicked() {
					c.After(a.createEnvironment)
				}
			})
			ui.TextField(c, &s.filter, a.S.Env.Filter, a.S.Env.Filter).Icon(icons.Search).FillWidth().Height(30).Background(a.palette.InputBg)
		})
		ui.Row(c).FillWidth().Height(1).Background(a.palette.BorderSubtle)
		ui.Column(c).FillWidth().Grow(1).MinHeight(0).PadX(Space2).PadY(Space2).Gap(Space1).Children(func() {
			a.envGlobalsSidebarRow(c)
			ui.Row(c).FillWidth().PadX(Space2).PadTop(Space1).Items(ui.Center).Gap(Space1).Children(func() {
				ui.Icon(c, icons.Globe).Size(12, 12).Color(theme.MutedForeground).Shrink(0)
				ui.Text(c, a.S.Env.ScopeGlobal).FontSize(11).Bold().Muted().Grow(1).Ellipsis()
				ui.Text(c, strconv.Itoa(len(envs))).FontSize(10).Mono().Muted().
					Background(a.palette.Subtle).Border(1, theme.Border).Radius(gfx.RadiusFull).PadX(6).Shrink(0)
			})
			activeID := a.Svc.Settings.Get().ActiveEnvID
			query := strings.ToLower(strings.TrimSpace(s.filter))
			ui.Scroll(c).FillWidth().Grow(1).Gap(Space1).Children(func() {
				found := false
				for _, env := range envs {
					if query != "" && !strings.Contains(strings.ToLower(env.Name), query) {
						continue
					}
					draft := s.draft(env.ID)
					if draft == nil {
						continue
					}
					found = true
					a.envSidebarRow(c, env, draft, activeID == env.ID)
				}
				if len(envs) == 0 {
					ui.Text(c, a.S.Env.NoGlobalEnvironments).FontSize(theme.Metrics.FontSizeS).Muted().PadX(Space2).PadY(Space2)
				} else if query != "" && !found {
					ui.Text(c, a.S.Env.NoMatches).FontSize(theme.Metrics.FontSizeS).Muted().PadX(Space2).PadY(Space2)
				}
			})
		})
	})
}

func (a *App) envSidebarRow(c ui.C, env model.Environment, draft *envDraft, active bool) {
	s, theme := &a.env, c.Theme()
	ui.Row(c.Key(env.ID)).FillWidth().Gap(Space1).Items(ui.Center).Children(func() {
		row := ui.ButtonBase(c, env.Name).Grow(1).MinWidth(0).Height(theme.Metrics.ControlHeight).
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
			statusDot(c, dotColor)
			label := ui.Text(c, env.Name).FontSize(theme.Metrics.FontSizeS).Grow(1).MinWidth(0).Ellipsis()
			if s.selected == env.ID {
				label.Bold()
			}
			if draft.dirty() {
				ui.Text(c, a.S.Env.UnsavedMark).Color(a.palette.Warning).Shrink(0)
			}
			if count := len(draft.variables); count > 0 {
				ui.Text(c, strconv.Itoa(count)).FontSize(10).Mono().Muted().
					Background(a.palette.Subtle).Radius(gfx.RadiusFull).PadX(5).Shrink(0)
			}
			if active {
				ui.Icon(c, icons.Check).Size(14, 14).Color(theme.Success).Shrink(0)
			}
		})
		if row.Clicked() {
			s.selected, s.rename, s.err = env.ID, false, ""
		}
		more := ui.Button(c, a.S.Env.Actions).Icon(icons.Ellipsis).IconOnly().Ghost().Size(28, 28).Tooltip(a.S.Env.Actions)
		if more.Clicked() {
			draft.menu = !draft.menu
		}
		actions := func(menu *ui.MenuItems) { a.envActions(c, menu, draft) }
		ui.Menu(c, more, &draft.menu, actions)
		ui.ContextMenu(c, row, actions)
	})
}

func (a *App) envActions(c ui.C, menu *ui.MenuItems, d *envDraft) {
	s := &a.env
	if menu.Item(a.S.Env.SetActive).Icon(icons.Check).Disabled(a.Svc.Settings.Get().ActiveEnvID == d.id).Clicked() {
		c.After(func() { a.selectEnvironment("", d.id) })
	}
	menu.Separator()
	if menu.Item(a.S.Env.Rename).Clicked() {
		s.selected, s.rename, s.err = d.id, true, ""
	}
	if menu.Item(a.S.Env.Duplicate).Clicked() {
		c.After(func() {
			env := d.environment()
			env.ID, env.Name = storage.NewID(), fmt.Sprintf(a.S.Env.CopyName, env.Name)
			if err := a.Svc.Environments.Save(env); err != nil {
				a.envError(err)
				return
			}
			s.drafts = append(s.drafts, newEnvDraft(env))
			s.selected, s.rename, s.err = env.ID, true, ""
		})
	}
	menu.Separator()
	if menu.Item(a.S.Env.Delete).Destructive().Clicked() {
		s.deleteID, s.deleteOpen, s.err = d.id, true, ""
	}
}

// envDialog now contains only the destructive-action confirmation; editing is a page.
func (a *App) envDialog(c ui.C) {
	s := &a.env
	if !s.deleteOpen {
		return
	}
	env, ok := a.Svc.Environments.Get(s.deleteID)
	if !ok {
		s.deleteOpen = false
		return
	}
	ui.Modal(c, &s.deleteOpen, a.S.Env.Delete, ui.ModalSpec{}, func() {
		ui.Wrap(c, fmt.Sprintf(a.S.Env.DeleteConfirm, env.Name))
		if s.err != "" {
			ui.Wrap(c, s.err).Color(c.Theme().Danger)
		}
	}, func() {
		if ui.Button(c, a.S.Env.Cancel).Outline().Clicked() {
			s.deleteOpen = false
		}
		if ui.Button(c, a.S.Env.Delete).Destructive().Clicked() {
			c.After(func() {
				settings := a.Svc.Settings.Get()
				if settings.ActiveEnvID == env.ID {
					next := settings
					next.ActiveEnvID = ""
					if err := a.Svc.Settings.Save(next); err != nil {
						a.envError(err)
						return
					}
				}
				if err := a.Svc.Environments.Delete(env.ID); err != nil {
					if a.Svc.Settings.Get() != settings {
						if restoreErr := a.Svc.Settings.Save(settings); restoreErr != nil {
							a.envError(restoreErr)
						}
					}
					a.envError(err)
					return
				}
				s.deleteOpen, s.err = false, ""
				a.syncEnvironments()
			})
		}
	})
}

func (a *App) envReady() bool { return true }

type envHeaderSpec struct {
	icon      gfx.Icon
	title     string
	isGlobals bool
	active    bool
	dirty     bool
	onDiscard func()
	onSave    func()
}

func (a *App) envEditorHeader(c ui.C, spec envHeaderSpec) {
	theme := c.Theme()
	ui.Row(c).FillWidth().PadX(Space4 + Space1).PadY(Space3).Items(ui.Center).Gap(Space3).
		Background(a.palette.Sidebar).Children(func() {
		ui.Row(c).Absolute().Left(0).Right(0).Bottom(0).Height(1).Background(theme.Border)
		ui.Row(c).Size(34, 34).Shrink(0).Center().Radius(Space2).
			Background(theme.Primary.WithAlpha(0.14)).Border(1, theme.Primary.WithAlpha(0.32)).Children(func() {
			ui.Icon(c, spec.icon).Size(17, 17).Color(theme.Primary)
		})
		ui.Text(c, spec.title).FontSize(theme.Metrics.FontSizeL - 2).Bold().MinWidth(0).Ellipsis()
		if spec.isGlobals {
			ui.Text(c, a.S.Env.ScopeGlobalsTag).FontSize(11).Bold().Color(theme.Primary).
				Background(a.palette.RailActive).Border(1, theme.Primary.WithAlpha(0.28)).
				Radius(gfx.RadiusFull).PadX(Space2).Shrink(0)
		} else {
			a.envScopeBadge(c, envScopeGlobal, false)
		}
		if spec.active {
			ui.Text(c, a.S.Env.Active).FontSize(11).Bold().Color(theme.Success).
				PadX(Space2).Radius(gfx.RadiusFull).Background(theme.Success.WithAlpha(0.12)).
				Border(1, theme.Success.WithAlpha(0.28)).Shrink(0)
		}
		if spec.dirty {
			ui.Text(c, a.S.Env.Unsaved).FontSize(theme.Metrics.FontSizeS).Color(a.palette.Warning).Shrink(0)
		}
		ui.Spacer(c)
		if ui.Button(c, a.S.Env.Discard).Small().Outline().Shrink(0).Disabled(!spec.dirty).Clicked() {
			c.After(spec.onDiscard)
		}
		if ui.Button(c, a.S.Env.Save).Small().Icon(icons.Check).Shrink(0).Disabled(!spec.dirty).Clicked() {
			c.After(spec.onSave)
		}
	})
}

func (a *App) envMain(c ui.C) {
	a.syncEnvironments()
	if a.env.selected == globalsSidebarID {
		a.envGlobalsMain(c)
		return
	}
	s, theme := &a.env, c.Theme()
	d := s.current()
	if d == nil {
		ui.Column(c).Fill().Center().Gap(Space4).Children(func() {
			ui.Icon(c, icons.Globe).Size(Space6*2, Space6*2).Color(theme.MutedForeground)
			ui.Text(c, a.S.Env.ScopeGlobal).Bold().FontSize(theme.Metrics.FontSizeL)
			ui.Wrap(c, a.S.Env.Empty).Muted()
			if ui.Button(c, a.S.Env.New).Icon(icons.Plus).Clicked() {
				c.After(a.createEnvironment)
			}
			if s.err != "" {
				ui.Wrap(c, s.err).Color(theme.Danger)
			}
		})
		return
	}
	// Synchronize fields before dirty indicators and shortcut save see the draft.
	d.table.syncBulk(&d.variables)
	d.table.sync(d.variables)
	active := a.Svc.Settings.Get().ActiveEnvID == d.id
	title := strings.TrimSpace(d.name)
	if title == "" {
		title = a.S.Env.NewEnvironment
	}
	ui.Column(c.Key(d.id)).Fill().Children(func() {
		a.envEditorHeader(c, envHeaderSpec{
			icon:   icons.Globe,
			title:  title,
			active: active,
			dirty:  d.dirty(),
			onDiscard: func() {
				if env, ok := a.Svc.Environments.Get(d.id); ok {
					*d = *newEnvDraft(env)
				}
				s.err, s.rename = "", false
			},
			onSave: a.saveEnvironments,
		})
		ui.Row(c).FillWidth().Basis(0).Grow(1).MinHeight(0).Pad(Space4).Gap(Space4).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).FillHeight().Gap(Space3).Children(func() {
				a.envPrecedenceBar(c, false)
				ui.Column(c).FillWidth().Basis(0).Grow(1).MinHeight(0).Pad(Space4).Gap(Space3).
					Background(theme.Card).Border(1, theme.Border).Radius(theme.Metrics.RadiusSurface).Children(func() {
					ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
						ui.Text(c, a.S.Env.Variables).FontSize(theme.Metrics.FontSizeM).Bold().Ellipsis()
						ui.Text(c, strconv.Itoa(len(d.variables))).FontSize(11).Mono().Muted().
							Background(a.palette.Subtle).Border(1, theme.Border).Radius(gfx.RadiusFull).PadX(6).Shrink(0)
					})
					labeledField(c, a.S.Env.Name, func() {
						name := ui.TextField(c, &d.name, a.S.Env.Name, a.S.Env.NewEnvironment).FillWidth().Background(a.palette.InputBg)
						if s.rename {
							name.AutoFocus()
						}
					})
					ui.Scroll(c).FillWidth().Basis(0).Grow(1).MinHeight(0).Gap(Space3).Children(func() {
						if !a.Svc.Settings.Get().DisableModuleURLs {
							a.sharedModuleLink(c, d.id)
						}
						a.kvTableWithLabels(c, &d.table, &d.variables, "", a.S.Env.Key, a.S.Env.Value, a.S.Env.Description, a.S.Env.AddRow)
					})
				})
				if s.err != "" {
					ui.Wrap(c, s.err).Color(theme.Danger)
				}
				if ui.Shortcut(c, ui.Primary, "s") {
					c.After(a.saveEnvironments)
				}
			})
			if a.studioInspectorFits(c) {
				a.studioEnvironmentInspector(c, d, active)
			}
		})
	})
}

func (a *App) envPrecedenceBar(c ui.C, highlightGlobals bool) {
	theme, labels := c.Theme(), &a.S.Env
	tag := func(text string, fg, bg, border ui.Color) {
		ui.Text(c, text).FontSize(11).Color(fg).Background(bg).
			Border(1, border).Radius(gfx.RadiusFull).PadX(Space2).Shrink(0)
	}
	globalFg, globalBg, globalBorder := theme.MutedForeground, a.palette.Subtle, theme.Border
	envFg, envBg, envBorder := theme.Primary, a.palette.RailActive, theme.Primary.WithAlpha(0.28)
	if highlightGlobals {
		globalFg, globalBg, globalBorder = theme.Primary, a.palette.RailActive, theme.Primary.WithAlpha(0.28)
		envFg, envBg, envBorder = theme.MutedForeground, a.palette.Subtle, theme.Border
	}
	ui.Row(c).FillWidth().PadX(Space3).PadY(Space2).Gap(Space2).Items(ui.Center).
		Background(theme.Card).Border(1, theme.Border).Radius(theme.Metrics.RadiusControl).Children(func() {
		ui.Text(c, labels.PrecedenceTitle).FontSize(theme.Metrics.FontSizeS).Bold().Muted().Shrink(0)
		tag(labels.PrecedenceGlobal, globalFg, globalBg, globalBorder)
		ui.Text(c, "→").FontSize(11).Muted().Shrink(0)
		tag(labels.PrecedenceCollection, theme.MutedForeground, a.palette.Subtle, theme.Border)
		ui.Text(c, "→").FontSize(11).Muted().Shrink(0)
		tag(labels.PrecedenceEnv, envFg, envBg, envBorder)
		if c.Bounds().Width >= 1120 {
			ui.Text(c, "→").FontSize(11).Muted().Shrink(0)
			tag(labels.PrecedenceScript, theme.Success, theme.Success.WithAlpha(0.14), theme.Success.WithAlpha(0.28))
		}
	})
}

func (a *App) studioEnvironmentInspector(c ui.C, draft *envDraft, active bool) {
	theme, labels := c.Theme(), a.S.Env
	enabled := envEnabledCount(draft.variables)
	ui.Column(c).Width(studioInspectorWidth).Shrink(0).Children(func() {
		studioCard(c, labels.Details, icons.Info, func() {
			ui.Row(c).FillWidth().Items(ui.Center).Gap(Space2).Children(func() {
				ui.Text(c, draft.name).Grow(1).Bold().MinWidth(0).Ellipsis()
				if active {
					ui.Text(c, labels.Active).FontSize(theme.Metrics.FontSizeS).Color(theme.Success).
						PadX(Space2).Radius(theme.Metrics.RadiusControl).Background(theme.Success.WithAlpha(0.12)).Shrink(0)
				}
			})
			studioDetail(c, labels.Scope, labels.ScopeGlobal)
			studioDetail(c, labels.Variables, strconv.Itoa(len(draft.variables)))
			studioDetail(c, labels.EnabledVariables, fmt.Sprintf("%d / %d", enabled, len(draft.variables)))
			if !active && ui.Button(c, labels.SetActive).Outline().Icon(icons.Check).FillWidth().Clicked() {
				c.After(func() { a.selectEnvironment("", draft.id) })
			}
		})
	})
}

func (a *App) saveEnvironments() {
	s := &a.env
	d := s.current()
	if d == nil {
		return
	}
	d.table.sync(d.variables)
	if strings.TrimSpace(d.name) == "" {
		s.err, s.rename = a.S.Env.NameRequired, true
		return
	}
	env := d.environment()
	if err := a.Svc.Environments.Save(env); err != nil {
		a.envError(err)
		return
	}
	d.name, d.saved, s.err, s.rename = env.Name, env, "", false
}
