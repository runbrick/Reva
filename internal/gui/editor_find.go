package gui

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

type editorPattern struct {
	query                   string
	sensitive, whole, regex bool
}

type editorSearch struct {
	wholeWord, regex        bool
	pattern                 editorPattern
	source                  string
	matches                 []text.Span
	current                 int
	count                   string
	invalid, pending, focus bool
	key                     func(gfx.KeyEvent) gfx.EventResult
}

func wordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r)
}

func (p editorPattern) find(src string) ([]text.Span, bool) {
	if p.query == "" {
		return nil, false
	}
	expr := p.query
	if !p.regex {
		expr = regexp.QuoteMeta(expr)
	}
	if !p.sensitive {
		expr = "(?i)" + expr
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return nil, true
	}
	var matches []text.Span
	for _, loc := range re.FindAllStringIndex(src, -1) {
		start, end := loc[0], loc[1]
		if p.whole {
			left, _ := utf8.DecodeLastRuneInString(src[:start])
			right, _ := utf8.DecodeRuneInString(src[end:])
			if wordRune(left) || wordRune(right) {
				continue
			}
		}
		matches = append(matches, text.Span{Start: start, End: end})
	}
	return matches, false
}

// CountEditorMatches counts non-overlapping literal matches.
func CountEditorMatches(src, query string, caseSensitive bool) int {
	matches, _ := (editorPattern{query: query, sensitive: caseSensitive}).find(src)
	return len(matches)
}

// ReplaceEditorMatches replaces the first or all literal matches.
func ReplaceEditorMatches(src, query, replacement string, caseSensitive, all bool) (string, int) {
	matches, _ := (editorPattern{query: query, sensitive: caseSensitive}).find(src)
	if !all && len(matches) > 1 {
		matches = matches[:1]
	}
	return replaceSpans(src, replacement, matches), len(matches)
}

// Use the same byte offsets as navigation. Replacement text is literal, including dollar signs.
func replaceSpans(src, replacement string, matches []text.Span) string {
	if len(matches) == 0 {
		return src
	}
	var out strings.Builder
	from := 0
	for _, m := range matches {
		out.WriteString(src[from:m.Start])
		out.WriteString(replacement)
		from = m.End
	}
	out.WriteString(src[from:])
	return out.String()
}

func (s *EditorEnhanceState) openFind() {
	s.FindOpen, s.focus = true, true
	s.pending = len(s.matches) > 0
}

func (s *EditorEnhanceState) toggleFind() {
	if s.FindOpen {
		s.FindOpen = false
	} else {
		s.openFind()
	}
}

func (s *EditorEnhanceState) update(src string) {
	p := editorPattern{s.FindQuery, s.CaseSensitive, s.wholeWord, s.regex}
	if s.count != "" && s.source == src && s.pattern == p {
		return
	}
	changed := s.pattern != p
	s.pattern, s.source = p, src
	s.matches, s.invalid = p.find(src)
	s.current = 0
	// Typing in the document must not move its caret back to the first hit.
	s.pending = changed
	s.updateCount()
}

func (s *EditorEnhanceState) updateCount() {
	if len(s.matches) == 0 {
		s.count = "0/0"
		return
	}
	s.count = fmt.Sprintf("%d/%d", s.current+1, len(s.matches))
}

func (s *EditorEnhanceState) step(delta int) {
	if n := len(s.matches); n > 0 {
		s.current = (s.current + delta + n) % n
		s.pending = true
		s.updateCount()
	}
}

func (s *EditorEnhanceState) reveal(doc *text.Editor, view *components.CodeEditor) {
	if !s.FindOpen || !s.pending || doc == nil || doc.String() != s.source {
		return
	}
	s.pending = false
	if len(s.matches) == 0 {
		doc.MoveTo(doc.Caret(), false)
		return
	}
	m := s.matches[s.current]
	doc.SetSelection(text.Range{Start: doc.RuneIndex(m.Start), End: doc.RuneIndex(m.End)})
	if view != nil {
		view.Reveal(m.Start)
	}
}

func (s *EditorEnhanceState) replace(src *string, all bool, changed func()) {
	s.update(*src)
	if len(s.matches) == 0 {
		return
	}
	spans := s.matches
	if !all {
		spans = spans[s.current : s.current+1]
	}
	next := replaceSpans(*src, s.ReplaceText, spans)
	if next != *src {
		*src = next
		changed()
	}
	s.update(next)
	s.current = 0
	if !all {
		after := spans[0].Start + len(s.ReplaceText)
		if spans[0].Start == spans[0].End && s.ReplaceText == "" {
			after++
		}
		for i, m := range s.matches {
			if m.Start >= after {
				s.current = i
				break
			}
		}
	}
	s.step(0)
}

func (s *EditorEnhanceState) onKey(event gfx.KeyEvent) gfx.EventResult {
	cmd, _ := components.FindBarCommandForKey(event, true)
	switch cmd {
	case components.FindBarNext:
		s.step(1)
	case components.FindBarPrevious:
		s.step(-1)
	case components.FindBarCloseCommand:
		s.FindOpen = false
	default:
		return gfx.EventResult{}
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (a *App) editorFindBar(s *EditorEnhanceState, src *string, changed func()) {
	if !s.FindOpen {
		return
	}
	if s.key == nil {
		s.key = s.onKey
	}
	theme, l := ui.PageTheme(), a.S.P3
	ui.Column().FillWidth().Gap(Space1).Pad(Space2).
		Background(a.palette.Subtle).Border(1, a.palette.BorderSubtle).Radius(theme.Metrics.RadiusControl).Children(func() {
		ui.Row().FillWidth().Gap(Space1).Items(ui.Center).Children(func() {
			field := ui.TextField(&s.FindQuery, l.EditorQuery, l.EditorFind).Height(28).Grow(1).MinWidth(0).OnKey(s.key)
			if s.focus {
				field.RequestFocus()
				s.focus = false
			}
			s.update(*src)
			if s.invalid {
				ui.Text(l.EditorInvalidRegex).FontSize(theme.Metrics.FontSizeS).Color(theme.Danger)
			} else {
				ui.Text(s.count).FontSize(theme.Metrics.FontSizeS).Muted().Shrink(0)
			}
			if ui.Button(l.EditorPrevious).Icon(icons.ChevronUp).IconOnly().Ghost().Size(28, 28).Tooltip(l.EditorPrevious).Disabled(len(s.matches) == 0).Clicked() {
				s.step(-1)
			}
			if ui.Button(l.EditorNext).Icon(icons.ChevronDown).IconOnly().Ghost().Size(28, 28).Tooltip(l.EditorNext).Disabled(len(s.matches) == 0).Clicked() {
				s.step(1)
			}
			if ui.Button(a.S.Response.CloseSearch).Icon(icons.X).IconOnly().Ghost().Size(28, 28).Tooltip(a.S.Response.CloseSearch).Clicked() {
				s.FindOpen = false
			}
		})
		ui.Flow().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
			ui.Checkbox(&s.CaseSensitive, l.EditorCase)
			ui.Checkbox(&s.wholeWord, l.EditorWholeWord)
			ui.Checkbox(&s.regex, l.EditorRegex)
		})
		s.update(*src)
		ui.Row().FillWidth().Gap(Space1).Items(ui.Center).Children(func() {
			ui.TextField(&s.ReplaceText, l.EditorReplace, l.EditorReplace).Height(28).Grow(1).MinWidth(0).OnKey(s.key)
			if ui.Button(l.EditorReplaceOne).Small().Outline().Shrink(0).Disabled(len(s.matches) == 0).Clicked() {
				s.replace(src, false, changed)
			}
			if ui.Button(l.EditorReplaceAll).Small().Outline().Shrink(0).Disabled(len(s.matches) == 0).Clicked() {
				s.replace(src, true, changed)
			}
		})
	})
	if s.pending && len(s.matches) > 0 {
		s.Folded = false
	}
}
