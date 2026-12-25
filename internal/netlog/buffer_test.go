package netlog

import (
	"github.com/runbrick/reva/internal/model"
	"testing"
)

func TestBufferSnapshotIsolation(t *testing.T) {
	log := New(2)
	event := Event{RequestHeaders: []model.KV{{Key: "Accept", Value: "json"}}, ResponseHeaders: []model.KV{{Key: "X-Id", Value: "42"}}}
	log.Add(event)
	event.RequestHeaders[0].Value = "mutated"
	snapshot := log.List()
	snapshot[0].ResponseHeaders[0].Value = "mutated"
	got := log.List()[0]
	if got.RequestHeaders[0].Value != "json" || got.ResponseHeaders[0].Value != "42" {
		t.Fatal("caller modified stored headers")
	}
}
