package capture

import (
	"testing"
	"time"

	"github.com/runbrick/reva/internal/model"
)

func BenchmarkFullBufferAdd(b *testing.B) {
	log := NewRingBuffer(DefaultCapacity)
	event := Entry{ID: "sample", Timestamp: time.Unix(1, 0), URL: "https://example.test/orders", StatusCode: 200,
		RequestHeaders:  []model.KV{{Key: "Accept", Value: "application/json"}},
		ResponseHeaders: []model.KV{{Key: "Content-Type", Value: "application/json"}}}
	for range DefaultCapacity {
		log.Add(event)
	}
	for b.Loop() {
		log.Add(event)
	}
}
