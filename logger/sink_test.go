package logger

import (
	"context"
	"sync"
	"testing"
)

type recordingSink struct {
	mu     sync.Mutex
	events []Event
}

func (s *recordingSink) Write(_ context.Context, events []Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, events...)
	return nil
}

func TestEventSinkFlushesBeforeStop(t *testing.T) {
	sink := &recordingSink{}
	StartEventSink(sink, 2)
	t.Cleanup(func() { _ = StopEventSink(context.Background()) })
	enqueueEvent(Event{EventID: "event-1"})
	enqueueEvent(Event{EventID: "event-2"})
	if err := StopEventSink(context.Background()); err != nil {
		t.Fatal(err)
	}

	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.events) != 2 {
		t.Fatalf("flushed events = %d, want 2", len(sink.events))
	}
}
