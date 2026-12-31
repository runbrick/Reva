package gui

import (
	"fmt"
	"strings"
	"time"

	"github.com/runbrick/reva/internal/gui/icons"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/vars"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

const (
	varHoverOpenDelay  = 180 * time.Millisecond
	varHoverCloseDelay = 220 * time.Millisecond
)

type varStatus uint8

const (
	varStatusUnresolved varStatus = iota
	varStatusResolved
	varStatusDynamic
)

type varToken struct {
	Start int
	End   int
	Name  string
}

type varTokenLayout struct {
	token  varToken
	status varStatus
	rect   gfx.Rect
}

type varInfo struct {
	Name        string
	Status      varStatus
	RawValue    string
	Value       string
	Scope       string
	Description string
	Target      varTarget
}

func parseVarTokens(s string, dst []varToken) []varToken {
	dst = dst[:0]
	for offset := 0; offset < len(s); {
		relStart := strings.Index(s[offset:], "{{")
		if relStart < 0 {
			break
		}
		start := offset + relStart
		relEnd := strings.Index(s[start+2:], "}}")
		if relEnd < 0 {
			break
		}
		end := start + 2 + relEnd + 2
		name := strings.TrimSpace(s[start+2 : end-2])
		if name != "" {
			dst = append(dst, varToken{Start: start, End: end, Name: name})
		}
		offset = end
	}
	return dst
}

func lookupKVEntry(list []model.KV, name string) (model.KV, bool) {
	for i := len(list) - 1; i >= 0; i-- {
		if !list[i].Disabled && list[i].Key == name {
			return list[i], true
		}
	}
	return model.KV{}, false
}

func (a *App) resolveVarInfo(t *Tab, name string) varInfo {
	col, _ := a.tabCollection(t)
	env, _ := a.activeScopedEnvironment(col)
	if info, ok := a.staticVarInfo(col, env, a.globalVariables(), name); ok {
		var allVars []model.KV
		if t != nil {
			allVars = a.VarsFor(t)
		} else {
			allVars = a.Vars()
		}
		info.Value = vars.Expand(info.RawValue, allVars)
		return info
	}
	if vars.IsDynamic(name) {
		val, _ := vars.LookupDynamic(name)
		return varInfo{
			Name:   name,
			Status: varStatusDynamic,
			Value:  val,
			Scope:  a.S.Request.VarScopeDynamic,
		}
	}
	return varInfo{
		Name:   name,
		Status: varStatusUnresolved,
		Scope:  a.S.Request.VarScopeUnresolved,
	}
}

// staticVarInfo identifies the winning definition without expanding its value.
func (a *App) staticVarInfo(col model.Collection, scopedEnv scopedEnvironment, globals []model.KV, name string) (varInfo, bool) {
	if scopedEnv.env.ID != "" {
		if kv, ok := lookupKVEntry(scopedEnv.env.Variables, name); ok {
			return varInfo{
				Name:        name,
				Status:      varStatusResolved,
				RawValue:    kv.Value,
				Scope:       a.varEnvironmentLabel(scopedEnv),
				Description: kv.Description,
				Target:      varTarget{scope: varDestinationEnvironment, id: scopedEnv.env.ID},
			}, true
		}
	}
	if col.ID != "" {
		if kv, ok := lookupKVEntry(col.Variables, name); ok {
			return varInfo{
				Name:        name,
				Status:      varStatusResolved,
				RawValue:    kv.Value,
				Scope:       fmt.Sprintf(a.S.Request.VarScopeCollection, col.Name),
				Description: kv.Description,
				Target:      varTarget{scope: varDestinationCollection, id: col.ID},
			}, true
		}
	}
	if kv, ok := lookupKVEntry(globals, name); ok {
		return varInfo{
			Name:        name,
			Status:      varStatusResolved,
			RawValue:    kv.Value,
			Scope:       a.S.Request.VarScopeGlobal,
			Description: kv.Description,
			Target:      varTarget{scope: varDestinationGlobal},
		}, true
	}
	return varInfo{}, false
}

func (a *App) varTokenStatus(t *Tab, name string) varStatus {
	var allVars []model.KV
	if t != nil {
		allVars = a.VarsFor(t)
	} else {
		allVars = a.Vars()
	}
	if _, ok := vars.Lookup(allVars, name); ok {
		return varStatusResolved
	}
	if vars.IsDynamic(name) {
		return varStatusDynamic
	}
	return varStatusUnresolved
}

func varStatusColors(theme *ui.Theme, status varStatus) (fg, bg, border ui.Color) {
	switch status {
	case varStatusResolved:
		return theme.Primary, theme.Primary.WithAlpha(0.13), theme.Primary.WithAlpha(0.36)
	case varStatusDynamic:
		return theme.Success, theme.Success.WithAlpha(0.13), theme.Success.WithAlpha(0.36)
	default:
		return theme.Danger, theme.Danger.WithAlpha(0.13), theme.Danger.WithAlpha(0.42)
	}
}

type varFieldStyle struct {
	height         float32
	padX           float32
	radius         float32
	borderWidth    float32
	borderColor    ui.Color
	bgColor        ui.Color
	minWidth       float32
	grow           float32
	basis          float32
	hasBasis       bool
	fillWidth      bool
	shortcutSubmit bool
}

type varFieldState struct {
	native     app.TextInput
	input      ui.Handlers
	blink      base.CaretBlink
	id         gfx.ID
	synced     string
	committed  string
	changed    bool
	submitted  bool
	completion *variableCompletion

	// Paint configuration updated each frame before Draw runs.
	label       string
	placeholder string
	style       varFieldStyle
	textBounds  gfx.Rect
	fieldRect   gfx.Rect
	paint       func(*ui.DrawContext)
	paintCard   func(*ui.DrawContext)

	// Token parsing & layout cache.
	parsedText string
	parsed     []varToken
	tokens     []varTokenLayout
	statuses   []varStatus

	// Hover card state.
	hoveredIndex      int
	cardOpen          bool
	pendingOpen       bool
	pendingClose      bool
	hoverSince        time.Duration
	openToken         varTokenLayout
	cardRect          gfx.Rect
	dynamicCacheName  string
	dynamicCacheValue string
	definition        varDefinitionState
}

func (s *varFieldState) ensureEditor(initial string) *text.Editor {
	if s.native.Editor == nil {
		s.native = app.TextInput{Editor: text.NewEditor(initial), HideNativeOverlays: true}
		s.synced = initial
		s.committed = s.native.Editor.CommittedString()
		s.hoveredIndex = -1
		s.input = ui.Handlers{
			Role:    gfx.RoleTextField,
			Key:     s.key,
			Text:    s.textInput,
			Pointer: s.pointer,
		}
		s.paint = s.draw
		s.paintCard = s.drawCard
	}
	return s.native.Editor
}

func (s *varFieldState) Text() string {
	return s.ensureEditor("").String()
}

func (s *varFieldState) CommittedText() string {
	return s.ensureEditor("").CommittedString()
}

func (s *varFieldState) markSynced(value string) {
	s.synced = value
	s.committed = value
}

func (s *varFieldState) SetText(value string) {
	ed := s.ensureEditor(value)
	if ed.String() != value {
		ed.SetSelection(text.Range{Start: 0, End: ed.RuneCount()})
		ed.Insert(value)
	}
	s.synced = ed.CommittedString()
	s.committed = s.synced
}

func (s *varFieldState) Changed() bool   { return s.changed }
func (s *varFieldState) Submitted() bool { return s.submitted }

func (s *varFieldState) key(event gfx.KeyEvent) gfx.EventResult {
	if s.style.shortcutSubmit && event.Key == gfx.KeyEnter &&
		event.Modifiers&(gfx.ModifierControl|gfx.ModifierMeta) != 0 {
		// Viva offers the chord to the shortcut registry before this handler.
		// Keep an unbound chord from falling through to the field's plain submit.
		return gfx.EventResult{Handled: true}
	}
	if s.completion != nil {
		return s.completion.key(event)
	}
	return gfx.EventResult{}
}

func (s *varFieldState) textInput(ctx app.TextInputContext) *app.TextInput {
	s.native.Alignment = ctx.Alignment
	if s.textBounds.Width > 0 && s.textBounds.Height > 0 {
		s.native.Bounds = s.textBounds
	} else {
		s.native.Bounds = ctx.Bounds
	}
	return &s.native
}

func (s *varFieldState) pointer(event gfx.PointerEvent) gfx.EventResult {
	switch event.Kind {
	case gfx.PointerMove:
		idx := s.tokenAt(gfx.Point{X: event.X, Y: event.Y})
		if idx != s.hoveredIndex {
			s.hoveredIndex = idx
			return gfx.EventResult{Repaint: true}
		}
	case gfx.PointerExit:
		if s.hoveredIndex != -1 {
			s.hoveredIndex = -1
			return gfx.EventResult{Repaint: true}
		}
	}
	return gfx.EventResult{}
}

func (s *varFieldState) tokenAt(p gfx.Point) int {
	for i := range s.tokens {
		if rectContains(s.tokens[i].rect, p) {
			return i
		}
	}
	return -1
}

func rectContains(r gfx.Rect, p gfx.Point) bool {
	return r.Width > 0 && r.Height > 0 && p.X >= r.X && p.Y >= r.Y && p.X < r.X+r.Width && p.Y < r.Y+r.Height
}

func (a *App) varTextField(t *Tab, s *varFieldState, source *string, label, placeholder string, st varFieldStyle) *varFieldState {
	ed := s.ensureEditor(*source)
	value := ed.CommittedString()
	s.changed = false
	switch {
	case value != s.committed:
		*source = value
		s.synced = value
		s.committed = value
		s.changed = true
	case *source != s.synced:
		if *source != value {
			ed.SetSelection(text.Range{Start: 0, End: ed.RuneCount()})
			ed.Insert(*source)
		}
		s.synced = *source
		s.committed = ed.CommittedString()
	}

	display := ed.String()
	if display != s.parsedText {
		s.parsed = parseVarTokens(display, s.parsed)
		s.parsedText = display
	}
	s.statuses = s.statuses[:0]
	for _, tok := range s.parsed {
		s.statuses = append(s.statuses, a.varTokenStatus(t, tok.Name))
	}

	s.label = label
	s.placeholder = placeholder
	s.style = st

	box := ui.Control(label, &s.input)
	id := box.N().ID
	s.id = id
	theme := ui.PageTheme()
	hitOpts := gfx.HitOptions{
		Role:               gfx.RoleTextField,
		Cursor:             gfx.PointerCursorText,
		Value:              display,
		TextBounds:         s.textBounds,
		TextSize:           theme.Metrics.FontSizeM,
		TextColor:          gfx.Color{},
		HideNativeOverlays: true,
	}
	box.HitWith(id, label, hitOpts)
	if st.fillWidth {
		box.FillWidth()
	}
	if st.hasBasis {
		box.Basis(st.basis)
	}
	if st.grow > 0 {
		box.Grow(st.grow)
	}
	if st.minWidth > 0 {
		box.MinWidth(st.minWidth)
	}
	if st.height > 0 {
		box.Height(st.height)
	}
	box.Draw(s.paint)

	// Report submission for this paint only (matching ui.TextField.Submitted).
	s.submitted = ui.Canvas().ClickedByKey(id)

	// Settle hover card timing and declare popup if open.
	if a.suggestVariables(box, ed) {
		s.completion = &a.request.completion
		s.native.NavigationKeys = true
		s.cardOpen = false
		s.definition = varDefinitionState{}
	} else {
		s.completion = nil
		s.native.NavigationKeys = false
		a.settleVarHover(t, s)
	}
	return s
}

func (s *varFieldState) draw(d *ui.DrawContext) {
	s.fieldRect = d.Rect
	theme := d.Theme
	focused := d.State.Focused || (!s.id.IsZero() && d.Canvas.Focused() == s.id)
	st := s.style

	// Paint field background and border.
	bg := st.bgColor
	borderColor := st.borderColor
	borderWidth := st.borderWidth
	if focused && borderWidth > 0 {
		borderColor = theme.Primary
	}
	if borderWidth > 0 && borderColor.Alpha > 0 {
		d.Canvas.RoundedBorder(d.Rect, st.radius, borderWidth, borderColor, bg)
	} else if bg.Alpha > 0 {
		d.Canvas.Rounded(d.Rect, st.radius, bg)
	}

	padX := st.padX
	if padX <= 0 {
		padX = theme.Metrics.TextInsetX()
	}
	content := gfx.Rect{
		X:      d.Rect.X + padX,
		Y:      d.Rect.Y,
		Width:  max(0, d.Rect.Width-2*padX),
		Height: d.Rect.Height,
	}

	ed := s.native.Editor
	display := ed.String()
	selection := ed.Selection()
	caretByte := ed.ByteOffset(ed.Caret())
	selStart := ed.ByteOffset(selection.Start)
	selEnd := ed.ByteOffset(selection.End)
	if selStart > selEnd {
		selStart, selEnd = selEnd, selStart
	}
	var compStart, compEnd int
	if marked, ok := ed.Composition(); ok {
		compStart = ed.ByteOffset(marked.Start)
		compEnd = ed.ByteOffset(marked.End)
	}

	fontSize := theme.Metrics.FontSizeM
	lineHeight := max(0, min(fontSize+6, content.Height))
	lineTop := content.Y + (content.Height-lineHeight)/2
	s.textBounds = gfx.Rect{X: content.X, Y: lineTop, Width: content.Width, Height: lineHeight}

	bandHeight := max(0, min(fontSize+10, content.Height-8))
	if bandHeight <= 0 {
		bandHeight = lineHeight
	}
	bandTop := content.Y + (content.Height-bandHeight)/2

	textStyle := gfx.TextStyle{Size: fontSize, Color: theme.Foreground}

	// Compute token rects for text-color highlighting and hover hit-testing.
	s.tokens = s.tokens[:0]
	if len(s.parsed) > 0 && content.Width > 0 && content.Height > 0 {
		origin := d.Canvas.LabelOrigin(display, content, textStyle, gfx.AlignStart)
		var spans [4]gfx.TextSpan
		for i, tok := range s.parsed {
			if tok.End > len(display) {
				continue
			}
			status := varStatusUnresolved
			if i < len(s.statuses) {
				status = s.statuses[i]
			}
			got := d.Canvas.TextSelectionStyle(spans[:0], display, textStyle, tok.Start, tok.End)
			if len(got) == 0 {
				continue
			}
			x := origin + got[0].X
			w := got[0].Width
			for _, sp := range got[1:] {
				endX := origin + sp.X + sp.Width
				if endX > x+w {
					w = endX - x
				}
			}
			// Clamp to content rect.
			visX := max(x, content.X)
			visEnd := min(x+w, content.X+content.Width)
			if visEnd <= visX {
				continue
			}
			tokenRect := gfx.Rect{
				X:      visX,
				Y:      bandTop,
				Width:  visEnd - visX,
				Height: bandHeight,
			}
			s.tokens = append(s.tokens, varTokenLayout{token: tok, status: status, rect: tokenRect})
		}
	}

	// Paint the native-parity text, selection, composition, and blinking caret.
	snap := components.InputSnapshot{
		Label:            s.label,
		Value:            display,
		Placeholder:      s.placeholder,
		Focused:          focused,
		HideEditorText:   true,
		ShowCaret:        focused && selStart == selEnd,
		Caret:            caretByte,
		SelectionStart:   selStart,
		SelectionEnd:     selEnd,
		CompositionStart: compStart,
		CompositionEnd:   compEnd,
		Blink:            &s.blink,
	}
	components.PaintInputContent(d.Canvas, *theme, d.Rect, content, snap)

	// Repaint variable token text in its semantic accent color when not overlapped
	// by an active selection or caret, keeping editing and selection crisp.
	if len(s.tokens) > 0 && content.Width > 0 && content.Height > 0 {
		baseBg := bg
		if baseBg.Alpha < 1 {
			baseBg = baseBg.Over(theme.Background)
		}
		lineRect := gfx.Rect{X: content.X, Y: lineTop, Width: content.Width, Height: lineHeight}
		d.Canvas.Clip(content)
		for i, item := range s.tokens {
			tok := item.token
			if focused {
				// Skip colored text overlay on tokens touching the caret or active selection
				// so the native caret and selection highlight remain 100% unobstructed.
				if selEnd > selStart && selStart < tok.End && selEnd > tok.Start {
					continue
				}
				if caretByte >= tok.Start && caretByte <= tok.End {
					continue
				}
			}
			fg, _, _ := varStatusColors(theme, item.status)
			d.Canvas.Clip(item.rect)
			d.Canvas.Fill(item.rect, baseBg)
			coloredStyle := textStyle
			coloredStyle.Color = fg
			d.Canvas.LabelAligned(display, lineRect, coloredStyle, gfx.AlignStart)
			if i == s.hoveredIndex || (s.cardOpen && s.openToken.token.Start == tok.Start && s.openToken.token.End == tok.End) {
				d.Canvas.Fill(gfx.Rect{X: item.rect.X, Y: lineTop + lineHeight - 1, Width: item.rect.Width, Height: 1}, fg.WithAlpha(0.75))
			}
			d.Canvas.Unclip()
		}
		d.Canvas.Unclip()
	}
}

func (a *App) settleVarHover(t *Tab, s *varFieldState) {
	canvas := ui.Canvas()
	page := ui.CurrentPage()
	pointerIn, pointer := page.GetPointerIn(), page.GetPointer()
	// If the currently open token no longer exists in the text, close the card.
	if s.cardOpen {
		found := false
		for _, tok := range s.parsed {
			if tok.Name == s.openToken.token.Name {
				found = true
				break
			}
		}
		if !found || ui.Shortcut(0, "escape") {
			s.definition = varDefinitionState{}
			s.cardOpen = false
			s.pendingOpen = false
			s.pendingClose = false
			s.cardRect = gfx.Rect{}
		}
	}

	var hovered *varTokenLayout
	if pointerIn && (canvas.Hovered() == s.id || (s.hoveredIndex >= 0 && rectContains(s.fieldRect, pointer))) {
		if idx := s.tokenAt(pointer); idx >= 0 {
			hovered = &s.tokens[idx]
			s.hoveredIndex = idx
		} else {
			s.hoveredIndex = -1
		}
	} else {
		s.hoveredIndex = -1
	}

	interacting := s.definition.focused || s.definition.selectOpen
	onCard := s.cardOpen && (interacting || (pointerIn && rectContains(s.cardRect, pointer)))
	now := canvas.Now()

	if hovered != nil && !interacting {
		s.pendingClose = false
		if s.cardOpen {
			if s.openToken.token.Name != hovered.token.Name {
				s.dynamicCacheName = ""
			}
			s.openToken = *hovered
			s.pendingOpen = false
		} else {
			if !s.pendingOpen || s.openToken.token.Name != hovered.token.Name {
				s.pendingOpen = true
				s.hoverSince = now
				s.openToken = *hovered
				s.dynamicCacheName = ""
			}
			if wait := varHoverOpenDelay - (now - s.hoverSince); wait > 0 {
				canvas.RequestFrameIn(wait)
			} else {
				s.pendingOpen = false
				s.cardOpen = true
			}
		}
	} else if onCard {
		s.pendingClose = false
		s.pendingOpen = false
	} else {
		s.pendingOpen = false
		if s.cardOpen {
			if !s.pendingClose {
				s.pendingClose = true
				s.hoverSince = now
			}
			if wait := varHoverCloseDelay - (now - s.hoverSince); wait > 0 {
				canvas.RequestFrameIn(wait)
			} else {
				s.pendingClose = false
				s.cardOpen = false
				s.cardRect = gfx.Rect{}
				s.dynamicCacheName = ""
			}
		} else {
			s.pendingClose = false
		}
	}

	if !s.cardOpen {
		s.definition = varDefinitionState{}
		return
	}
	a.declareVarHoverCard(t, s)
}

func (s *varFieldState) drawCard(d *ui.DrawContext) {
	s.cardRect = d.Rect
	if d.Rect.Width <= 0 || d.Rect.Height <= 0 {
		return
	}
	pad := float32(8)
	viewport := gfx.Rect{
		X: d.Rect.X - pad, Y: d.Rect.Y - pad,
		Width: d.Rect.Width + 2*pad, Height: d.Rect.Height + 2*pad,
	}
	components.BeginHoverCard(d.Canvas, *d.Theme, viewport, gfx.Rect{X: viewport.X, Y: viewport.Y}, components.HoverCardOptions{
		ContentSize: gfx.Size{Width: d.Rect.Width, Height: d.Rect.Height},
	}).Paint("", "")
}

func (a *App) declareVarHoverCard(t *Tab, s *varFieldState) {
	info := a.resolveVarInfo(t, s.openToken.token.Name)
	if info.Status == varStatusDynamic {
		if s.dynamicCacheName == info.Name && s.dynamicCacheValue != "" {
			info.Value = s.dynamicCacheValue
		} else {
			s.dynamicCacheName = info.Name
			s.dynamicCacheValue = info.Value
		}
	}

	theme := ui.PageTheme()
	labels := &a.S.Request
	fg, badgeBg, _ := varStatusColors(theme, info.Status)

	bounds := ui.PageBounds().Inset(gfx.All(Space2))
	anchor := s.openToken.rect
	anchor.Y, anchor.Height = s.fieldRect.Y, s.fieldRect.Height
	ui.KeyInt(int(s.id.Bits()))
	popup := ui.CurrentFrame().Popup().
		Below(anchor, Space1, ui.Center).
		Width(min(Space6*15, bounds.Width)).
		Pad(Space4).
		Gap(Space2).
		Within(bounds)
	popup.HitWith(popup.N().ID, "{{"+info.Name+"}}", gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true})
	popup.Draw(s.paintCard)
	if s.definition.name != info.Name {
		s.definition = varDefinitionState{name: info.Name}
	}
	popup.Children(func() {
		ui.Row().FillWidth().Gap(Space2).Items(ui.Center).Children(func() {
			ui.Text("{{" + info.Name + "}}").Mono().Bold().Color(fg).Grow(1).MinWidth(0).Ellipsis()
			ui.Text(info.Scope).FontSize(theme.Metrics.FontSizeS).Color(fg).Background(badgeBg).
				PadX(Space2).PadY(Space1).Radius(theme.Metrics.RadiusControl).MaxWidth(Space6 * 6).Ellipsis()
			if len(s.parsed) > 1 {
				a.varFieldListButton(s)
			}
			closeLabel := a.S.Common.Close
			if ui.Button(closeLabel).Icon(icons.X).IconOnly().Ghost().Size(Space6, Space6).Tooltip(closeLabel).Shrink(0).Clicked() {
				s.cardOpen = false
			}
		})
		ui.Divider()
		if s.definition.list && len(s.parsed) > 1 {
			a.varFieldList(t, s)
		}
		// The edit field below already shows a literal value. Repeat it only
		// when it differs from what will be sent, or the field shows another scope.
		otherScope := s.definition.target.scope != 0 && s.definition.target != info.Target
		if info.Value != "" && (info.Status == varStatusDynamic || info.Status == varStatusResolved && (info.RawValue != info.Value || otherScope)) {
			label := labels.VarValue
			if info.RawValue != info.Value {
				label = labels.VarExpandedValue
			}
			if info.Status == varStatusDynamic {
				label = labels.VarDynamicPreview
			}
			ui.Text(label).FontSize(theme.Metrics.FontSizeS).Muted()
			ui.Text(info.Value).Mono().FontSize(theme.Metrics.FontSizeS).
				Color(theme.PopoverForeground).FillWidth().Ellipsis().EllipsisTooltip(true)
		}
		if info.Description != "" {
			ui.Text(info.Description).FontSize(theme.Metrics.FontSizeS).Muted().FillWidth().Ellipsis().EllipsisTooltip(true)
		}
		a.varDefinitionForm(t, s, info)
	})
	s.definition.focused = popup.StateWithin().Focused
}
