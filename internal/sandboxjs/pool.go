package sandboxjs

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

// ErrPoolBusy is returned when acquiring a concurrency slot times out before a slot becomes free.
var ErrPoolBusy = errors.New("sandbox concurrency pool is busy")

// PoolStats reports point-in-time utilization counters for a bounded execution Pool.
type PoolStats struct {
	Name     string `json:"name"`
	Capacity int    `json:"capacity"`
	Active   int64  `json:"active"`
	Waiting  int64  `json:"waiting"`
	Acquired int64  `json:"acquired"`
	Rejected int64  `json:"rejected"`
}

// Pool is a bounded concurrency semaphore with observability metrics, used to isolate
// realtime function execution from background scheduled jobs and workflows.
type Pool struct {
	name     string
	capacity int
	sem      chan struct{}
	active   atomic.Int64
	waiting  atomic.Int64
	acquired atomic.Int64
	rejected atomic.Int64
}

// NewPool creates a named bounded concurrency pool with capacity >= 1.
func NewPool(name string, capacity int) *Pool {
	if capacity <= 0 {
		capacity = 1
	}
	return &Pool{
		name:     name,
		capacity: capacity,
		sem:      make(chan struct{}, capacity),
	}
}

// NewRealtimePool creates a bounded semaphore dedicated to low-latency request functions and MCP script actions.
func NewRealtimePool(capacity int) *Pool {
	return NewPool("realtime", capacity)
}

// NewBackgroundPool creates a bounded semaphore dedicated to scheduled jobs and durable workflow ticks.
func NewBackgroundPool(capacity int) *Pool {
	return NewPool("background", capacity)
}

// Capacity returns the maximum number of concurrent executions allowed in this pool.
func (p *Pool) Capacity() int {
	if p == nil {
		return 0
	}
	return p.capacity
}

// Active returns the number of executions currently holding a slot.
func (p *Pool) Active() int {
	if p == nil {
		return 0
	}
	return int(p.active.Load())
}

// Stats returns a snapshot of pool capacity, active slots, waiters, and counters.
func (p *Pool) Stats() PoolStats {
	if p == nil {
		return PoolStats{}
	}
	return PoolStats{
		Name:     p.name,
		Capacity: p.capacity,
		Active:   p.active.Load(),
		Waiting:  p.waiting.Load(),
		Acquired: p.acquired.Load(),
		Rejected: p.rejected.Load(),
	}
}

func (p *Pool) makeRelease() func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			p.active.Add(-1)
			<-p.sem
		})
	}
}

// TryAcquire attempts to acquire a slot without blocking.
// Returns (release, true) on success or (nil, false) if all slots are busy.
func (p *Pool) TryAcquire() (func(), bool) {
	if p == nil {
		return func() {}, true
	}
	select {
	case p.sem <- struct{}{}:
		p.active.Add(1)
		p.acquired.Add(1)
		return p.makeRelease(), true
	default:
		p.rejected.Add(1)
		return nil, false
	}
}

// Acquire blocks until a slot becomes available or ctx is cancelled.
func (p *Pool) Acquire(ctx context.Context) (func(), error) {
	if p == nil {
		return func() {}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	// Fast path without touching waiting counter.
	select {
	case p.sem <- struct{}{}:
		p.active.Add(1)
		p.acquired.Add(1)
		return p.makeRelease(), nil
	default:
	}
	p.waiting.Add(1)
	defer p.waiting.Add(-1)
	select {
	case p.sem <- struct{}{}:
		p.active.Add(1)
		p.acquired.Add(1)
		return p.makeRelease(), nil
	case <-ctx.Done():
		p.rejected.Add(1)
		return nil, ctx.Err()
	}
}

// AcquireTimeout blocks up to wait for a slot to become available, returning ErrPoolBusy on timeout.
func (p *Pool) AcquireTimeout(ctx context.Context, wait time.Duration) (func(), error) {
	if p == nil {
		return func() {}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if wait <= 0 {
		rel, ok := p.TryAcquire()
		if !ok {
			return nil, ErrPoolBusy
		}
		return rel, nil
	}
	select {
	case p.sem <- struct{}{}:
		p.active.Add(1)
		p.acquired.Add(1)
		return p.makeRelease(), nil
	default:
	}
	p.waiting.Add(1)
	defer p.waiting.Add(-1)
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case p.sem <- struct{}{}:
		p.active.Add(1)
		p.acquired.Add(1)
		return p.makeRelease(), nil
	case <-timer.C:
		p.rejected.Add(1)
		return nil, ErrPoolBusy
	case <-ctx.Done():
		p.rejected.Add(1)
		return nil, ctx.Err()
	}
}
