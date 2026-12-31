package gui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/request"
	"github.com/runbrick/reva/internal/vars"
)

func TestP1EnvironmentPrecedenceAndHint(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)

	// Seed collection and environment variables with the same key.
	col, err := h.Svc.Collections.Create("Demo")
	if err != nil {
		t.Fatal(err)
	}
	col.EnvironmentScope = nil
	col.Variables = []model.KV{
		{Key: "shared", Value: "from-col"},
		{Key: "onlyCol", Value: "c-val"},
	}
	if err := h.Svc.Collections.Save(col); err != nil {
		t.Fatal(err)
	}
	env := addEnv(t, h.Svc, col.ID, model.Environment{Name: "Prod", Variables: []model.KV{{Key: "shared", Value: "from-env"}}})
	useEnv(t, h.Svc, col.ID, env.ID)

	h.App.Active().CollectionID = col.ID
	gotVars := h.App.VarsFor(h.App.Active())
	if len(gotVars) != 3 {
		t.Fatalf("expected combined vars, got %+v", gotVars)
	}
	// Verify order: Collection < Environment
	if gotVars[0].Value != "from-col" || gotVars[len(gotVars)-1].Value != "from-env" {
		t.Fatalf("unexpected precedence order: %+v", gotVars)
	}

	// The Environments page explains the precedence.
	h.click(h.App.S.Shell.Environments)
	h.pump()
	info := tabsHit(t, h, h.App.S.Env.Precedence).Bounds
	authMust(t, h.D.Move(info.X+info.Width/2, info.Y+info.Height/2))
	authMust(t, h.D.Advance(time.Second))
	if !showsWrapped(h, h.App.S.Env.PrecedenceTip) {
		t.Fatalf("expected the precedence tooltip")
	}
}

func TestP1ScriptVarWriteBackAndNetworkLogAndStats(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Test-Resp", "ok")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"token":"fresh-token"}`))
	}))
	defer srv.Close()

	svc := fake.New()
	svc.Requests = request.New()
	env := addEnv(t, svc, "", model.Environment{Name: "Dev", Variables: []model.KV{{Key: "token", Value: "old-token"}}})
	useEnv(t, svc, "", env.ID)

	settings := svc.Settings.Get()
	settings.PersistScriptVars = true
	_ = svc.Settings.Save(settings)

	h := newHarness(t, svc)
	tab := h.App.Active()
	tab.Request.URL = srv.URL
	tab.Request.TestScript = `
		pm.environment.set("token", pm.response.json().token);
		pm.globals.set("lastCode", String(pm.response.code));
	`
	h.click(h.App.S.Request.Send)
	h.waitFor("send complete", func() bool { return !tab.Sending })

	// Verify script variable write-back persisted to environment and collection.
	updatedEnv, _ := findEnv(svc, env.ID)
	if len(updatedEnv.Variables) == 0 || updatedEnv.Variables[0].Value != "fresh-token" {
		t.Fatalf("env write-back failed: %+v", updatedEnv.Variables)
	}
	col := envCollection(t, svc)
	if got, ok := vars.Lookup(col.Variables, "lastCode"); !ok || got != "200" {
		t.Fatalf("pm.globals write-back to collection failed: %+v", col.Variables)
	}

	// Verify Network Event Log recorded the send and renders cleanly via History rail.
	events := h.App.ensureP1().netlog.List()
	if len(events) != 1 || events[0].StatusCode != 200 {
		t.Fatalf("netlog events = %+v", events)
	}
	h.click(h.App.S.Shell.History)
	h.pump()
	h.click(h.App.S.P1.HistoryTabNetLog)
	h.pump()
	if !h.shows(h.App.S.P1.NetLogDetail) {
		t.Fatalf("expected network log detail pane to render")
	}

	// Switch to Response Stats Summary tab and verify KPIs & export buttons render.
	h.click(h.App.S.P1.HistoryTabStats)
	h.pump()
	if !h.shows(h.App.S.P1.StatsTitle) || !h.shows(h.App.S.P1.StatsExportJSON) {
		t.Fatalf("expected response stats panel to render")
	}
}

func TestP1SettingsProxyMTLSAndCookieManagerUI(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	h := newHarness(t)

	// Seed a persistent cookie first.
	if err := h.App.ensureP1().cookies.Upsert(model.Cookie{
		Domain: "api.example.com",
		Path:   "/",
		Name:   "sid",
		Value:  "cookie-val",
	}); err != nil {
		t.Fatal(err)
	}

	// Click Settings on the rail, then click Requests section.
	if err := h.D.Resize(1280, 1400); err != nil {
		t.Fatal(err)
	}
	h.click(h.App.S.Settings.Title)
	h.pump()
	h.click(h.App.S.Settings.Requests)
	h.pump()
	if !h.shows(h.App.S.P1.PersistScriptVars) || !h.shows(h.App.S.P1.ProxySection) || !h.shows(h.App.S.P1.CertsSection) {
		t.Fatalf("expected P1 request settings cards to render")
	}

	// Click Cookie Manager button to open modal and verify stored cookie is shown.
	h.click(h.App.S.P1.CookiesManager)
	h.pump()
	if !h.shows(h.App.S.P1.CookiesManagerTitle) || !h.shows("sid") {
		t.Fatalf("expected Cookie Manager modal to display stored cookie")
	}
	h.click(h.App.S.Settings.Close)
	h.pump()

	// Switch back to APIs workbench, open Request Settings tab, verify per-request proxy override.
	h.click(h.App.S.Shell.APIs)
	h.pump()
	h.click(h.App.S.Request.Settings)
	h.pump()
	if !h.shows(h.App.S.P1.RequestProxy) {
		t.Fatalf("expected per-request proxy override field to render")
	}
}

func TestP1NetworkLogCapturesTransportError(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	svc.Requests = &fake.Requests{
		Fn: func(ctx context.Context, req model.Request) (model.Response, error) {
			return model.Response{}, context.DeadlineExceeded
		},
	}
	h := newHarness(t, svc)
	tab := h.App.Active()
	tab.Request.URL = "https://timeout.test/api"
	h.click(h.App.S.Request.Send)
	h.waitFor("failed send", func() bool { return !tab.Sending })

	events := h.App.ensureP1().netlog.List()
	if len(events) != 1 || events[0].ErrorCategory != "timeout" {
		t.Fatalf("expected timeout error event in netlog, got %+v", events)
	}
}
