package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/runner"
)

func TestCLIOrderReplay(t *testing.T) {
	var sends atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		sends.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Set-Cookie", "sid=private-cookie")
		switch req.Method + " " + req.URL.Path {
		case "POST /orders":
			w.WriteHeader(201)
			_, _ = io.WriteString(w, `{"id":"42"}`)
		case "GET /orders/42":
			_, _ = io.WriteString(w, `{"id":"42","count":2}`)
		default:
			http.NotFound(w, req)
		}
	}))
	defer server.Close()
	create, read := testItem("create-order", "{{baseUrl}}/orders"), testItem("read-order", "{{baseUrl}}/orders/{{orderId}}")
	create.Request.Method = model.MethodPost
	create.Request.TestScript = `pm.test("捕获订单号", () => {
		pm.expect(pm.response.captureJSON("/id", "orderId")).to.equal(true)
	})`
	read.Request.TestScript = `pm.test("订单数量", () => {
		const expected = Number(pm.iterationData.get("expectedCount"))
		pm.expect(pm.response.json().count).to.equal(expected)
	})`
	col := testCollection(model.Item{ID: "folder", Name: "Orders folder", Type: model.ItemFolder, Items: []model.Item{create, read}})
	col.Auth = model.Auth{Type: model.AuthBearer, Token: secret}
	col.Variables = []model.KV{{Key: "baseUrl", Value: server.URL}}
	for _, tc := range []struct {
		name, expected string
		stop           bool
		exit           int
		outcomes       [4]runner.Outcome
		status         [4]int
		counts         runner.Counts
		assertions     runner.Assertions
	}{
		{"continue", "3", false, exitFailed, [4]runner.Outcome{runner.Passed, runner.Failed, runner.Passed, runner.Passed},
			[4]int{201, 200, 201, 200}, runner.Counts{Total: 4, Passed: 3, Failed: 1}, runner.Assertions{Passed: 3, Failed: 1}},
		{"stop", "3", true, exitFailed, [4]runner.Outcome{runner.Passed, runner.Failed, runner.Skipped, runner.Skipped},
			[4]int{201, 200, 0, 0}, runner.Counts{Total: 4, Passed: 1, Failed: 1, Skipped: 2}, runner.Assertions{Passed: 1, Failed: 1}},
		{"fixed", "2", false, exitOK, [4]runner.Outcome{runner.Passed, runner.Passed, runner.Passed, runner.Passed},
			[4]int{201, 200, 201, 200}, runner.Counts{Total: 4, Passed: 4}, runner.Assertions{Passed: 4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("REVA_HOME", dir)
			writeCollection(t, dir, col)
			writeJSON(t, dir, "environments/run-env.json", model.Environment{ID: "run-env", Version: model.SchemaVersion, Name: "Run environment"})
			path := workflowFile(t, dir, "private-file.csv", "expectedCount\n"+tc.expected+"\n2\n")
			args := []string{"--folder", "folder", "--environment", "run-env", "--cookie-session", "--data-file", path}
			if tc.stop {
				args = append(args, "--stop-on-failure")
			}
			sends.Store(0)
			exit, out, stderr := invoke(t, context.Background(), dir, args...)
			if exit != tc.exit || stderr != "" || sends.Load() != int32(tc.counts.Total-tc.counts.Skipped) {
				t.Fatalf("wrong process result: exit %d; sends %d; stderr %q", exit, sends.Load(), stderr)
			}
			for _, private := range []string{dir, "private-file", "private-cookie", server.URL, "/orders", "expectedCount",
				"create-order", "read-order", "run-env", "Orders folder", `"count":2`} {
				if strings.Contains(out, private) {
					t.Fatalf("report leaked %q", private)
				}
			}
			report := decodeReport(t, out)
			if report.Iterations != 2 || report.Counts != tc.counts || report.Assertions != tc.assertions || len(report.Requests) != 4 {
				t.Fatalf("wrong order replay summary: %+v", report)
			}
			for i, entry := range report.Requests {
				if entry.Iteration != i/2+1 || entry.Ordinal != i+1 || entry.Outcome != tc.outcomes[i] || entry.StatusCode != tc.status[i] {
					t.Fatalf("wrong execution at position %d: %+v", i, entry)
				}
				want := runner.Assertions{Passed: 1}
				switch entry.Outcome {
				case runner.Failed:
					want = runner.Assertions{Failed: 1}
					if entry.Code != runner.CodeAssertion {
						t.Fatalf("incorrect assertion failure: %+v", entry)
					}
				case runner.Skipped:
					want = runner.Assertions{}
				}
				if entry.Assertions != want {
					t.Fatalf("wrong assertions at position %d: %+v", i, entry)
				}
			}
		})
	}
}
