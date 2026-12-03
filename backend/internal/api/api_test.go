package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"elevator-sim/internal/simulation"
)

func TestValidateZones(t *testing.T) {
	valid := []simulation.Zone{
		{Name: "Lobby", StartFloor: 1, EndFloor: 2},
		{Name: "Offices", StartFloor: 3, EndFloor: 8},
	}
	if err := validateZones(valid, 8); err != nil {
		t.Fatalf("valid zones rejected: %v", err)
	}

	invalid := []simulation.Zone{
		{Name: "Low rise", StartFloor: 1, EndFloor: 4},
		{Name: "High rise", StartFloor: 4, EndFloor: 8},
	}
	if err := validateZones(invalid, 8); err == nil {
		t.Fatal("overlapping zones were accepted")
	}
}

func TestIsAllowedOrigin(t *testing.T) {
	tests := []struct {
		name        string
		origin      string
		requestHost string
		want        bool
	}{
		{name: "missing origin", origin: "", requestHost: "localhost:8080", want: true},
		{name: "vite localhost origin", origin: "http://localhost:5173", requestHost: "localhost:8080", want: true},
		{name: "vite loopback origin", origin: "http://127.0.0.1:5173", requestHost: "localhost:8080", want: true},
		{name: "same host production origin", origin: "https://example.com", requestHost: "example.com", want: true},
		{name: "external origin", origin: "https://example.net", requestHost: "localhost:8080", want: false},
		{name: "malformed origin", origin: "not a url", requestHost: "localhost:8080", want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := isAllowedOrigin(test.origin, test.requestHost); got != test.want {
				t.Fatalf("isAllowedOrigin(%q, %q) = %v, want %v", test.origin, test.requestHost, got, test.want)
			}
		})
	}
}

func TestHandleFirefighterCallAcceptsDuringEmergencyMode(t *testing.T) {
	sim := simulation.NewTransientSim(14, 2)
	if !sim.SetFireServiceAccessCars([]int{2}) {
		t.Fatal("expected designated FSAE car to be configured")
	}
	if !sim.ActivateEmergencyMode("fire_recall") {
		t.Fatal("expected fire recall mode activation")
	}

	server := NewServer(sim, time.Second)
	request := httptest.NewRequest(http.MethodPost, "/api/firefighter-call", strings.NewReader(`{"floor":9}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	server.httpServer.Handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusAccepted)
	}
	found := false
	for _, instruction := range sim.Cars[1].Queue {
		if instruction.Phase == "firefighter" && instruction.Floor == 9 {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected designated car queue to include firefighter route: %+v", sim.Cars[1].Queue)
	}
}

func TestHandleFirefighterCallRejectsOutsideEmergencyModes(t *testing.T) {
	sim := simulation.NewTransientSim(14, 2)
	server := NewServer(sim, time.Second)
	request := httptest.NewRequest(http.MethodPost, "/api/firefighter-call", strings.NewReader(`{"floor":9}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	server.httpServer.Handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusConflict)
	}
}

func TestHandleGenerateReport(t *testing.T) {
	sim := simulation.NewTransientSim(8, 3)
	server := NewServer(sim, time.Second)
	request := httptest.NewRequest(http.MethodPost, "/api/report", nil)
	recorder := httptest.NewRecorder()

	server.httpServer.Handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var report struct {
		Filename string `json:"filename"`
		Text     string `json:"text"`
		Energy   struct {
			Cars []struct {
				CarID int `json:"carId"`
			} `json:"cars"`
		} `json:"energy"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &report); err != nil {
		t.Fatalf("invalid report JSON: %v", err)
	}
	if report.Filename == "" {
		t.Fatal("report filename should not be empty")
	}
	if !strings.Contains(report.Text, "Aggregate Metrics") || !strings.Contains(report.Text, "Energy (Current 24-Hour Day)") {
		t.Fatalf("report text missing required sections:\n%s", report.Text)
	}
	if len(report.Energy.Cars) != 3 {
		t.Fatalf("energy per-car count = %d, want 3", len(report.Energy.Cars))
	}
	_ = os.Remove(report.Filename)
}
