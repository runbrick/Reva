package execution_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/execution"
	"github.com/runbrick/reva/internal/model"
)

func headerValue(headers []model.KV, name string) string {
	for _, header := range headers {
		if strings.EqualFold(header.Key, name) {
			return header.Value
		}
	}
	return ""
}

func TestCollectionScriptsRunAroundRequestScripts(t *testing.T) {
	req := model.NewRequest("item")
	req.Name, req.URL = "Scripted", "https://example.test/"
	req.Headers = []model.KV{{Key: "X-Order", Value: "{{trace}}"}}
	req.PreScript = `console.log("request-pre"); pm.variables.set("trace", pm.variables.get("trace") + ",request-pre"); pm.request.headers.upsert({key:"X-Request-Pre", value:"yes"});`
	req.TestScript = `pm.test("request-test", function(){ pm.expect(pm.variables.get("trace")).to.equal("collection-pre,request-pre"); }); console.log("request-test"); pm.variables.set("trace", pm.variables.get("trace") + ",request-test");`
	col := model.Collection{
		ID: "col", Name: "Scripts",
		PreScript:  `console.log("collection-pre"); pm.variables.set("trace", "collection-pre"); pm.request.headers.upsert({key:"X-Collection-Pre", value:"yes"});`,
		TestScript: `pm.test("collection-test", function(){ pm.expect(pm.variables.get("trace")).to.equal("collection-pre,request-pre,request-test"); pm.expect(pm.response.code).to.equal(200); }); console.log("collection-test");`,
		Items:      []model.Item{{ID: req.ID, Type: model.ItemRequest, Name: req.Name, Request: &req}},
	}
	values := []model.KV{{Key: "trace", Value: "saved"}}
	plan := newPlan(t, execution.Input{Request: req, Collection: col, Variables: values})
	if !plan.HasPreScript() {
		t.Fatal("collection pre-script not reported")
	}
	var sent model.Request
	r := plan.Run(context.Background(), requestFunc(func(_ context.Context, got model.Request, _ []model.KV) (model.Response, error) {
		sent = got
		return model.Response{StatusCode: 200, Status: "200 OK"}, nil
	}))
	if r.Failed() || r.Response == nil || r.Response.StatusCode != 200 {
		t.Fatalf("execution = %+v", r)
	}
	if len(r.Tests.Assertions) != 2 || r.Tests.Assertions[0].Name != "request-test" || r.Tests.Assertions[1].Name != "collection-test" || !r.Tests.Assertions[0].Passed || !r.Tests.Assertions[1].Passed {
		t.Fatalf("assertion order or results = %+v", r.Tests.Assertions)
	}
	if !reflect.DeepEqual(r.Pre.Logs, []string{"collection-pre", "request-pre"}) || !reflect.DeepEqual(r.Tests.Logs, []string{"request-test", "collection-test"}) {
		t.Fatalf("logs = pre %+v tests %+v", r.Pre.Logs, r.Tests.Logs)
	}
	if headerValue(sent.Headers, "X-Collection-Pre") != "yes" || headerValue(sent.Headers, "X-Request-Pre") != "yes" || headerValue(sent.Headers, "X-Order") != "collection-pre,request-pre" {
		t.Fatalf("sent headers = %+v", sent.Headers)
	}
	if plan.Request().PreScript != req.PreScript || strings.Contains(r.HistoryRequest.PreScript, "collection-pre") || strings.Contains(r.HistoryRequest.TestScript, "collection-test") {
		t.Fatalf("collection scripts leaked into request snapshot: %+v", r.HistoryRequest)
	}
	if len(values) != 1 || values[0].Value != "saved" || req.Headers[0].Value != "{{trace}}" {
		t.Fatal("script runtime changed inputs")
	}
}

func TestCollectionPreScriptFailureAbortsBeforeRequestScripts(t *testing.T) {
	req := model.NewRequest("item")
	req.URL = "https://example.test/"
	req.PreScript = `console.log("request-pre-must-not-run");`
	req.TestScript = `throw new Error("request test must not run");`
	col := model.Collection{
		ID: "col", PreScript: `console.log("collection-pre"); throw new Error("collection failed");`,
		TestScript: `throw new Error("collection test must not run");`,
	}
	called := false
	r := newPlan(t, execution.Input{Request: req, Collection: col}).Run(context.Background(), requestFunc(func(context.Context, model.Request, []model.KV) (model.Response, error) {
		called = true
		return model.Response{StatusCode: 200}, nil
	}))
	if called || r.TransportStarted || r.Response != nil || r.Tests.Err != nil || len(r.Tests.Assertions) != 0 || r.Stage != execution.StagePre {
		t.Fatalf("collection pre-script failure ran later stages: %+v", r)
	}
	if r.Pre.Err == nil || !strings.Contains(r.Pre.Err.Error(), "collection failed") || !reflect.DeepEqual(r.Pre.Logs, []string{"collection-pre"}) {
		t.Fatalf("pre diagnostics = %+v", r.Pre)
	}
}

func TestPlanHasPreScriptCoversCollectionAndRequest(t *testing.T) {
	req := model.NewRequest("item")
	if newPlan(t, execution.Input{Request: req}).HasPreScript() {
		t.Fatal("empty plan reported a pre-script")
	}
	col := model.Collection{ID: "col", PreScript: `console.log("collection");`}
	if !newPlan(t, execution.Input{Request: req, Collection: col}).HasPreScript() {
		t.Fatal("collection pre-script not detected")
	}
	req.PreScript = `console.log("request");`
	if !newPlan(t, execution.Input{Request: req}).HasPreScript() {
		t.Fatal("request pre-script not detected")
	}
}
