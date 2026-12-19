package runner

import (
	"context"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
)

func TestModuleRunnerUsesSelectedEnvironment(t *testing.T) {
	req := model.NewRequest("r")
	req.URL = "/orders"
	col := model.Collection{Items: []model.Item{{Type: model.ItemRequest, ID: req.ID, Request: &req}}, EnvironmentScope: &model.CollectionEnvironmentScope{ActiveID: "prod", ModuleURLs: []model.ModuleURL{{EnvironmentID: "dev", ModuleID: model.DefaultModule, URL: "https://dev.test"}}}}
	snap := NewSnapshot(col, model.DefaultSettings(), nil)
	col.EnvironmentScope.ModuleURLs[0].URL = "https://changed.test"
	calls := 0
	sender := &fake.Requests{Fn: func(_ context.Context, r model.Request) (model.Response, error) {
		calls++
		if r.URL != "https://dev.test/orders" {
			t.Fatalf("unexpected URL %s", r.URL)
		}
		return model.Response{StatusCode: 200}, nil
	}}
	if result := snap.WithEnvironmentID("dev").RunReport(t.Context(), sender, Options{}); result.Counts.Passed != 1 {
		t.Fatalf("dev: %+v", result)
	}
	if result := snap.WithEnvironmentID("prod").RunReport(t.Context(), sender, Options{}); result.Requests[0].Code != CodeModuleURL || calls != 1 {
		t.Fatalf("prod: %+v", result)
	}
}
