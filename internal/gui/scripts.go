package gui

import (
	"fmt"
	"strings"

	"github.com/runbrick/reva/internal/execution"
	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/vivaui/viva/ui"
)

// scriptsState is the scripts section's UI state. Owned by the scripts PR.
type scriptsState struct {
	tabs map[int]*scriptTabState
}

type scriptEditorsState struct {
	preFind, testFind EditorEnhanceState
	testsEditor       bool
	menuOpen          bool
	preEditor         scriptCodeEditor
	testEditor        scriptCodeEditor
}

type scriptTabState struct {
	scriptEditorsState
	preError      string
	logs          []string
	visualization string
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
	s.preError, s.logs, s.visualization = "", nil, ""
}

// applyScripts only presents results; all JavaScript runs inside the effect.
func (a *App) applyScripts(t *Tab, result execution.Result) {
	s := a.scriptTab(t)
	t.Tests = nil
	s.visualization = result.Tests.Visualization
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
func (a *App) scriptFailurePane(t *Tab) {
	ui.Column().Fill().Pad(Space3).Gap(Space2).Children(func() {
		if t.Err != "" {
			ui.Wrap(t.Err).FillWidth().Bold().Color(ui.PageTheme().Danger)
		}
		a.testsSection(t)
	})
}

// scriptsSection declares the editors for t's pre-request and test
// scripts; the request editor shows it as one of its sections.
func (a *App) scriptsSection(t *Tab) {
	s := a.scriptTab(t)
	ui.Column().Fill().Children(func() {
		a.scriptEditors(&s.scriptEditorsState, &t.Request.PreScript, &t.Request.TestScript, a.S.Scripts.Help, func() { t.Dirty = true })
	})
}

// scriptEditors declares the shared pre-request/test editor pair for a request
// or collection draft.
func (a *App) scriptEditors(st *scriptEditorsState, pre, test *string, help string, markDirty func()) {
	panel := ui.Column().FillWidth().Gap(Space2).Children(func() {
		ui.Row().FillWidth().Gap(Space2).Children(func() {
			ui.Choice(&st.testsEditor, scriptEditorChoices, func(tests bool) string {
				if tests {
					return a.S.Scripts.Tests
				}
				return a.S.Scripts.PreRequest
			})
			ui.Spacer()
			if ui.Button(a.S.P3.EditorFind).Icon(icons.Search).IconOnly().Ghost().Tooltip(a.S.P3.EditorFind).Clicked() {
				st.findState().toggleFind()
			}
			button := ui.Button(a.S.Scripts.Snippets).Outline()
			if button.Clicked() {
				st.menuOpen = !st.menuOpen
			}
			ui.Menu(button, &st.menuOpen, func(menu *ui.MenuItems) {
				if menu.Item(a.S.Scripts.StatusSnippetLabel).Clicked() {
					insertScriptInto(st, test, a.S.Scripts.StatusSnippet)
					markDirty()
				}
				if menu.Item(a.S.Scripts.TimeSnippetLabel).Clicked() {
					insertScriptInto(st, test, a.S.Scripts.TimeSnippet)
					markDirty()
				}
				if menu.Item(a.S.Scripts.VariableSnippetLabel).Clicked() {
					insertScriptInto(st, test, a.S.Scripts.VariableSnippet)
					markDirty()
				}
			})
		})
		ui.Wrap(help).Muted()
		text, label := pre, a.S.Scripts.PreRequest
		editor := &st.preEditor
		if st.testsEditor {
			text, label = test, a.S.Scripts.Tests
			editor = &st.testEditor
		}
		find := st.findState()
		a.editorFindBar(find, text, markDirty)
		if editor.declare(a, text, label, a.S.Scripts.ResizeEditor, a.palette, st.testsEditor) {
			markDirty()
		}
		find.reveal(editor.editor, &editor.view)
	})
	if panel.Shortcut(ui.Primary, "f") {
		st.findState().openFind()
	}
}

func (st *scriptEditorsState) findState() *EditorEnhanceState {
	if st.testsEditor {
		return &st.testFind
	}
	return &st.preFind
}

func insertScriptInto(st *scriptEditorsState, test *string, source string) {
	st.testsEditor = true
	if *test != "" && !strings.HasSuffix(*test, "\n") {
		*test += "\n"
	}
	*test += source + "\n"
}

// All offered snippets use the response API, so insert them in the test editor.
func (a *App) insertScript(t *Tab, s *scriptTabState, source string) {
	insertScriptInto(&s.scriptEditorsState, &t.Request.TestScript, source)
	t.Dirty = true
}

// testsSection declares t.Tests; the response viewer shows it as one of
// its sections.
func (a *App) testsSection(t *Tab) {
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
	theme := ui.PageTheme()
	diagnostic := &t.diagnostics
	first := -1
	if diagnostic.locateFailure {
		first = diagnostic.firstFailure
	}
	scroll := ui.Scroll().FillWidth().Grow(1).MinHeight(0).Scrollbars()
	if diagnostic.jumpToFailure {
		scroll.ScrollState().ScrollTo(0)
		diagnostic.jumpToFailure = false
	}
	scroll.Children(func() {
		ui.TextSelectionArea(&s.selection).FillWidth().Gap(Space2).Children(func() {
			ui.Text(s.summary).Bold()
			if len(t.Tests) == 0 && s.visualization == "" {
				ui.Wrap(a.S.Scripts.Empty).FillWidth().Muted()
			}
			render := func(i int) {
				result := t.Tests[i]
				ui.KeyInt(i)
				row := ui.Column().FillWidth().Gap(Space1)
				if i == first {
					row.Pad(Space2).Background(theme.Danger.WithAlpha(0.08)).
						Border(1, theme.Danger.WithAlpha(0.30)).Radius(theme.Metrics.RadiusControl)
				}
				row.Children(func() {
					ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
						marker, color := a.S.Scripts.FailMarker, theme.Danger
						if result.Passed {
							marker, color = a.S.Scripts.PassMarker, theme.Success
						}
						ui.Text(marker).Color(color).Shrink(0)
						ui.Wrap(result.Name).Grow(1).MinWidth(0)
					})
					if result.Error != "" {
						ui.Column().FillWidth().Pad(Space2).Gap(Space1).
							Background(theme.Muted).Border(1, theme.Danger.WithAlpha(0.35)).
							Radius(theme.Metrics.RadiusControl).Children(func() {
							for _, line := range strings.Split(result.Error, "\n") {
								ui.Wrap(line).FillWidth().Mono().FontSize(theme.Metrics.FontSizeS).Color(theme.Danger)
							}
						})
					}
				})
			}
			if first >= 0 {
				render(first)
			}
			for i := range t.Tests {
				if i != first {
					render(i)
				}
			}
			if s.visualization != "" {
				ui.Key("script-visualizer")
				ui.Column().FillWidth().Gap(Space2).Children(func() {
					ui.Divider()
					ui.Text(a.S.Scripts.Visualizer).Bold()
					ui.Wrap(s.visualization).FillWidth()
				})
			}
			a.scriptConsole(s.logs)
		})
	})
}

func (a *App) scriptConsole(logs []string) {
	if len(logs) == 0 {
		return
	}
	ui.Key("script-console")
	ui.Column().FillWidth().Gap(Space2).Children(func() {
		ui.Divider()
		ui.Text(a.S.Scripts.Console).Bold()
		for i, line := range logs {
			ui.KeyInt(i)
			ui.Row().FillWidth().Children(func() {
				ui.Wrap(line).Grow(1).MinWidth(0).Mono().FontSize(ui.PageTheme().Metrics.FontSizeS)
			})
		}
	})
}
