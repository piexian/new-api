package logger

import (
	"testing"
	"time"
)

func resetAggregationState() {
	noAvailableChannelState.Lock()
	noAvailableChannelState.entries = nil
	noAvailableChannelState.Unlock()
	accessLogSkipState.Lock()
	accessLogSkipState.requests = nil
	accessLogSkipState.Unlock()
}

func TestNoAvailableChannelAggregation(t *testing.T) {
	resetAggregationState()
	t.Cleanup(resetAggregationState)
	first := Event{
		RequestID: "request-1",
		UserID:    7,
		GroupName: "group-a",
		ModelName: "model-a",
		Path:      "/v1/embeddings",
		Message:   "分组 group-a 下模型 model-a 无可用渠道（distributor）",
	}
	if summary, keep := aggregateEvent(first); summary != nil || !keep {
		t.Fatalf("first event result = summary=%v keep=%v", summary, keep)
	}
	if !ConsumeSkipAccessLog(first.RequestID) {
		t.Fatal("first access log was not marked for suppression")
	}

	second := first
	second.RequestID = "request-2"
	if summary, keep := aggregateEvent(second); summary != nil || keep {
		t.Fatalf("repeated event result = summary=%v keep=%v", summary, keep)
	}
	if !ConsumeSkipAccessLog(second.RequestID) {
		t.Fatal("repeated access log was not marked for suppression")
	}

	noAvailableChannelState.Lock()
	entry := noAvailableChannelState.entries[aggregateKey(first)]
	entry.last = time.Now().Add(-noAvailableChannelWindow - time.Second)
	noAvailableChannelState.entries[aggregateKey(first)] = entry
	noAvailableChannelState.Unlock()

	third := first
	third.RequestID = "request-3"
	summary, keep := aggregateEvent(third)
	if summary == nil || !keep {
		t.Fatalf("expired event result = summary=%v keep=%v", summary, keep)
	}
	if summary.RepeatCount != 2 || summary.Level != Warn {
		t.Fatalf("summary = %+v", summary)
	}
}
