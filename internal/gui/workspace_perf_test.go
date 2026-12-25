package gui

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service/fake"
	"github.com/runbrick/reva/internal/service/store"
	"github.com/runbrick/reva/internal/storage"
	"github.com/vivaui/viva/app"
)

func workspaceFixture(t testing.TB) string {
	dir := t.TempDir()
	t.Setenv(storage.EnvHome, dir)
	s, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	col := workbenchOrderCollection("en")
	seed := col.Items[0]
	col.Items = nil
	for i := range 1000 {
		item := seed
		req := seed.Request.Clone()
		req.ID = fmt.Sprint(i)
		item.ID = req.ID
		item.Request = &req
		col.Items = append(col.Items, item)
	}
	if err := s.Collections().Save(col); err != nil {
		t.Fatal(err)
	}
	return dir
}

func workspaceDriver(t testing.TB, dir string) *app.Driver {
	s, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if errs := s.LoadErrors(); len(errs) > 0 {
		t.Fatal(errs)
	}
	svc := fake.New()
	svc.Collections, svc.Settings, svc.History, svc.Environments = s.Collections(), s.Settings(), s.History(), s.Environments()
	a := NewDesktop(svc)
	d, err := app.NewDriver(a.Config(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func BenchmarkWorkspaceStart(b *testing.B) {
	dir := workspaceFixture(b)
	for b.Loop() {
		d := workspaceDriver(b, dir)
		d.Close()
	}
}

func BenchmarkWorkspacePaint(b *testing.B) {
	d := workspaceDriver(b, workspaceFixture(b))
	defer d.Close()
	for b.Loop() {
		if err := d.Resize(1440, 900); err != nil {
			b.Fatal(err)
		}
	}
}

func TestWorkspaceHeap(t *testing.T) {
	dir := workspaceFixture(t)
	workspaceDriver(t, dir).Close()
	var start, end runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&start)
	d := workspaceDriver(t, dir)
	defer d.Close()
	for range 10 {
		if err := d.Resize(1440, 900); err != nil {
			t.Fatal(err)
		}
	}
	runtime.GC()
	runtime.ReadMemStats(&end)
	t.Logf("live heap delta %d bytes", int64(end.HeapAlloc)-int64(start.HeapAlloc))
}

func BenchmarkWorkspaceHistoryFilter(b *testing.B) {
	a := New(fake.New())
	var entries []model.HistoryEntry
	now := time.Now()
	for i := range 200 {
		e := historyEntry(fmt.Sprint(i), "https://example.test/items", model.MethodPost, now)
		e.Request.Body = model.Body{Mode: model.BodyJSON, Text: strings.Repeat("?", 8192)}
		entries = append(entries, e)
	}
	for b.Loop() {
		if a.history.search == "" {
			a.history.search = "items"
		} else {
			a.history.search = ""
		}
		a.history.rebuild(entries, a.S.History, now)
	}
}

func BenchmarkWorkspaceRequestPaint(b *testing.B) {
	s, err := store.Open(workspaceFixture(b))
	if err != nil {
		b.Fatal(err)
	}
	svc := fake.New()
	svc.Collections, svc.Settings, svc.History, svc.Environments = s.Collections(), s.Settings(), s.History(), s.Environments()
	a := NewDesktop(svc)
	col := svc.Collections.List()[0]
	a.OpenRequest(*col.Items[len(col.Items)-1].Request, col.ID)
	d, err := app.NewDriver(a.Config(), nil)
	if err != nil {
		b.Fatal(err)
	}
	defer d.Close()
	for b.Loop() {
		if err := d.Resize(1440, 900); err != nil {
			b.Fatal(err)
		}
	}
}

func TestHistoryReplacementRefreshesSameID(t *testing.T) {
	t.Setenv(storage.EnvHome, t.TempDir())
	svc := fake.New()
	svc.History = workspaceStore(t).History()
	entry := historyEntry("fixed", "https://example.test/old", model.MethodGet, time.Now())
	authMust(t, svc.History.Add(entry))
	h := newHarness(t, svc)
	h.App.Main = PageHistory
	authMust(t, h.D.Resize(1280, 800))
	if !h.shows(entry.Request.URL) {
		t.Fatal("original entry missing")
	}
	entry.Request.URL = "https://example.test/new"
	authMust(t, svc.History.(interface {
		ReplaceHistory([]model.HistoryEntry) error
	}).ReplaceHistory([]model.HistoryEntry{entry}))
	authMust(t, h.D.Resize(1280, 800))
	if !h.shows(entry.Request.URL) {
		t.Fatal("stale entry after same-ID replacement")
	}
}
