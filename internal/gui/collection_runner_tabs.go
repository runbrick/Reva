package gui

import (
	"weak"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/runner"
	"github.com/vivaui/viva/ui"
)

func (a *App) openCollectionRunTabs() {
	state := &a.collections.runner
	if len(state.requests) == 0 {
		return
	}
	available := make(map[string]*Tab)
	for _, tab := range a.tabs {
		if tab.Kind == requestTabKind && tab.CollectionID == state.collectionID && !tab.Dirty && !tab.Sending && tab.sse == nil {
			available[tab.Request.ID] = tab
		}
	}
	state.tabs = make(map[string]collectionRunTab, len(state.requests))
	var first int
	for _, req := range state.requests {
		tab := available[req.ID]
		if tab == nil {
			tab = a.NewTab()
			tab.Request, tab.CollectionID = req.Clone(), state.collectionID
		}
		state.tabs[req.ID] = collectionRunTab{id: tab.ID, send: tab.job}
		if first == 0 {
			first = tab.ID
		}
	}
	state.hasTabs = true
	a.SelectSection(SectionAPIs)
	a.active = a.requestTabIndex(first)
}

func (a *App) applyCollectionRunResults(results map[string]runner.RequestResult) {
	state := &a.collections.runner
	for _, tab := range a.tabs {
		id := tab.Request.ID
		result, ok := results[id]
		if !ok {
			continue
		}
		target := state.tabs[id]
		if target.id != tab.ID || tab.job != target.send || tab.Dirty || tab.Sending || tab.sse != nil ||
			tab.CollectionID != state.collectionID || (result.Outcome == runner.Skipped && target.ordinal != 0 && target.outcome != runner.Skipped) {
			continue
		}
		target.ordinal, target.outcome = result.Ordinal, result.Outcome
		state.tabs[id] = target
		a.applyCollectionRunResult(tab, result)
	}
}

func (a *App) collectionRunEntryRequest(entry runner.RequestReport) (model.Request, bool) {
	state := &a.collections.runner
	count := len(state.requests)
	if count == 0 || entry.Ordinal <= 0 {
		return model.Request{}, false
	}
	position := entry.Ordinal - 1
	if state.report.Iterations != 0 && entry.Iteration != position/count+1 {
		return model.Request{}, false
	}
	return state.requests[position%count], true
}

func (a *App) collectionRunEntryTab(req model.Request, entry runner.RequestReport) *Tab {
	state := &a.collections.runner
	target := state.tabs[req.ID]
	if target.ordinal != entry.Ordinal || target.id == 0 {
		return nil
	}
	index := a.requestTabIndex(target.id)
	if index < 0 {
		return nil
	}
	tab := a.tabs[index]
	if tab.Dirty || tab.Sending || tab.sse != nil || tab.job != target.send ||
		tab.CollectionID != state.collectionID || tab.Request.ID != req.ID {
		return nil
	}
	return tab
}

func (a *App) openCollectionRunEntry(entry runner.RequestReport) {
	req, ok := a.collectionRunEntryRequest(entry)
	if !ok {
		return
	}
	state := &a.collections.runner
	tab := a.collectionRunEntryTab(req, entry)
	if tab == nil {
		tab = a.NewTab()
		tab.Request, tab.CollectionID = req.Clone(), state.collectionID
		a.Toast(i18n.RunnerFor(a.S.Lang).DetailUnavailable, "", ui.ToastInfo)
	}
	a.SelectSection(SectionAPIs)
	a.active = a.requestTabIndex(tab.ID)
	a.viewCollectionRunTabs()
}

func (a *App) applyCollectionRunResult(tab *Tab, result runner.RequestResult) {
	text := a.S.Collections
	tab.Response, tab.Err, tab.Tests = nil, "", nil
	tab.resetResponseDiagnostics()
	if detail := result.Execution; detail != nil {
		tab.diagnostics.record(*detail)
		tab.Response = detail.Response
		if tab.Response != nil {
			state := &a.collections.runner
			id := state.replay.EnvironmentID
			tab.responseContext.origin = responseOrigin{
				response: weak.Make(tab.Response),
				env:      responseEnvironment{id: id, name: state.environmentNames[id], known: true},
			}
		} else {
			if len(detail.FailedRedirects) > 0 {
				tab.failedRedirects = &model.Response{Redirects: detail.FailedRedirects}
			}
			tab.failedTrace = detail.FailedTrace
		}
		if a.scripts.tabs[tab.ID] != nil || detail.Tests.Visualization != "" || len(detail.Pre.Logs)+len(detail.Tests.Logs)+len(detail.Tests.Assertions) != 0 ||
			detail.Pre.Err != nil || detail.Tests.Err != nil {
			display := *detail
			display.EnvMutations, display.CollectionMutations, display.GlobalMutations = nil, nil, nil
			a.applyScripts(tab, display)
		}
	} else if a.scripts.tabs[tab.ID] != nil {
		a.resetScripts(tab)
	}
	if tab.Response != nil {
		return
	}
	switch {
	case result.Outcome == runner.Cancelled:
		tab.Err = text.RunCancelled
	case result.Outcome == runner.Skipped:
		tab.Err = text.RunSkipped
	case result.Code == runner.CodePreScript:
		tab.Err = a.S.Scripts.PreScriptError
	case result.Err != nil:
		tab.Err = result.Err.Error()
	default:
		tab.Err = text.RunFailed
	}
}
