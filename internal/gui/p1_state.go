package gui

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/runbrick/reva/internal/cookies"
	"github.com/runbrick/reva/internal/execution"
	"github.com/runbrick/reva/internal/globals"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/mtls"
	"github.com/runbrick/reva/internal/netlog"
	"github.com/runbrick/reva/internal/script"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/ui"
)

type historyViewTab uint8

const (
	historyTabList historyViewTab = iota
	historyTabNetLog
	historyTabStats
)

var historyViewTabs = []historyViewTab{historyTabList, historyTabNetLog, historyTabStats}

// p1State holds all UI state and stores for P1 features so App only needs one field.
type p1State struct {
	initialized bool
	globals     *globals.Store
	certs       *mtls.Store
	cookies     *cookies.Store
	netlog      *netlog.Log

	globalsUI  globalsUIState
	proxyUI    proxySettingsUIState
	mtlsUI     mtlsUIState
	cookiesUI  cookieManagerState
	netlogUI   netlogUIState
	historyTab historyViewTab
}

func (a *App) ensureP1() *p1State {
	p := &a.p1
	if p.initialized {
		return p
	}
	p.initialized = true
	p.netlog = netlog.New(netlog.DefaultCapacity)

	dir := os.Getenv("REVA_HOME")
	if dir == "" {
		if d, err := storage.Dir(); err == nil {
			dir = d
		}
	}
	if dir != "" {
		if p.globals == nil {
			if st, err := globals.Open(dir); err == nil {
				p.globals = st
			}
		}
		if p.certs == nil {
			if st, err := mtls.Open(dir); err == nil {
				p.certs = st
			}
		}
		if p.cookies == nil {
			if st, err := cookies.Open(dir); err == nil {
				p.cookies = st
			}
		}
	}
	if p.globals == nil {
		p.globals = globals.NewMemory()
	}
	if p.certs == nil {
		p.certs = mtls.NewMemory()
	}
	if p.cookies == nil {
		p.cookies = cookies.NewMemory()
	}
	return p
}

// p1ModuleDir returns the sandboxed scripts directory for local require().
func (a *App) p1ModuleDir() string {
	dir := os.Getenv("REVA_HOME")
	if dir == "" {
		if d, err := storage.Dir(); err == nil {
			dir = d
		}
	}
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "scripts")
}

// applyScriptVarWriteBack persists set/unset calls on pm.environment,
// pm.collectionVariables and pm.globals unless Settings.DisablePersistScriptVars is set.
func (a *App) applyScriptVarWriteBack(t *Tab, r execution.Result) {
	if !a.Svc.Settings.Get().ScriptVarPersistenceEnabled() {
		return
	}
	p := a.ensureP1()
	if len(r.GlobalMutations) > 0 {
		for _, m := range r.GlobalMutations {
			if m.Unset {
				_ = p.globals.Unset(m.Key)
			} else {
				_ = p.globals.Set(m.Key, m.Value)
			}
		}
		p.globalsUI.loaded = false
	}
	if len(r.CollectionMutations) > 0 {
		a.writeBackCollectionVars(t, r.CollectionMutations)
	}
	if len(r.EnvMutations) > 0 {
		col, _ := a.tabCollection(t)
		env, ok := a.activeEnvironment(col)
		if !ok || env.ID == "" {
			return
		}
		varsList := applyVarMutations(env.Variables, r.EnvMutations)
		env.Variables = varsList
		var saveErr error
		savedLocal := false
		if col.ID != "" && col.EnvironmentScope != nil {
			if _, local := col.EnvironmentScope.FindLocal(env.ID); local {
				col.EnvironmentScope = col.EnvironmentScope.Clone()
				for i := range col.EnvironmentScope.Local {
					if col.EnvironmentScope.Local[i].ID == env.ID {
						col.EnvironmentScope.Local[i] = env
						break
					}
				}
				saveErr = a.Svc.Collections.Save(col)
				savedLocal = true
			} else {
				saveErr = a.Svc.Environments.Save(env)
			}
		} else {
			saveErr = a.Svc.Environments.Save(env)
		}
		if saveErr == nil {
			if savedLocal {
				for _, openTab := range a.tabs {
					if openTab.Kind == collectionSettingsTabKind && openTab.CollectionID == col.ID && openTab.TargetID == "" {
						if d := a.collections.settings[openTab.ID]; d != nil && !d.environments.dirty() {
							d.environments = newCollectionEnvironmentDraft(col.EnvironmentScope)
						}
					}
				}
			} else {
				for _, d := range a.env.drafts {
					if d.id == env.ID && !d.dirty() {
						*d = *newEnvDraft(env)
					}
				}
			}
		}
	}
}

// writeBackCollectionVars saves script changes to t's collection variables and
// carries them into an open settings tab, so saving that tab keeps them.
func (a *App) writeBackCollectionVars(t *Tab, mutations []script.VarMutation) {
	col, ok := a.tabCollection(t)
	if !ok || col.ID == "" {
		return
	}
	col.Variables = applyVarMutations(col.Variables, mutations)
	if err := a.Svc.Collections.Save(col); err != nil {
		a.Toast(a.S.Common.Error, err.Error(), ui.ToastError)
		return
	}
	for _, tab := range a.tabs {
		if tab.Kind != collectionSettingsTabKind || tab.CollectionID != col.ID || tab.TargetID != "" {
			continue
		}
		if d := a.collections.settings[tab.ID]; d != nil {
			d.table.syncBulk(&d.variables)
			d.table.sync(d.variables)
			d.variables = applyVarMutations(d.variables, mutations)
			d.savedVariables = applyVarMutations(d.savedVariables, mutations)
			d.table = kvTableState{}
		}
	}
}

// applyVarMutations returns a copy of rows with a script's set/unset calls applied.
func applyVarMutations(rows []model.KV, mutations []script.VarMutation) []model.KV {
	rows = slices.Clone(rows)
	for _, m := range mutations {
		if m.Unset {
			rows = slices.DeleteFunc(rows, func(kv model.KV) bool { return kv.Key == m.Key })
			continue
		}
		updated := false
		for i := len(rows) - 1; i >= 0; i-- {
			if rows[i].Key == m.Key {
				rows[i].Value, rows[i].Disabled, updated = m.Value, false, true
				break
			}
		}
		if !updated {
			rows = append(rows, model.KV{Key: m.Key, Value: m.Value})
		}
	}
	return rows
}

func (a *App) p1Dialogs() {
	a.cookieManagerDialog()
	a.mtlsAddDialog()
}
