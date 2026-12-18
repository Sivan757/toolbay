package events

import (
	"sync/atomic"
	"testing"
)

func TestBusPublishOrderAndUnsubscribe(t *testing.T) {
	bus := NewBus()
	var order []string
	var countB atomic.Int32

	unsubA := bus.Subscribe(func(ev Event) {
		order = append(order, "A:"+ev.Name+":"+ev.ToolSlug)
	})
	_ = bus.Subscribe(func(ev Event) {
		countB.Add(1)
		order = append(order, "B:"+ev.Name+":"+ev.ToolSlug)
	})

	bus.Publish(Event{ToolID: "t1", ToolSlug: "demo", Name: "row.created"})
	if len(order) != 2 || order[0] != "A:row.created:demo" || order[1] != "B:row.created:demo" {
		t.Fatalf("unexpected delivery order: %v", order)
	}

	unsubA()
	unsubA() // idempotent second call
	bus.Publish(Event{ToolID: "t1", ToolSlug: "demo", Name: "tool.published"})
	if len(order) != 3 || order[2] != "B:tool.published:demo" || countB.Load() != 2 {
		t.Fatalf("unexpected post-unsubscribe order: %v", order)
	}
}
