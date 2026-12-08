package loadtest

import (
	"context"
	"math"
	"math/rand/v2"
	"sync"
	"time"
)

// ComputeStepDelay calculates the think-time delay for a step according to its
// JMeter-style TimerConfig (falling back to legacy ThinkTimeMs when unset).
func ComputeStepDelay(step Step, rng *rand.Rand) time.Duration {
	delayMs := step.Timer.DelayMs
	if delayMs <= 0 && step.ThinkTimeMs > 0 {
		delayMs = step.ThinkTimeMs
	}
	kind := step.Timer.Kind
	if kind == "" {
		kind = TimerConstant
	}
	rangeMs := step.Timer.RangeMs

	var totalMs float64
	switch kind {
	case TimerUniform:
		totalMs = float64(delayMs)
		if rangeMs > 0 && rng != nil {
			totalMs += rng.Float64() * float64(rangeMs)
		}
	case TimerGaussian:
		totalMs = float64(delayMs)
		if rangeMs > 0 && rng != nil {
			totalMs += rng.NormFloat64() * float64(rangeMs)
		}
	case TimerPoisson:
		// JMeter PoissonRandomTimer: constant delay + Poisson(lambda) ms
		totalMs = float64(delayMs)
		if rangeMs > 0 && rng != nil {
			totalMs += float64(samplePoisson(float64(rangeMs), rng))
		}
	default: // TimerConstant
		totalMs = float64(delayMs)
	}
	if totalMs <= 0 {
		return 0
	}
	return time.Duration(totalMs * float64(time.Millisecond))
}

func samplePoisson(lambda float64, rng *rand.Rand) int {
	if lambda <= 0 {
		return 0
	}
	if lambda > 30 {
		// Normal approximation for large lambda to avoid exp(-lambda) underflow.
		v := math.Round(lambda + math.Sqrt(lambda)*rng.NormFloat64())
		if v < 0 {
			return 0
		}
		return int(v)
	}
	l := math.Exp(-lambda)
	k := 0
	p := 1.0
	for p > l {
		k++
		p *= rng.Float64()
	}
	return k - 1
}

// ThroughputPacer implements JMeter's ConstantThroughputTimer by spacing out
// request dispatches across all VUs to maintain TargetTPS requests/second.
type ThroughputPacer struct {
	mu       sync.Mutex
	interval time.Duration
	nextSlot time.Time
}

// NewThroughputPacer creates a pacer for targetTPS (>0). Returns nil if <=0.
func NewThroughputPacer(targetTPS float64) *ThroughputPacer {
	if targetTPS <= 0 {
		return nil
	}
	interval := time.Duration(float64(time.Second) / targetTPS)
	if interval < time.Microsecond {
		interval = time.Microsecond
	}
	return &ThroughputPacer{
		interval: interval,
		nextSlot: time.Now(),
	}
}

// Wait blocks until the caller's scheduled throughput slot or ctx cancellation.
func (p *ThroughputPacer) Wait(ctx context.Context) bool {
	if p == nil {
		return true
	}
	p.mu.Lock()
	now := time.Now()
	if p.nextSlot.Before(now) {
		p.nextSlot = now
	}
	slot := p.nextSlot
	p.nextSlot = slot.Add(p.interval)
	p.mu.Unlock()

	wait := time.Until(slot)
	if wait <= 0 {
		return ctx.Err() == nil
	}
	return sleepContext(ctx, wait)
}

// SyncBarrier implements JMeter's Synchronizing Timer (SyncTimer): it holds
// arriving VUs until groupSize VUs have reached the step, then releases them
// together for coordinated concurrency spikes.
type SyncBarrier struct {
	mu        sync.Mutex
	groupSize int
	timeout   time.Duration
	waiting   int
	releaseCh chan struct{}
}

// NewSyncBarrier creates a barrier releasing batches of groupSize VUs.
func NewSyncBarrier(groupSize int, timeoutMs int) *SyncBarrier {
	if groupSize <= 1 {
		return nil
	}
	timeout := time.Duration(timeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &SyncBarrier{
		groupSize: groupSize,
		timeout:   timeout,
		releaseCh: make(chan struct{}),
	}
}

// Arrive blocks until the batch reaches groupSize, timeout expires, or ctx ends.
func (b *SyncBarrier) Arrive(ctx context.Context) bool {
	if b == nil {
		return true
	}
	b.mu.Lock()
	ch := b.releaseCh
	b.waiting++
	if b.waiting >= b.groupSize {
		close(b.releaseCh)
		b.releaseCh = make(chan struct{})
		b.waiting = 0
		b.mu.Unlock()
		return ctx.Err() == nil
	}
	b.mu.Unlock()

	timer := time.NewTimer(b.timeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-ch:
		return ctx.Err() == nil
	case <-timer.C:
		// Release the current waiting generation on timeout so VUs don't stall.
		b.mu.Lock()
		if b.releaseCh == ch {
			close(b.releaseCh)
			b.releaseCh = make(chan struct{})
			b.waiting = 0
		}
		b.mu.Unlock()
		return ctx.Err() == nil
	}
}
