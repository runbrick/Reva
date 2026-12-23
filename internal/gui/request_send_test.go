package gui

import (
	"context"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestRequestSendSplitCaptionAndKeyboard(t *testing.T) {
	for _, variant := range []struct{ lang, theme, caption string }{
		{"zh", "light", "发送"}, {"zh", "dark", "发送"},
		{"en", "light", "Send"}, {"en", "dark", "Send"},
	} {
		t.Run(variant.lang+"/"+variant.theme, func(t *testing.T) {
			svc := fake.New()
			settings := model.DefaultSettings()
			settings.Language, settings.Theme, settings.FontSize = variant.lang, variant.theme, "large"
			authMust(t, svc.Settings.Save(settings))
			h := newHarness(t, svc)
			studioResize(t, h, 960, 600)
			labels := h.App.S.Request
			primary := tabsHit(t, h, labels.SendAccessible)
			more := tabsHit(t, h, labels.SendMenu)
			var found bool
			for _, label := range h.D.Snapshot().Labels {
				b := label.Bounds
				if b.X >= primary.Bounds.X && b.X < more.Bounds.X && b.Y >= primary.Bounds.Y && b.Y < primary.Bounds.Y+primary.Bounds.Height {
					if label.Value != variant.caption {
						t.Fatalf("painted Send caption = %q, want %q", label.Value, variant.caption)
					}
					found = true
				}
			}
			if !found || primary.ID == more.ID || primary.Role != gfx.RoleButton || more.Role != gfx.RoleButton {
				t.Fatal("split action needs its caption and two accessible buttons")
			}

			calls := requestCapture(h)
			h.click(labels.URL)
			for tries := 0; h.D.Snapshot().Focused != primary.ID && tries < len(h.D.Snapshot().Hits); tries++ {
				authMust(t, h.D.Key(gfx.KeyTab, 0))
			}
			if h.D.Snapshot().Focused != primary.ID {
				t.Fatal("Tab did not reach Send")
			}
			authMust(t, h.D.Key(gfx.KeyTab, 0))
			if h.D.Snapshot().Focused != more.ID {
				t.Fatal("Tab did not move from Send to its arrow")
			}
			authMust(t, h.D.Key(gfx.KeyEnter, 0))
			if !h.App.requestTab(h.App.Active()).menu {
				t.Fatal("Enter on arrow did not open menu")
			}
			authMust(t, h.D.Key(gfx.KeyEscape, 0))
			if h.App.requestTab(h.App.Active()).menu || h.D.Snapshot().Focused != more.ID || h.App.Active().Sending || len(calls) != 0 {
				t.Fatal("Escape did not restore arrow focus without sending")
			}

			authMust(t, h.D.Key(gfx.KeyTab, gfx.ModifierShift))
			if h.D.Snapshot().Focused != primary.ID {
				t.Fatal("Shift-Tab did not restore primary focus")
			}
			authMust(t, h.D.Key(gfx.KeyEnter, 0))
			h.waitFor("keyboard send", func() bool { return h.App.Active().Response != nil })
			if len(calls) != 1 {
				t.Fatalf("primary keyboard activation calls = %d, want 1", len(calls))
			}
			if _, opened := h.D.LastSaveFileRequest(); opened {
				t.Fatal("ordinary Send opened a file picker")
			}
		})
	}
}

func TestRequestSendMenuClipboardImportWithoutSend(t *testing.T) {
	h := newHarness(t)
	requestEnglish(h)
	calls := requestCapture(h)
	tab := h.App.Active()
	draft := tab.Request
	h.D.SetClipboard(`curl 'https://example.test/orders' -d '{"count":3}'`)
	h.click(h.App.S.Request.SendMenu)
	collectionsOption(h, h.App.S.Import.ClipboardCurl)
	h.waitFor("clipboard cURL review", func() bool { return h.App.importer.preview != nil })
	if !h.App.importer.open || !reflect.DeepEqual(tab.Request, draft) || tab.Sending || len(calls) != 0 {
		t.Fatal("clipboard import changed or sent the current draft")
	}
	h.click(h.App.S.Import.Submit)
	if h.App.Active().Request.URL != "https://example.test/orders" || h.App.Active().Sending || len(calls) != 0 {
		t.Fatal("clipboard import did not open an unsent request")
	}
}

func TestRequestSendSplitCancelAndRetry(t *testing.T) {
	h := newHarness(t)
	requestEnglish(h)
	tab, labels := h.App.Active(), h.App.S.Request
	tab.Request.URL = "https://example.test/orders"
	draft := tab.Request
	original := tabsHit(t, h, labels.SendAccessible)
	more := tabsHit(t, h, labels.SendMenu)
	oldCanceled, oldRelease, oldReturned := make(chan struct{}), make(chan struct{}), make(chan struct{})
	release := sync.OnceFunc(func() { close(oldRelease) })
	t.Cleanup(release)
	var calls atomic.Int32
	h.Svc.Requests.(*fake.Requests).Fn = func(ctx context.Context, req model.Request) (model.Response, error) {
		if calls.Add(1) == 1 {
			<-ctx.Done()
			close(oldCanceled)
			<-oldRelease
			defer close(oldReturned)
			return model.Response{StatusCode: 200, Body: []byte("stale")}, nil
		}
		return model.Response{StatusCode: 201, Body: []byte("current")}, nil
	}

	authMust(t, h.D.Key(gfx.KeyEnter, ui.Primary))
	h.waitFor("first transport call", func() bool { return calls.Load() == 1 && tab.Sending })
	cancel := tabsHit(t, h, labels.Cancel)
	if cancel.ID != original.ID || cancel.Bounds != original.Bounds || tabsHit(t, h, labels.SendMenu).Bounds != more.Bounds {
		t.Fatal("Cancel moved or replaced the primary control")
	}
	job := tab.job
	authMust(t, h.D.Key(gfx.KeyEnter, ui.Primary))
	if tab.job != job || calls.Load() != 1 {
		t.Fatal("send shortcut restarted the pending request")
	}
	requestClickNth(h, labels.Cancel, 0)
	h.waitFor("transport cancellation", func() bool { return requestSendSignal(oldCanceled) })
	if tab.Sending || !reflect.DeepEqual(tab.Request, draft) || tabsHit(t, h, labels.SendAccessible).Bounds != original.Bounds {
		t.Fatal("cancel did not restore Send in place with the same draft")
	}
	h.click(labels.SendAccessible)
	h.waitFor("retry response", func() bool { return !tab.Sending && tab.Response != nil })
	release()
	h.waitFor("old transport returning late", func() bool { return requestSendSignal(oldReturned) })
	h.pump()
	if calls.Load() != 2 || tab.Response.StatusCode != 201 || string(tab.Response.Body) != "current" || len(h.Svc.History.List()) != 1 {
		t.Fatalf("unexpected result after retry: calls=%d response=%+v", calls.Load(), tab.Response)
	}
}

func requestSendSignal(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}
