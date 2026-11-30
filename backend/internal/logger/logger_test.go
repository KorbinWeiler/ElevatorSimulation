package logger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecordStoresEventInMemoryAndJSONLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	eventLogger, err := New(path)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	eventLogger.Record(7, "call_queued", map[string]int{"floor": 3})
	events := eventLogger.Events()
	if len(events) != 1 {
		t.Fatalf("events length = %d, want 1", len(events))
	}
	if events[0].Tick != 7 || events[0].Type != "call_queued" {
		t.Fatalf("event = %+v, want tick 7 call_queued", events[0])
	}
	if events[0].SimulationTime != "00:00:35" {
		t.Fatalf("simulation time = %q, want 00:00:35", events[0].SimulationTime)
	}
	if err := eventLogger.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if !strings.Contains(string(content), `"tick":7`) ||
		!strings.Contains(string(content), `"simulationTime":"00:00:35"`) ||
		!strings.Contains(string(content), `"type":"call_queued"`) {
		t.Fatalf("JSON Lines content = %q", content)
	}
}

func TestRecordLimitsEventsInMemory(t *testing.T) {
	eventLogger, err := New("")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	for tick := 1; tick <= maxInMemoryEvents+1; tick++ {
		eventLogger.Record(tick, "tick", nil)
	}

	events := eventLogger.Events()
	if len(events) != maxInMemoryEvents {
		t.Fatalf("events length = %d, want %d", len(events), maxInMemoryEvents)
	}
	if events[0].Tick != 2 {
		t.Fatalf("first retained tick = %d, want 2", events[0].Tick)
	}
	if events[len(events)-1].Tick != maxInMemoryEvents+1 {
		t.Fatalf("last retained tick = %d, want %d", events[len(events)-1].Tick, maxInMemoryEvents+1)
	}
}
