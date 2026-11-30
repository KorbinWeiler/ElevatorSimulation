package logger

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Event struct {
	Tick           int         `json:"tick"`
	SimulationTime string      `json:"simulationTime"`
	Type           string      `json:"type"`
	Timestamp      string      `json:"timestamp"`
	Data           interface{} `json:"data,omitempty"`
}

type Logger struct {
	mu     sync.RWMutex
	events []Event
	file   *os.File
}

const maxInMemoryEvents = 1000

func New(path string) (*Logger, error) {
	l := &Logger{}
	if path == "" {
		return l, nil
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	l.file = file
	return l, nil
}

func (l *Logger) Record(tick int, eventType string, data interface{}) {
	if l == nil {
		return
	}

	event := Event{
		Tick:           tick,
		SimulationTime: formatSimulationTime(tick),
		Type:           eventType,
		Timestamp:      time.Now().UTC().Format(time.RFC3339Nano),
		Data:           data,
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.events) == maxInMemoryEvents {
		copy(l.events, l.events[1:])
		l.events[len(l.events)-1] = event
	} else {
		l.events = append(l.events, event)
	}

	if l.file != nil {
		_ = json.NewEncoder(l.file).Encode(event)
	}
}

func (l *Logger) Events() []Event {
	if l == nil {
		return []Event{}
	}

	l.mu.RLock()
	defer l.mu.RUnlock()
	events := make([]Event, len(l.events))
	copy(events, l.events)
	return events
}

func (l *Logger) Close() error {
	if l == nil {
		return nil
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}

func formatSimulationTime(tick int) string {
	totalSeconds := tick * 5
	hours := totalSeconds / 3600
	minutes := (totalSeconds % 3600) / 60
	seconds := totalSeconds % 60
	return fmt.Sprintf("%02d:%02d:%02d", hours, minutes, seconds)
}
