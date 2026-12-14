package gui

import (
	"fmt"
	"strings"

	"github.com/runbrick/reva/internal/execution"
	"github.com/vivaui/viva/ui"
)

// scriptsState is the scripts section's UI state. Owned by the scripts PR.
type scriptsState struct {
	tabs map[int]*scriptTabState
}

type scriptTabState struct {
	testsEditor   bool
	menuOpen      bool
	preEditor     scriptCodeEditor
	testEditor    scriptCodeEditor
	preError      string
	logs          []string
	summary       string
	summaryFormat string
	passed, total int
	selection     ui.TextSelectionState
}

var scriptEditorChoices = []bool{false, true}

func (a *App) scriptTab(t *Tab) *scriptTabState {
	if a.scripts.tabs == nil {
		a.scripts.tabs = make(map[int]*scriptTabState)
	}
	// The shell has no feature close hook. Retire state for closed tabs here.
	for id := range a.scripts.tabs {
		found := false
		for _, open := range a.tabs {
			if open.ID == id {
				found = true
				break
			}
		}
		if !found {
			delete(a.scripts.tabs, id)
		}
	}
	s := a.scripts.tabs[t.ID]
	if s == nil {
		s = &scriptTabState{}
		a.scripts.tabs[t.ID] = s
	}
	return s
}

// resetScripts clears the previous run before starting the asynchronous effect.
func (a *App) resetScripts(t *Tab) {
	s := a.scriptTab(t)
	s.preError, s.logs = "", nil
}

// applyScripts only presents results; all JavaScript runs inside the effect.
func (a *App) applyScripts(t *Tab, result execution.Result) {
	s := a.scriptTab(t)
	t.Tests = nil
	s.logs = append(append([]string(nil), result.Pre.Logs...), result.Tests.Logs...)
	if result.Pre.Err != nil {
		s.preError = result.Pre.Err.Error()
		t.Tests = append(t.Tests, TestResult{Name: a.S.Scripts.PreScriptError, Error: s.preError})
	}
	for _, result := range result.Tests.Assertions {
		t.Tests = append(t.Tests, TestResult{Name: result.Name, Passed: result.Passed, Error: result.Error})
	}
	if result.Tests.Err != nil {
		t.Tests = append(t.Tests, TestResult{Name: a.S.Scripts.TestScriptError, Error: result.Tests.Err.Error()})
	}
	a.applyScriptVarWriteBack(t, result)
}

// scriptFailurePane makes pre-script diagnostics available without inventing a
// response/status or a successful history entry for an aborted send.
func (a *App) scriptFailurePane(c ui.C, t *Tab) {
	ui.Column(c).Fill().Pad(Space3).Gap(Space2).Children(func() {
		if t.Err != "" {
			ui.Wrap(c, t.Err).FillWidth().Bold().Color(c.Theme().Danger)
		}
		a.testsSection(c, t)
	})
}

// scriptsSection declares the editors for t's pre-request and test
// scripts; the request editor shows it as one of its sections.
func (a *App) scriptsSection(c ui.C, t *Tab) {
	s := a.scriptTab(t)
	ui.Column(c).Fill().Gap(Space2).Children(func() {
		ui.Row(c).FillWidth().Gap(Space2).Children(func() {
			ui.Choice(c, &s.testsEditor, scriptEditorChoices, func(tests bool) string {
				if tests {
					return a.S.Scripts.Tests
				}
				return a.S.Scripts.PreRequest
			})
			ui.Spacer(c)
			button := ui.Button(c, a.S.Scripts.Snippets).Outline()
			if button.Clicked() {
				s.menuOpen = !s.menuOpen
			}
			ui.Menu(c, button, &s.menuOpen, func(menu *ui.MenuItems) {
				if menu.Item(a.S.Scripts.StatusSnippetLabel).Clicked() {
					a.insertScript(t, s, a.S.Scripts.StatusSnippet)
				}
				if menu.Item(a.S.Scripts.TimeSnippetLabel).Clicked() {
					a.insertScript(t, s, a.S.Scripts.TimeSnippet)
				}
				if menu.Item(a.S.Scripts.VariableSnippetLabel).Clicked() {
					a.insertScript(t, s, a.S.Scripts.VariableSnippet)
				}
			})
		})
		ui.Wrap(c, a.S.Scripts.Help).Muted()
		text, label := &t.Request.PreScript, a.S.Scripts.PreRequest
		editor := &s.preEditor
		if s.testsEditor {
			text, label = &t.Request.TestScript, a.S.Scripts.Tests
			editor = &s.testEditor
		}
		if editor.declare(c, text, label, a.S.Scripts.ResizeEditor, a.palette, s.testsEditor) {
			t.Dirty = true
		}
	})
}

// All offered snippets use the response API, so insert them in the test editor.
func (a *App) insertScript(t *Tab, s *scriptTabState, source string) {
	s.testsEditor = true
	if t.Request.TestScript != "" && !strings.HasSuffix(t.Request.TestScript, "\n") {
		t.Request.TestScript += "\n"
	}
	t.Request.TestScript += source + "\n"
	t.Dirty = true
}

// testsSection declares t.Tests; the response viewer shows it as one of
// its sections.
func (a *App) testsSection(c ui.C, t *Tab) {
	s := a.scriptTab(t)
	passed := 0
	for _, result := range t.Tests {
		if result.Passed {
			passed++
		}
	}
	if s.summary == "" || s.passed != passed || s.total != len(t.Tests) || s.summaryFormat != a.S.Scripts.PassedSummary {
		s.passed, s.total, s.summaryFormat = passed, len(t.Tests), a.S.Scripts.PassedSummary
		s.summary = fmt.Sprintf(s.summaryFormat, passed, len(t.Tests))
	}
	theme := c.Theme()
	ui.Scroll(c).FillWidth().Grow(1).MinHeight(0).Scrollbars().Children(func() {
		ui.TextSelectionArea(c, &s.selection).FillWidth().Gap(Space2).Children(func() {
			ui.Text(c, s.summary).Bold()
			if len(t.Tests) == 0 {
				ui.Wrap(c, a.S.Scripts.Empty).FillWidth().Muted()
			}
			for i, result := range t.Tests {
				row := c.KeyInt(i)
				ui.Column(row).FillWidth().Gap(Space1).Children(func() {
					ui.Row(row).FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
						marker, color := a.S.Scripts.FailMarker, theme.Danger
						if result.Passed {
							marker, color = a.S.Scripts.PassMarker, theme.Success
						}
						ui.Text(row, marker).Color(color).Shrink(0)
						ui.Wrap(row, result.Name).Grow(1).MinWidth(0)
					})
					if result.Error != "" {
						ui.Column(row).FillWidth().Pad(Space2).Gap(Space1).
							Background(theme.Muted).Border(1, theme.Danger.WithAlpha(0.35)).
							Radius(theme.Metrics.RadiusControl).Children(func() {
							for _, line := range strings.Split(result.Error, "\n") {
								ui.Wrap(row, line).FillWidth().Mono().FontSize(theme.Metrics.FontSizeS).Color(theme.Danger)
							}
						})
					}
				})
			}
			if len(s.logs) > 0 {
				ui.Divider(c)
				ui.Text(c, a.S.Scripts.Console).Bold()
				for _, line := range s.logs {
					ui.Wrap(c, line).FillWidth().Mono().FontSize(theme.Metrics.FontSizeS)
				}
			}
		})
	})
}
