package runner_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/runner"
)

func TestRunnerAppliesCollectionScriptsToEveryRequest(t *testing.T) {
	headers := make(chan string, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers <- r.Header.Get("X-Collection")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	col := collection(item("one", srv.URL+"/one"), item("two", srv.URL+"/two"))
	col.PreScript = `pm.request.headers.upsert({key:"X-Collection", value:"yes"});`
	col.TestScript = `pm.test("collection status", function(){ pm.response.to.have.status(200); });`
	result := run(context.Background(), col, runner.Options{})
	if result.Outcome != runner.Passed || len(result.Requests) != 2 {
		t.Fatalf("run = %+v", result)
	}
	for _, request := range result.Requests {
		if request.Outcome != runner.Passed || request.Execution == nil || len(request.Execution.Tests.Assertions) != 1 || request.Execution.Tests.Assertions[0].Name != "collection status" || !request.Execution.Tests.Assertions[0].Passed {
			t.Fatalf("request result = %+v", request)
		}
	}
	for range 2 {
		if got := <-headers; got != "yes" {
			t.Fatalf("collection header = %q", got)
		}
	}
}

func TestRunnerCollectionTestFailureIsAssertionFailure(t *testing.T) {
	col := collection(item("one", "https://example.test/one"))
	col.TestScript = `pm.test("collection fails", function(){ pm.expect(1).to.equal(2); });`
	result := runner.Run(context.Background(), requestFunc(func(context.Context, model.Request, []model.KV) (model.Response, error) {
		return model.Response{StatusCode: 200, Status: "200 OK"}, nil
	}), col, model.DefaultSettings(), nil, runner.Options{})
	if result.Outcome != runner.Failed || len(result.Requests) != 1 {
		t.Fatalf("run = %+v", result)
	}
	request := result.Requests[0]
	if request.Outcome != runner.Failed || request.Code != runner.CodeAssertion || request.Execution == nil || len(request.Execution.Tests.Assertions) != 1 || request.Execution.Tests.Assertions[0].Passed {
		t.Fatalf("request result = %+v", request)
	}
}
