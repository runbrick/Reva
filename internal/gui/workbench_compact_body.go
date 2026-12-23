package gui

import (
	"fmt"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/jsonc"
	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type requestBodyMenu struct {
	open                       bool
	focus                      gfx.ID
	pills                      [6]gfx.ID
	mode                       model.BodyMode
	label, accessible, pattern string
}

func (a *App) requestBodyModesWidth() float32 {
	width := 2*Space1 + 2 + Space1*float32(len(model.BodyModes)-1)
	for _, mode := range model.BodyModes {
		width += workbenchTextWidth(a.requestBodyModeLabel(mode), ui.PageTheme().Metrics.FontSizeS) + 2*Space2 + 2
	}
	return width
}

func setRequestBodyMode(t *Tab, mode model.BodyMode) {
	t.Request.Body.Mode = mode
	t.Dirty = true
	if mode != model.BodyJSON && t.Request.Body.ContentType == graphQLBodyTag {
		t.Request.Body.ContentType = ""
	}
}

func (a *App) requestBodyModes(t *Tab, s *requestTabState) {
	b, m, theme := &t.Request.Body, &s.bodyMenu, ui.PageTheme()
	m.open = false
	ui.Row().FillWidth().Pad(Space1).Gap(Space1).Background(a.palette.InputBg).Border(1, theme.Border).
		Radius(theme.Metrics.RadiusControl).FocusGroup(ui.FocusHorizontal).Children(func() {
		for i, mode := range model.BodyModes {
			label := a.requestBodyModeLabel(mode)
			ui.Key(string(mode))
			pill := ui.RadioBase(&b.Mode, mode, label).Shrink(0).PadX(Space2).
				Width(workbenchTextWidth(label, theme.Metrics.FontSizeS) + 2*Space2 + 2).
				Height(theme.Metrics.ControlHeight - 6).Radius(theme.Metrics.RadiusControl - 2).
				Hover(ui.Look{}.Background(theme.Hover)).Focus(ui.Look{}.Ring(2, theme.Ring))
			m.pills[i] = pill.N().ID
			if pill.Changed() {
				setRequestBodyMode(t, b.Mode)
			}
			if b.Mode == mode && !m.focus.IsZero() && ui.Canvas().Focused() == m.focus {
				pill.RequestFocus()
			}
			fg := theme.MutedForeground
			if b.Mode == mode {
				fg = theme.Foreground
				pill.Background(theme.Card).Border(1, theme.Border)
			}
			pill.Children(func() {
				lbl := ui.Text(label).Color(fg).FontSize(theme.Metrics.FontSizeS)
				if b.Mode == mode {
					lbl.Bold()
				}
			})
		}
	})
}

func bodyPickerWidth(label string) float32 {
	return workbenchTextWidth(label, ui.PageTheme().Metrics.FontSizeS) + Space4*2 + Space2
}

func (a *App) requestBodyPicker(t *Tab, s *requestTabState, width float32, fold string) {
	m, theme := &s.bodyMenu, ui.PageTheme()
	mode := t.Request.Body.Mode
	label := a.requestBodyModeLabel(mode)
	if pattern := a.S.Compact().BodyType; m.mode != mode || m.label != label || m.pattern != pattern {
		m.mode, m.label, m.pattern = mode, label, pattern
		m.accessible = fmt.Sprintf(pattern, label)
	}
	ui.Key("body-type")
	previous := m.focus
	button := ui.ButtonBase(m.accessible).Width(min(bodyPickerWidth(label), width)).
		Height(theme.Metrics.ControlHeight-Space1).Shrink(0).PadX(Space2).Gap(Space1).
		Radius(theme.Metrics.RadiusControl).Background(theme.Card).Border(1, theme.Border).
		Hover(ui.Look{}.Background(theme.Hover)).Focus(ui.Look{}.Ring(2, theme.Ring)).Tooltip(m.accessible)
	m.focus = button.N().ID
	if !previous.IsZero() && previous != m.focus && previous == ui.Canvas().Focused() {
		button.RequestFocus()
	}
	for _, id := range m.pills {
		if !id.IsZero() && id == ui.Canvas().Focused() {
			button.RequestFocus()
			break
		}
	}
	button.Children(func() {
		ui.Text(label).FontSize(theme.Metrics.FontSizeS).Bold().MinWidth(0).Ellipsis()
		ui.Icon(icons.ChevronDown).Size(Space4, Space4).Shrink(0).Color(theme.MutedForeground)
	})
	if button.Clicked() {
		m.open = !m.open
	}
	ui.Menu(button, &m.open, func(menu *ui.MenuItems) {
		for _, candidate := range model.BodyModes {
			if menu.Item(a.requestBodyModeLabel(candidate)).Checked(candidate == mode).Clicked() && candidate != mode {
				ui.After(func() { setRequestBodyMode(t, candidate) })
			}
		}
		if fold != "" {
			menu.Separator()
			if menu.Item(fold).Clicked() {
				s.editorEnhance.Folded = !s.editorEnhance.Folded
			}
		}
	})
}

func (a *App) requestJSONToolbar(t *Tab, s *requestTabState, width float32, compact bool) {
	state, source := &s.editorEnhance, &t.Request.Body.Text
	formatJSON := func() {
		if result, err := jsonc.Indent(*source); err != nil {
			a.Toast(a.S.Request.InvalidJSON, err.Error(), ui.ToastError)
		} else if result != *source {
			*source, t.Dirty = result, true
		}
	}
	onChange := func() { t.Dirty = true }
	theme, l := ui.PageTheme(), a.S.P3
	foldLabel, foldIcon := l.EditorFoldAll, icons.ChevronsDownUp
	if state.Folded {
		foldLabel, foldIcon = l.EditorUnfoldAll, icons.ChevronsUpDown
	}
	formatLabel := a.S.Request.Format
	chipWidth := func(label string) float32 {
		// Match editorActionChip's icon, padding and gap.
		return workbenchTextWidth(label, theme.Metrics.FontSizeS) + 13 + 2*Space2 + Space1
	}
	pickerWidth := float32(0)
	if compact {
		pickerWidth = bodyPickerWidth("JSON")
	}
	available := width - pickerWidth - 2*Space2 - 3*Space1
	compactActions := chipWidth(formatLabel)+chipWidth(l.EditorFind) > available
	foldFits := chipWidth(formatLabel)+chipWidth(l.EditorFind)+max(chipWidth(l.EditorFoldAll), chipWidth(l.EditorUnfoldAll))+Space1 <= available
	foldDirect := !compact || foldFits
	compactActions = compactActions || (!compact && !foldFits)
	foldMenuLabel := foldLabel
	if foldDirect {
		foldMenuLabel = ""
	}
	ui.Row().FillWidth().Height(theme.Metrics.ControlHeight).PadX(Space2).Gap(Space1).Items(ui.Center).
		Background(a.palette.Subtle).Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Children(func() {
		if compact {
			a.requestBodyPicker(t, s, pickerWidth, foldMenuLabel)
		}
		ui.Spacer().MinWidth(0)
		action := func(label string, icon gfx.Icon, active bool) bool {
			if compactActions {
				return ui.Button(label).Icon(icon).IconOnly().Small().Ghost().Tooltip(label).Clicked()
			}
			return a.editorActionChip(label, icon, active).Clicked()
		}
		ui.Key("format")
		if action(formatLabel, icons.Braces, false) {
			formatJSON()
		}
		if foldDirect {
			ui.Key("fold")
			if action(foldLabel, foldIcon, state.Folded) {
				state.Folded = !state.Folded
			}
		}
		ui.Key("find")
		if action(l.EditorFind, icons.Search, state.FindOpen) {
			state.FindOpen = !state.FindOpen
		}
	})
	if !state.FindOpen {
		return
	}
	matches := CountEditorMatches(*source, state.FindQuery, state.CaseSensitive)
	ui.Column().FillWidth().Gap(Space1+2).Pad(Space2).
		Background(a.palette.Subtle).Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Children(func() {
		ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
			ui.TextField(&state.FindQuery, l.EditorFind, l.EditorFind).Height(28).Grow(1).MinWidth(0)
			ui.TextField(&state.ReplaceText, l.EditorReplace, l.EditorReplace).Height(28).Grow(1).MinWidth(0)
		})
		actions := ui.Flow().FillWidth().Gap(Space2).Items(ui.Center)
		actions.Children(func() {
			ui.Checkbox(&state.CaseSensitive, l.EditorCase)
			ui.Text(fmt.Sprintf("%s: %d", l.EditorMatches, matches)).FontSize(theme.Metrics.FontSizeS).Muted().Shrink(0)
			if ui.Button(l.EditorReplaceOne).Small().Outline().Shrink(0).Disabled(matches == 0).Clicked() {
				ui.After(func() {
					next, n := ReplaceEditorMatches(*source, state.FindQuery, state.ReplaceText, state.CaseSensitive, false)
					if n > 0 {
						*source = next
						onChange()
					}
				})
			}
			if ui.Button(l.EditorReplaceAll).Small().Outline().Shrink(0).Disabled(matches == 0).Clicked() {
				ui.After(func() {
					next, n := ReplaceEditorMatches(*source, state.FindQuery, state.ReplaceText, state.CaseSensitive, true)
					if n > 0 {
						*source = next
						onChange()
					}
				})
			}
		})
	})
}
