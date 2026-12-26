package logger

import (
	"strings"
)

// EventWriter adapts package log output to the unified runtime logger.
type EventWriter struct {
	Level    string
	Category string
}

func NewEventWriter(level, category string) *EventWriter {
	return &EventWriter{Level: level, Category: category}
}

func (w *EventWriter) Write(data []byte) (int, error) {
	message := strings.TrimSpace(string(data))
	if message != "" {
		Log(nil, Event{Level: w.Level, Category: w.Category, Message: message})
	}
	return len(data), nil
}
