package capture

import (
	"github.com/runbrick/reva/internal/model"
	"testing"
)

func TestBufferSnapshotIsolation(t *testing.T) {
	log := NewRingBuffer(2)
	event := Entry{RequestHeaders: []model.KV{{Key: "Accept", Value: "json"}}, ResponseHeaders: []model.KV{{Key: "X-Id", Value: "42"}}}
	log.Add(event)
	event.RequestHeaders[0].Value = "mutated"
	snapshot := log.Entries()
	snapshot[0].ResponseHeaders[0].Value = "mutated"
	got := log.Entries()[0]
	if got.RequestHeaders[0].Value != "json" || got.ResponseHeaders[0].Value != "42" {
		t.Fatal("caller modified stored headers")
	}
}
