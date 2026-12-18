package events

import (
	"sync"
	"time"
)

// Event represents a domain lifecycle or data mutation event emitted by a ToolBay micro-app.
type Event struct {
	ToolID     string
	ToolSlug   string
	Name       string
	Data       map[string]any
	OccurredAt time.Time
}

// Handler processes a published domain Event synchronously or enqueues it onto an async worker queue.
type Handler func(ev Event)

type subEntry struct {
	id uint64
	fn Handler
}

// Bus provides an explicit, thread-safe in-process pub/sub bus decoupling domain mutations
// from outbound consumers (legacy per-tool Webhooks, Notification Rules, audit hooks).
type Bus struct {
	mu     sync.RWMutex
	nextID uint64
	subs   []subEntry
}

// NewBus constructs a ready-to-use domain Event Bus.
func NewBus() *Bus {
	return &Bus{}
}

// Subscribe registers fn to receive all published domain events and returns an idempotent unsubscribe closure.
func (b *Bus) Subscribe(fn Handler) func() {
	if b == nil || fn == nil {
		return func() {}
	}
	b.mu.Lock()
	b.nextID++
	id := b.nextID
	b.subs = append(b.subs, subEntry{id: id, fn: fn})
	b.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			for i, s := range b.subs {
				if s.id == id {
					b.subs = append(b.subs[:i], b.subs[i+1:]...)
					return
				}
			}
		})
	}
}

// Publish dispatches ev to all current subscribers in registration order without holding locks during callbacks.
func (b *Bus) Publish(ev Event) {
	if b == nil {
		return
	}
	if ev.OccurredAt.IsZero() {
		ev.OccurredAt = time.Now().UTC()
	}
	b.mu.RLock()
	if len(b.subs) == 0 {
		b.mu.RUnlock()
		return
	}
	snapshot := make([]Handler, len(b.subs))
	for i, s := range b.subs {
		snapshot[i] = s.fn
	}
	b.mu.RUnlock()

	for _, fn := range snapshot {
		fn(ev)
	}
}
