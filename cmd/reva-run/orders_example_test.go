package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/execution"
	"github.com/runbrick/reva/internal/mockserver"
	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/runner"
)

func TestOrdersExampleCLI(t *testing.T) {
	fixture := filepath.Join("..", "..", "examples", "orders")
	for _, existing := range []bool{false, true} {
		name := "empty"
		if existing {
			name = "same-name-collection-in-personal-home"
		}
		t.Run(name, func(t *testing.T) {
			personal := t.TempDir()
			t.Setenv("REVA_HOME", personal)
			if existing {
				// Even the same ID as the sample is safe in a separate workspace.
				writeJSON(t, personal, "collections/orders.json", model.Collection{
					Version: 1, ID: "orders", Name: "Orders (sample data)", Items: []model.Item{},
				})
				writeJSON(t, personal, "environments/personal.json", model.Environment{
					Version: 1, ID: "personal", Name: "Personal", Variables: []model.KV{{Key: "baseUrl", Value: "private"}},
				})
				if err := os.WriteFile(filepath.Join(personal, "drafts.json"), []byte(`{"draft":"personal"}`), 0600); err != nil {
					t.Fatal(err)
				}
			}
			personalBefore := ordersFiles(t, personal)
			demo := t.TempDir()
			for _, path := range []string{"reva-data/collections/orders.json", "reva-data/mock_servers.json", "rows.csv"} {
				contents, err := os.ReadFile(filepath.Join(fixture, path))
				if err != nil {
					t.Fatal(err)
				}
				target := filepath.Join(demo, path)
				if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(target, contents, 0600); err != nil {
					t.Fatal(err)
				}
			}
			dir := filepath.Join(demo, "reva-data")
			input, code := loadInput(dir, "orders", "")
			if code != "" {
				t.Fatal(code)
			}
			mockStore, err := mockserver.OpenStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			cfg, ok := mockStore.Get("orders-mock")
			if !ok || cfg.ID != "orders-mock" || cfg.Host != "127.0.0.1" || cfg.Port != 18080 ||
				len(cfg.Routes) != 2 || len(input.collection.Variables) != 1 ||
				input.collection.Variables[0] != (model.KV{Key: "baseUrl", Value: "http://127.0.0.1:18080"}) {
				t.Fatalf("unexpected sample configuration: %+v %+v", cfg, input.collection.Variables)
			}
			// Use an OS-assigned loopback port to keep the test independent of other runs.
			cfg.Port = 0
			manager := mockserver.NewManager()
			t.Cleanup(manager.StopAll)
			addr, err := manager.Start(cfg, nil)
			if err != nil {
				t.Fatal(err)
			}
			input.collection.Variables[0].Value = "http://" + addr
			writeJSON(t, dir, "collections/orders.json", input.collection)
			original := filepath.Join(demo, "rows.csv")
			fixed := filepath.Join(demo, "rows-fixed.csv")
			csv, err := os.ReadFile(original)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(strings.Fields(string(csv)), " ") != "expectedCount 3 2" {
				t.Fatalf("unexpected original CSV: %q", csv)
			}
			if err := os.WriteFile(fixed, bytes.Replace(csv, []byte("3"), []byte("2"), 1), 0600); err != nil {
				t.Fatal(err)
			}
			beforeRuns := ordersFiles(t, demo)
			for _, variant := range []struct {
				name, rows string
				stop       bool
				exit       int
				outcomes   []runner.Outcome
				counts     runner.Counts
				assertions runner.Assertions
			}{
				{"continue", original, false, exitFailed, []runner.Outcome{runner.Passed, runner.Failed, runner.Passed, runner.Passed},
					runner.Counts{Total: 4, Passed: 3, Failed: 1}, runner.Assertions{Passed: 3, Failed: 1}},
				{"stop", original, true, exitFailed, []runner.Outcome{runner.Passed, runner.Failed, runner.Skipped, runner.Skipped},
					runner.Counts{Total: 4, Passed: 1, Failed: 1, Skipped: 2}, runner.Assertions{Passed: 1, Failed: 1}},
				{"corrected", fixed, false, exitOK, []runner.Outcome{runner.Passed, runner.Passed, runner.Passed, runner.Passed},
					runner.Counts{Total: 4, Passed: 4}, runner.Assertions{Passed: 4}},
			} {
				t.Run(variant.name, func(t *testing.T) {
					manager.ClearLogs(cfg.ID)
					ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					defer cancel()
					var stdout, stderr bytes.Buffer
					args := []string{"--data-dir", dir, "--collection", "orders", "--data-file", variant.rows}
					if variant.stop {
						args = append(args, "--stop-on-failure")
					}
					if got := run(ctx, args, &stdout, &stderr); got != variant.exit || stderr.Len() != 0 {
						t.Fatalf("exit=%d stderr=%s report=%s", got, &stderr, &stdout)
					}
					var report runner.Report
					if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
						t.Fatal(err)
					}
					if report.Iterations != 2 || report.Counts != variant.counts ||
						report.Assertions != variant.assertions || len(report.Requests) != 4 {
						t.Fatalf("unexpected report: %+v", report)
					}
					calls := manager.Logs(cfg.ID)
					if len(calls) != 4-variant.counts.Skipped {
						t.Fatalf("unexpected calls: %+v", calls)
					}
					for i, entry := range report.Requests {
						outcome := variant.outcomes[i]
						sent := outcome != runner.Skipped
						if entry.Ordinal != i+1 || entry.Iteration != i/2+1 || entry.Outcome != outcome || entry.Sent != sent {
							t.Fatalf("unexpected request position or outcome: %+v", entry)
						}
						if !sent {
							if entry.StatusCode != 0 || entry.Assertions != (runner.Assertions{}) {
								t.Fatalf("skipped request has execution data: %+v", entry)
							}
							continue
						}
						method, path, status := "POST", "/orders", 201
						if i%2 == 1 {
							method, path, status = "GET", "/orders/42", 200
						}
						call := calls[len(calls)-1-i]
						if !call.Matched || call.Method != method || call.Path != path || call.StatusCode != status || entry.StatusCode != status {
							t.Fatalf("unexpected request or response: %+v %+v", call, entry)
						}
						assertions := runner.Assertions{Passed: 1}
						if outcome == runner.Failed {
							assertions = runner.Assertions{Failed: 1}
							if entry.Code != runner.CodeAssertion || entry.Stage != execution.StageComplete {
								t.Fatalf("expected assertion failure: %+v", entry)
							}
						}
						if entry.Assertions != assertions {
							t.Fatalf("unexpected request assertions: %+v", entry)
						}
					}
				})
			}
			if after := ordersFiles(t, demo); !reflect.DeepEqual(after, beforeRuns) {
				t.Fatal("running the sample changed its saved files")
			}
			if err := manager.Stop(cfg.ID); err != nil {
				t.Fatal(err)
			}
			ln, err := net.Listen("tcp", addr)
			if err != nil {
				t.Fatalf("stop did not release %s: %v", addr, err)
			}
			_ = ln.Close()
			for path := range beforeRuns {
				if err := os.Remove(filepath.Join(demo, path)); err != nil {
					t.Fatal(err)
				}
			}
			if len(ordersFiles(t, demo)) != 0 || !reflect.DeepEqual(ordersFiles(t, personal), personalBefore) {
				t.Fatal("cleanup left sample files or changed personal files")
			}
		})
	}
}

func ordersFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	if err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		files[relative] = string(data)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return files
}
