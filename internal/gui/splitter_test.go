package gui

import (
	"context"
	"fmt"
	"math"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type blockingRequestSender struct {
	release chan struct{}
}

func (s *blockingRequestSender) Send(ctx context.Context, _ model.Request, _ []model.KV) (model.Response, error) {
	select {
	case <-s.release:
		return model.Response{StatusCode: 200, Status: "200 OK", Body: []byte(`{"ok":true}`)}, nil
	case <-ctx.Done():
		return model.Response{}, ctx.Err()
	}
}

func TestWorkbenchCardsHaveSquareCorners(t *testing.T) {
	for _, layout := range []string{model.WorkbenchLayoutHorizontal, model.WorkbenchLayoutVertical} {
		t.Run(layout, func(t *testing.T) {
			svc := fake.New()
			s := model.DefaultSettings()
			s.WorkbenchLayout = layout
			authMust(t, svc.Settings.Save(s))

			h := newHarness(t, svc)
			collectionsPaint(h)
			collectionsPaint(h)

			snap := h.D.Snapshot()
			workbenchLeft := RailWidth + h.App.sideSplit.Pos
			urlY := tabsHit(t, h, h.App.S.Request.URL).Bounds.Y
			reqTabY := tabsHit(t, h, h.App.S.Request.Params).Bounds.Y
			for _, prim := range snap.Primitives {
				if prim.Bounds.X < workbenchLeft || prim.Radius <= 0 {
					continue
				}
				// Outer workbench containers sit at the workbench card edges (MarginX=10)
				// and span the full URL bar width or full pane height; they must have square corners.
				isURLCard := prim.Bounds.X <= workbenchLeft+20 && prim.Bounds.Width > 800 && prim.Bounds.Y <= urlY && prim.Bounds.Y+prim.Bounds.Height >= urlY
				isPaneCard := prim.Bounds.Width > 220 && prim.Bounds.Height > 140 && prim.Bounds.Y <= reqTabY+4 && prim.Bounds.Y+prim.Bounds.Height >= reqTabY+100
				if isURLCard || isPaneCard {
					t.Fatalf("workbench card still has rounded corners (radius=%v): bounds=%+v", prim.Radius, prim.Bounds)
				}
			}
		})
	}
}

func TestWorkbenchSplitterDragIsFixedAcrossRequestStates(t *testing.T) {
	t.Run("horizontal", func(t *testing.T) {
		svc := fake.New()
		sender := &blockingRequestSender{release: make(chan struct{})}
		svc.Requests = sender
		t.Cleanup(func() { close(sender.release) })
		h := newHarness(t, svc)
		collectionsPaint(h)
		collectionsPaint(h)

		initialSideX := tabsHit(t, h, h.App.S.Shell.SidebarLabel).Bounds.X
		splitHit := tabsHit(t, h, h.App.S.Shell.SplitLabel).Bounds
		startPos := h.App.mainSplitH.Pos
		startX := splitHit.X + splitHit.Width/2
		midY := splitHit.Y + splitHit.Height/2

		// Drag divider 110px left in smooth steps.
		if err := h.D.Press(startX, midY, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		for _, dx := range []float32{-30, -70, -110} {
			if err := h.D.Move(startX+dx, midY); err != nil {
				t.Fatal(err)
			}
		}
		if err := h.D.Release(startX-110, midY, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}

		wantPos := startPos - 110
		if math.Abs(float64(h.App.mainSplitH.Pos-wantPos)) > 1 {
			t.Fatalf("after drag mainSplitH.Pos = %v, want %v", h.App.mainSplitH.Pos, wantPos)
		}
		draggedSplitX := tabsHit(t, h, h.App.S.Shell.SplitLabel).Bounds.X
		if math.Abs(float64(draggedSplitX-(splitHit.X-110))) > 1 {
			t.Fatalf("divider did not track pointer 1:1: got X=%v, want %v", draggedSplitX, splitHit.X-110)
		}

		assertLocked := func(stage string) {
			t.Helper()
			collectionsPaint(h)
			collectionsPaint(h)
			gotSplitX := tabsHit(t, h, h.App.S.Shell.SplitLabel).Bounds.X
			gotSideX := tabsHit(t, h, h.App.S.Shell.SidebarLabel).Bounds.X
			if gotSplitX != draggedSplitX {
				t.Fatalf("%s: horizontal splitter drifted from X=%v to X=%v (Pos=%v)", stage, draggedSplitX, gotSplitX, h.App.mainSplitH.Pos)
			}
			if gotSideX != initialSideX {
				t.Fatalf("%s: sidebar splitter drifted from X=%v to X=%v (sidePos=%v)", stage, initialSideX, gotSideX, h.App.sideSplit.Pos)
			}
			if problems := headless.CheckLayout(h.D.Snapshot()); len(problems) > 0 {
				t.Fatalf("%s: layout problems: %+v", stage, problems)
			}
		}

		tab := h.App.Active()
		longErr := `send request: Get "http://http//119.3.193.162:7688/api_check/web/index.php?r=index/get-data-pack-info&platform=red_web&project_name=F3_org&biz_date=2026_12_06": dial tcp: lookup http: no such host`

		// 1. Sending state (real in-flight request)
		tab.Request.URL = "https://example.test/ping"
		h.App.Send(tab)
		assertLocked("sending")
		h.App.Cancel(tab)

		// 2. Script failure pane with long unbroken URL error + console logs (matches user screenshot)
		tab.Response = nil
		tab.Err = longErr
		h.App.scriptTab(tab).logs = []string{
			"timestamp: 1797474203",
			"sign: f6df74e179133fa7a7157cd9cac6691f387828e7c3542e063d6e04d86407b453",
		}
		assertLocked("scriptFailurePane-long-error")

		// 3. Regular transport error pane (no script logs)
		h.App.scriptTab(tab).logs = nil
		assertLocked("responsePane-long-error")

		// 4. 200 OK JSON response with headers & cookies
		tab.Err = ""
		tab.Response = &model.Response{
			StatusCode: 200,
			Status:     "200 OK",
			Headers: []model.KV{
				{Key: "Content-Type", Value: "application/json; charset=utf-8"},
				{Key: "X-Very-Long-Header-Value", Value: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
			},
			Body: []byte(`{"status":"ok","url":"https://example.test/very/long/path/that/exceeds/pane/width","items":[1,2,3]}`),
		}
		assertLocked("json-response")

		// 5. Response headers tab
		h.click(h.App.S.Response.Headers)
		assertLocked("response-headers")

		// 6. Empty state again
		tab.Response = nil
		assertLocked("empty-again")

		// 7. New tab and back
		h.App.NewTab()
		assertLocked("new-tab")
		h.App.active = 0
		assertLocked("back-to-first-tab")
	})

	t.Run("vertical", func(t *testing.T) {
		svc := fake.New()
		s := model.DefaultSettings()
		s.WorkbenchLayout = model.WorkbenchLayoutVertical
		authMust(t, svc.Settings.Save(s))

		h := newHarness(t, svc)
		collectionsPaint(h)
		collectionsPaint(h)

		splitHit := tabsHit(t, h, h.App.S.Shell.SplitLabel).Bounds
		startPos := h.App.mainSplit.Pos
		midX := splitHit.X + splitHit.Width/2
		startY := splitHit.Y + splitHit.Height/2

		if err := h.D.Press(midX, startY, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		if err := h.D.Move(midX, startY-80); err != nil {
			t.Fatal(err)
		}
		if err := h.D.Release(midX, startY-80, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}

		wantPos := startPos - 80
		if math.Abs(float64(h.App.mainSplit.Pos-wantPos)) > 1 {
			t.Fatalf("after vertical drag mainSplit.Pos = %v, want %v", h.App.mainSplit.Pos, wantPos)
		}
		draggedSplitY := tabsHit(t, h, h.App.S.Shell.SplitLabel).Bounds.Y

		tab := h.App.Active()
		tab.Err = `send request: Get "http://example.test/very-long-error-url": dial tcp: lookup example.test: no such host`
		h.App.scriptTab(tab).logs = []string{"line1", "line2", "line3"}
		collectionsPaint(h)
		collectionsPaint(h)
		if gotY := tabsHit(t, h, h.App.S.Shell.SplitLabel).Bounds.Y; gotY != draggedSplitY {
			t.Fatalf("vertical splitter drifted on error state: got Y=%v, want %v", gotY, draggedSplitY)
		}

		tab.Err = ""
		h.App.scriptTab(tab).logs = nil
		tab.Response = &model.Response{StatusCode: 200, Status: "200 OK", Body: []byte(`{"ok":true}`)}
		collectionsPaint(h)
		collectionsPaint(h)
		if gotY := tabsHit(t, h, h.App.S.Shell.SplitLabel).Bounds.Y; gotY != draggedSplitY {
			t.Fatalf("vertical splitter drifted on response state: got Y=%v, want %v", gotY, draggedSplitY)
		}
	})
}

func TestSplitterKeyboardAndResizeBehavior(t *testing.T) {
	h := newHarness(t)
	collectionsPaint(h)
	collectionsPaint(h)

	before := h.App.mainSplitH.Pos
	h.click(h.App.S.Shell.SplitLabel)
	if err := h.D.Key(gfx.KeyRight, 0); err != nil {
		t.Fatal(err)
	}
	if h.App.mainSplitH.Pos != before+splitKeyboardStep {
		t.Fatalf("KeyRight moved Pos to %v, want %v", h.App.mainSplitH.Pos, before+splitKeyboardStep)
	}
	if err := h.D.Key(gfx.KeyHome, 0); err != nil {
		t.Fatal(err)
	}
	if h.App.mainSplitH.Pos != 240 {
		t.Fatalf("KeyHome moved Pos to %v, want min 240", h.App.mainSplitH.Pos)
	}
	if err := h.D.Key(gfx.KeyEnd, 0); err != nil {
		t.Fatal(err)
	}
	wantHi := h.App.mainSplitH.Span - splitDividerThickness - 240
	if math.Abs(float64(h.App.mainSplitH.Pos-wantHi)) > 1 {
		t.Fatalf("KeyEnd moved Pos to %v, want %v", h.App.mainSplitH.Pos, wantHi)
	}

	// Sidebar remembers preferred width across temporary narrow resize.
	h.App.sideSplit.Pos = 320
	collectionsPaint(h)
	if err := h.D.Resize(960, 700); err != nil {
		t.Fatal(err)
	}
	if h.App.sideSplit.Pos > 960-RailWidth-splitDividerThickness-640+1 {
		t.Fatalf("sidebar was not clamped in narrow window: Pos=%v", h.App.sideSplit.Pos)
	}
	if err := h.D.Resize(1400, 800); err != nil {
		t.Fatal(err)
	}
	if h.App.sideSplit.Pos != 320 {
		t.Fatalf("sidebar did not restore preferred width 320 after widening: got %v", h.App.sideSplit.Pos)
	}
}

func BenchmarkWorkbenchSplitterDrag(b *testing.B) {
	a := New(fake.New())
	a.Active().Response = &model.Response{
		StatusCode: 200,
		Status:     "200 OK",
		Headers:    []model.KV{{Key: "Content-Type", Value: "application/json"}},
		Body:       []byte(`{"status":"ok","items":[1,2,3,4,5]}`),
	}
	page := ui.NewPage(ui.PageConfig{View: a.Page, Theme: &a.theme})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 1280, Height: 800}), nil)
	if err != nil {
		b.Fatal(err)
	}
	defer driver.Close()

	var splitRect gfx.Rect
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == a.S.Shell.SplitLabel {
			splitRect = hit.Bounds
			break
		}
	}
	if splitRect.Width == 0 {
		b.Fatal("workbench splitter not found")
	}
	cx := splitRect.X + splitRect.Width/2
	cy := splitRect.Y + splitRect.Height/2
	if err := driver.Press(cx, cy, gfx.PointerButtonPrimary); err != nil {
		b.Fatal(err)
	}
	defer func() { _ = driver.Release(cx, cy, gfx.PointerButtonPrimary) }()

	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		dx := float32((i%80)-40) * 2
		if err := driver.Move(cx+dx, cy); err != nil {
			b.Fatal(fmt.Errorf("move %d: %w", i, err))
		}
	}
}
