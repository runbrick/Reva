package execution_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/execution"
	"github.com/runbrick/reva/internal/model"
)

func TestMultipleScriptsRunInOrderAndSkipDisabledItems(t *testing.T) {
	req := model.NewRequest("multi")
	req.URL = "https://example.test/"
	req.PreScripts = []model.Script{
		{ID: "request-disabled", Enabled: false, Source: `throw new Error("disabled")`},
		{ID: "request-pre-1", Name: "Request setup", Enabled: true, Source: `console.log("request-1"); pm.variables.set("trace", pm.variables.get("trace") + ",request-1");`},
		{ID: "request-pre-2", Name: "Request header", Enabled: true, Source: `console.log("request-2"); pm.request.headers.upsert({key:"X-Trace", value:pm.variables.get("trace") + ",request-2"});`},
	}
	req.TestScripts = []model.Script{
		{ID: "request-test", Name: "Request assertion", Enabled: true, Source: `pm.test("request", function(){ pm.expect(pm.variables.get("trace")).to.equal("collection-1,collection-2,request-1"); });`},
	}
	col := model.Collection{
		ID: "multi-col",
		PreScripts: []model.Script{
			{ID: "collection-disabled", Enabled: false, Source: `throw new Error("disabled")`},
			{ID: "collection-pre-1", Name: "Collection setup", Enabled: true, Source: `console.log("collection-1"); pm.variables.set("trace", "collection-1");`},
			{ID: "collection-pre-2", Name: "Collection continuation", Enabled: true, Source: `console.log("collection-2"); pm.variables.set("trace", pm.variables.get("trace") + ",collection-2");`},
		},
		TestScripts: []model.Script{{ID: "collection-test", Name: "Collection assertion", Enabled: true, Source: `pm.test("collection", function(){ pm.expect(pm.variables.get("trace")).to.equal("collection-1,collection-2,request-1"); });`}},
	}
	plan := newPlan(t, execution.Input{Request: req, Collection: col, Variables: []model.KV{{Key: "trace", Value: "initial"}}})
	var sent model.Request
	result := plan.Run(context.Background(), requestFunc(func(_ context.Context, got model.Request, _ []model.KV) (model.Response, error) {
		sent = got
		return model.Response{StatusCode: 200, Status: "200 OK"}, nil
	}))
	if result.Failed() || len(result.Tests.Assertions) != 2 {
		t.Fatalf("multi-script execution = %+v", result)
	}
	if !reflect.DeepEqual(result.Pre.Logs, []string{"collection-1", "collection-2", "request-1", "request-2"}) {
		t.Fatalf("pre logs = %#v", result.Pre.Logs)
	}
	if !reflect.DeepEqual(result.Tests.Logs, []string(nil)) {
		t.Fatalf("unexpected test logs = %#v", result.Tests.Logs)
	}
	if got := headerValue(sent.Headers, "X-Trace"); got != "collection-1,collection-2,request-1,request-2" {
		t.Fatalf("trace header = %q", got)
	}
}

func TestMultipleScriptsReportTheFailingScriptName(t *testing.T) {
	req := model.NewRequest("multi-failure")
	req.URL = "https://example.test/"
	req.PreScripts = []model.Script{
		{ID: "first", Name: "First", Enabled: true, Source: `console.log("first")`},
		{ID: "second", Name: "Second", Enabled: true, Source: `throw new Error("broken")`},
		{ID: "third", Name: "Third", Enabled: true, Source: `throw new Error("must not run")`},
	}
	result := newPlan(t, execution.Input{Request: req}).Run(context.Background(), requestFunc(func(context.Context, model.Request, []model.KV) (model.Response, error) {
		t.Fatal("request should not be sent")
		return model.Response{}, nil
	}))
	if result.Pre.Err == nil || result.Pre.FailedScript != "Second" || strings.Contains(strings.Join(result.Pre.Logs, "\n"), "must not run") {
		t.Fatalf("failure details = %+v", result.Pre)
	}
}
