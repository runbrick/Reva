package gui

import (
	"unicode"
	"unicode/utf8"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
)

type codeDragMode uint8

const (
	codeDragNone codeDragMode = iota
	codeDragChar
	codeDragWord
	codeDragLine
)

// codePointerSelection implements click, double-click word selection,
// triple-click line selection, and drag-extending for Viva CodeEditor controls.
type codePointerSelection struct {
	mode   codeDragMode
	anchor text.Range
}

func (s *codePointerSelection) handle(event gfx.PointerEvent, editor *text.Editor, view *components.CodeEditor, value string) gfx.EventResult {
	switch event.Kind {
	case gfx.PointerUp:
		s.mode = codeDragNone
		return gfx.EventResult{}
	case gfx.PointerDown:
		if event.Button != gfx.PointerButtonPrimary {
			return gfx.EventResult{}
		}
		offset, ok := view.OffsetAt(gfx.Point{X: event.X, Y: event.Y})
		if !ok {
			return gfx.EventResult{}
		}
		switch {
		case event.ClickCount >= 3:
			startByte, endByte := text.LineSpan(value, offset)
			r := text.Range{Start: editor.RuneIndex(startByte), End: editor.RuneIndex(endByte)}
			editor.SetSelection(r)
			s.mode = codeDragLine
			s.anchor = r
		case event.ClickCount == 2:
			startByte, endByte := codeWordSpan(value, offset)
			r := text.Range{Start: editor.RuneIndex(startByte), End: editor.RuneIndex(endByte)}
			editor.SetSelection(r)
			s.mode = codeDragWord
			s.anchor = r
		default:
			editor.MoveTo(editor.RuneIndex(offset), event.Modifiers&gfx.ModifierShift != 0)
			s.mode = codeDragChar
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	case gfx.PointerMove:
		if s.mode == codeDragNone {
			return gfx.EventResult{}
		}
		offset, ok := view.OffsetAt(gfx.Point{X: event.X, Y: event.Y})
		if !ok {
			return gfx.EventResult{}
		}
		switch s.mode {
		case codeDragChar:
			editor.MoveTo(editor.RuneIndex(offset), true)
		case codeDragWord:
			startByte, endByte := codeWordSpan(value, offset)
			cur := text.Range{Start: editor.RuneIndex(startByte), End: editor.RuneIndex(endByte)}
			editor.SetSelection(combineCodeDragRanges(s.anchor, cur))
		case codeDragLine:
			startByte, endByte := text.LineSpan(value, offset)
			cur := text.Range{Start: editor.RuneIndex(startByte), End: editor.RuneIndex(endByte)}
			editor.SetSelection(combineCodeDragRanges(s.anchor, cur))
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	default:
		return gfx.EventResult{}
	}
}

func combineCodeDragRanges(anchor, current text.Range) text.Range {
	if current.Start < anchor.Start {
		return text.Range{Start: anchor.End, End: current.Start}
	}
	return text.Range{Start: anchor.Start, End: current.End}
}

// codeWordSpan returns the byte range of the identifier, horizontal whitespace,
// or punctuation run around offset without ever crossing line breaks.
// Identifiers include Unicode letters, digits, '_' and '$'.
func codeWordSpan(value string, offset int) (start, end int) {
	if len(value) == 0 {
		return 0, 0
	}
	offset = max(0, min(offset, len(value)))
	if offset == len(value) {
		r, size := utf8.DecodeLastRuneInString(value)
		if r == '\n' || r == '\r' {
			return len(value), len(value)
		}
		offset = len(value) - size
	}
	for offset > 0 && !utf8.RuneStart(value[offset]) {
		offset--
	}
	r, size := utf8.DecodeRuneInString(value[offset:])
	if r == '\n' || r == '\r' {
		if offset == 0 {
			return offset, offset
		}
		prev, prevSize := utf8.DecodeLastRuneInString(value[:offset])
		if prev == '\n' || prev == '\r' {
			return offset, offset
		}
		offset -= prevSize
		r, size = prev, prevSize
	}
	kind := codeWordClass(r)
	if kind < 0 {
		return offset, offset
	}
	start, end = offset, offset+size
	for start > 0 {
		prev, prevSize := utf8.DecodeLastRuneInString(value[:start])
		if codeWordClass(prev) != kind {
			break
		}
		start -= prevSize
	}
	for end < len(value) {
		next, nextSize := utf8.DecodeRuneInString(value[end:])
		if codeWordClass(next) != kind {
			break
		}
		end += nextSize
	}
	return start, end
}

func codeWordClass(r rune) int {
	if r == '\n' || r == '\r' {
		return -1
	}
	if r == ' ' || r == '\t' {
		return 0
	}
	if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '$' {
		return 1
	}
	return 2
}
