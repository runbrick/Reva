package loadtest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/request"
)

func TestRunIterationsWithProgressDoesNotDeadlock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	plan := Plan{
		ID:   "p-iter",
		Name: "Iter Progress",
		ThreadGroup: ThreadGroup{
			Mode:        ModeFixed,
			Concurrency: 2,
			DurationMs:  0,
			Iterations:  2,
		},
		Steps: []Step{{Name: "s1", Request: model.Request{Method: model.MethodGet, URL: srv.URL}}},
	}
	var progressCalls atomic.Int32
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rep, err := Run(ctx, plan, RunOptions{
		Sender:        request.New(),
		ProgressEvery: 10 * time.Millisecond,
		OnProgress:    func(Report) { progressCalls.Add(1) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Metrics.TotalRequests != 4 {
		t.Fatalf("total requests = %d, want 4", rep.Metrics.TotalRequests)
	}
}

func TestRunSpikeIterationsDoesNotHang(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(15 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	plan := Plan{
		ID:   "p-spike",
		Name: "Spike Iter",
		ThreadGroup: ThreadGroup{
			Mode:            ModeSpike,
			Concurrency:     1,
			SpikeBase:       1,
			SpikePeak:       3,
			SpikeAtMs:       5,
			SpikeDurationMs: 25,
			DurationMs:      0,
			Iterations:      2,
		},
		Steps: []Step{{Name: "s1", Request: model.Request{Method: model.MethodGet, URL: srv.URL}}},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := Run(ctx, plan, RunOptions{Sender: request.New()}); err != nil {
		t.Fatal(err)
	}
}

func TestDistributedTrailingSlashAndZeroMinMs(t *testing.T) {
	ws := &WorkerServer{ID: "w1", Sender: request.New()}
	wSrv := httptest.NewServer(ws.Handler())
	defer wSrv.Close()
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()

	master := NewMasterCoordinator(wSrv.Client())
	master.Register(wSrv.URL + "/")
	plan := Plan{
		ID:   "p-dist",
		Name: "Dist",
		ThreadGroup: ThreadGroup{
			Mode:        ModeFixed,
			Concurrency: 1,
			Iterations:  1,
		},
		Steps: []Step{{Name: "s1", Request: model.Request{Method: model.MethodGet, URL: target.URL}}},
	}
	rep, err := master.Execute(context.Background(), plan)
	if err != nil {
		t.Fatalf("distributed execute with trailing slash failed: %v", err)
	}
	if rep.Metrics.TotalRequests != 1 {
		t.Fatalf("total requests = %d, want 1", rep.Metrics.TotalRequests)
	}

	agg := AggregateReports(plan, []Report{
		{Metrics: Metrics{TotalRequests: 1, MinMs: 0, MaxMs: 1, AvgMs: 0.5}},
		{Metrics: Metrics{TotalRequests: 1, MinMs: 5, MaxMs: 10, AvgMs: 7.5}},
	})
	if agg.Metrics.MinMs != 0 {
		t.Fatalf("MinMs = %v, want 0", agg.Metrics.MinMs)
	}
}
