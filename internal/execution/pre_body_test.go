package execution_test

import (
	"context"
	"testing"

	"github.com/runbrick/reva/internal/execution"
	"github.com/runbrick/reva/internal/model"
)

func TestPreScriptReadsBodyWithVariables(t *testing.T) {
	req := model.NewRequest("r")
	req.URL = "https://example.test"
	req.Body = model.Body{Mode: model.BodyJSON, Text: `{"c":"{{col}}","e":"{{env}}","g":"{{glob}}","s":"{{sign}}","t":"{{$timestamp}}"}`}
	req.PreScript = `console.log(pm.request.body.raw); pm.environment.set("sign", "ok");`
	plan, err := execution.New(execution.Input{
		Request:    req,
		Collection: model.Collection{Variables: []model.KV{{Key: "col", Value: "C"}}, Items: []model.Item{{ID: "r", Type: model.ItemRequest, Request: &req}}},
		Variables:  []model.KV{{Key: "col", Value: "C"}, {Key: "env", Value: "E"}},
		Globals:    []model.KV{{Key: "glob", Value: "G"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	result := plan.Run(context.Background(), requestFunc(func(context.Context, model.Request, []model.KV) (model.Response, error) {
		return model.Response{StatusCode: 200}, nil
	}))
	want := `{"c":"C","e":"E","g":"G","s":"{{sign}}","t":"{{$timestamp}}"}`
	if len(result.Pre.Logs) != 1 || result.Pre.Logs[0] != want {
		t.Fatalf("logs %q (err %v), want %q", result.Pre.Logs, result.Pre.Err, want)
	}
}
