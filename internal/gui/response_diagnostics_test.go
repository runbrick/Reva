package gui

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestResponseDiagnosticsAcrossSendsAndTabs(t *testing.T) {
	for _, variant := range []struct {
		theme string
		lang  i18n.Lang
	}{{"light", i18n.En}, {"dark", i18n.Zh}} {
		t.Run(variant.theme, func(t *testing.T) {
			t.Setenv("REVA_HOME", t.TempDir())
			svc := fake.New()
			settings := svc.Settings.Get()
			settings.Theme, settings.Language = variant.theme, string(variant.lang)
			if err := svc.Settings.Save(settings); err != nil {
				t.Fatal(err)
			}
			var calls atomic.Int32
			svc.Requests.(*fake.Requests).Fn = func(_ context.Context, req model.Request) (model.Response, error) {
				if strings.HasSuffix(req.URL, "/other") {
					return model.Response{}, fmt.Errorf("untyped timeout: x509: example detail")
				}
				switch calls.Add(1) {
				case 1:
					return model.Response{}, fmt.Errorf("wrapped: %w", context.DeadlineExceeded)
				case 2:
					return model.Response{StatusCode: 401, Status: "401 Unauthorized",
						Body: []byte("auth-body-evidence")}, nil
				case 3:
					return model.Response{StatusCode: 200, Status: "200 OK",
						Body: []byte("{\"keep\":true}")}, nil
				default:
					return model.Response{StatusCode: 204, Status: "204 No Content",
						Headers: []model.KV{{Key: "X-Cleared", Value: "yes"}}}, nil
				}
			}
			h := newHarness(t, svc)
			h.App.S = i18n.For(variant.lang)
			tab := h.App.Active()
			tab.Dirty = true
			tab.Request.Method, tab.Request.URL = model.MethodPost, "https://example.test/order"
			tab.Request.TestScript = `
				for (let i = 0; i < 50; i++) pm.test("pass " + i, () => {});
				pm.test("first failed assertion", () => pm.expect(pm.response.code).to.equal(204));
				pm.test("second failed assertion", () => pm.expect(pm.response.code).to.equal(204));
			`
			tab.Request.ID, tab.CollectionID = "order", "shop"
			tab.Request.Auth.Type = model.AuthInherit
			if err := svc.Collections.Save(model.Collection{
				ID: "shop", Name: "Shop", Auth: model.Auth{Type: model.AuthBearer, Token: "fixture-token"},
				Items: []model.Item{{Type: model.ItemRequest, ID: tab.Request.ID, Request: &tab.Request}},
			}); err != nil {
				t.Fatal(err)
			}
			labels := i18n.ResponseDiagnosticsFor(variant.lang)
			send := func() {
				t.Helper()
				responsePaint(h)
				h.click(h.App.S.Request.Send)
				h.waitFor("completed send", func() bool { return !h.App.Active().Sending })
				h.pump()
			}
			show := func(label string) {
				t.Helper()
				if !h.shows(label) {
					t.Fatalf("missing %q; hits: %q", label, h.hitLabels())
				}
			}
			send()
			show(labels.Timeout)
			h.click(labels.ViewTimeout)
			if h.App.requestTab(tab).section != requestSettings || calls.Load() != 1 {
				t.Fatal("timeout navigation did not open request settings without sending")
			}
			send()
			show(labels.Unauthorized)
			show("auth-body-evidence")
			h.click(labels.ViewAuth)
			if !h.App.request.preview.open || h.App.request.preview.tabID != tab.ID || calls.Load() != 2 {
				t.Fatal("401 navigation did not open the current request preview without sending")
			}
			show(fmt.Sprintf(h.App.S.Request.AuthFromCollection, h.App.requestAuthTypeLabel(model.AuthBearer), "Shop"))
			h.click(h.App.S.Common.Close)
			h.click(fmt.Sprintf(labels.ViewFailedTests, 2))
			show("first failed assertion")

			send()
			show("200 OK")
			show(fmt.Sprintf(labels.SuccessfulWithFailures, 2))
			responseClickTab(h, h.App.S.Response.Body)
			show("keep")
			if dir := os.Getenv("REVA_DIAGNOSTICS_CAPTURE_DIR"); dir != "" {
				page := ui.NewPage(ui.PageConfig{View: h.App.Page, Theme: &h.App.theme})
				session, err := headless.Open(desktop.Configure(page, app.Config{Width: 1586, Height: 992}), nil, headless.Options{Scale: 1})
				if err != nil {
					t.Fatal(err)
				}
				err = session.Screenshot(filepath.Join(dir, fmt.Sprintf("assertions-%s-%s.png", variant.lang, variant.theme)))
				session.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
			h.click(labels.ViewTests)
			show("first failed assertion")

			other := h.App.NewTab()
			other.Request.URL = "https://example.test/other"
			send()
			show(labels.TransportFailure)
			show("untyped timeout: x509: example detail")
			if h.shows(labels.Timeout) || h.shows(h.App.S.Response.TLSErrorTitle) {
				t.Fatal("generic failure was classified from its text")
			}

			h.App.active = h.App.requestTabIndex(tab.ID)
			responsePaint(h)
			show(fmt.Sprintf(labels.SuccessfulWithFailures, 2))
			send()
			show(labels.NoContent)
			if h.shows(labels.ViewTests) || h.shows(labels.Unauthorized) || h.shows(labels.Timeout) {
				t.Fatal("204 retained a stale diagnostic")
			}
			h.click(labels.ViewHeaders)
			show("X-Cleared")
			if calls.Load() != 4 || !tab.Dirty || tab.Request.URL != "https://example.test/order" {
				t.Fatal("navigation replayed a POST or changed the draft")
			}
			h.App.active = h.App.requestTabIndex(other.ID)
			responsePaint(h)
			show(labels.TransportFailure)
		})
	}
}

func TestResponseDiagnosticsCancelAndResend(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	started := make(chan struct{})
	stopped := make(chan struct{})
	var calls atomic.Int32
	svc.Requests.(*fake.Requests).Fn = func(ctx context.Context, _ model.Request) (model.Response, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-ctx.Done()
			close(stopped)
			return model.Response{}, ctx.Err()
		}
		return model.Response{StatusCode: http.StatusOK, Status: "200 OK"}, nil
	}
	h := newHarness(t, svc)
	h.App.S = i18n.For(i18n.En)
	tab := h.App.Active()
	tab.Request.URL, tab.Dirty = "https://example.test/order", true
	responsePaint(h)
	h.click(h.App.S.Request.Send)
	h.waitFor("first send to start", func() bool {
		select {
		case <-started:
			return true
		default:
			return false
		}
	})
	h.click(h.App.S.Request.Cancel)
	h.waitFor("first send to stop", func() bool {
		select {
		case <-stopped:
			return true
		default:
			return false
		}
	})
	labels := i18n.ResponseDiagnosticsFor(i18n.En)
	if !h.shows(labels.Canceled) || tab.Response != nil || !tab.Dirty || calls.Load() != 1 {
		t.Fatal("cancel did not preserve the draft and stop waiting")
	}
	h.click(h.App.S.Request.Send)
	h.waitFor("second send completed", func() bool { return tab.Response != nil })
	if h.shows(labels.Canceled) || !h.shows("200 OK") || calls.Load() != 2 {
		t.Fatal("successful resend retained the canceled result")
	}
}

func TestResponseDiagnosticsTimeoutTraceNavigation(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	var calls atomic.Int32
	svc.Requests.(*fake.Requests).Fn = func(_ context.Context, req model.Request) (model.Response, error) {
		calls.Add(1)
		return model.Response{Trace: &model.RequestTrace{Hops: []model.TraceHop{
			{Method: req.Method, URL: "https://example.test/attempted-hop", Error: "trace evidence"},
		}}}, context.DeadlineExceeded
	}
	h := newHarness(t, svc)
	h.App.S = i18n.For(i18n.En)
	labels := i18n.ResponseDiagnosticsFor(i18n.En)
	tab := h.App.Active()
	tab.Request.Method, tab.Request.URL = model.MethodPost, "https://example.test/request"
	tab.Request.PreScript = `console.log("before send")`
	responsePaint(h)
	h.click(h.App.S.Request.Send)
	h.waitFor("timeout with trace", func() bool { return !tab.Sending })
	if !h.shows(labels.Timeout) || !h.shows("before send") || h.shows(labels.ViewTimeout) || h.shows("trace evidence") {
		t.Fatal("unexpected timeout actions before trace navigation")
	}
	h.click(labels.ViewTrace)
	if !h.shows("trace evidence") || calls.Load() != 1 || tab.Dirty {
		t.Fatal("trace navigation lost evidence or modified/replayed the request")
	}
}
