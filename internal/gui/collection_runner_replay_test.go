package gui

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/runner"
	"github.com/runbrick/reva/internal/service/fake"
	requestservice "github.com/runbrick/reva/internal/service/request"
)

func TestCollectionRunnerOrderReplay(t *testing.T) {
	for _, tc := range []struct {
		name, expected string
		stop           bool
		outcomes       [4]runner.Outcome
		status         [4]int
		counts         runner.Counts
		assertions     runner.Assertions
	}{
		{"continue", "3", false, [4]runner.Outcome{runner.Passed, runner.Failed, runner.Passed, runner.Passed},
			[4]int{201, 200, 201, 200}, runner.Counts{Total: 4, Passed: 3, Failed: 1}, runner.Assertions{Passed: 3, Failed: 1}},
		{"stop", "3", true, [4]runner.Outcome{runner.Passed, runner.Failed, runner.Skipped, runner.Skipped},
			[4]int{201, 200, 0, 0}, runner.Counts{Total: 4, Passed: 1, Failed: 1, Skipped: 2}, runner.Assertions{Passed: 1, Failed: 1}},
		{"fixed", "2", false, [4]runner.Outcome{runner.Passed, runner.Passed, runner.Passed, runner.Passed},
			[4]int{201, 200, 201, 200}, runner.Counts{Total: 4, Passed: 4}, runner.Assertions{Passed: 4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("REVA_HOME", dir)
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
			svc := fake.New()
			svc.Requests = requestservice.New()
			settings := model.DefaultSettings()
			if tc.stop {
				settings.Theme, settings.Language = "dark", "en"
			}
			if err := svc.Settings.Save(settings); err != nil {
				t.Fatal(err)
			}
			create := collectionRunItem("create-order", "{{baseUrl}}/orders")
			read := collectionRunItem("read-order", "{{baseUrl}}/orders/{{orderId}}")
			create.Request.Method = model.MethodPost
			create.Request.TestScript = `pm.test("捕获订单号", () => {
				pm.expect(pm.response.captureJSON("/id", "orderId")).to.equal(true)
			})`
			read.Request.TestScript = `pm.test("订单数量", () => {
				const expected = Number(pm.iterationData.get("expectedCount"))
				pm.expect(pm.response.json().count).to.equal(expected)
			})`
			col := model.Collection{ID: "orders", Name: "Orders", Auth: model.Auth{Type: model.AuthBearer, Token: "private-token"},
				Variables: []model.KV{{Key: "baseUrl", Value: server.URL}}, Items: []model.Item{
					{ID: "folder", Name: "Orders folder", Type: model.ItemFolder, Items: []model.Item{create, read}},
				}}
			if err := svc.Collections.Save(col); err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{"run-env", "other-env"} {
				if err := svc.Environments.Save(model.Environment{ID: id, Name: id}); err != nil {
					t.Fatal(err)
				}
			}
			path := filepath.Join(dir, "private-file.csv")
			if err := os.WriteFile(path, []byte("expectedCount\n"+tc.expected+"\n2\n"), 0600); err != nil {
				t.Fatal(err)
			}

			h := newHarness(t, svc)
			a := h.App
			draft := a.NewTab()
			draft.CollectionID, draft.Request, draft.Dirty = col.ID, read.Request.Clone(), true
			draft.Request.ID, draft.Request.URL = read.ID, "http://dirty-draft.invalid"
			draft.Response = &model.Response{StatusCode: 202}
			h.pump()
			collectionRunOverview(h, col.ID, "")
			text, labels := a.S.Collections, i18n.RunnerFor(a.S.Lang)
			h.click(text.RunCollection)
			h.click(labels.Scope)
			collectionsOption(h, "Orders folder")
			h.click(text.RunEnvironment)
			collectionsOption(h, "run-env")
			if err := h.D.QueueOpenFiles([]string{path}, nil); err != nil {
				t.Fatal(err)
			}
			h.click(labels.BrowseData)
			h.click(text.RunUseCookieSession)
			if tc.stop {
				h.click(text.RunStopOnFailure)
			}
			h.click(labels.PreviewCommand)
			if sends.Load() != 0 || !h.shows(labels.CommandDataFile) {
				t.Fatal("setup preview did not show the data placeholder or sent requests")
			}
			h.click(labels.CopyCommand)
			before := h.D.Clipboard()
			for _, part := range []string{"--collection orders", "--folder folder", "--environment run-env",
				"--cookie-session", "--data-dir '<DATA_DIR>'", "--data-file '<DATA_FILE>'"} {
				if !strings.Contains(before, part) {
					t.Fatalf("clipboard missing %q: %q", part, before)
				}
			}
			for _, private := range []string{dir, "private-file", "private-token", "private-cookie", server.URL, "expectedCount", "create-order"} {
				if strings.Contains(before, private) {
					t.Fatalf("clipboard leaked %q", private)
				}
			}
			if strings.Contains(before, "--stop-on-failure") != tc.stop || sends.Load() != 0 {
				t.Fatal("wrong stop option or clipboard action sent a request")
			}
			h.click(labels.BackToRunner)
			h.click(text.RunStart)
			report := collectionRunReport(h)
			if report.Iterations != 2 || report.Counts != tc.counts || report.Assertions != tc.assertions ||
				sends.Load() != int32(tc.counts.Total-tc.counts.Skipped) {
				t.Fatalf("wrong order replay summary: %+v; sends %d", report, sends.Load())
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
			a.selectEnvironment(col.ID, "other-env")
			t.Setenv("REVA_HOME", "")
			h.pump()
			h.click(labels.PreviewCommand)
			h.click(labels.CopyCommand)
			if after := h.D.Clipboard(); after != before {
				t.Fatalf("run options changed after execution: %q", after)
			}
			h.click(labels.BackToRunner)
			h.click(labels.FailuresOnly)
			if tc.expected == "2" {
				if !h.shows(labels.NoFailures) {
					t.Fatal("all-pass run should have no failed rows")
				}
				return
			}
			h.click(fmt.Sprintf("%s 1 · 2 · 200", labels.Iteration))
			if !h.shows(labels.StageTests) || h.shows(labels.DetailUnavailable) == tc.stop {
				t.Fatalf("stage shown %t; unavailable shown %t; selected %d; controls %q", h.shows(labels.StageTests),
					h.shows(labels.DetailUnavailable), a.collections.runner.list.Selected(), h.hitLabels())
			}
			h.click(labels.OpenRequest)
			selected := a.tabs[a.active]
			if selected == draft || selected.Request.ID != read.ID || selected.CollectionID != col.ID ||
				(selected.Response != nil) != tc.stop {
				t.Fatalf("wrong request or response selected: %+v", selected)
			}
			if tc.stop {
				env := selected.displayedResponseEnvironment()
				if !env.known || env.id != "run-env" || env.name != "run-env" || selected.diagnostics.failedAssertions != 1 {
					t.Fatalf("failed result lost its run environment or assertion count: %+v, %d", env, selected.diagnostics.failedAssertions)
				}
			}
			if !draft.Dirty || draft.Request.URL != "http://dirty-draft.invalid" || draft.Response.StatusCode != 202 ||
				sends.Load() != int32(tc.counts.Total-tc.counts.Skipped) {
				t.Fatal("locating failed execution changed draft or sent a request")
			}
			collectionRunOverview(h, col.ID, "")
			h.click(text.RunCollection)
			if !a.collections.runner.failuresOnly || a.collections.runner.report.Counts != tc.counts {
				t.Fatal("viewing a request discarded the run summary")
			}
			h.click(text.RunViewRequests)
			a.settings.dir = t.TempDir()
			h.click(text.RunCollection)
			if a.collections.runner.report.Version != 0 {
				t.Fatal("a summary from the previous workspace was reopened")
			}
		})
	}
}

func TestCollectionRunnerCommandBlocksStaleTargets(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	svc := fake.New()
	col := model.Collection{ID: "orders", Name: "Orders", Items: []model.Item{
		{ID: "folder", Name: "Orders folder", Type: model.ItemFolder},
	}}
	if err := svc.Collections.Save(col); err != nil {
		t.Fatal(err)
	}
	if err := svc.Environments.Save(model.Environment{ID: "test-env", Name: "Test environment"}); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, svc)
	collectionRunOverview(h, col.ID, "")
	text, labels := h.App.S.Collections, i18n.RunnerFor(h.App.S.Lang)
	h.click(text.RunCollection)
	h.click(labels.Scope)
	collectionsOption(h, "Orders folder")
	h.click(text.RunEnvironment)
	collectionsOption(h, "Test environment")
	h.click(labels.PreviewCommand)
	h.click(labels.CopyCommand)
	before := h.D.Clipboard()
	col.Items = nil
	if err := svc.Collections.Save(col); err != nil {
		t.Fatal(err)
	}
	if err := svc.Environments.Delete("test-env"); err != nil {
		t.Fatal(err)
	}
	h.D.SetClipboard("untouched")
	h.click(labels.CopyCommand)
	p := h.App.collections.runner.preview
	if h.D.Clipboard() != "untouched" || !p.blocked() || p.command != before ||
		!h.shows(labels.MissingFolder) || !h.shows(text.RunMissingEnvironment) {
		t.Fatal("an invalidated preview lost the selection, copied a command, or hid the stale targets")
	}
}

func BenchmarkCollectionRunnerSummaryPaint(b *testing.B) {
	application, collection := authBenchmarkApp(b)
	state := &application.collections.runner
	*state = collectionRunnerState{open: true, collectionID: collection.ID, failuresOnly: true}
	state.report = runner.Report{Version: runner.ReportVersion, Outcome: runner.Failed, Iterations: 1000}
	state.report.Counts = runner.Counts{Total: 10000, Passed: 9000, Failed: 1000}
	for i := range 10000 {
		entry := runner.RequestReport{Ordinal: i + 1, Iteration: i/10 + 1, Outcome: runner.Passed, StatusCode: 200}
		if i%10 == 9 {
			entry.Outcome, entry.Code = runner.Failed, runner.CodeAssertion
			state.failures = append(state.failures, i)
		}
		state.report.Requests = append(state.report.Requests, entry)
	}
	authBenchmarkPaint(b, application, application.Page, 960, 600)
}
