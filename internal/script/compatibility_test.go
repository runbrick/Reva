package script

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/vars"
)

func TestScriptMomentCalendar(t *testing.T) {
	const script = `
		const date = require("moment");
		pm.expect(date).to.equal(moment);
		const baseline = date.utc("2024-03-31T15:04:05.678");
		pm.expect(baseline.clone().subtract(1, "month").format("YYYY-MM-DD")).to.equal("2024-02-29");
		pm.expect(baseline.clone().subtract(1, "day").add(2, "h").format("YYYY-MM-DD HH:mm:ss.SSS Z"))
			.to.equal("2024-03-30 17:04:05.678 +00:00");
		pm.expect(baseline.clone().startOf("isoWeek").format("YYYY-MM-DD")).to.equal("2024-03-25");
		pm.expect(baseline.clone().endOf("month").toISOString()).to.equal("2024-03-31T23:59:59.999Z");
		pm.expect(baseline.format()).to.equal("2024-03-31T15:04:05Z");
		pm.expect(date.utc("2024-02-29").subtract(1, "y").format("MMM D, YYYY [at] hh:mm A"))
			.to.equal("Feb 28, 2023 at 12:00 AM");
		pm.expect(date("2026-04-05").format("YYYY-MM-DD HH:mm")).to.equal("2026-04-05 00:00");
		pm.expect(date.utc("2024-01-01T00:30:00+02:00").format("YYYY-MM-DD HH:mm")).to.equal("2023-12-31 22:30");
		pm.expect(date.unix(1).valueOf()).to.equal(1000);
		pm.expect(date.utc("invalid").isValid()).to.be.false;
		pm.expect(date.utc("2023-02-29").isValid()).to.be.false;
		pm.expect(date(null).format()).to.equal("Invalid date");
		pm.expect(date().isValid()).to.be.true;
	`
	req := model.NewRequest("date")
	if _, _, err := RunPre(script, &req, nil, 0); err != nil {
		t.Fatalf("pre-request: %v", err)
	}
	results, _, err := RunTests(`const moment = require("moment"); pm.test("dates", () => {`+script+`});`, req, testResponse(), nil, 0)
	if err != nil || len(results) != 1 || !results[0].Passed {
		t.Fatalf("tests = %+v, error = %v", results, err)
	}
}

func TestLegacyScriptRequestAndHeaders(t *testing.T) {
	req := model.NewRequest("legacy")
	req.URL = "https://example.test/{{resource}}"
	req.Method = model.MethodPost
	req.Body = model.Body{Mode: model.BodyURLEncoded, URLEncoded: []model.KV{
		{Key: "count", Value: "2"}, {Key: "hidden", Value: "3", Disabled: true},
	}}
	req.Headers = []model.KV{{Key: "X-Count", Value: "2"}, {Key: "X-Hidden", Disabled: true}}
	const script = `
		pm.expect(request.url).to.equal("https://example.test/{{resource}}");
		pm.expect(request.method).to.equal("POST");
		pm.expect(request.data).to.eql({count: "2"});
		pm.expect(request.headers).to.eql({"X-Count": "2"});
		pm.expect(pm.request.headers.toObject()).to.eql({"X-Count": "2"});
		pm.expect(pm.request.headers.has("x-count")).to.be.true;
		pm.expect(pm.request.headers.has("X-Hidden")).to.be.false;
		pm.expect(pm.request.headers.all()).to.eql([{key: "X-Count", value: "2"}]);
		request.headers["X-Count"] = "ignored";
		pm.expect(pm.request.headers.get("x-count")).to.equal("2");
		console.info("sending", request.method);
		console.warn("count", request.data.count);
		pm.request.body.formdata = [{key: "text", value: "value"}, {key: "hidden", disabled: true}];
		pm.expect(request.data).to.eql({text: "value"});
	`
	_, logs, err := RunPre(script, &req, nil, 0)
	if err != nil || !reflect.DeepEqual(logs, []string{"sending POST", "count 2"}) {
		t.Fatalf("logs = %q, error = %v", logs, err)
	}
	if _, _, err := RunTests(`pm.expect(request.data).to.eql({text: "value"});`, req, testResponse(), nil, 0); err != nil {
		t.Fatalf("response script: %v", err)
	}
}

func TestScriptAwaitsSubRequestWithVariables(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		if r.URL.Path != "/token" || r.Header.Get("X-Seed") != "ready" ||
			r.Header.Get("X-Disabled") != "" || r.PostForm.Get("value") != "ready" || r.PostForm.Has("skip") {
			t.Errorf("path = %q, headers = %v, form = %v", r.URL.Path, r.Header, r.PostForm)
		}
		_, _ = w.Write([]byte(`{"token":"fresh"}`))
	}))
	defer server.Close()
	req := model.NewRequest("await")
	out := RunPreWithOptions(`
		pm.variables.set("seed", "ready");
		const res = await pm.sendRequest({
			url: "{{server}}/{{path}}",
			method: "POST",
			header: [
				{key: "X-Seed", value: "{{seed}}"},
				{key: "X-Disabled", value: "skip", disabled: true}
			],
			body: {mode: "urlencoded", urlencoded: [
				{key: "value", value: "{{seed}}"},
				{key: "skip", value: "skip", disabled: true}
			]}
		});
		pm.environment.set("token", res.json().token);
	`, &req, nil, 0, RunOptions{
		Globals:       []model.KV{{Key: "server", Value: server.URL}},
		IterationData: []model.KV{{Key: "path", Value: "token"}},
	})
	if token, _ := vars.Lookup(out.Vars, "token"); out.Err != nil || token != "fresh" {
		t.Fatalf("token = %q, error = %v", token, out.Err)
	}
}

func TestScriptAsyncAssertionsAndRejections(t *testing.T) {
	req := model.NewRequest("async")
	results, _, err := RunTests(`
		pm.test("async pass", async () => {
			const n = await Promise.resolve(4);
			pm.expect(n).to.equal(4);
		});
		pm.test("sync false", () => false);
		pm.test("callback pass", done => { Promise.resolve().then(() => done()); });
		pm.test("rejected", async () => { throw new Error("assertion"); });
		pm.test("unfinished callback", done => {});
	`, req, testResponse(), nil, 0)
	want := []Result{
		{Name: "async pass", Passed: true}, {Name: "sync false", Error: "Test returned false"},
		{Name: "callback pass", Passed: true}, {Name: "rejected", Error: "assertion"},
		{Name: "unfinished callback", Error: "Test did not finish"},
	}
	if err != nil || !reflect.DeepEqual(results, want) {
		t.Fatalf("results = %+v, error = %v", results, err)
	}
	for _, tc := range []struct{ src, want string }{
		{`await Promise.reject(new Error("failure"));`, "failure"},
		{`Promise.reject(new Error("ignored"));`, "ignored"},
		{`await new Promise(() => {});`, "did not finish awaiting"},
	} {
		if _, _, err := RunPre(tc.src, &req, nil, 0); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %q", tc.src, err, tc.want)
		}
	}
	if _, _, err := RunPre(`try { await Promise.reject("handled"); } catch (_) {}`, &req, nil, 0); err != nil {
		t.Fatalf("handled rejection: %v", err)
	}
	if _, _, err := RunPre(`await Promise.resolve(); while (true) {}`, &req, nil, 20*time.Millisecond); !errors.Is(err, ErrTimeout) {
		t.Fatalf("async timeout: %v", err)
	}
}
