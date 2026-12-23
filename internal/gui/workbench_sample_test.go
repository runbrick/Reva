package gui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestWorkbenchOrderSample(t *testing.T) {
	for _, config := range []struct {
		name, lang, theme, font string
		width, height           int
	}{
		{"narrow", "en", "light", "large", 960, 600},
		{"narrow-response", "en", "light", "large", 960, 600},
		{"errors", "zh", "dark", "medium", 960, 600},
		{"regular", "zh", "light", "medium", 1280, 800},
		{"wide", "en", "dark", "medium", 1440, 900},
	} {
		t.Run(config.name, func(t *testing.T) {
			t.Setenv(storage.EnvHome, t.TempDir())
			svc := fake.New()
			settings := model.DefaultSettings()
			settings.Language, settings.Theme, settings.FontSize = config.lang, config.theme, config.font
			authMust(t, svc.Settings.Save(settings))
			collection := workbenchOrderCollection(config.lang)
			authMust(t, svc.Collections.Save(collection))

			a := New(svc)
			a.sideSplit.Pos, a.mainSplitH.Ratio = 264, 0.5
			if config.name == "narrow-response" {
				// Exercise wrapped diagnostics even on platforms with narrower fonts.
				a.mainSplitH.Ratio = 0.62
			}
			draft := *collection.Items[0].Request
			a.OpenRequest(draft, collection.ID)
			tab := a.Active()
			a.requestTab(tab).section = requestBody
			page := ui.NewPage(ui.PageConfig{View: a.Page, Theme: &a.theme})
			session, err := headless.Open(desktop.Configure(page, app.Config{Width: config.width, Height: config.height}), nil, headless.Options{Scale: 1})
			authMust(t, err)
			t.Cleanup(session.Close)
			h := &harness{t: t, App: a, Svc: svc, D: session.Driver()}
			h.pump()

			frame := func(name string) {
				t.Helper()
				switch config.name {
				case "narrow-response":
					return
				case "narrow":
					if name != "created" && name != "timeout" && name != "failure" {
						return
					}
				case "errors":
					if name != "assertion" && name != "timeout" {
						return
					}
				case "regular":
					if name != "idle" && name != "waiting" && name != "canceled" && name != "failure" {
						return
					}
				case "wide":
					if name != "horizontal" && name != "vertical" {
						return
					}
				}
				if dir := os.Getenv("REVA_ORDER_CAPTURE_DIR"); dir != "" {
					authMust(t, session.Screenshot(filepath.Join(dir, config.name+"-"+name+".png")))
				}
			}
			measure := func(name string) {
				t.Helper()
				request := a.S.Request
				editor := requestField(h, request.BodyText, 0).Bounds
				url := requestField(h, request.URL, 0).Bounds
				send := tabsHit(t, h, request.SendAccessible).Bounds
				more := tabsHit(t, h, request.SendMenu).Bounds
				first, last, rows, font := workbenchOrderRows(h, editor)
				if first != 1 || rows < 1 || last != rows || a.sideSplit.Pos < 263 || a.sideSplit.Pos > 264 || len(a.requestTab(tab).jsonBody.view.SoftWrapOffsets(nil)) != 0 {
					t.Fatalf("sample geometry: sidebar=%v editor=%+v complete lines %d–%d (%d)", a.sideSplit.Pos, editor, first, last, rows)
				}
				t.Logf("%s: %dx%d %s %s %s, editor font %.0f px height %.0f px, complete lines %d–%d (%d), URL field %.0f px, Send %+v, options %+v",
					name, config.width, config.height, config.lang, config.theme, config.font, font, editor.Height, first, last, rows, url.Width, send, more)
				frame(name)
			}

			var calls atomic.Int32
			var reply atomic.Int32
			timeoutErr := context.DeadlineExceeded
			if config.name == "narrow-response" {
				// Include transport context so the error detail also wraps.
				timeoutErr = fmt.Errorf("POST /orders: %w", timeoutErr)
			}
			svc.Requests.(*fake.Requests).Fn = func(ctx context.Context, req model.Request) (model.Response, error) {
				calls.Add(1)
				if req.Method != draft.Method || req.URL != draft.URL || req.Body.Text != draft.Body.Text {
					return model.Response{}, fmt.Errorf("unexpected sample request")
				}
				switch reply.Load() {
				case 0:
					<-ctx.Done()
					return model.Response{}, ctx.Err()
				case 1:
					return orderSampleResponse(201, "201 Created", 3), nil
				case 2:
					return orderSampleResponse(200, "200 OK", 2), nil
				default:
					return model.Response{}, timeoutErr
				}
			}
			labels := a.S.Request
			diagnostics := i18n.ResponseDiagnosticsFor(a.S.Lang)
			measure("idle")
			h.click(labels.SendAccessible)
			h.waitFor("waiting request", func() bool { return calls.Load() == 1 && h.shows(a.S.Response.Sending) })
			t.Logf("waiting: Cancel %+v, options %+v", tabsHit(t, h, labels.Cancel).Bounds, tabsHit(t, h, labels.SendMenu).Bounds)
			frame("waiting")
			requestClickNth(h, labels.Cancel, 0)
			h.waitFor("canceled request", func() bool { return !tab.Sending })
			measure("canceled")
			if !reflect.DeepEqual(tab.Request, draft) {
				t.Fatal("cancel changed the order draft")
			}

			for step, status := range []int{201, 200, 0} {
				reply.Store(int32(step + 1))
				h.click(labels.SendAccessible)
				h.waitFor("order outcome", func() bool { return !tab.Sending })
				if calls.Load() != int32(step+2) {
					t.Fatalf("outcome %d: got %d calls, want %d", status, calls.Load(), step+2)
				}
				if status == 0 {
					if tab.Response != nil || tab.Err != timeoutErr.Error() {
						t.Fatalf("expected timeout without an HTTP response, got response=%+v error=%q", tab.Response, tab.Err)
					}
					for _, message := range []string{diagnostics.Timeout, timeoutErr.Error()} {
						if !orderSampleShowsMessage(h, message) {
							t.Fatalf("timeout pane did not show %q", message)
						}
					}
					more := tabsHit(t, h, labels.SendMenu)
					authMust(t, h.D.Key(gfx.KeyTab, 0))
					// Focus can start on Send or be cleared by the response redraw.
					for tries := 0; h.D.Snapshot().Focused != more.ID && tries < len(h.D.Snapshot().Hits); tries++ {
						authMust(t, h.D.Key(gfx.KeyTab, 0))
					}
					if h.D.Snapshot().Focused != more.ID {
						t.Fatal("send options unreachable after timeout")
					}
					t.Log("timeout: error pane visible, Send options keyboard focused")
					frame("timeout")
					continue
				}
				if tab.Response == nil || tab.Response.StatusCode != status || len(tab.Tests) != 1 || tab.Tests[0].Passed != (status == 201) {
					t.Fatalf("outcome %d: response=%+v tests=%+v error=%q", status, tab.Response, tab.Tests, tab.Err)
				}
				if status == 201 {
					measure("created")
					if config.name == "wide" {
						response := tab.Response
						for _, layout := range []struct{ label, value string }{
							{a.S.Settings.LayoutVertical, model.WorkbenchLayoutVertical},
							{a.S.Settings.LayoutHorizontal, model.WorkbenchLayoutHorizontal},
						} {
							h.click(a.S.Settings.Title)
							h.click(layout.label)
							h.click(a.S.Shell.APIs)
							h.pump()
							if a.workbenchLayout != layout.value || svc.Settings.Get().WorkbenchLayout != layout.value ||
								tab != a.Active() || tab.Response != response || !reflect.DeepEqual(tab.Request, draft) {
								t.Fatal("switching layouts lost the draft, response, or layout preference")
							}
							measure(layout.value)
							for _, action := range []string{labels.Format, a.S.P3.EditorFoldAll, a.S.P3.EditorFind, labels.SendMenu} {
								t.Logf("%s: %s %+v", layout.value, action, tabsHit(t, h, action).Bounds)
							}
						}
					}
				} else {
					if !orderSampleShowsMessage(h, fmt.Sprintf(diagnostics.SuccessfulWithFailures, 1)) {
						t.Fatal("order response did not report its failed assertion")
					}
					frame("failure")
					h.click(diagnostics.ViewTests)
					summary := fmt.Sprintf(a.S.Scripts.PassedSummary, 0, 1)
					if !h.shows(summary) || !h.shows("200 OK") {
						t.Fatal("HTTP status and assertion failure summary must both be visible")
					}
					t.Logf("assertion: 200 OK, %s", summary)
					frame("assertion")
				}
			}
			t.Logf("calls: wait/cancel=1, created=2, assertion=3, timeout=%d", calls.Swap(0))
		})
	}
}

// Viva emits one label per painted line and can consume spaces at wrap points.
func orderSampleShowsMessage(h *harness, want string) bool {
	var painted strings.Builder
	for _, label := range h.D.Snapshot().Labels {
		painted.WriteString(strings.ReplaceAll(label.Value, " ", ""))
	}
	return strings.Contains(painted.String(), strings.ReplaceAll(want, " ", ""))
}

func workbenchOrderCollection(lang string) model.Collection {
	name := "商城 API"
	names := []string{"创建订单", "查询订单详情", "查询订单列表", "修改收货地址", "取消订单"}
	if lang == "en" {
		name = "Store API"
		names = []string{"Create order", "Get order", "List orders", "Update shipping address", "Cancel order"}
	}
	collection := model.Collection{ID: "order-sample", Name: name, Version: model.SchemaVersion}
	for i, route := range []struct{ method, path string }{
		{"POST", "/orders"}, {"GET", "/orders/42"}, {"GET", "/orders"}, {"PATCH", "/orders/42/shipping"}, {"DELETE", "/orders/42"},
	} {
		req := &model.Request{ID: fmt.Sprintf("order-%d", i), Name: names[i], Method: model.Method(route.method), URL: "https://api.test.example" + route.path}
		if i == 0 {
			var body strings.Builder
			body.WriteString("{\n  \"sku\": \"RP\",\n  \"count\": 3,\n  \"ccy\": \"CNY\",\n")
			for line := 5; line <= 29; line++ {
				fmt.Fprintf(&body, "  \"k%02d\": %d", line, line)
				if line < 29 {
					body.WriteByte(',')
				}
				body.WriteByte('\n')
			}
			body.WriteByte('}')
			req.Body = model.Body{Mode: model.BodyJSON, Text: body.String()}
			req.TestScript = `pm.test("order count", () => { pm.expect(pm.response.json().order.count).to.equal(3); });`
		}
		collection.Items = append(collection.Items, model.Item{ID: req.ID, Name: req.Name, Type: model.ItemRequest, Request: req})
	}
	return collection
}

func orderSampleResponse(code int, status string, count int) model.Response {
	body := []byte(fmt.Sprintf(`{"status":"ok","order":{"id":"42","product":"Reva Pro","count":%d,"currency":"CNY","state":"created"}}`, count))
	return model.Response{StatusCode: code, Status: status, Body: body, Size: int64(len(body)), Duration: 82 * time.Millisecond,
		Headers: []model.KV{{Key: "Content-Type", Value: "application/json"}}}
}

// The fixture has no wrapped lines. Count gutter rows fully inside the paint clip.
func workbenchOrderRows(h *harness, editor gfx.Rect) (first, last, count int, font float32) {
	for _, label := range h.D.Snapshot().Labels {
		b := label.Bounds
		if !label.Mono || b.X < editor.X || b.X > editor.X+Space6 ||
			b.Y < editor.Y || b.Y+b.Height > editor.Y+editor.Height ||
			(label.Clipped && (b.Y < label.Clip.Y || b.Y+b.Height > label.Clip.Y+label.Clip.Height)) {
			continue
		}
		line, err := strconv.Atoi(strings.TrimSpace(label.Value))
		if err == nil {
			if count == 0 {
				first = line
			}
			last, font = line, label.FontSize
			count++
		}
	}
	return
}
