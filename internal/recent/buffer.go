// Package recent stores bounded, newest-first snapshots of network activity.
package recent

import "sync"

// Buffer owns its values. The clone function must detach all mutable fields.
type Buffer[T any] struct {
	mu          sync.RWMutex
	values      []T
	limit, next int
	revision    uint64
	clone       func(T) T
}

func New[T any](limit int, clone func(T) T) *Buffer[T] {
	return &Buffer[T]{limit: limit, clone: clone}
}

func (b *Buffer[T]) Add(value T) {
	value = b.clone(value)
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.values) < b.limit {
		b.values = append(b.values, value)
	} else {
		b.values[b.next] = value
		b.next = (b.next + 1) % b.limit
	}
	b.revision++
}

func (b *Buffer[T]) Snapshot() []T {
	b.mu.RLock()
	n := len(b.values)
	var out []T
	if n > 0 {
		out = make([]T, n)
		j := b.next
		for i := range out {
			if j == 0 {
				j = n
			}
			j--
			out[i] = b.values[j]
		}
	}
	b.mu.RUnlock()
	// Stored values are replaced wholesale, so deep copies need no lock.
	for i := range out {
		out[i] = b.clone(out[i])
	}
	return out
}

func (b *Buffer[T]) Clear() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.values = nil
	b.next = 0
	b.revision++
}

func (b *Buffer[T]) Version() uint64 {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.revision
}

func (b *Buffer[T]) Len() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.values)
}
