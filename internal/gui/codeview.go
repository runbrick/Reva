package gui

import (
	"fmt"
	"sort"

	"github.com/runbrick/reva/internal/format"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

const (
	codeViewPadY    float32 = 8
	codeViewBarSize float32 = 12
)

type codeFoldEntry struct {
	fold   format.JSONFold
	endCol int
}

type visibleFoldHit struct {
	id    gfx.ID
	index int
}

// responseCodeView only connects the response's immutable text and cached tokens
// to Viva's virtualized editor. Geometry, scrolling, wrapping and visible-line
// painting remain in components.CodeEditor.
type responseCodeView struct {
	view           components.CodeEditor
	editor         *text.Editor
	input          ui.Handlers
	snapshot       components.CodeEditorSnapshot
	tokens         [][]format.Token
	folds          []codeFoldEntry
	collapsed      []bool
	collapsedCount int
	collapseLabels []string
	expandLabels   []string
	collapseFmt    string
	expandFmt      string
	visibleFolds   []visibleFoldHit
	links          []codeLink
	linkLabels     []string
	linkFmt        string
	linkHint       string
	linksReady     bool
	linksJSON      bool
	linksXML       bool
	visibleLinks   []visibleLinkHit
	hasPendingLink bool
	pendingLink    int
	pendingLinkX   float32
	pendingLinkY   float32
	onOpenLink     func(string)
	palette        Palette
	paint          func(*ui.DrawContext)
	selection      codePointerSelection
}

func (v *responseCodeView) set(value string, tokens [][]format.Token) {
	v.setWithOptions(value, tokens, nil, false, false)
}

func (v *responseCodeView) setWithFolds(value string, tokens [][]format.Token, folds []format.JSONFold) {
	v.setWithOptions(value, tokens, folds, len(folds) > 0, false)
}

func (v *responseCodeView) setWithOptions(value string, tokens [][]format.Token, folds []format.JSONFold, isJSON, isXML bool) {
	sameValue := v.editor != nil && v.snapshot.Value == value
	sameLinks := v.linksReady == (v.onOpenLink != nil) && v.linksJSON == isJSON && v.linksXML == isXML
	if sameValue && len(v.folds) == len(folds) && sameLinks {
		return
	}
	if !sameValue {
		v.editor = text.NewEditor(value)
		v.editor.MoveTo(0, false)
		v.tokens = tokens
		v.view = components.CodeEditor{}
		if v.paint == nil {
			v.paint = v.draw
			v.input.Key = v.key
			v.input.Pointer = v.pointer
			v.input.Scroll = v.view.Scroll
			v.snapshot.HighlightLine = v.highlight
		}
		v.snapshot.Value = value
		v.snapshot.ReadOnly = true
		v.snapshot.LineNumbers = true
		v.snapshot.ShowIndentGuides = true
	}
	if !sameValue || len(v.folds) != len(folds) {
		v.installFolds(value, folds)
	}
	if !sameValue || !sameLinks {
		v.linksReady = v.onOpenLink != nil
		v.linksJSON = isJSON
		v.linksXML = isXML
		v.installLinks(value, isJSON, isXML)
	}
}

func (v *responseCodeView) installFolds(value string, folds []format.JSONFold) {
	v.collapsedCount = 0
	v.snapshot.FoldedLines = v.snapshot.FoldedLines[:0]
	v.visibleFolds = v.visibleFolds[:0]
	if len(folds) == 0 {
		v.folds = nil
		v.collapsed = nil
		v.collapseLabels = nil
		v.expandLabels = nil
		return
	}
	v.folds = make([]codeFoldEntry, len(folds))
	for i, fold := range folds {
		v.folds[i] = codeFoldEntry{
			fold:   fold,
			endCol: codeLineCells(value[fold.LineStart:fold.LineEnd]),
		}
	}
	v.collapsed = make([]bool, len(folds))
	v.collapseLabels = make([]string, len(folds))
	v.expandLabels = make([]string, len(folds))
}

func (v *responseCodeView) setFoldLabels(collapseFmt, expandFmt string) {
	if v.collapseFmt == collapseFmt && v.expandFmt == expandFmt {
		return
	}
	v.collapseFmt, v.expandFmt = collapseFmt, expandFmt
	clear(v.collapseLabels)
	clear(v.expandLabels)
}

func (v *responseCodeView) hasFolds() bool {
	return len(v.folds) > 0
}

func (v *responseCodeView) anyCollapsed() bool {
	return v.collapsedCount > 0
}

func (v *responseCodeView) allCollapsed() bool {
	return len(v.folds) > 0 && v.collapsedCount == len(v.folds)
}

func (v *responseCodeView) toggleFold(index int) {
	if index < 0 || index >= len(v.folds) {
		return
	}
	collapsing := !v.collapsed[index]
	v.collapsed[index] = collapsing
	if collapsing {
		v.collapsedCount++
		if v.editor != nil {
			fold := v.folds[index].fold
			caret := v.editor.ByteOffset(v.editor.Caret())
			if caret > fold.LineEnd && caret <= fold.CloseEnd {
				v.editor.MoveTo(v.editor.RuneIndex(fold.OpenOffset), false)
			}
		}
	} else {
		v.collapsedCount--
	}
	v.rebuildFoldedLines()
}

func (v *responseCodeView) collapseAll() {
	if len(v.folds) == 0 || v.collapsedCount == len(v.folds) {
		return
	}
	for i := range v.collapsed {
		v.collapsed[i] = true
	}
	v.collapsedCount = len(v.folds)
	v.rebuildFoldedLines()
	if v.editor != nil {
		v.editor.MoveTo(0, false)
	}
}

func (v *responseCodeView) expandAll() {
	if v.collapsedCount == 0 {
		return
	}
	clear(v.collapsed)
	v.collapsedCount = 0
	v.snapshot.FoldedLines = v.snapshot.FoldedLines[:0]
}

func (v *responseCodeView) unfoldOffset(offset int) bool {
	if v.collapsedCount == 0 {
		return false
	}
	changed := false
	for i := range v.folds {
		if !v.collapsed[i] {
			continue
		}
		fold := v.folds[i].fold
		if offset > fold.LineEnd && offset <= fold.CloseEnd {
			v.collapsed[i] = false
			v.collapsedCount--
			changed = true
		}
	}
	if changed {
		v.rebuildFoldedLines()
	}
	return changed
}

func (v *responseCodeView) rebuildFoldedLines() {
	ranges := v.snapshot.FoldedLines[:0]
	hiddenUntil := -1
	for i, entry := range v.folds {
		if entry.fold.Header <= hiddenUntil || !v.collapsed[i] {
			continue
		}
		ranges = append(ranges, components.CodeEditorFoldRange{
			Header:   entry.fold.Header,
			LastLine: entry.fold.LastLine,
		})
		hiddenUntil = entry.fold.LastLine
	}
	v.snapshot.FoldedLines = ranges
}

func (v *responseCodeView) foldLabel(index int, collapsed bool) string {
	lineNo := v.folds[index].fold.Header + 1
	if collapsed {
		if v.expandLabels[index] == "" {
			pattern := v.expandFmt
			if pattern == "" {
				pattern = "Expand line %d"
			}
			v.expandLabels[index] = fmt.Sprintf(pattern, lineNo)
		}
		return v.expandLabels[index]
	}
	if v.collapseLabels[index] == "" {
		pattern := v.collapseFmt
		if pattern == "" {
			pattern = "Collapse line %d"
		}
		v.collapseLabels[index] = fmt.Sprintf(pattern, lineNo)
	}
	return v.collapseLabels[index]
}

func (v *responseCodeView) declare(c ui.C, label string, palette Palette, wrap bool, marks []text.Span) {
	v.palette = palette
	v.snapshot.Wrap = wrap
	// Viva's Marks use fixed yellow colors. SelectionRanges uses the theme's
	// Selection instead, keeping search highlights correct in both themes.
	v.snapshot.SelectionRanges = marks
	b := ui.Control(c, label, &v.input).FillWidth().Grow(1).MinHeight(Space6 * 3)
	// These identities are allocated by the page, and routed back to this control.
	v.snapshot.ScrollbarID = v.input.Parts().At(0)
	v.snapshot.HorizontalScrollbarID = v.input.Parts().At(1)
	b.Draw(v.paint)
}

func (v *responseCodeView) draw(d *ui.DrawContext) {
	selection := v.editor.Selection()
	v.snapshot.SelectionStart = v.editor.ByteOffset(selection.Start)
	v.snapshot.SelectionEnd = v.editor.ByteOffset(selection.End)
	v.snapshot.Caret = v.editor.ByteOffset(v.editor.Caret())
	v.snapshot.Focused = d.State.Focused
	// The component uses MutedForeground for its line-number lane and Background/Card for surface.
	theme := *d.Theme
	theme.Background = v.palette.InputBg
	theme.Card = v.palette.InputBg
	theme.MutedForeground = d.Fade(v.palette.CodeLineNo)
	theme.Input = v.palette.BorderSubtle
	painted := v.view.Paint(d.Canvas, theme, d.Rect, v.snapshot)
	v.paintFolds(d, painted)
	v.paintLinks(d, painted)
}

func (v *responseCodeView) paintFolds(d *ui.DrawContext, painted gfx.Rect) {
	v.visibleFolds = v.visibleFolds[:0]
	if len(v.folds) == 0 {
		return
	}
	m := v.contentMetrics(d, painted)
	if !m.ok {
		return
	}
	theme := *d.Theme
	size, cellWidth, cellHeight, lineHeight, content := m.size, m.cellWidth, m.cellHeight, m.lineHeight, m.content

	firstLine, lastLine := v.view.VisibleLines()
	startIdx := sort.Search(len(v.folds), func(i int) bool { return v.folds[i].fold.Header >= firstLine })
	folded := v.snapshot.FoldedLines
	foldedIdx := 0
	if startIdx < len(v.folds) && len(folded) > 0 {
		header := v.folds[startIdx].fold.Header
		foldedIdx = sort.Search(len(folded), func(i int) bool { return folded[i].LastLine >= header })
	}

	boxSize := min(max(cellHeight-2, 12), 14)
	gap := max(float32(4), cellWidth*0.5)
	barLen := max(float32(4), boxSize-6)
	barThick := float32(1.5)
	parts := v.input.Parts()
	hoveredID := d.Canvas.Hovered()

	d.Canvas.Clip(content)
	for i := startIdx; i < len(v.folds); i++ {
		entry := v.folds[i]
		line := entry.fold.Header
		if line > lastLine {
			break
		}
		for foldedIdx < len(folded) && folded[foldedIdx].LastLine < line {
			foldedIdx++
		}
		if foldedIdx < len(folded) && folded[foldedIdx].Header < line && line <= folded[foldedIdx].LastLine {
			continue
		}

		var screenX, screenY float32
		if !v.snapshot.Wrap {
			yRel, ok := v.view.YAtOffset(entry.fold.LineStart)
			if !ok {
				continue
			}
			screenY = content.Y + yRel - v.view.ScrollY()
			screenX = content.X - v.view.ScrollX() + float32(entry.endCol)*cellWidth
		} else {
			yRel, ok := v.view.YAtOffset(entry.fold.OpenOffset)
			if !ok {
				continue
			}
			rowIndex := int(yRel / lineHeight)
			rowTop := float32(rowIndex) * lineHeight
			screenY = content.Y + rowTop - v.view.ScrollY()
			rowStart, ok := v.view.OffsetAtY(rowTop)
			if !ok {
				continue
			}
			col := codeLineCells(v.snapshot.Value[rowStart:entry.fold.LineEnd])
			screenX = content.X + float32(col)*cellWidth
		}
		if screenY+lineHeight <= content.Y || screenY >= content.Y+content.Height {
			continue
		}

		foldID := parts.At(2 + i)
		isCollapsed := v.collapsed[i]
		hovered := !foldID.IsZero() && hoveredID == foldID

		btnX := screenX + gap
		btnY := screenY + (lineHeight-boxSize)/2
		btnRect := gfx.Rect{X: btnX, Y: btnY, Width: boxSize, Height: boxSize}

		var bgColor, borderColor, glyphColor gfx.Color
		switch {
		case isCollapsed && hovered:
			bgColor = theme.Primary.WithAlpha(0.22)
			borderColor = theme.Primary
			glyphColor = theme.Primary
		case isCollapsed:
			bgColor = theme.Primary.WithAlpha(0.12)
			borderColor = theme.Primary.WithAlpha(0.55)
			glyphColor = theme.Primary
		case hovered:
			bgColor = theme.Primary.WithAlpha(0.14)
			borderColor = theme.Primary
			glyphColor = theme.Primary
		default:
			bgColor = v.palette.Subtle
			borderColor = theme.Border
			glyphColor = theme.MutedForeground
		}
		d.Canvas.RoundedBorder(btnRect, 2.5, 1, borderColor, bgColor)
		d.Canvas.Fill(gfx.Rect{
			X:      btnX + (boxSize-barLen)/2,
			Y:      btnY + (boxSize-barThick)/2,
			Width:  barLen,
			Height: barThick,
		}, glyphColor)
		if isCollapsed {
			d.Canvas.Fill(gfx.Rect{
				X:      btnX + (boxSize-barThick)/2,
				Y:      btnY + (boxSize-barLen)/2,
				Width:  barThick,
				Height: barLen,
			}, glyphColor)
		}

		hitRight := btnX + boxSize + 2
		if isCollapsed {
			const ellipsis = "..."
			pillX := btnX + boxSize + 4
			pillW := float32(len(ellipsis))*cellWidth + 8
			pillH := min(lineHeight-2, cellHeight+2)
			pillY := screenY + (lineHeight-pillH)/2
			pillBg := theme.Muted
			pillBorder := theme.Border
			pillFg := theme.MutedForeground
			if hovered {
				pillBg = theme.Primary.WithAlpha(0.12)
				pillBorder = theme.Primary.WithAlpha(0.5)
				pillFg = theme.Primary
			}
			d.Canvas.RoundedBorder(gfx.Rect{X: pillX, Y: pillY, Width: pillW, Height: pillH}, 3, 1, pillBorder, pillBg)
			ellipsisRuns := [1]gfx.TextRun{{Column: 0, Bytes: int32(len(ellipsis)), Cells: int32(len(ellipsis)), Color: pillFg}}
			d.Canvas.LabelRuns(ellipsis, gfx.Rect{
				X:      pillX + 4,
				Y:      screenY + (lineHeight-cellHeight)/2,
				Width:  float32(len(ellipsis)) * cellWidth,
				Height: cellHeight,
			}, gfx.TextStyle{Size: size, Color: pillFg, Mono: true, MonoFace: v.snapshot.MonoFace}, cellWidth, ellipsisRuns[:])

			closeText := jsonFoldCloseText(entry.fold.CloseChar, entry.fold.HasComma)
			closeX := pillX + pillW + 4
			closeW := float32(len(closeText)) * cellWidth
			closeColor := v.palette.CodePunct
			closeRuns := [1]gfx.TextRun{{Column: 0, Bytes: int32(len(closeText)), Cells: int32(len(closeText)), Color: closeColor}}
			d.Canvas.LabelRuns(closeText, gfx.Rect{
				X:      closeX,
				Y:      screenY + (lineHeight-cellHeight)/2,
				Width:  closeW,
				Height: cellHeight,
			}, gfx.TextStyle{Size: size, Color: closeColor, Mono: true, MonoFace: v.snapshot.MonoFace}, cellWidth, closeRuns[:])
			hitRight = closeX + closeW + 2
		}

		hitRect := rectIntersect(gfx.Rect{
			X:      btnX - 2,
			Y:      screenY,
			Width:  hitRight - (btnX - 2),
			Height: lineHeight,
		}, content)
		if !foldID.IsZero() && hitRect.Width >= 4 && hitRect.Height >= 4 {
			v.visibleFolds = append(v.visibleFolds, visibleFoldHit{id: foldID, index: i})
			d.Canvas.HitWithOptions(foldID, hitRect, v.foldLabel(i, isCollapsed), gfx.HitOptions{
				Role:   gfx.RoleButton,
				Cursor: gfx.PointerCursorHand,
			})
		}
	}
	d.Canvas.Unclip()
}

func jsonFoldCloseText(closeChar byte, hasComma bool) string {
	if closeChar == ']' {
		if hasComma {
			return "],"
		}
		return "]"
	}
	if hasComma {
		return "},"
	}
	return "}"
}

func codeLineCells(line string) int {
	col := 0
	for _, r := range line {
		if r == '\t' {
			col += 4 - col%4
			continue
		}
		col += text.CellWidth(r)
	}
	return col
}

func codeDecimalDigits(n int) int {
	digits := 1
	for ; n >= 10; n /= 10 {
		digits++
	}
	return digits
}

func rectIntersect(a, b gfx.Rect) gfx.Rect {
	x0 := max(a.X, b.X)
	y0 := max(a.Y, b.Y)
	x1 := min(a.X+a.Width, b.X+b.Width)
	y1 := min(a.Y+a.Height, b.Y+b.Height)
	if x1 <= x0 || y1 <= y0 {
		return gfx.Rect{}
	}
	return gfx.Rect{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}
}

func (v *responseCodeView) highlight(_ string, line int, _ string, dst []components.CodeEditorRun) []components.CodeEditorRun {
	if line >= len(v.tokens) {
		return dst
	}
	for _, token := range v.tokens[line] {
		var color ui.Color
		switch token.Kind {
		case format.Key:
			color = v.palette.CodeKey
		case format.String:
			color = v.palette.CodeString
		case format.Number:
			color = v.palette.CodeNumber
		case format.Literal:
			color = v.palette.CodeLiteral
		case format.Punctuation:
			color = v.palette.CodePunct
		case format.Comment:
			color = v.palette.CodeLineNo
		default:
			continue
		}
		dst = append(dst, components.CodeEditorRun{Start: token.Start, End: token.End, Color: color})
	}
	return dst
}

func (v *responseCodeView) pointer(event gfx.PointerEvent) gfx.EventResult {
	if result := v.view.Pointer(event); result.Handled {
		return result
	}
	if event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonPrimary {
		for _, hit := range v.visibleFolds {
			if event.Target == hit.id {
				v.hasPendingLink = false
				v.toggleFold(hit.index)
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
		if event.ClickCount == 1 && event.Modifiers&gfx.ModifierShift == 0 {
			if idx, ok := v.visibleLinkIndex(event.Target); ok {
				v.hasPendingLink = true
				v.pendingLink = idx
				v.pendingLinkX = event.X
				v.pendingLinkY = event.Y
			} else {
				v.hasPendingLink = false
			}
		} else {
			v.hasPendingLink = false
		}
	}
	if event.Kind == gfx.PointerMove && v.hasPendingLink {
		dx := event.X - v.pendingLinkX
		dy := event.Y - v.pendingLinkY
		if dx*dx+dy*dy > 16 {
			v.hasPendingLink = false
		}
	}
	if event.Kind == gfx.PointerUp {
		wasPending := v.hasPendingLink
		pending := v.pendingLink
		v.hasPendingLink = false
		if wasPending && pending >= 0 && pending < len(v.links) && event.Button == gfx.PointerButtonPrimary {
			dx := event.X - v.pendingLinkX
			dy := event.Y - v.pendingLinkY
			if dx*dx+dy*dy <= 16 && v.selectedText() == "" {
				v.selection.handle(event, v.editor, &v.view, v.snapshot.Value)
				if v.onOpenLink != nil {
					v.onOpenLink(v.links[pending].url)
				}
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
	}
	return v.selection.handle(event, v.editor, &v.view, v.snapshot.Value)
}

func (v *responseCodeView) key(event gfx.KeyEvent) gfx.EventResult {
	if event.Release {
		return gfx.EventResult{}
	}
	movement, extend := components.TextareaMovementForKey(event.Key, event.Modifiers)
	if movement == components.TextareaMoveNone {
		return gfx.EventResult{}
	}
	offset := v.view.Move(v.snapshot.Value, v.editor.ByteOffset(v.editor.Caret()), movement)
	v.editor.MoveTo(v.editor.RuneIndex(offset), extend)
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (v *responseCodeView) selectMatch(match text.Span) {
	v.unfoldOffset(match.Start)
	v.editor.SetSelection(text.Range{Start: v.editor.RuneIndex(match.Start), End: v.editor.RuneIndex(match.End)})
	v.view.Reveal(match.Start)
}

func (v *responseCodeView) selectedText() string {
	selection := v.editor.Selection()
	return v.snapshot.Value[v.editor.ByteOffset(selection.Start):v.editor.ByteOffset(selection.End)]
}
