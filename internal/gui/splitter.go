package gui

import (
	"math"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	splitDividerThickness float32 = 8
	splitKeyboardStep     float32 = 16
)

// splitPane lays out two panes separated by a draggable divider.
//
// Using ui.CustomLayout keeps both panes locked to the split position instead
// of flexing with either pane's intrinsic content width/height (such as a long
// error message or wide response table). Handling pointer events through
// ui.Control updates the split directly inside onPointer, avoiding the extra
// full-page pointer-delivery repaint that ui.Splitter triggers on every move.
type splitPane struct {
	state        *ui.SplitterState
	vertical     bool // false: left/right (vertical bar); true: top/bottom (horizontal bar)
	minFirst     float32
	minSecond    float32
	thickness    float32
	preferred    float32
	applied      float32
	hasPreferred bool
	lo, hi       float32
	dragging     bool
	startPointer float32
	startPos     float32
	handlers     ui.Handlers
	draw         func(*ui.DrawContext)
}

func (p *splitPane) configure(state *ui.SplitterState, vertical bool, minFirst, minSecond float32) {
	p.state = state
	p.vertical = vertical
	p.minFirst = max(minFirst, 0)
	p.minSecond = max(minSecond, 0)
	p.thickness = splitDividerThickness
	p.handlers.Role = gfx.RoleSlider
	if vertical {
		p.handlers.Cursor = gfx.PointerCursorResizeVertical
	} else {
		p.handlers.Cursor = gfx.PointerCursorResizeHorizontal
	}
	if p.draw == nil {
		p.handlers.Pointer = p.onPointer
		p.handlers.Key = p.onKey
		p.draw = p.paintDivider
	}
}

func (p *splitPane) declare(c ui.C, state *ui.SplitterState, vertical bool, minFirst, minSecond float32) ui.Box {
	p.configure(state, vertical, minFirst, minSecond)
	return ui.CustomLayout(c, p)
}

func (p *splitPane) divider(c ui.C, label string) ui.Box {
	return ui.Control(c, label, &p.handlers).Draw(p.draw)
}

func (p *splitPane) MeasureWidth(*ui.LayoutContext) float32  { return 0 }
func (p *splitPane) MeasureHeight(*ui.LayoutContext) float32 { return 0 }

func (p *splitPane) PlaceWidth(ctx *ui.LayoutContext, bounds ui.Rect) {
	if ctx.Count() < 3 {
		return
	}
	if p.vertical {
		for i := 0; i < 3; i++ {
			ctx.SetX(i, bounds.X)
			ctx.SetWidth(i, bounds.Width)
		}
		return
	}
	pos, thickness, second := p.resolve(bounds.Width)
	ctx.SetX(0, bounds.X)
	ctx.SetWidth(0, pos)
	ctx.SetX(1, bounds.X+pos)
	ctx.SetWidth(1, thickness)
	ctx.SetX(2, bounds.X+pos+thickness)
	ctx.SetWidth(2, second)
}

func (p *splitPane) PlaceHeight(ctx *ui.LayoutContext, bounds ui.Rect) {
	if ctx.Count() < 3 {
		return
	}
	if !p.vertical {
		for i := 0; i < 3; i++ {
			ctx.SetY(i, bounds.Y)
			ctx.SetHeight(i, bounds.Height)
		}
		return
	}
	pos, thickness, second := p.resolve(bounds.Height)
	ctx.SetY(0, bounds.Y)
	ctx.SetHeight(0, pos)
	ctx.SetY(1, bounds.Y+pos)
	ctx.SetHeight(1, thickness)
	ctx.SetY(2, bounds.Y+pos+thickness)
	ctx.SetHeight(2, second)
}

func (p *splitPane) resolve(span float32) (pos, thickness, second float32) {
	thickness = p.thickness
	if thickness <= 0 {
		thickness = splitDividerThickness
	}
	lo := p.minFirst
	hi := max(span-thickness-p.minSecond, lo)

	s := p.state
	if s.Pos != p.applied && (p.hasPreferred || s.Pos > 0) {
		p.preferred, p.applied, p.hasPreferred = s.Pos, s.Pos, true
	}

	switch {
	case s.Ratio > 0:
		pos = float32(math.Round(float64(s.Ratio * max(span-thickness, 0))))
	case p.hasPreferred:
		pos = p.preferred
	default:
		pos = s.Pos
	}
	if hi > lo {
		pos = min(pos, hi)
	}
	pos = max(pos, lo)

	s.Pos = pos
	s.Span = span
	p.applied = pos
	p.lo, p.hi = lo, hi
	second = max(span-pos-thickness, 0)
	return pos, thickness, second
}

func (p *splitPane) limit(pos float32) float32 {
	if p.hi > p.lo {
		pos = min(pos, p.hi)
	}
	return max(pos, p.lo)
}

func (p *splitPane) applyPosition(pos float32) bool {
	s := p.state
	if s == nil {
		return false
	}
	next := p.limit(float32(math.Round(float64(pos))))
	if next == s.Pos {
		return false
	}
	s.Pos = next
	p.preferred = next
	p.applied = next
	p.hasPreferred = true
	if s.Ratio > 0 && s.Span > p.thickness {
		s.Ratio = min(max(next/(s.Span-p.thickness), 0), 1)
	}
	return true
}

func (p *splitPane) onPointer(event gfx.PointerEvent) gfx.EventResult {
	if p.state == nil {
		return gfx.EventResult{}
	}
	pointer := event.X
	if p.vertical {
		pointer = event.Y
	}
	switch event.Kind {
	case gfx.PointerDown:
		if event.Button > gfx.PointerButtonPrimary {
			return gfx.EventResult{}
		}
		p.dragging = true
		p.startPointer = pointer
		p.startPos = p.state.Pos
		return gfx.EventResult{Handled: true, Repaint: true}
	case gfx.PointerMove:
		if !p.dragging {
			return gfx.EventResult{}
		}
		moved := p.applyPosition(p.startPos + pointer - p.startPointer)
		return gfx.EventResult{Handled: true, Repaint: moved}
	case gfx.PointerUp, gfx.PointerExit:
		if !p.dragging {
			return gfx.EventResult{}
		}
		p.dragging = false
		return gfx.EventResult{Handled: true, Repaint: true}
	default:
		return gfx.EventResult{}
	}
}

func (p *splitPane) onKey(event gfx.KeyEvent) gfx.EventResult {
	if event.Release || p.state == nil {
		return gfx.EventResult{}
	}
	pos := p.state.Pos
	switch event.Key {
	case gfx.KeyLeft, gfx.KeyUp:
		pos -= splitKeyboardStep
	case gfx.KeyRight, gfx.KeyDown:
		pos += splitKeyboardStep
	case gfx.KeyHome:
		pos = p.lo
	case gfx.KeyEnd:
		pos = p.hi
	default:
		return gfx.EventResult{}
	}
	moved := p.applyPosition(pos)
	return gfx.EventResult{Handled: true, Repaint: moved}
}

func (p *splitPane) paintDivider(d *ui.DrawContext) {
	theme := d.Theme
	pressed := d.State.Pressed || p.dragging
	hovered := d.State.Hovered
	line, thickness := theme.Border, float32(1)
	switch {
	case pressed:
		line, thickness = theme.Primary, 3
	case hovered:
		line, thickness = theme.Ring, 3
	}
	r := d.Rect
	var bar gfx.Rect
	if !p.vertical {
		bar = gfx.Rect{X: r.X + (r.Width-thickness)/2, Y: r.Y, Width: thickness, Height: r.Height}
	} else {
		bar = gfx.Rect{X: r.X, Y: r.Y + (r.Height-thickness)/2, Width: r.Width, Height: thickness}
	}
	if d.State.FocusVisible {
		ring := theme.Ring
		ring.Alpha *= 0.5
		d.Canvas.Rounded(gfx.Rect{X: bar.X - 1, Y: bar.Y - 1, Width: bar.Width + 2, Height: bar.Height + 2}, 2, ring)
	}
	if thickness > 1 {
		d.Canvas.Rounded(bar, 1, line)
	} else {
		d.Canvas.Fill(bar, line)
	}
}
