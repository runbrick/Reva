package gui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/runbrick/reva/internal/execution"
	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/ui"
)

// scriptsState is the scripts section's UI state. Owned by the scripts PR.
type scriptsState struct {
	tabs map[int]*scriptTabState
}

type scriptEditorsState struct {
	preFind, testFind  EditorEnhanceState
	testsEditor        bool
	menuOpen, helpOpen bool
	collapsed          map[string]bool
	preEditor          scriptCodeEditor
	testEditor         scriptCodeEditor
	preSelected        string
	testSelected       string
	preEditors         map[string]*scriptCodeEditor
	testEditors        map[string]*scriptCodeEditor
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
		name := a.S.Scripts.PreScriptError
		if result.Pre.FailedScript != "" {
			name = fmt.Sprintf("%s · %s", name, result.Pre.FailedScript)
		}
		t.Tests = append(t.Tests, TestResult{Name: name, Error: s.preError})
	}
	for _, result := range result.Tests.Assertions {
		t.Tests = append(t.Tests, TestResult{Name: result.Name, Passed: result.Passed, Error: result.Error})
	}
	if result.Tests.Err != nil {
		name := a.S.Scripts.TestScriptError
		if result.Tests.FailedScript != "" {
			name = fmt.Sprintf("%s · %s", name, result.Tests.FailedScript)
		}
		t.Tests = append(t.Tests, TestResult{Name: name, Error: result.Tests.Err.Error()})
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
	t.Request.NormalizeScripts()
	ui.Column().Fill().Children(func() {
		a.scriptEditors(&s.scriptEditorsState, &t.Request.PreScripts, &t.Request.TestScripts, "", func() {
			t.Request.SetPreScripts(t.Request.PreScripts)
			t.Request.SetTestScripts(t.Request.TestScripts)
			t.Dirty = true
		})
	})
}

// scriptEditors declares the shared pre-request/test editor pair for a request
// or collection draft.
func (a *App) scriptEditors(st *scriptEditorsState, pre, test *[]model.Script, collectionHelp string, markDirty func()) {
	ensureScriptList(pre, a.S.Scripts.UntitledScript)
	ensureScriptList(test, a.S.Scripts.UntitledScript)
	if st.preEditors == nil {
		st.preEditors = make(map[string]*scriptCodeEditor)
	}
	if st.testEditors == nil {
		st.testEditors = make(map[string]*scriptCodeEditor)
	}
	if st.collapsed == nil {
		st.collapsed = make(map[string]bool)
	}
	panel := ui.Column().FillWidth().Gap(Space2).Children(func() {
		l := &a.S.Scripts
		if collectionHelp != "" {
			ui.Wrap(collectionHelp).Muted()
		}
		ui.Row().FillWidth().Gap(Space1).Items(ui.Center).Children(func() {
			if ui.Button(l.HelpLabel).Icon(icons.Info).IconOnly().Small().Ghost().Tooltip(l.HelpLabel).Clicked() {
				st.helpOpen = !st.helpOpen
			}
			ui.Spacer()
			if ui.Button(a.S.P3.EditorFind).Icon(icons.Search).IconOnly().Small().Ghost().Tooltip(a.S.P3.EditorFind).Clicked() {
				st.findState().toggleFind()
			}
			button := ui.Button(l.Snippets).Icon(icons.CodeXml).Small().Outline()
			if button.Clicked() {
				st.menuOpen = !st.menuOpen
			}
			ui.Menu(button, &st.menuOpen, func(menu *ui.MenuItems) {
				insert := func(label, snippet string, after bool) {
					if menu.Item(label).Clicked() {
						st.testsEditor = after
						items := pre
						selected := &st.preSelected
						if after {
							items, selected = test, &st.testSelected
						}
						ensureSelected(items, selected)
						if item := selectedScript(*items, *selected); item != nil {
							appendScript(&item.Source, snippet)
						}
						markDirty()
					}
				}
				menu.Label(l.PreRequest)
				insert(l.TimestampSnippetLabel, l.TimestampSnippet, false)
				menu.Separator()
				menu.Label(l.Tests)
				insert(l.StatusSnippetLabel, l.StatusSnippet, true)
				insert(l.TimeSnippetLabel, l.TimeSnippet, true)
				insert(l.VariableSnippetLabel, l.VariableSnippet, true)
			})
		})
		if st.helpOpen {
			ui.Wrap(l.Help).Muted()
		}
		items := pre
		selected := &st.preSelected
		if st.testsEditor {
			items, selected = test, &st.testSelected
		}
		ensureSelected(items, selected)
		item := selectedScript(*items, *selected)
		var source *string
		if item != nil {
			source = &item.Source
		}
		a.editorFindBar(st.findState(), source, markDirty)
		ui.Row().FillWidth().Gap(Space2).Children(func() {
			ui.Column().Width(a.scriptSidebarWidth()).Shrink(0).Gap(Space1).Children(func() {
				if a.scriptStage(l.PreRequest, !st.testsEditor, scriptListPopulated(*pre)) {
					st.testsEditor = false
					st.collapsed[st.preSelected] = false
				}
				if a.scriptStage(l.Tests, st.testsEditor, scriptListPopulated(*test)) {
					st.testsEditor = true
					st.collapsed[st.testSelected] = false
				}
				items := pre
				selected = &st.preSelected
				if st.testsEditor {
					items, selected = test, &st.testSelected
				}
				ensureSelected(items, selected)
				for i := range *items {
					item := &(*items)[i]
					id := item.ID
					if id == "" {
						item.ID = storage.NewID()
						id = item.ID
					}
					ui.Key("script-row-" + id)
					ui.Row().FillWidth().Gap(Space1).Items(ui.Center).Children(func() {
						enabled := item.Enabled
						if ui.Switch(&enabled, "").Label("").Changed() {
							item.Enabled = enabled
							markDirty()
						}
						name := scriptDisplayName(*item, l.UntitledScript)
						if ui.Button(name).Width(Space6 * 2).MinWidth(0).Shrink(0).Ghost().Ellipsis().EllipsisTooltip(true).Clicked() {
							*selected = id
							st.collapsed[id] = false
						}
					})
					if id == *selected {
						ui.Key("script-actions-" + id)
						ui.Column().FillWidth().Children(func() {
							if ui.Button(l.MoveUp).Icon(icons.ChevronUp).IconOnly().Small().Ghost().Tooltip(l.MoveUp).FillWidth().Clicked() && i > 0 {
								selectedID := item.ID
								slices.Reverse((*items)[i-1 : i+1])
								*selected = selectedID
								markDirty()
							}
							if ui.Button(l.MoveDown).Icon(icons.ChevronDown).IconOnly().Small().Ghost().Tooltip(l.MoveDown).FillWidth().Clicked() && i+1 < len(*items) {
								selectedID := item.ID
								slices.Reverse((*items)[i : i+2])
								*selected = selectedID
								markDirty()
							}
							if ui.Button(l.RemoveScript).Icon(icons.Trash2).IconOnly().Small().Ghost().Tooltip(l.RemoveScript).FillWidth().Clicked() && len(*items) > 1 {
								ui.After(func() {
									*items = append((*items)[:i], (*items)[i+1:]...)
									ensureSelected(items, selected)
									markDirty()
								})
							}
						})
					}
				}
				add := ui.Button(l.AddScript).Small().Outline().FillWidth().Height(ui.PageTheme().Metrics.ControlHeight + Space1).Dashed()
				add.Children(func() {
					ui.Icon(icons.Plus).Size(Space4, Space4).Color(ui.PageTheme().Primary)
					ui.Text(l.AddOperation).Color(ui.PageTheme().Primary)
				})
				if add.Clicked() {
					item := model.Script{ID: storage.NewID(), Name: l.UntitledScript, Enabled: true}
					*items = append(*items, item)
					*selected = item.ID
					st.collapsed[item.ID] = false
					markDirty()
				}
			})
			ui.Divider().Vertical()
			ui.Column().Grow(1).MinWidth(0).Children(func() {
				items := pre
				selected := &st.preSelected
				label := a.S.Scripts.PreRequest
				tests := false
				if st.testsEditor {
					items, selected, label, tests = test, &st.testSelected, a.S.Scripts.Tests, true
				}
				ensureSelected(items, selected)
				item := selectedScript(*items, *selected)
				if item == nil {
					return
				}
				theme := ui.PageTheme()
				card := ui.Column().FillWidth().Background(theme.Card).Border(1, theme.Border).Radius(theme.Metrics.RadiusSurface).Clip()
				card.Children(func() {
					ui.Row().FillWidth().Height(theme.Metrics.ControlHeight + Space1).PadX(Space2).Gap(Space1).Items(ui.Center).Background(theme.Muted).Children(func() {
						enabled := item.Enabled
						if ui.Switch(&enabled, "").Label("").Changed() {
							item.Enabled = enabled
							markDirty()
						}
						ui.Text(l.ScriptBadge).Color(theme.Primary).Background(a.palette.RailActive).PadX(Space1).Radius(theme.Metrics.RadiusControl).Shrink(0)
						arrow, accessible := icons.ChevronDown, l.CollapseScript
						if st.collapsed[item.ID] {
							arrow, accessible = icons.ChevronRight, l.ExpandScript
						}
						if ui.Button(accessible).Icon(arrow).IconOnly().Small().Ghost().Tooltip(accessible).Clicked() {
							st.collapsed[item.ID] = !st.collapsed[item.ID]
						}
						if ui.TextField(&item.Name, l.ScriptName, l.ScriptNamePlaceholder).Grow(1).MinWidth(0).Changed() {
							markDirty()
						}
						if ui.Button(l.EditScript).Icon(icons.Pencil).IconOnly().Small().Ghost().Tooltip(l.EditScript).Clicked() {
							st.collapsed[item.ID] = false
						}
						index := slices.IndexFunc(*items, func(candidate model.Script) bool { return candidate.ID == item.ID })
						if index > 0 && ui.Button(l.MoveUp).Icon(icons.ChevronUp).IconOnly().Small().Ghost().Tooltip(l.MoveUp).Clicked() {
							selectedID := item.ID
							slices.Reverse((*items)[index-1 : index+1])
							*selected = selectedID
							markDirty()
						}
						if index >= 0 && index+1 < len(*items) && ui.Button(l.MoveDown).Icon(icons.ChevronDown).IconOnly().Small().Ghost().Tooltip(l.MoveDown).Clicked() {
							selectedID := item.ID
							slices.Reverse((*items)[index : index+2])
							*selected = selectedID
							markDirty()
						}
						if len(*items) > 1 && ui.Button(l.RemoveScript).Icon(icons.Trash2).IconOnly().Small().Ghost().Tooltip(l.RemoveScript).Clicked() {
							ui.After(func() {
								*items = append((*items)[:index], (*items)[index+1:]...)
								ensureSelected(items, selected)
								markDirty()
							})
						}
					})
					if !st.collapsed[item.ID] {
						ui.Column().FillWidth().Pad(Space2).Gap(Space1).Children(func() {
							editor := a.scriptEditorFor(st, item.ID, tests)
							find := st.findState()
							if editor.declare(a, &item.Source, label, a.S.Scripts.ResizeEditor, a.palette, tests) {
								markDirty()
							}
							if tests {
								st.testEditor = *editor
							} else {
								st.preEditor = *editor
							}
							find.reveal(editor.editor, &editor.view)
						})
					}
				})
			})
		})
	})
	if a.shortcutIn(panel, shortcutFind) {
		st.findState().openFind()
	}
}

// scriptSidebarWidth leaves enough room for the enable switch and script name
// while preserving a usable editor when the request pane becomes compact.
func (a *App) scriptSidebarWidth() float32 {
	const (
		minWidth = Space6 * 5
		maxWidth = Space6 * 7
	)

	paneWidth := a.requestPaneWidth()
	if paneWidth <= 0 {
		return maxWidth
	}
	width := float32(int(paneWidth*0.27/Space1)) * Space1
	return min(max(width, minWidth), maxWidth)
}

func ensureScriptList(items *[]model.Script, defaultName string) {
	if len(*items) != 0 {
		return
	}
	*items = []model.Script{{ID: storage.NewID(), Name: defaultName, Enabled: true}}
}

func ensureSelected(items *[]model.Script, selected *string) {
	if len(*items) == 0 {
		*selected = ""
		return
	}
	for _, item := range *items {
		if item.ID == *selected {
			return
		}
	}
	*selected = (*items)[0].ID
}

func selectedScript(items []model.Script, id string) *model.Script {
	for i := range items {
		if items[i].ID == id {
			return &items[i]
		}
	}
	return nil
}

func scriptDisplayName(item model.Script, fallback string) string {
	if strings.TrimSpace(item.Name) != "" {
		return item.Name
	}
	return fallback
}

func scriptListPopulated(items []model.Script) bool {
	for _, item := range items {
		if strings.TrimSpace(item.Source) != "" {
			return true
		}
	}
	return false
}

func (a *App) scriptEditorFor(st *scriptEditorsState, id string, tests bool) *scriptCodeEditor {
	editors := st.preEditors
	selected := &st.preSelected
	active := &st.preEditor
	if tests {
		editors, selected, active = st.testEditors, &st.testSelected, &st.testEditor
	}
	if *selected != id {
		if *selected != "" {
			if old := editors[*selected]; old != nil {
				copy := *old
				editors[*selected] = &copy
			}
		}
		if saved := editors[id]; saved != nil {
			*active = *saved
		} else {
			*active = scriptCodeEditor{}
		}
		*selected = id
	}
	if editors[id] != active {
		editors[id] = active
	}
	return active
}

func (st *scriptEditorsState) findState() *EditorEnhanceState {
	if st.testsEditor {
		return &st.testFind
	}
	return &st.preFind
}

func (a *App) scriptStage(label string, active, populated bool) bool {
	theme := ui.PageTheme()
	row := ui.ButtonBase(label).FillWidth().Height(theme.Metrics.ControlHeight).PadX(Space2).Gap(Space2).
		Radius(theme.Metrics.RadiusControl).Hover(ui.Look{}.Background(theme.Hover)).Focus(ui.Look{}.Ring(2, theme.Ring))
	fg := theme.MutedForeground
	if active {
		row.Background(a.palette.RailActive)
		fg = theme.Primary
	}
	row.Children(func() {
		title := ui.Text(label).Color(fg).Shrink(0)
		if active {
			title.Bold()
		}
		ui.Spacer()
		if populated {
			statusDot(theme.Primary)
		} else {
			ui.Slot().Width(Space2)
		}
	})
	return row.Clicked()
}

func appendScript(dst *string, source string) {
	if *dst != "" && !strings.HasSuffix(*dst, "\n") {
		*dst += "\n"
	}
	*dst += source + "\n"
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
