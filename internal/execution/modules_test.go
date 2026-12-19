package execution

import (
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
)

func TestModuleURLsByEnvironment(t *testing.T) {
	col := model.Collection{Items: []model.Item{{Type: model.ItemFolder, ModuleID: "orders", Items: []model.Item{{ID: "nested", Items: []model.Item{{ID: "r"}}}}}}, EnvironmentScope: &model.CollectionEnvironmentScope{ModuleURLs: []model.ModuleURL{
		{EnvironmentID: "dev", ModuleID: "orders", URL: "https://{{host}}/v1/"},
		{EnvironmentID: "prod", ModuleID: "orders", URL: "https://prod.test"},
		{EnvironmentID: "dev", ModuleID: model.DefaultModule, URL: "https://root.test"},
	}}}
	for _, tc := range []struct{ env, module, path, want string }{
		{"dev", "", "/path?x=1", "https://dev.test/v1/path?x=1"},
		{"prod", "", "/path", "https://prod.test/path"},
		{"dev", model.DefaultModule, "/path", "https://root.test/path"},
		{"dev", "gone", "/path", ""},
		{"", "", "/path", ""},
		{"dev", "", "//other.test", ""},
		{"", "", "https://other.test/path", "https://other.test/path"},
		{"dev", "", "{{baseUrl}}/path", "https://old.test/path"},
	} {
		req := model.NewRequest("r")
		req.URL, req.ModuleID = tc.path, tc.module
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
