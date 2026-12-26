package logger

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	noAvailableChannelWindow = time.Minute
	maxAggregatedErrors      = 4096
)

type aggregateEntry struct {
	event Event
	count int
	last  time.Time
}

var noAvailableChannelState struct {
	sync.Mutex
	entries map[string]aggregateEntry
}

var accessLogSkipState struct {
	sync.Mutex
	requests map[string]time.Time
}

func isNoAvailableChannel(event Event) bool {
	message := strings.ToLower(event.Message)
	return strings.Contains(message, "no available channel") ||
		strings.Contains(event.Message, "无可用渠道") ||
		strings.Contains(event.Message, "無可用管道")
}

func aggregateKey(event Event) string {
	return fmt.Sprintf("%d\x00%s\x00%s\x00%s", event.UserID, event.GroupName, event.ModelName, event.Path)
}

func aggregateEvent(event Event) (*Event, bool) {
	if !isNoAvailableChannel(event) {
		return nil, true
	}
	if event.RequestID != "" {
		markAccessLogSkip(event.RequestID)
	}

	now := time.Now()
	key := aggregateKey(event)
	noAvailableChannelState.Lock()
	defer noAvailableChannelState.Unlock()
	if noAvailableChannelState.entries == nil {
		noAvailableChannelState.entries = make(map[string]aggregateEntry)
	}
	for existingKey, entry := range noAvailableChannelState.entries {
		if existingKey != key && now.Sub(entry.last) >= noAvailableChannelWindow {
			delete(noAvailableChannelState.entries, existingKey)
		}
	}
	if len(noAvailableChannelState.entries) >= maxAggregatedErrors {
		for existingKey := range noAvailableChannelState.entries {
			delete(noAvailableChannelState.entries, existingKey)
			break
		}
	}

	if entry, ok := noAvailableChannelState.entries[key]; ok {
		if now.Sub(entry.last) < noAvailableChannelWindow {
			entry.count++
			entry.last = now
			noAvailableChannelState.entries[key] = entry
			return nil, false
		}
		summary := entry.event
		summary.Level = Warn
		summary.Message = fmt.Sprintf("%s; repeated=%d window_seconds=%d", entry.event.Message, entry.count, int(noAvailableChannelWindow/time.Second))
		summary.RepeatCount = entry.count
		summary.FirstSeenAt = entry.event.FirstSeenAt
		summary.LastSeenAt = entry.last.UnixMilli()
		noAvailableChannelState.entries[key] = aggregateEntry{event: event, count: 1, last: now}
		return &summary, true
	}

	noAvailableChannelState.entries[key] = aggregateEntry{event: event, count: 1, last: now}
	return nil, true
}

func markAccessLogSkip(requestID string) {
	if requestID == "" {
		return
	}
	accessLogSkipState.Lock()
	if accessLogSkipState.requests == nil {
		accessLogSkipState.requests = make(map[string]time.Time)
	}
	accessLogSkipState.requests[requestID] = time.Now().Add(noAvailableChannelWindow)
	accessLogSkipState.Unlock()
}

// ConsumeSkipAccessLog suppresses the matching access record once.
func ConsumeSkipAccessLog(requestID string) bool {
	if requestID == "" {
		return false
	}
	accessLogSkipState.Lock()
	defer accessLogSkipState.Unlock()
	deadline, ok := accessLogSkipState.requests[requestID]
	if !ok {
		return false
	}
	delete(accessLogSkipState.requests, requestID)
	return time.Now().Before(deadline)
}
