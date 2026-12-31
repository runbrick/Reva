package gui

import (
	"github.com/runbrick/reva/internal/format"
	"github.com/runbrick/reva/internal/jsonc"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

type requestJSONEditor struct {
	view            components.CodeEditor
	native          app.TextInput
	completionInput app.TextInput
	input           ui.Handlers
	snapshot        components.CodeEditorSnapshot
	tokens          [][]format.Token
	palette         Palette
	theme           ui.Theme
	app             *App
	tab             *Tab
	paint           func(*ui.DrawContext)
	synced          string
	committed       string
	selection       codePointerSelection
	xml             bool
	folded          bool
	varScratch      []varToken
	// hover holds the variable card state shared with single-line fields.
	hover varFieldState
}

func (editor *requestJSONEditor) declare(a *App, t *Tab, source *string, label string, palette Palette, folded bool) bool {
	return editor.declareWithSyntax(a, t, source, label, palette, false, folded, "json-body")
}

func (editor *requestJSONEditor) declareXML(a *App, t *Tab, source *string, label string, palette Palette, folded bool) bool {
	return editor.declareWithSyntax(a, t, source, label, palette, true, folded, "xml-body")
}

func (editor *requestJSONEditor) declareWithSyntax(a *App, t *Tab, source *string, label string, palette Palette, xmlMode, folded bool, part string) bool {
	if editor.native.Editor == nil {
		editor.native = app.TextInput{Editor: text.NewEditor(*source), HideNativeOverlays: true, NavigationKeys: true}
		editor.native.Editor.MoveTo(0, false)
		editor.input = ui.Handlers{Role: gfx.RoleTextField, Text: editor.textInput, Pointer: editor.pointer, Key: editor.key, Scroll: editor.view.Scroll}
		editor.snapshot = components.CodeEditorSnapshot{LineNumbers: true, CurrentLine: true, Wrap: true, HighlightLine: editor.highlight}
		editor.synced, editor.committed = *source, editor.native.Editor.CommittedString()
		editor.paint = editor.draw
	}
	doc := editor.native.Editor
	if *source != editor.synced {
		doc.SetSelection(text.Range{End: doc.RuneCount()})
		doc.Paste(*source)
		editor.synced, editor.committed = *source, doc.CommittedString()
	}
	value := doc.CommittedString()
	changed := value != editor.committed
	if changed {
		*source, editor.synced, editor.committed = value, value, value
	}
	textChanged := false
	if display := doc.String(); display != editor.snapshot.Value || editor.xml != xmlMode {
		editor.xml = xmlMode
		if xmlMode {
			editor.tokens = format.TokenizeXMLDraft(display)
		} else {
			editor.tokens = format.TokenizeJSONDraft(display)
		}
		editor.snapshot.Value = display
		textChanged = true
	}
	if textChanged || editor.folded != folded {
		editor.folded = folded
		if folded {
			source := editor.snapshot.Value
			if !xmlMode {
				source = jsonc.StripLineComments(source)
			}
			editor.snapshot.FoldedLines = ComputeTopLevelFoldRanges(source)
		} else {
			editor.snapshot.FoldedLines = nil
		}
	}
	editor.palette = palette
	editor.theme = *ui.PageTheme()
	editor.app = a
	editor.tab = t
	id := partID(part)
	ui.Part(part)
	box := ui.Control(label, &editor.input).
		HitWith(id, label, gfx.HitOptions{
			Role: gfx.RoleTextField, Cursor: gfx.PointerCursorText, Value: editor.snapshot.Value,
			Multiline: true, Placement: &editor.view, HideNativeOverlays: true,
		}).FillWidth().Height(Space6 * 6)
	if !xmlMode {
		box.Grow(1)
		if box.Shortcut(gfx.ModifierControl, "/") {
			ui.After(func() { doc.ToggleLineComment(text.CodeOptions{LineComment: "//"}) })
		}
	}
	editor.snapshot.ScrollbarID = editor.input.Parts().At(0)
	box.Draw(editor.paint)
	caret, _ := editor.view.CaretBounds()
	if a.suggestVariables(box, doc, caret) {
		editor.hover.cardOpen, editor.hover.pendingOpen = false, false
		editor.hover.definition = varDefinitionState{}
	} else {
		editor.settleHover(box.N().ID)
	}
	return changed
}

// settleHover opens the variable card for the {{name}} under the pointer.
func (editor *requestJSONEditor) settleHover(id gfx.ID) {
	s := &editor.hover
	if s.paintCard == nil {
		s.paintCard, s.hoveredIndex = s.drawCard, -1
	}
	s.id = id
	if s.parsedText != editor.snapshot.Value {
		s.parsedText = editor.snapshot.Value
		s.parsed = parseVarTokens(s.parsedText, s.parsed)
	}
	s.tokens = s.tokens[:0]
	page := ui.CurrentPage()
	if pointer := page.GetPointer(); page.GetPointerIn() && ui.Canvas().Hovered() == id {
		if token, ok := editor.tokenAtPoint(pointer); ok {
			// The editor reports offsets, not token rectangles. Anchor a box wide
			// enough for the whole token and keep it still while hovering it.
			if s.openToken.token != token || !rectContains(s.fieldRect, pointer) {
				size := ui.PageTheme().Metrics.FontSizeM
				reach := size * float32(token.End-token.Start)
				s.fieldRect = gfx.Rect{X: pointer.X - reach, Y: pointer.Y - size, Width: 2 * reach, Height: 2 * size}
				s.openToken = varTokenLayout{token: token, rect: s.fieldRect}
				s.cardOpen, s.pendingOpen = false, false
			}
			s.tokens = append(s.tokens, varTokenLayout{token: token, rect: s.fieldRect})
		}
	}
	editor.app.settleVarHover(editor.tab, s)
}

func (editor *requestJSONEditor) tokenAtPoint(p gfx.Point) (varToken, bool) {
	offset, ok := editor.view.OffsetAt(p)
	if !ok {
		return varToken{}, false
	}
	for _, token := range editor.hover.parsed {
		if offset > token.Start && offset < token.End {
			return token, true
		}
	}
	return varToken{}, false
}

func (editor *requestJSONEditor) draw(d *ui.DrawContext) {
	doc := editor.native.Editor
	selection := doc.Selection()
	editor.snapshot.Caret = doc.ByteOffset(doc.Caret())
	editor.snapshot.SelectionStart = doc.ByteOffset(selection.Start)
	editor.snapshot.SelectionEnd = doc.ByteOffset(selection.End)
	editor.snapshot.Focused, editor.snapshot.ShowCaret = d.State.Focused, d.State.Focused
	editor.snapshot.CompositionStart, editor.snapshot.CompositionEnd = 0, 0
	if marked, ok := doc.Composition(); ok {
		editor.snapshot.CompositionStart = doc.ByteOffset(marked.Start)
		editor.snapshot.CompositionEnd = doc.ByteOffset(marked.End)
	}
	theme := *d.Theme
	theme.MutedForeground = d.Fade(editor.palette.CodeLineNo)
	editor.view.Paint(d.Canvas, theme, d.Rect, editor.snapshot)
}

func (editor *requestJSONEditor) textInput(context app.TextInputContext) *app.TextInput {
	editor.native.Bounds = context.Bounds
	if caret, ok := editor.view.CaretBounds(); ok {
		editor.native.Bounds = caret
	}
	if s := &editor.app.request.completion; s.doc == editor.native.Editor && len(s.names) > 0 && !s.dismissed {
		editor.completionInput = editor.native
		editor.completionInput.Editor = nil
		editor.completionInput.State = app.TextStateOf(editor.native.Editor)
		editor.completionInput.OnEvent = editor.onCompletionText
		return &editor.completionInput
	}
	return &editor.native
}

func (editor *requestJSONEditor) onCompletionText(event app.TextEvent) (app.TextState, error) {
	doc := editor.native.Editor
	if !editor.app.request.completion.newline(doc, event) {
		event.Apply(doc)
	}
	return app.TextStateOf(doc), nil
}

func (editor *requestJSONEditor) highlight(_ string, line int, lineText string, dst []components.CodeEditorRun) []components.CodeEditorRun {
	varToks := parseVarTokens(lineText, editor.varScratch)
	editor.varScratch = varToks
	colors := [...]ui.Color{
		format.Key: editor.palette.CodeKey, format.String: editor.palette.CodeString,
		format.Number: editor.palette.CodeNumber, format.Literal: editor.palette.CodeLiteral,
		format.Punctuation: editor.palette.CodePunct, format.Comment: editor.palette.CodeLineNo,
	}
	if line < len(editor.tokens) {
		for _, token := range editor.tokens[line] {
			if token.Kind == format.Plain {
				continue
			}
			if len(varToks) == 0 {
				dst = append(dst, components.CodeEditorRun{Start: token.Start, End: token.End, Color: colors[token.Kind]})
				continue
			}
			// Split JSON token around any overlapping {{var}} placeholders so variable
			// colors take precedence cleanly without overlapping runs.
			pos := token.Start
			for _, vt := range varToks {
				if vt.End <= pos || vt.Start >= token.End {
					continue
				}
				if vt.Start > pos {
					dst = append(dst, components.CodeEditorRun{Start: pos, End: vt.Start, Color: colors[token.Kind]})
				}
				if vt.End > pos {
					pos = min(vt.End, token.End)
				}
			}
			if pos < token.End {
				dst = append(dst, components.CodeEditorRun{Start: pos, End: token.End, Color: colors[token.Kind]})
			}
		}
	}
	for _, vt := range varToks {
		status := varStatusUnresolved
		if editor.app != nil {
			status = editor.app.varTokenStatus(editor.tab, vt.Name)
		}
		fg, _, _ := varStatusColors(&editor.theme, status)
		dst = append(dst, components.CodeEditorRun{Start: vt.Start, End: vt.End, Color: fg})
	}
	return dst
}

func (editor *requestJSONEditor) pointer(event gfx.PointerEvent) gfx.EventResult {
	if result := editor.view.Pointer(event); result.Handled {
		return result
	}
	doc := editor.native.Editor
	result := editor.selection.handle(event, doc, &editor.view, doc.String())
	// Repaint so the page notices the pointer reaching or leaving a variable.
	if event.Kind == gfx.PointerMove && len(editor.hover.parsed) > 0 {
		result.Repaint = true
	}
	return result
}

func (editor *requestJSONEditor) key(event gfx.KeyEvent) gfx.EventResult {
	if result := editor.app.request.completion.key(event); result.Handled {
		return result
	}
	if event.Release {
		return gfx.EventResult{}
	}
	movement, extend := components.TextareaMovementForKey(event.Key, event.Modifiers)
	if movement == components.TextareaMoveNone {
		return gfx.EventResult{}
	}
	doc := editor.native.Editor
	offset := editor.view.Move(doc.String(), doc.ByteOffset(doc.Caret()), movement)
	doc.MoveTo(doc.RuneIndex(offset), extend)
	return gfx.EventResult{Handled: true, Repaint: true}
}
