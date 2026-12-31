package gui

import (
	"slices"
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

// Only the focused editor owns the suggestions. Keep offsets in bytes until
// applying the edit, where Viva's selection uses runes.
type variableCompletion struct {
	id                gfx.ID
	doc               *text.Editor
	value             string
	start, caret, end int
	names             []string
	selected          int
	dismissed         bool
}

func variablePrefix(value string, caret int) (start, end int, prefix string, ok bool) {
	start = strings.LastIndex(value[:caret], "{{")
	if start < 0 {
		return
	}
	partial := value[start+2 : caret]
	if strings.ContainsAny(partial, "{}\r\n") {
		return
	}
	end = caret
	tail := value[caret:]
	if i := strings.IndexAny(tail, "{}\r\n"); i >= 0 && strings.HasPrefix(tail[i:], "}}") && !strings.ContainsAny(tail[:i], "\"'/,?:&") {
		end += i + 2
	} else if strings.HasPrefix(tail, "}") {
		end++
	}
	return start, end, strings.TrimSpace(partial), true
}

func (s *variableCompletion) accept() {
	s.doc.SetSelection(text.Range{Start: s.doc.RuneIndex(s.start), End: s.doc.RuneIndex(s.end)})
	s.doc.Paste("{{" + s.names[s.selected] + "}}")
	s.names = s.names[:0]
}

func (s *variableCompletion) newline(doc *text.Editor, event app.TextEvent) bool {
	if s.doc != doc || s.dismissed || len(s.names) == 0 || event.Kind != app.TextCommandEvent || event.Command != app.TextInsertNewline {
		return false
	}
	s.accept()
	return true
}

func (s *variableCompletion) key(e gfx.KeyEvent) gfx.EventResult {
	if e.Release || e.Modifiers != 0 || e.Target != s.id || len(s.names) == 0 || s.dismissed {
		return gfx.EventResult{}
	}
	switch e.Key {
	case gfx.KeyDown:
		s.selected = (s.selected + 1) % len(s.names)
	case gfx.KeyUp:
		s.selected = (s.selected + len(s.names) - 1) % len(s.names)
	case gfx.KeyEnter, gfx.KeyTab:
		s.accept()
	case gfx.KeyEscape:
		s.dismissed = true
	default:
		return gfx.EventResult{}
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}

// suggestVariables offers names while the user edits a placeholder. Only placing
// the caret in one does not, so it cannot cover the variable's card. The list
// hangs below caret when the editor reports one, otherwise below box.
func (a *App) suggestVariables(box ui.Box, doc *text.Editor, caretRect ...gfx.Rect) bool {
	id := box.N().ID
	if a.request.completion.id == id && ui.Canvas().Focused() != id {
		a.request.completion = variableCompletion{}
	}
	if id.IsZero() || doc == nil || ui.Canvas().Focused() != id {
		return false
	}
	s := &a.request.completion
	value := doc.String()
	caret := doc.ByteOffset(doc.Caret())
	sel := doc.Selection()
	if _, composing := doc.Composition(); composing || sel.Start != sel.End {
		// Keep the text seen, so replacing a selection still counts as an edit.
		*s = variableCompletion{id: id, doc: doc, value: value, caret: -1}
		return false
	}
	if s.id != id || s.doc != doc || s.value != value || s.caret != caret {
		edited := s.id == id && s.doc == doc && s.value != value
		*s = variableCompletion{id: id, doc: doc, value: value, caret: caret, names: s.names[:0]}
		start, end, prefix, ok := variablePrefix(value, caret)
		if !ok || !edited {
			return false
		}
		// The caret rectangle is from the last paint; place the list again.
		ui.Canvas().RequestFrame()
		s.start, s.end = start, end
		prefix = strings.ToLower(prefix)
		for _, kv := range a.VarsFor(a.Active()) {
			if !kv.Disabled && kv.Key != "" && strings.HasPrefix(strings.ToLower(kv.Key), prefix) {
				s.names = append(s.names, kv.Key)
			}
		}
		slices.Sort(s.names)
		s.names = slices.Compact(s.names)
	}
	if s.dismissed || len(s.names) == 0 {
		return false
	}
	theme := ui.PageTheme()
	const visible = 6
	first := max(0, s.selected-visible+1)
	popup := ui.CurrentFrame().Popup()
	if len(caretRect) > 0 && caretRect[0].Height > 0 {
		popup.Below(caretRect[0], Space1, ui.Start)
	} else {
		popup.BelowBox(box, Space1, ui.Start)
	}
	popup.Width(Space6*15).Pad(Space1).
		Within(ui.PageBounds().Inset(gfx.All(Space2))).Background(theme.Popover).Border(1, theme.Border).Radius(theme.Metrics.RadiusControl)
	popup.Children(func() {
		for i := first; i < min(first+visible, len(s.names)); i++ {
			label := "{{" + s.names[i] + "}}"
			ui.KeyInt(i)
			row := ui.Row().FillWidth().Height(theme.Metrics.ControlHeight).PadX(Space2).Items(ui.Center).
				Radius(theme.Metrics.RadiusControl).Hover(ui.Look{}.Background(theme.Hover))
			row.HitWith(keyID(label), label, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
			fg := theme.PopoverForeground
			if i == s.selected {
				row.Background(a.palette.RailActive)
				fg = theme.Primary
			}
			info := a.resolveVarInfo(a.Active(), s.names[i])
			row.Gap(Space2).Children(func() {
				ui.Text(label).Mono().Color(fg).Shrink(0).MaxWidth(Space6 * 8).Ellipsis()
				// One line, so multi-line values do not break the row.
				ui.Text(strings.Join(strings.Fields(info.Value), " ")).Mono().FontSize(theme.Metrics.FontSizeS).
					Muted().Grow(1).MinWidth(0).Ellipsis()
			})
			if row.Clicked() {
				s.selected = i
				s.accept()
				ui.Canvas().RequestFocus(id)
				ui.Canvas().RequestFrame()
				break
			}
		}
	})
	return len(s.names) > 0
}

func variableField[T ui.TextValue](a *App, value T, label, hint string) ui.Box {
	box := ui.TextField(value, label, hint)
	if id := box.N().ID; id == ui.Canvas().Focused() {
		input := ui.CurrentPage().TextInput(app.TextInputContext{ID: id})
		if input != nil && a.suggestVariables(box, input.Editor) {
			box.OnKey(a.request.completion.key)
		}
	}
	return box
}

// TextArea reserves Enter for newlines and has no TextField.OnKey.
// Offer a focused shortcut alongside pointer selection.
func variableArea[T ui.TextValue](a *App, value T, label, hint string) ui.Box {
	box := ui.TextArea(value, label, hint)
	if id := box.N().ID; id == ui.Canvas().Focused() {
		input := ui.CurrentPage().TextInput(app.TextInputContext{ID: id})
		if input != nil && a.suggestVariables(box, input.Editor) && box.Shortcut(ui.Primary, "j") {
			a.request.completion.accept()
			ui.Canvas().RequestFrame()
		}
	}
	return box
}
