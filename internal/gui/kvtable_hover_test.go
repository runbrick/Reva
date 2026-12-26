package gui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/model"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestKVTableHoverKeepsRowsAndActionsStable(t *testing.T) {
	ui.MemoCheck(true)
	t.Cleanup(func() { ui.MemoCheck(false) })
	for _, tc := range []struct {
		name  string
		width int
	}{
		{"query", 1440},
		{"narrow query", 1080},
		{"headers", 1080},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			requestEnglish(h)
			tab := h.App.Active()
			rows := &tab.Request.Params
			rowLabel := h.App.S.Request.ParamName
			if tc.name == "headers" {
				rows = &tab.Request.Headers
				rowLabel = h.App.S.Request.HeaderName
				h.click(h.App.S.Request.Headers)
			}
			for i := range 5 {
				*rows = append(*rows, model.KV{Key: fmt.Sprintf("key%d", i), Value: "2026-12-18 03:00:00"})
			}
			if err := h.D.Resize(tc.width, 800); err != nil {
				t.Fatal(err)
			}
			base := h.D.Snapshot()
			tableHits := func(frame app.Snapshot) []gfx.Hit {
				var hits []gfx.Hit
				for _, hit := range frame.Hits {
					if hit.Label == rowLabel || hit.Label == h.App.S.Common.Delete ||
						hit.Label == h.App.S.Common.Value || hit.Label == h.App.S.Request.Description ||
						hit.Label == h.App.S.Common.Key {
						hits = append(hits, hit)
					}
				}
				return hits
			}
			var rowBoxes, checks, deletes, values []gfx.Hit
			for _, hit := range tableHits(base) {
				switch {
				case hit.Label == rowLabel:
					rowBoxes = append(rowBoxes, hit)
				case hit.Role == gfx.RoleCheckbox:
					checks = append(checks, hit)
				case hit.Label == h.App.S.Common.Delete:
					deletes = append(deletes, hit)
				case hit.Label == h.App.S.Common.Value:
					values = append(values, hit)
				}
			}
			if len(rowBoxes) != 5 || len(checks) != 5 || len(deletes) != 5 || len(values) != 5 {
				t.Fatalf("found %d rows, %d checkboxes, %d delete buttons, %d values", len(rowBoxes), len(checks), len(deletes), len(values))
			}
			wantLayout := tableHits(base)
			checkFrame := func(step string, hovered gfx.ID, visible ...int) {
				t.Helper()
				frame := h.D.Snapshot()
				if !slices.EqualFunc(tableHits(frame), wantLayout, func(a, b gfx.Hit) bool {
					return a.ID == b.ID && a.Bounds == b.Bounds
				}) {
					t.Errorf("%s: table hit identities or bounds changed", step)
				}
				if !hovered.IsZero() && frame.Hovered != hovered {
					t.Errorf("%s: pointer routed to %v, want %v", step, frame.Hovered, hovered)
				}
				if got := kvVisibleDeleteIcons(frame, deletes); !slices.Equal(got, visible) {
					t.Errorf("%s: visible delete icons on rows %v, want %v", step, got, visible)
				}
				var highlighted []int
				for i, row := range rowBoxes {
					if slices.ContainsFunc(frame.Primitives, func(p app.Primitive) bool {
						if p.Color != h.App.theme.Hover {
							return false
						}
						y := row.Bounds.Y + row.Bounds.Height/2
						if p.Kind == app.TrianglePrimitive {
							// The rounded table clip can turn the last row's fill into triangles.
							return p.Points[0] == (gfx.Point{X: row.Bounds.X + row.Bounds.Width/2, Y: y})
						}
						return p.Kind == app.RectanglePrimitive && p.Bounds == row.Bounds
					}) {
						highlighted = append(highlighted, i)
					}
				}
				if !slices.Equal(highlighted, visible) {
					t.Errorf("%s: highlighted rows %v, want %v", step, highlighted, visible)
				}
			}
			move := func(step string, x, y float32, hovered gfx.ID, visible ...int) {
				t.Helper()
				if err := h.D.Move(x, y); err != nil {
					t.Fatal(err)
				}
				checkFrame(step, hovered, visible...)
				for range 3 {
					if err := h.D.Advance(16 * time.Millisecond); err != nil {
						t.Fatal(err)
					}
					if err := h.D.Paint(); err != nil {
						t.Fatal(err)
					}
					checkFrame(step+" (stationary)", hovered, visible...)
				}
			}
			checkFrame("initial", gfx.ID{})
			for i, row := range rowBoxes {
				y := row.Bounds.Y + row.Bounds.Height/2
				move(fmt.Sprintf("left gutter %d", i), (row.Bounds.X+checks[i].Bounds.X)/2, y, row.ID, i)
				for _, control := range []gfx.Hit{checks[i], values[i], deletes[i]} {
					x := control.Bounds.X + control.Bounds.Width/2
					move(fmt.Sprintf("%s %d", control.Label, i), x, y, control.ID, i)
				}
				if i+1 < len(rowBoxes) {
					next := rowBoxes[i+1]
					move("divider", deletes[i].Bounds.X+3, (row.Bounds.Y+row.Bounds.Height+next.Bounds.Y)/2, gfx.ID{})
					move("next delete button", deletes[i+1].Bounds.X+3, next.Bounds.Y+next.Bounds.Height/2, deletes[i+1].ID, i+1)
				}
			}
			move("outside table", rowBoxes[0].Bounds.X+3, rowBoxes[0].Bounds.Y-8, gfx.ID{})
			move("reenter table", deletes[0].Bounds.X+3, deletes[0].Bounds.Y+3, deletes[0].ID, 0)
			if err := h.D.Leave(); err != nil {
				t.Fatal(err)
			}
			checkFrame("outside window", gfx.ID{})

			seen := make(map[gfx.ID]bool)
			for _, row := range rowBoxes {
				if seen[row.ID] {
					t.Errorf("duplicate row hit identity %v", row.ID)
				}
				seen[row.ID] = true
			}
			click := func(hit gfx.Hit) {
				t.Helper()
				bounds := hit.Bounds
				if err := h.D.Click(bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2); err != nil {
					t.Fatal(err)
				}
			}
			click(checks[1])
			if !(*rows)[1].Disabled || (*rows)[0].Disabled {
				t.Fatalf("checkbox targeted the wrong row: %+v", *rows)
			}
			click(deletes[2])
			if len(*rows) != 4 || (*rows)[2].Key != "key3" {
				t.Fatalf("delete targeted the wrong row: %+v", *rows)
			}
			if !slices.ContainsFunc(h.D.Snapshot().Hits, func(hit gfx.Hit) bool {
				return hit.ID == deletes[3].ID && hit.Bounds == deletes[2].Bounds
			}) {
				t.Fatal("row below deleted row did not keep its delete button identity")
			}
			click(values[1])
			if err := h.D.Type("x"); err != nil {
				t.Fatal(err)
			}
			if (*rows)[1].Value == "2026-12-18 03:00:00" {
				t.Fatal("surviving row value did not edit")
			}
		})
	}
}

func kvVisibleDeleteIcons(frame app.Snapshot, buttons []gfx.Hit) []int {
	var visible []int
	for i, button := range buttons {
		bounds := button.Bounds
		// The icon is painted as triangles, even while its button keeps the
		// same hit rectangle at zero opacity.
		if slices.ContainsFunc(frame.Primitives, func(p app.Primitive) bool {
			point := p.Points[0]
			return p.Kind == app.TrianglePrimitive && p.Color.Alpha > 0 &&
				point.X >= bounds.X && point.X < bounds.X+bounds.Width &&
				point.Y >= bounds.Y && point.Y < bounds.Y+bounds.Height
		}) {
			visible = append(visible, i)
		}
	}
	return visible
}
