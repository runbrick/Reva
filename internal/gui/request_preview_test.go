package gui

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/vars"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

type previewCollectionWrites struct {
	service.CollectionService
	saves int
}

func (w *previewCollectionWrites) Save(col model.Collection) error {
	w.saves++
	return w.CollectionService.Save(col)
}

type previewEnvironmentWrites struct {
	service.EnvironmentService
	saves int
}

func (w *previewEnvironmentWrites) Save(env model.Environment) error {
	w.saves++
	return w.EnvironmentService.Save(env)
}

type previewSettingsWrites struct {
	service.SettingsService
	saves int
}

func (w *previewSettingsWrites) Save(settings model.Settings) error {
	w.saves++
	return w.SettingsService.Save(settings)
}

func previewFixture(t testing.TB, svc service.Services) model.Collection {
	t.Helper()
	test := model.Environment{ID: "test", Name: "Test environment", Variables: []model.KV{{Key: "host", Value: "api.test.example"}}}
	stage := model.Environment{ID: "stage", Name: "Staging environment", Variables: []model.KV{{Key: "host", Value: "api.stage.example"}}}
	req := model.NewRequest("create-order")
	req.Name, req.Method, req.URL = "Create order", model.MethodPost, "/orders"
	req.Auth.Type = model.AuthInherit
	col := model.Collection{
		ID: "shop", Name: "Shop API", Version: 1,
		Auth: model.Auth{Type: model.AuthBearer, Token: "COLLECTION_PRIVATE_MARKER"},
		Variables: []model.KV{
			{Key: "host", Value: "api.fallback.example"},
			{Key: "customer", Value: "PATH_PRIVATE_MARKER"},
			{Key: "query", Value: "QUERY_PRIVATE_MARKER"},
			{Key: "cycleA", Value: "{{cycleB}}"}, {Key: "cycleB", Value: "{{cycleA}}"},
		},
		Items: []model.Item{{ID: "orders", ModuleID: "orders", Type: model.ItemFolder, Name: "Order folder",
			Auth:  model.Auth{Type: model.AuthBearer, Token: "TOKEN_PRIVATE_MARKER"},
			Items: []model.Item{{ID: req.ID, Name: req.Name, Type: model.ItemRequest, Request: &req}},
		}},
		EnvironmentScope: &model.CollectionEnvironmentScope{
			ActiveID: test.ID, Local: []model.Environment{test, stage},
			ModuleURLs: []model.ModuleURL{
				{EnvironmentID: test.ID, ModuleID: "orders", URL: "https://{{host}}"},
				{EnvironmentID: stage.ID, ModuleID: "orders", URL: "https://{{host}}"},
			},
		},
	}
	if err := svc.Collections.Save(col); err != nil {
		t.Fatal(err)
	}
	return col
}

func TestRequestPreviewRedactionAndReadOnly(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	col := previewFixture(t, svc)
	calls, envs, settings := &previewCollectionWrites{CollectionService: svc.Collections},
		&previewEnvironmentWrites{EnvironmentService: svc.Environments}, &previewSettingsWrites{SettingsService: svc.Settings}
	svc.Collections, svc.Environments, svc.Settings = calls, envs, settings
	h := newHarness(t, svc)
	sent := envCaptureRequests(h)
	req := col.Items[0].Items[0].Request.Clone()
	req.URL = "https://USER_PRIVATE_MARKER:PASS_PRIVATE_MARKER@{{host}}/orders/{{customer}}?q={{query}}&literal=LITERAL_QUERY_PRIVATE_MARKER#FRAGMENT_PRIVATE_MARKER"
	req.Headers = []model.KV{
		{Key: "Authorization", Value: "EXPLICIT_TOKEN_PRIVATE_MARKER"},
		{Key: "Cookie", Value: "session=COOKIE_PRIVATE_MARKER"},
		{Key: "X-Trace", Value: "{{$uuid}}"},
	}
	req.PreScript = `pm.sendRequest("https://script.invalid"); pm.environment.set("unexpected", "1");`
	h.App.OpenRequest(req, col.ID)
	h.pump()
	tab := h.App.Active()
	before := tab.Request.Clone()
	labels := i18n.RequestPreviewFor(h.App.S.Lang)
	for range 2 {
		h.click(labels.Title)
		h.pump()
		if !h.shows("https://api.test.example/orders/…") || !h.shows("Authorization") || !h.shows("q, literal") {
			t.Fatalf("preview did not show the safe draft details: %s", requestPreviewText(h.App.requestPreviewSummary(tab, labels)))
		}
		assertRequestPreviewFrameRedacted(t, h, labels)
		h.click(labels.Copy)
		summary := h.D.Clipboard()
		if strings.Contains(summary, "PRIVATE_MARKER") || !strings.Contains(summary, labels.Script) || !strings.Contains(summary, "{{$uuid}} · "+labels.Dynamic) ||
			summary != requestPreviewText(h.App.requestPreviewSummary(tab, labels)) {
			t.Fatalf("unexpected copied preview: %q", summary)
		}
		authMust(t, h.D.Key(gfx.KeyEscape, 0))
		h.pump()
	}
	if len(sent) != 0 || tab.Sending || tab.Dirty || !reflect.DeepEqual(before, tab.Request) || calls.saves != 0 || envs.saves != 0 || settings.saves != 0 || len(svc.History.List()) != 0 {
		t.Fatal("opening or copying the preview changed state")
	}
}

func assertRequestPreviewFrameRedacted(t *testing.T, h *harness, labels i18n.RequestPreview) {
	t.Helper()
	frame := h.D.Snapshot()
	var layer uint16
	for _, hit := range frame.Hits {
		if hit.Label == labels.Copy {
			layer = hit.Layer
		}
	}
	if layer == 0 {
		t.Fatal("missing preview overlay")
	}
	// The covered request editor still owns its draft. Inspect the preview's
	// own paint and accessibility payload, including clipped text and hints.
	targetSeen := false
	for _, painted := range frame.Texts {
		if painted.Layer < layer {
			continue
		}
		targetSeen = targetSeen || strings.Contains(painted.Value, "api.test.example")
		if strings.Contains(painted.Value, "PRIVATE_MARKER") {
			t.Fatal("private marker in preview paint")
		}
	}
	if !targetSeen {
		t.Fatal("preview target missing from inspected paint")
	}
	for _, hit := range frame.Hits {
		if hit.Layer >= layer && strings.Contains(hit.Label+hit.Value+hit.Hint+hit.Description, "PRIVATE_MARKER") {
			t.Fatal("private marker in preview accessibility metadata")
		}
	}
}

func TestRequestPreviewRedactsSubstitutedURLComponents(t *testing.T) {
	resolver := vars.NewPreviewResolver([]model.KV{
		{Key: "base", Value: "preview.example/PRIVATE_PREFIX"},
		{Key: "path", Value: "PRIVATE_PARENT/PRIVATE_CHILD"},
		{Key: "key", Value: "PRIVATE_QUERY_KEY"},
	})
	raw := "{{base}}/orders/{{path}}?{{key}}=PRIVATE_VALUE&region=north&%E5%9F%8E%E5%B8%82=north"
	_, display, keys := previewTarget(resolver.Expand(raw))
	if display != "http://preview.example/…/orders/…/…" || !reflect.DeepEqual(keys, []string{"region", "城市"}) {
		t.Fatalf("display %q, query names %q", display, keys)
	}
}

func TestRequestPreviewSourcesAndStaticSend(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	col := previewFixture(t, svc)
	h := newHarness(t, svc)
	sent := envCaptureRequests(h)
	authMust(t, h.App.ensureP1().globals.Set("host", "api.global.example"))
	h.App.OpenRequest(*col.Items[0].Items[0].Request, col.ID)
	h.pump()
	tab := h.App.Active()
	labels := i18n.RequestPreviewFor(h.App.S.Lang)
	h.App.openRequestPreview(tab)
	requestRepaint(h)
	summary := func() string {
		return requestPreviewText(h.App.requestPreviewSummary(tab, labels))
	}
	if got := summary(); !strings.Contains(got, "https://api.test.example/orders") || !strings.Contains(got, h.App.varEnvironmentLabel(scopedEnvironment{env: col.EnvironmentScope.Local[0], scope: envScopeCollection})) || !strings.Contains(got, "Order folder") {
		t.Fatalf("initial preview: %s", got)
	}
	col.EnvironmentScope.Local[0].Variables[0].Disabled = true
	col.Items[0].Auth = model.Auth{Type: model.AuthNone}
	authMust(t, svc.Collections.Save(col))
	requestRepaint(h)
	if got := summary(); !strings.Contains(got, "https://api.fallback.example/orders") || !strings.Contains(got, fmt.Sprintf(h.App.S.Request.VarScopeCollection, col.Name)) || !strings.Contains(got, h.App.requestAuthTypeLabel(model.AuthNone)) || strings.Contains(got, h.App.requestAuthTypeLabel(model.AuthBearer)) {
		t.Fatalf("fallback and auth boundary: %s", got)
	}
	col.Variables[0].Disabled = true
	authMust(t, svc.Collections.Save(col))
	requestRepaint(h)
	if got := summary(); !strings.Contains(got, "https://api.global.example/orders") || !strings.Contains(got, h.App.S.Request.VarScopeGlobal) {
		t.Fatalf("global fallback: %s", got)
	}
	h.click(labels.ChooseEnvironment)
	h.click(labels.ChooseEnvironment)
	h.click(h.App.varEnvironmentLabel(scopedEnvironment{env: col.EnvironmentScope.Local[1], scope: envScopeCollection}))
	h.click(labels.Apply)
	h.pump()
	if !h.shows("https://api.stage.example/orders") {
		t.Fatalf("environment did not refresh preview: %s", summary())
	}
	authMust(t, h.D.Key(gfx.KeyEscape, 0))
	wire := envSend(h, sent)
	u, err := url.Parse(wire.URL)
	authMust(t, err)
	if !strings.Contains(summary(), u.Scheme+"://"+u.Host+u.Path) || u.Host != "api.stage.example" {
		t.Fatalf("wire host disagrees with summary: %s", wire.URL)
	}
}

func TestRequestPreviewMissingVariableNavigationAndNarrowURL(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	col := previewFixture(t, svc)
	col.EnvironmentScope.ActiveID = ""
	authMust(t, svc.Collections.Save(col))
	h := newHarness(t, svc)
	req := col.Items[0].Items[0].Request.Clone()
	req.URL = "https://{{host}}/orders/{{tenantId}}/{{cycleA}}?trace={{$uuid}}"
	h.App.OpenRequest(req, col.ID)
	authMust(t, h.D.Resize(960, 600))
	h.pump()
	labels := i18n.RequestPreviewFor(h.App.S.Lang)
	assertRequestPreviewURLControls(t, h, labels)
	h.click(labels.Title)
	h.pump()
	summary := requestPreviewText(h.App.requestPreviewSummary(h.App.Active(), labels))
	for _, want := range []string{labels.UnknownTarget, labels.Dynamic, labels.Cycle, "{{tenantId}}", "\ntrace\n", h.App.S.Env.NoEnvironment} {
		if !strings.Contains(summary, want) {
			t.Fatalf("preview missing %q in %q", want, summary)
		}
	}
	define := labels.Define + " {{tenantId}}"
	h.click(define)
	h.typeInto(h.App.S.Request.VarEditValue, "discarded")
	h.click(labels.Back)
	unchanged, _ := svc.Collections.Get(col.ID)
	if _, ok := lookupKVEntry(unchanged.Variables, "tenantId"); ok {
		t.Fatal("returning from the editor saved an unconfirmed value")
	}
	h.click(define)
	h.typeInto(h.App.S.Request.VarEditValue, "acme")
	h.click(h.App.S.Request.VarSave)
	h.click(labels.Back)
	current, _ := svc.Collections.Get(col.ID)
	if value, ok := lookupKVEntry(current.Variables, "tenantId"); !ok || value.Value != "acme" {
		t.Fatal("variable was not saved through the existing definition form")
	}
	if strings.Contains(strings.Join(h.hitLabels(), "\n"), define) {
		t.Fatal("saved variable still offers a missing-variable action")
	}
	h.click(labels.ChooseEnvironment)
	h.click(labels.ChooseEnvironment)
	h.click(h.App.varEnvironmentLabel(scopedEnvironment{env: col.EnvironmentScope.Local[0], scope: envScopeCollection}))
	h.click(labels.Apply)
	current, _ = svc.Collections.Get(col.ID)
	if current.EnvironmentScope.ActiveID != col.EnvironmentScope.Local[0].ID {
		t.Fatal("preview did not persist the confirmed environment selection")
	}
}

func assertRequestPreviewURLControls(t *testing.T, h *harness, labels i18n.RequestPreview) {
	t.Helper()
	names := []string{h.App.S.Request.URL, h.App.S.P1.ProxySection, labels.Title, h.App.S.Request.SendAccessible}
	hits := h.D.Snapshot().Hits
	for _, name := range names {
		found := false
		for _, hit := range hits {
			if hit.Label == name && hit.Bounds.Width >= Space6 && hit.Bounds.X+hit.Bounds.Width <= 960 {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("narrow workbench clipped %q", name)
		}
	}
}

func TestRequestPreviewHeadlessCapture(t *testing.T) {
	dir := os.Getenv("REVA_REQUEST_PREVIEW_CAPTURE_DIR")
	if dir == "" {
		t.Skip("set REVA_REQUEST_PREVIEW_CAPTURE_DIR to capture the preview")
	}
	t.Setenv("REVA_HOME", t.TempDir())
	authMust(t, os.MkdirAll(dir, 0o700))
	for _, variant := range []struct {
		lang, theme   string
		width, height int
	}{
		{"zh", "light", 1440, 900},
		{"en", "dark", 960, 600},
	} {
		svc := fake.New()
		col := previewFixture(t, svc)
		settings := svc.Settings.Get()
		settings.Language, settings.Theme = variant.lang, variant.theme
		authMust(t, svc.Settings.Save(settings))
		a := New(svc)
		req := col.Items[0].Items[0].Request.Clone()
		req.URL = "/orders/{{customer}}?region=north"
		if variant.theme == "dark" {
			req.URL = "/orders/{{tenantId}}?trace={{$uuid}}"
		}
		a.OpenRequest(req, col.ID)
		page := ui.NewPage(ui.PageConfig{View: a.Page, Theme: &a.theme})
		session, err := headless.Open(desktop.Configure(page, app.Config{Width: variant.width, Height: variant.height}), nil, headless.Options{Scale: 1})
		authMust(t, err)
		t.Cleanup(session.Close)
		prefix := filepath.Join(dir, variant.lang+"-"+variant.theme)
		authMust(t, session.Screenshot(prefix+"-url.png"))
		labels := i18n.RequestPreviewFor(a.S.Lang)
		for _, hit := range session.Snapshot().Hits {
			if hit.Label == labels.Title {
				b := hit.Bounds
				authMust(t, session.Click(b.X+b.Width/2, b.Y+b.Height/2))
				break
			}
		}
		authMust(t, session.Expect("text", labels.Title))
		authMust(t, session.Advance(300*time.Millisecond))
		authMust(t, session.Screenshot(prefix+"-preview.png"))
	}
}

func BenchmarkRequestPreviewPaint(b *testing.B) {
	b.Setenv("REVA_HOME", b.TempDir())
	for _, open := range []bool{false, true} {
		b.Run(fmt.Sprintf("open=%t", open), func(b *testing.B) {
			svc := fake.New()
			col := previewFixture(b, svc)
			a := New(svc)
			req := col.Items[0].Items[0].Request.Clone()
			req.URL = "/orders/{{customer}}?q={{query}}"
			a.OpenRequest(req, col.ID)
			if open {
				a.openRequestPreview(a.Active())
			}
			authBenchmarkPaint(b, a, a.Page, 1280, 800)
		})
	}
}
