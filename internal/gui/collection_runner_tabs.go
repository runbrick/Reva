package gui

import (
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/runner"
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
			tab.Request, tab.CollectionID = req, state.collectionID
		}
		state.tabs[req.ID] = collectionRunTab{id: tab.ID, send: tab.job}
		if first == 0 {
			first = tab.ID
		}
	}
	state.hasTabs = true
	state.requests = nil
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
		if target.id != tab.ID || tab.job != target.send || tab.Sending || tab.CollectionID != state.collectionID ||
			(result.Outcome == runner.Skipped && target.attempted) {
			continue
		}
		target.attempted = result.Outcome != runner.Skipped
		state.tabs[id] = target
		a.applyCollectionRunResult(tab, result)
	}
}

func (a *App) applyCollectionRunResult(tab *Tab, result runner.RequestResult) {
	text := a.S.Collections
	tab.Response, tab.Err, tab.Tests = nil, "", nil
	tab.failedRedirects, tab.failedTrace = nil, nil
	if detail := result.Execution; detail != nil {
		tab.Response = detail.Response
		if tab.Response == nil {
			if len(detail.FailedRedirects) > 0 {
				tab.failedRedirects = &model.Response{Redirects: detail.FailedRedirects}
			}
			tab.failedTrace = detail.FailedTrace
		}
		if a.scripts.tabs[tab.ID] != nil || len(detail.Pre.Logs)+len(detail.Tests.Logs)+len(detail.Tests.Assertions) != 0 ||
			detail.Pre.Err != nil || detail.Tests.Err != nil {
			display := *detail
			display.EnvMutations, display.GlobalMutations = nil, nil
			a.applyScripts(tab, display)
		}
	} else if scripts := a.scripts.tabs[tab.ID]; scripts != nil {
		scripts.logs, scripts.preError = nil, ""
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
