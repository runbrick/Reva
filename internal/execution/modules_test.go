package execution

import (
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
)

func TestModuleURLsByEnvironment(t *testing.T) {
	col := model.Collection{Items: []model.Item{
		{Type: model.ItemFolder, ModuleID: "orders", Items: []model.Item{{ID: "nested", Items: []model.Item{{ID: "in-orders"}}}}},
		{Type: model.ItemFolder, ModuleID: "bare", Items: []model.Item{{ID: "in-bare"}}},
	}, EnvironmentScope: &model.CollectionEnvironmentScope{ModuleURLs: []model.ModuleURL{
		{EnvironmentID: "dev", ModuleID: "orders", URL: "https://{{host}}/v1/"},
		{EnvironmentID: "prod", ModuleID: "orders", URL: "https://prod.test"},
		{EnvironmentID: "dev", ModuleID: "bare", URL: "  "},
		{EnvironmentID: "dev", ModuleID: model.DefaultModule, URL: "https://root.test"},
	}}}
	for _, tc := range []struct{ env, id, stored, path, want string }{
		{"dev", "in-orders", "", "/path?x=1", "https://dev.test/v1/path?x=1"},
		{"prod", "in-orders", "", "/path", "https://prod.test/path"},
		// A choice saved by an earlier version no longer overrides the folder.
		{"dev", "in-orders", model.DefaultModule, "/path", "https://dev.test/v1/path"},
		{"dev", "root", "orders", "/path", "https://root.test/path"},
		// A module without its own URL uses the default one.
		{"dev", "in-bare", "", "/path", "https://root.test/path"},
		{"prod", "in-bare", "", "/path", ""},
		{"", "in-orders", "", "/path", ""},
		{"dev", "in-orders", "", "//other.test", ""},
		{"", "in-orders", "", "https://other.test/path", "https://other.test/path"},
		{"dev", "in-orders", "", "{{baseUrl}}/path", "https://old.test/path"},
	} {
		req := model.NewRequest(tc.id)
		req.ID, req.URL, req.ModuleID = tc.id, tc.path, tc.stored
		plan, err := New(Input{Collection: col, Request: req, EnvironmentID: tc.env, Variables: []model.KV{{Key: "host", Value: "dev.test"}, {Key: "baseUrl", Value: "https://old.test"}}})
		if err != nil {
			t.Fatal(err)
		}
		result := plan.Run(t.Context(), &fake.Requests{})
		if tc.want == "" {
			if result.TransportStarted || result.Err != ErrModuleURL {
				t.Fatalf("should block %+v", tc)
			}
			continue
		}
		if result.Err != nil || result.Response.URL != tc.want || result.HistoryRequest.URL != req.URL {
			t.Errorf("%+v: %v %v", tc, result.Err, result.Response)
		}
	}
}

func TestDisabledModuleURLsKeepExplicitURLs(t *testing.T) {
	in := Input{Settings: model.Settings{DisableModuleURLs: true}, EnvironmentID: "dev", Request: model.NewRequest("r"), Variables: []model.KV{{Key: "baseUrl", Value: "https://old.test"}}}
	in.Collection.EnvironmentScope = &model.CollectionEnvironmentScope{ModuleURLs: []model.ModuleURL{{EnvironmentID: "dev", ModuleID: model.DefaultModule, URL: "https://shop.test"}}}
	for _, raw := range []string{"/orders", "https://old.test/orders", "{{baseUrl}}/orders"} {
		in.Request.URL = raw
		plan, err := New(in)
		if err != nil {
			t.Fatal(err)
		}
		result := plan.Run(t.Context(), &fake.Requests{})
		if raw == "/orders" {
			if result.TransportStarted || result.Err != ErrModuleURL {
				t.Fatal("disabled prefix used")
			}
		} else if result.Err != nil || result.Response.URL != "https://old.test/orders" {
			t.Fatalf("explicit URL %q: %v", raw, result.Err)
		}
	}
}
