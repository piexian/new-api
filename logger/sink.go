package logger

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type EventSink interface {
	Write(context.Context, []Event) error
}

type SinkStats struct {
	Mode          string `json:"mode"`
	DatabaseReady bool   `json:"database_ready"`
	Fallback      bool   `json:"fallback"`
	QueueLength   int    `json:"queue_length"`
	QueueCapacity int    `json:"queue_capacity"`
	WriteFailures uint64 `json:"write_failures"`
	Dropped       uint64 `json:"dropped"`
	Total         uint64 `json:"total"`
	InstanceID    string `json:"instance_id"`
}

type eventSinkState struct {
	mu       sync.RWMutex
	sink     EventSink
	queue    chan Event
	done     chan struct{}
	stopped  chan struct{}
	capacity int
	running  bool
	failures atomic.Uint64
	dropped  atomic.Uint64
	total    atomic.Uint64
	fallback atomic.Bool
}

var runtimeSink eventSinkState

func RuntimeLogStorageMode() string {
	value := strings.ToLower(strings.TrimSpace(os.Getenv("RUNTIME_LOG_STORAGE")))
	if value == "database" || value == "both" {
		return value
	}
	return "file"
}

func StartEventSink(sink EventSink, capacity int) {
	if sink == nil {
		return
	}
	if capacity < 1 {
		capacity = 10000
	}
	_ = StopEventSink(context.Background())
	runtimeSink.mu.Lock()
	runtimeSink.sink = sink
	runtimeSink.queue = make(chan Event, capacity)
	runtimeSink.done = make(chan struct{})
	runtimeSink.stopped = make(chan struct{})
	runtimeSink.capacity = capacity
	runtimeSink.running = true
	runtimeSink.fallback.Store(false)
	runtimeSink.mu.Unlock()
	go eventSinkLoop()
}

func StopEventSink(ctx context.Context) error {
	runtimeSink.mu.Lock()
	if !runtimeSink.running {
		runtimeSink.mu.Unlock()
		return nil
	}
	close(runtimeSink.done)
	stopped := runtimeSink.stopped
	runtimeSink.running = false
	runtimeSink.mu.Unlock()
	select {
	case <-stopped:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func enqueueEvent(event Event) {
	runtimeSink.mu.RLock()
	queue := runtimeSink.queue
	running := runtimeSink.running
	runtimeSink.mu.RUnlock()
	if !running || queue == nil {
		return
	}
	runtimeSink.total.Add(1)
	select {
	case queue <- event:
	default:
		runtimeSink.dropped.Add(1)
		writeFallback([]Event{event})
	}
}

func eventSinkLoop() {
	runtimeSink.mu.RLock()
	queue := runtimeSink.queue
	sink := runtimeSink.sink
	done := runtimeSink.done
	stopped := runtimeSink.stopped
	runtimeSink.mu.RUnlock()
	defer close(stopped)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	batch := make([]Event, 0, 200)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		events := append([]Event(nil), batch...)
		batch = batch[:0]
		if err := sink.Write(context.Background(), events); err != nil {
			runtimeSink.failures.Add(1)
			runtimeSink.fallback.Store(true)
			if RuntimeLogStorageMode() == "database" {
				SetFileEnabled(true)
			}
			writeFallback(events)
			fmt.Fprintf(os.Stderr, "logger: runtime database write failed: %v\n", err)
		} else {
			runtimeSink.fallback.Store(false)
			if RuntimeLogStorageMode() == "database" {
				SetFileEnabled(false)
			}
		}
	}
	for {
		select {
		case event := <-queue:
			batch = append(batch, event)
			if len(batch) >= 200 {
				flush()
			}
		case <-ticker.C:
			flush()
		case <-done:
			for {
				select {
				case event := <-queue:
					batch = append(batch, event)
				default:
					flush()
					return
				}
			}
		}
	}
}

func writeFallback(events []Event) {
	if files == nil {
		return
	}
	for _, event := range events {
		if err := files.Write(event.line(), true); err != nil {
			fmt.Fprintf(os.Stderr, "logger: fallback write failed: %v\n", err)
		}
	}
}

func RuntimeLogSinkStats() SinkStats {
	runtimeSink.mu.RLock()
	queue := runtimeSink.queue
	capacity := runtimeSink.capacity
	running := runtimeSink.running
	fallback := runtimeSink.fallback.Load()
	runtimeSink.mu.RUnlock()
	length := 0
	if queue != nil {
		length = len(queue)
	}
	return SinkStats{
		Mode:          RuntimeLogStorageMode(),
		DatabaseReady: running && !fallback,
		Fallback:      runtimeSink.fallback.Load(),
		QueueLength:   length,
		QueueCapacity: capacity,
		WriteFailures: runtimeSink.failures.Load(),
		Dropped:       runtimeSink.dropped.Load(),
		Total:         runtimeSink.total.Load(),
		InstanceID:    InstanceID(),
	}
}
