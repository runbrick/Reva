package execution_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/execution"
	"github.com/runbrick/reva/internal/model"
	requestservice "github.com/runbrick/reva/internal/service/request"
)

func TestPreScriptVariablesAndSubRequestTransport(t *testing.T) {
	var subContentType string
	var gotPath, gotQuery, gotBody string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/sub" {
			subContentType = r.Header.Get("Content-Type")
			_, _ = w.Write([]byte(`{"token":"from-tls-sub"}`))
			return
		}
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		gotBody = string(body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	req := model.NewRequest("r-vars")
	req.Method = model.MethodPost
	req.URL = srv.URL + "/items?keep=1"
	req.Params = []model.KV{{Key: "existing", Value: "yes"}}
	req.Body = model.Body{
		Mode: model.BodyFormData,
		Form: []model.FormField{{Key: "old", Value: "form"}},
	}
	req.PreScript = `
		pm.expect(pm.environment.get("g1")).to.equal(undefined);
		pm.expect(pm.globals.get("g1")).to.equal("initial");
		pm.expect(pm.variables.get("g1")).to.equal("initial");
		pm.expect(pm.variables.replaceIn("{{overlap}}")).to.equal("var-wins");
		pm.expect(pm.variables.get("overlap")).to.equal("var-wins");

		pm.sendRequest({
			url: "` + srv.URL + `/sub",
			method: "POST",
			body: {mode: "json", raw: '{"ping":true}'}
		}, function(err, res) {
			if (err) throw err;
			pm.globals.set("gTok", res.json().token);
		});
		pm.globals.unset("g1");
		pm.request.url.query.add({key: "tok", value: "{{gTok}}"});
		pm.request.body.update("raw-override-{{gTok}}");
	`
	req.TestScript = `
		pm.test("pm.globals edits visible in test script", function() {
			pm.expect(pm.globals.get("gTok")).to.equal("from-tls-sub");
			pm.expect(pm.globals.has("g1")).to.equal(false);
		});
	`

	plan := newPlan(t, execution.Input{
		Request:       req,
		Collection:    model.Collection{Variables: []model.KV{{Key: "g1", Value: "initial"}, {Key: "overlap", Value: "collection-loses"}}},
		Variables:     []model.KV{{Key: "overlap", Value: "var-wins"}},
		IterationData: []model.KV{{Key: "overlap", Value: "iter-loses"}},
		Settings:      model.Settings{InsecureTLS: true, RequestTimeoutSec: 5},
	})
	res := plan.Run(context.Background(), requestservice.New())
	if res.Failed() {
		t.Fatalf("execution failed: err=%v pre=%+v tests=%+v", res.Err, res.Pre, res.Tests)
	}
	if !strings.Contains(subContentType, "application/json") {
		t.Fatalf("subrequest Content-Type = %q, want application/json", subContentType)
	}
	if gotPath != "/items" || !strings.Contains(gotQuery, "keep=1") || !strings.Contains(gotQuery, "existing=yes") || !strings.Contains(gotQuery, "tok=from-tls-sub") {
		t.Fatalf("unexpected request target: path=%q query=%q", gotPath, gotQuery)
	}
	if gotBody != "raw-override-from-tls-sub" {
		t.Fatalf("body = %q, want raw-override-from-tls-sub", gotBody)
	}
}
