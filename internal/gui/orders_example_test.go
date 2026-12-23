package gui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/runbrick/reva/internal/execution"
	"github.com/runbrick/reva/internal/i18n"
	"github.com/runbrick/reva/internal/mockserver"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/runner"
	"github.com/runbrick/reva/internal/service/fake"
	requestservice "github.com/runbrick/reva/internal/service/request"
	"github.com/runbrick/reva/internal/storage"
)

func TestOrdersExampleHeadlessRunner(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	fixture, err := filepath.Abs(filepath.Join("..", "..", "examples", "orders"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(fixture, "reva-data")
	var collection model.Collection
	if err := storage.ReadJSON(filepath.Join(dir, "collections", "orders.json"), &collection); err != nil {
		t.Fatal(err)
	}
	configs, err := mockserver.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg, ok := configs.Get("orders-mock")
	if !ok || cfg.Host != "127.0.0.1" {
		t.Fatalf("expected the loopback Mock configuration, got %+v", cfg)
	}
	cfg.Port = 0
	manager := mockserver.NewManager()
	t.Cleanup(manager.StopAll)
	addr, err := manager.Start(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	collection.Variables[0].Value = "http://" + addr
	original := filepath.Join(fixture, "rows.csv")
	fixed := filepath.Join(t.TempDir(), "rows-fixed.csv")
	if err := os.WriteFile(fixed, []byte("expectedCount\n2\n2\n"), 0600); err != nil {
		t.Fatal(err)
	}

	for _, variant := range []struct {
		name, rows string
		stop       bool
		counts     runner.Counts
		assertions runner.Assertions
	}{
		{"continue", original, false, runner.Counts{Total: 4, Passed: 3, Failed: 1}, runner.Assertions{Passed: 3, Failed: 1}},
		{"stop", original, true, runner.Counts{Total: 4, Passed: 1, Failed: 1, Skipped: 2}, runner.Assertions{Passed: 1, Failed: 1}},
		{"corrected", fixed, false, runner.Counts{Total: 4, Passed: 4}, runner.Assertions{Passed: 4}},
	} {
		t.Run(variant.name, func(t *testing.T) {
			svc := fake.New()
			svc.Requests = requestservice.New()
			if err := svc.Collections.Save(collection); err != nil {
				t.Fatal(err)
			}
			h := newHarness(t, svc)
			collectionRunOverview(h, collection.ID, "")
			text, labels := h.App.S.Collections, i18n.RunnerFor(h.App.S.Lang)
			h.click(text.RunCollection)
			if err := h.D.QueueOpenFiles([]string{variant.rows}, nil); err != nil {
				t.Fatal(err)
			}
			h.click(labels.BrowseData)
			if variant.stop {
				h.click(text.RunStopOnFailure)
			}
			h.click(text.RunStart)
			report := collectionRunReport(h)
			if report.Iterations != 2 || report.Counts != variant.counts ||
				report.Assertions != variant.assertions || len(report.Requests) != 4 {
				t.Fatalf("unexpected report: %+v", report)
			}
			for i, entry := range report.Requests {
				if entry.Ordinal != i+1 || entry.Iteration != i/2+1 {
					t.Fatalf("unexpected request position: %+v", entry)
				}
				outcome, status, assertions := runner.Passed, 201, runner.Assertions{Passed: 1}
				if i%2 == 1 {
					status = 200
				}
				if i == 1 && variant.counts.Failed != 0 {
					outcome, assertions = runner.Failed, runner.Assertions{Failed: 1}
					if entry.Code != runner.CodeAssertion || entry.Stage != execution.StageComplete {
						t.Fatalf("unexpected failure: %+v", entry)
					}
				}
				if i >= 2 && variant.stop {
					outcome, status, assertions = runner.Skipped, 0, runner.Assertions{}
				}
				if entry.Outcome != outcome || entry.StatusCode != status || entry.Assertions != assertions {
					t.Fatalf("unexpected request outcome: %+v", entry)
				}
			}
		})
	}
}
