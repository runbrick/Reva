package store_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service"
	"github.com/runbrick/reva/internal/storage"
)

func TestHistoryResultsRetention(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("REVA_HOME", dir)
	s := openStore(t, dir)
	h := s.History().(service.HistoryResults)
	entry := model.HistoryEntry{Request: model.NewRequest("request"), StatusCode: 200}
	response := &model.Response{
		StatusCode: 200, Body: []byte{0, 1, 255}, Size: 3,
		Headers: []model.KV{{Key: "X-Result", Value: "value"}},
		Trace:   &model.RequestTrace{Hops: []model.TraceHop{{RequestBody: "wire diagnostics"}}},
	}
	must(t, h.AddResult(entry, "collection", response))
	first := h.List()[0].ID
	must(t, h.AddResult(entry, "collection", &model.Response{StatusCode: 200, Body: []byte("second")}))
	second := h.List()[0].ID

	s = openStore(t, dir)
	h = s.History().(service.HistoryResults)
	got, err := h.Response(first)
	must(t, err)
	want := *response
	want.Trace = nil
	if !reflect.DeepEqual(got, &want) {
		t.Fatalf("reopened response = %#v, want %#v", got, want)
	}
	got, requestError, err := h.LatestResult("collection", entry.Request.ID)
	must(t, err)
	if got == nil || string(got.Body) != "second" || requestError != "" {
		t.Fatalf("latest result = %#v, request error %q", got, requestError)
	}
	got, _, err = h.LatestResult("different-collection", entry.Request.ID)
	must(t, err)
	if got != nil {
		t.Fatalf("result matched across collections: %#v", got)
	}
	must(t, h.ReplaceHistory(h.List()))
	got, _, err = h.LatestResult("collection", entry.Request.ID)
	must(t, err)
	if got == nil || string(got.Body) != "second" {
		t.Fatalf("replacing history summaries lost the response: %#v", got)
	}

	settings := s.Settings().Get()
	settings.HistoryLimit = 1
	must(t, s.Settings().Save(settings))
	got, err = h.Response(first)
	must(t, err)
	if got != nil {
		t.Fatal("trimmed response is still available")
	}
	files, err := os.ReadDir(filepath.Join(dir, storage.HistoryResponsesDir))
	must(t, err)
	if len(files) != 1 {
		t.Fatalf("after trimming: %d response files, want 1", len(files))
	}
	must(t, h.Delete(second))
	must(t, h.AddResult(entry, "collection", response))
	must(t, h.Clear())
	files, err = os.ReadDir(filepath.Join(dir, storage.HistoryResponsesDir))
	must(t, err)
	if len(files) != 0 {
		t.Fatalf("after clearing: %d response files, want 0", len(files))
	}
}

func TestHistoryResultWriteRollsBackWhenIndexWriteFails(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("REVA_HOME", dir)
	s := openStore(t, dir)
	h := s.History().(service.HistoryResults)
	index := filepath.Join(dir, "history.json")
	must(t, os.Mkdir(index, 0o755))
	entry := model.HistoryEntry{ID: "exchange", Request: model.NewRequest("request")}
	response := &model.Response{Body: []byte("response")}
	if err := h.AddResult(entry, "collection", response); err == nil {
		t.Fatal("saving history over a directory succeeded")
	}
	files, err := os.ReadDir(filepath.Join(dir, storage.HistoryResponsesDir))
	must(t, err)
	if len(h.List()) != 0 || len(files) != 0 {
		t.Fatalf("failed save left history entries or response files: %v, %v", h.List(), files)
	}
	must(t, os.Remove(index))
	must(t, h.AddResult(entry, "collection", response))
	got, err := h.Response(entry.ID)
	must(t, err)
	if got == nil || string(got.Body) != "response" {
		t.Fatalf("retry saved response %#v", got)
	}
}
