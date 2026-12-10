package gui

import (
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/importer"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/store"
)

const apiPostNativeFixture = `{
	"project_id": "ap-1",
	"name": "ApiPost Native Demo",
	"global": {
		"envs": [
			{
				"env_id": "e1",
				"name": "Dev",
				"server_list": [{"server_id": "1", "name": "prod", "uri": "https://dev.example.test"}],
				"env_var_list": {"secret": {"value": "Szzg$123@zzf", "description": ""}}
			}
		],
		"global_vars": {},
		"global_param": {"auth": {"type": "noauth"}}
	},
	"apis": [
		{
			"target_id": "f1",
			"parent_id": "0",
			"target_type": "folder",
			"name": "Auth",
			"sort": 1000
		},
		{
			"target_id": "a1",
			"parent_id": "f1",
			"target_type": "api",
			"name": "Login",
			"method": "POST",
			"url": "https://api.example.test/login?pwd=Szzg$123@zzf",
			"protocol": "http/1.1",
			"sort": 2000,
			"request": {
				"auth": {"type": "inherit"},
				"query": {"parameter": [{"key": "pwd", "value": "Szzg$123@zzf", "is_checked": 1}]},
				"header": {"parameter": []},
				"body": {"mode": "json", "raw": "{\"code\":\"a$b\"}"}
			}
		}
	]
}`

const apiPostOpenAPI3Fixture = `{
	"openapi": "3.0.0",
	"info": {"title": "ApiPost OpenAPI Demo", "version": "1.0.0"},
	"servers": [{"url": "https://api.example.test/v1"}],
	"paths": {
		"/users": {
			"get": {
				"summary": "List Users",
				"parameters": [
					{"name": "$filter", "in": "query", "required": true, "example": "a$b", "schema": {"type": "string"}}
				],
				"responses": {"200": {"description": "ok"}}
			}
		}
	}
}`

func TestImportApiPostNativeAndOpenAPI3UnderApiPostSource(t *testing.T) {
	t.Run("native project json", func(t *testing.T) {
		svc, dir := importRegressionServices(t)
		h := newHarness(t, svc)
		openImportForTest(h)
		text := h.App.S.Import
		h.click(text.ApiPostSource)
		importTypeInto(h, apiPostNativeFixture)
		reviewImportForTest(h)
		if h.App.importer.preview == nil {
			t.Fatalf("ApiPost native review failed: %s", h.App.importer.err)
		}
		if h.App.importer.preview.Kind != importer.KindApiPost {
			t.Fatalf("kind = %q, want %q", h.App.importer.preview.Kind, importer.KindApiPost)
		}
		if !h.shows(text.ApiPostCollection) {
			t.Fatal("review did not show ApiPost collection format label")
		}
		h.click(text.Submit)
		reloaded, err := store.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		cols := reloaded.Collections().List()
		if len(cols) != 1 || cols[0].Name != "ApiPost Native Demo" {
			t.Fatalf("saved collections = %#v", cols)
		}
		if cols[0].EnvironmentScope == nil || len(cols[0].EnvironmentScope.Local) != 1 {
			t.Fatalf("local environments not saved: %#v", cols[0].EnvironmentScope)
		}
		req := cols[0].Items[0].Items[0].Request
		if req.URL != "https://api.example.test/login" || len(req.Params) != 1 || req.Params[0].Value != "Szzg$123@zzf" {
			t.Fatalf("saved request lost dollar param: %#v", req)
		}
	})

	t.Run("openapi 3.0 under ApiPost source with host and basePath", func(t *testing.T) {
		svc := fake.New()
		h := newHarness(t, svc)
		openImportForTest(h)
		text := h.App.S.Import
		h.click(text.ApiPostSource)
		if importSmokeHit(t, h, text.AddHost).Disabled || importSmokeHit(t, h, text.AddBasePath).Disabled {
			t.Fatal("OpenAPI path toggles should be enabled under ApiPost source")
		}
		h.click(text.AddHost)
		h.click(text.AddBasePath)
		importTypeInto(h, apiPostOpenAPI3Fixture)
		reviewImportForTest(h)
		if h.App.importer.preview == nil {
			t.Fatalf("ApiPost OpenAPI 3.0 review failed: %s", h.App.importer.err)
		}
		if h.App.importer.preview.Kind != importer.KindOpenAPI {
			t.Fatalf("kind = %q, want %q", h.App.importer.preview.Kind, importer.KindOpenAPI)
		}
		h.click(text.Acknowledge)
		h.click(text.Submit)
		cols := svc.Collections.List()
		if len(cols) != 1 || cols[0].Items[0].Request.URL != "https://api.example.test/v1/users" {
			t.Fatalf("saved OpenAPI collection = %#v", cols)
		}
	})
}

func TestImportRootErrorDoesNotDisplayBareDollarPath(t *testing.T) {
	h := newHarness(t)
	openImportForTest(h)
	importTypeInto(h, `{"unrecognized": true}`)
	reviewImportForTest(h)
	h.pump()
	if h.App.importer.err != h.App.S.Import.Unknown {
		t.Fatalf("root error = %q, want exact %q without bare '$'", h.App.importer.err, h.App.S.Import.Unknown)
	}
	if strings.Contains(h.App.importer.err, "$") {
		t.Fatalf("root error should not contain bare '$': %q", h.App.importer.err)
	}

	// Nested structural errors still keep their path.
	h.click(h.App.S.Import.Input)
	importTypeInto(h, `{"info":{"name":"Bad"},"item":42}`)
	h.App.importer.input = `{"info":{"name":"Bad"},"item":42}`
	reviewImportForTest(h)
	h.pump()
	if !strings.Contains(h.App.importer.err, "$.item") {
		t.Fatalf("nested error should preserve structural path, got %q", h.App.importer.err)
	}
}
