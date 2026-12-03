package api

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"elevator-sim/internal/simulation"

	"github.com/gorilla/websocket"
)

type Server struct {
	sim          *simulation.Simulation
	tickInterval time.Duration
	baseInterval time.Duration
	speedChanges chan float64
	httpServer   *http.Server

	clients   map[*websocket.Conn]struct{}
	clientsMu sync.Mutex
}

type configRequest struct {
	NumFloors           int               `json:"numFloors"`
	NumCars             int               `json:"numCars"`
	Zones               []simulation.Zone `json:"zones"`
	Occupancy           []int             `json:"occupancy"`
	AveragePersonWeight float64           `json:"averagePersonWeight"`
}

type callRequest struct {
	Floor     int    `json:"floor"`
	Direction string `json:"direction"`
}

type modeRequest struct {
	AutoMode     bool `json:"autoMode"`
	MinAutoCalls int  `json:"minAutoCalls"`
	MaxAutoCalls int  `json:"maxAutoCalls"`
}

type speedRequest struct {
	Speed float64 `json:"speed"`
}

type trafficRequest struct {
	TrafficMode string `json:"trafficMode"`
}

type emergencyModeRequest struct {
	Mode            string `json:"mode"`
	FireRecallFloor int    `json:"fireRecallFloor"`
}

type firefighterDispatchRequest struct {
	Floor int `json:"floor"`
}

type compareScenarioRequest struct {
	Name      string            `json:"name"`
	NumFloors int               `json:"numFloors"`
	NumCars   int               `json:"numCars"`
	Zones     []simulation.Zone `json:"zones"`
	Occupancy []int             `json:"occupancy"`
}

type compareRequest struct {
	CompletedTripsTarget int                      `json:"completedTripsTarget"`
	Scenarios            []compareScenarioRequest `json:"scenarios"`
}

type compareScenarioResult struct {
	Name             string                     `json:"name"`
	NumFloors        int                        `json:"numFloors"`
	NumCars          int                        `json:"numCars"`
	Zones            []simulation.Zone          `json:"zones"`
	Occupancy        []int                      `json:"occupancy"`
	TicksRun         int                        `json:"ticksRun"`
	SimulatedSeconds int                        `json:"simulatedSeconds"`
	Metrics          simulation.MetricsSnapshot `json:"metrics"`
}

type compareResponse struct {
	CompletedTripsTarget int                     `json:"completedTripsTarget"`
	Scenarios            []compareScenarioResult `json:"scenarios"`
}

type reportResponse struct {
	Timestamp   string                           `json:"timestamp"`
	Filename    string                           `json:"filename"`
	Text        string                           `json:"text"`
	Metrics     simulation.MetricsSnapshot       `json:"metrics"`
	Energy      simulation.EnergySnapshot        `json:"energy"`
	DailyEnergy []simulation.DailyEnergySnapshot `json:"dailyEnergy"`
}

type eventEnvelope struct {
	Type string      `json:"type"`
	Data interface{} `json:"data"`
}

type tickEvent struct {
	Tick    int                        `json:"tick"`
	Cars    []simulation.CarState      `json:"cars"`
	Metrics simulation.MetricsSnapshot `json:"metrics"`
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return isAllowedOrigin(r.Header.Get("Origin"), r.Host)
	},
}

func isAllowedOrigin(originHeader string, requestHost string) bool {
	if originHeader == "" {
		return true
	}

	origin, err := url.Parse(originHeader)
	if err != nil || origin.Scheme == "" || origin.Host == "" {
		return false
	}

	if strings.EqualFold(origin.Host, requestHost) {
		return true
	}

	hostname := strings.ToLower(origin.Hostname())
	return hostname == "localhost" || hostname == "127.0.0.1" || hostname == "::1"
}

func NewServer(sim *simulation.Simulation, tickInterval time.Duration) *Server {
	if tickInterval <= 0 {
		tickInterval = time.Second
	}

	server := &Server{
		sim:          sim,
		tickInterval: tickInterval,
		baseInterval: tickInterval,
		speedChanges: make(chan float64, 1),
		clients:      make(map[*websocket.Conn]struct{}),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/config", server.handleUpdateConfig)
	mux.HandleFunc("/api/call", server.handleCallElevator)
	mux.HandleFunc("/api/metrics", server.handleMetrics)
	mux.HandleFunc("/api/mode", server.handleUpdateMode)
	mux.HandleFunc("/api/speed", server.handleUpdateSpeed)
	mux.HandleFunc("/api/traffic", server.handleUpdateTraffic)
	mux.HandleFunc("/api/compare", server.handleCompareConfigurations)
	mux.HandleFunc("/api/log", server.handleGetLog)
	mux.HandleFunc("/api/trigger/door-obstruction", server.handleTriggerDoorObstruction)
	mux.HandleFunc("/api/trigger/overload", server.handleTriggerOverload)
	mux.HandleFunc("/api/emergency", server.handleEmergencyMode)
	mux.HandleFunc("/api/firefighter-call", server.handleFirefighterCall)
	mux.HandleFunc("/api/cars/", server.handleCarStatus)
	mux.HandleFunc("/api/report", server.handleGenerateReport)
	mux.HandleFunc("/ws", server.handleWebSocket)
	mux.HandleFunc("/health", server.handleHealth)

	server.httpServer = &http.Server{
		Handler: mux,
	}

	return server
}

func (s *Server) Start(addr string) error {
	s.httpServer.Addr = addr
	go s.tickLoop()
	return s.httpServer.ListenAndServe()
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.sim.Snapshot().Metrics)
}

func (s *Server) handleUpdateConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var request configRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		s.sim.RecordRejectedCall("invalid configuration payload", nil)
		http.Error(w, "invalid request payload", http.StatusBadRequest)
		return
	}

	if request.NumFloors < 2 || request.NumCars < 1 {
		http.Error(w, "numFloors must be >= 2 and numCars must be >= 1", http.StatusBadRequest)
		return
	}
	if len(request.Occupancy) != request.NumFloors {
		http.Error(w, "occupancy must contain one non-negative value per floor", http.StatusBadRequest)
		return
	}
	for _, occupancy := range request.Occupancy {
		if occupancy < 0 {
			http.Error(w, "occupancy values must be non-negative", http.StatusBadRequest)
			return
		}
	}
	if err := validateZones(request.Zones, request.NumFloors); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if request.AveragePersonWeight > 0 {
		if request.AveragePersonWeight < 20 || request.AveragePersonWeight > 250 {
			http.Error(w, "averagePersonWeight must be between 20 and 250 kg", http.StatusBadRequest)
			return
		}
	}
	s.sim.ConfigureBuilding(request.NumFloors, request.NumCars, request.Zones, request.Occupancy)
	if request.AveragePersonWeight > 0 {
		s.sim.ConfigureAveragePersonWeight(request.AveragePersonWeight)
	}
	snapshot := s.sim.Snapshot()
	s.broadcast("config_updated", snapshot)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(snapshot)
}

func normalizeComparisonZones(zones []simulation.Zone, floors int) []simulation.Zone {
	if len(zones) == 0 {
		return []simulation.Zone{{Name: "All floors", StartFloor: 1, EndFloor: floors}}
	}

	sortedZones := append([]simulation.Zone(nil), zones...)
	sort.Slice(sortedZones, func(i int, j int) bool {
		return sortedZones[i].StartFloor < sortedZones[j].StartFloor
	})

	normalized := make([]simulation.Zone, 0, len(sortedZones)+1)
	nextStart := 1
	for _, zone := range sortedZones {
		if nextStart > floors {
			break
		}
		startFloor := zone.StartFloor
		if startFloor < nextStart {
			startFloor = nextStart
		}
		if startFloor > floors {
			break
		}
		endFloor := zone.EndFloor
		if endFloor < startFloor {
			endFloor = startFloor
		}
		if endFloor > floors {
			endFloor = floors
		}
		if startFloor > endFloor {
			continue
		}
		name := strings.TrimSpace(zone.Name)
		if name == "" {
			name = fmt.Sprintf("Zone %d", len(normalized)+1)
		}
		normalized = append(normalized, simulation.Zone{
			Name:       name,
			StartFloor: startFloor,
			EndFloor:   endFloor,
		})
		nextStart = endFloor + 1
	}

	if len(normalized) == 0 {
		return []simulation.Zone{{Name: "All floors", StartFloor: 1, EndFloor: floors}}
	}
	normalized[0].StartFloor = 1
	normalized[len(normalized)-1].EndFloor = floors
	return normalized
}

func validateZones(zones []simulation.Zone, floors int) error {
	if len(zones) == 0 {
		return fmt.Errorf("at least one zone is required")
	}
	covered := make([]bool, floors)
	for _, zone := range zones {
		if strings.TrimSpace(zone.Name) == "" {
			return fmt.Errorf("zone names cannot be empty")
		}
		if zone.StartFloor < 1 || zone.EndFloor < zone.StartFloor || zone.EndFloor > floors {
			return fmt.Errorf("zone %q must use a valid floor range", zone.Name)
		}
		for floor := zone.StartFloor; floor <= zone.EndFloor; floor++ {
			if covered[floor-1] {
				return fmt.Errorf("zone ranges cannot overlap at floor %d", floor)
			}
			covered[floor-1] = true
		}
	}
	for index, isCovered := range covered {
		if !isCovered {
			return fmt.Errorf("floor %d is not assigned to a zone", index+1)
		}
	}
	return nil
}

func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("websocket upgrade failed: %v", err)
		return
	}

	s.clientsMu.Lock()
	s.clients[conn] = struct{}{}
	s.clientsMu.Unlock()

	s.sendEvent(conn, "snapshot", s.sim.Snapshot())

	go s.readPump(conn)
}

func (s *Server) handleCallElevator(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var request callRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		s.sim.RecordRejectedCall("invalid call payload", nil)
		http.Error(w, "invalid request payload", http.StatusBadRequest)
		return
	}

	if request.Floor < 1 {
		s.sim.RecordRejectedCall("floor must be >= 1", request)
		http.Error(w, "floor must be >= 1", http.StatusBadRequest)
		return
	}
	snapshot := s.sim.Snapshot()
	if request.Floor > snapshot.NumFloors {
		s.sim.RecordRejectedCall("floor must be within configured numFloors", request)
		http.Error(w, "floor must be within configured numFloors", http.StatusBadRequest)
		return
	}
	direction := strings.ToLower(strings.TrimSpace(request.Direction))
	if direction == "" {
		if request.Floor == snapshot.NumFloors {
			direction = "down"
		} else {
			direction = "up"
		}
	}
	if direction != "up" && direction != "down" {
		s.sim.RecordRejectedCall("direction must be up or down", request)
		http.Error(w, "direction must be up or down", http.StatusBadRequest)
		return
	}

	if !s.sim.CallCarDirectional(request.Floor, direction) {
		http.Error(w, "call could not be queued for current mode or direction", http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) handleUpdateMode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var request modeRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request payload", http.StatusBadRequest)
		return
	}
	if request.MinAutoCalls < 0 || request.MaxAutoCalls < request.MinAutoCalls {
		http.Error(w, "auto call range must satisfy 0 <= minCalls <= maxCalls", http.StatusBadRequest)
		return
	}

	s.sim.ConfigureAutoMode(request.AutoMode, request.MinAutoCalls, request.MaxAutoCalls)
	snapshot := s.sim.Snapshot()
	s.broadcast("mode_updated", snapshot)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(snapshot)
}

func (s *Server) handleUpdateSpeed(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var request speedRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request payload", http.StatusBadRequest)
		return
	}

	validSpeed := false
	for _, speed := range []float64{0.25, 0.5, 1, 2, 5} {
		if request.Speed == speed {
			validSpeed = true
			break
		}
	}
	if !validSpeed {
		http.Error(w, "speed must be 0.25, 0.5, 1, 2, or 5", http.StatusBadRequest)
		return
	}

	s.sim.ConfigureSpeed(request.Speed)
sendLoop:
	for {
		select {
		case s.speedChanges <- request.Speed:
			break sendLoop
		default:
			select {
			case <-s.speedChanges:
			default:
			}
		}
	}
	snapshot := s.sim.Snapshot()
	s.broadcast("speed_updated", snapshot)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(snapshot)
}

func (s *Server) handleUpdateTraffic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var request trafficRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request payload", http.StatusBadRequest)
		return
	}
	validModes := map[string]bool{
		"random": true, "up_peak": true, "lunch": true,
		"down_peak": true, "daily": true,
	}
	if !validModes[request.TrafficMode] {
		http.Error(w, "invalid traffic mode", http.StatusBadRequest)
		return
	}

	s.sim.ConfigureTrafficMode(request.TrafficMode)
	snapshot := s.sim.Snapshot()
	s.broadcast("traffic_updated", snapshot)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(snapshot)
}

func (s *Server) handleGetLog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.sim.Events())
}

func (s *Server) handleTriggerDoorObstruction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.sim.TriggerNextDoorObstruction() {
		http.Error(w, "door obstruction trigger is already queued", http.StatusConflict)
		return
	}
	snapshot := s.sim.Snapshot()
	s.broadcast("safety_trigger_updated", snapshot)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"trigger": "door_obstruction", "target": "next_car_to_stop", "snapshot": snapshot})
}

func (s *Server) handleTriggerOverload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.sim.TriggerNextOverload() {
		http.Error(w, "overload trigger is already queued", http.StatusConflict)
		return
	}
	snapshot := s.sim.Snapshot()
	s.broadcast("safety_trigger_updated", snapshot)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"trigger": "overload", "target": "next_car_to_stop", "snapshot": snapshot})
}

func (s *Server) handleGenerateReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	timestamp := time.Now().UTC().Format("2006-01-02T15-04-05Z")
	filename := fmt.Sprintf("elevator-report-%s.txt", timestamp)
	snapshot := s.sim.Snapshot()
	energy := s.sim.EnergySnapshot()
	dailyEnergy := s.sim.DailyEnergySnapshots()

	var text strings.Builder
	fmt.Fprintln(&text, "Elevator Simulation Report")
	fmt.Fprintf(&text, "Timestamp: %s\n", timestamp)
	fmt.Fprintf(&text, "Building: %d floors, %d cars\n", snapshot.NumFloors, len(snapshot.Cars))
	fmt.Fprintf(&text, "Average person weight: %.1f kg\n", energy.AveragePersonKg)
	fmt.Fprintln(&text)
	fmt.Fprintln(&text, "Aggregate Metrics")
	fmt.Fprintf(&text, "Completed trips: %d\n", snapshot.Metrics.Aggregate.CompletedTrips)
	fmt.Fprintf(&text, "Average wait: %.1f seconds\n", snapshot.Metrics.Aggregate.AverageWaitSeconds)
	fmt.Fprintf(&text, "Average travel: %.1f seconds\n", snapshot.Metrics.Aggregate.AverageTravelSeconds)
	fmt.Fprintf(&text, "Median wait: %.1f seconds\n", snapshot.Metrics.Aggregate.MedianWaitSeconds)
	fmt.Fprintf(&text, "95th percentile wait: %.1f seconds\n", snapshot.Metrics.Aggregate.P95WaitSeconds)
	fmt.Fprintf(&text, "Median travel: %.1f seconds\n", snapshot.Metrics.Aggregate.MedianTravelSeconds)
	fmt.Fprintf(&text, "95th percentile travel: %.1f seconds\n", snapshot.Metrics.Aggregate.P95TravelSeconds)
	fmt.Fprintf(&text, "Throughput: %d trips/minute\n", snapshot.Metrics.Aggregate.ThroughputTripsPerMinute)
	fmt.Fprintf(&text, "Peak throughput: %d trips/minute\n", snapshot.Metrics.Aggregate.PeakThroughputTripsPerMinute)
	fmt.Fprintln(&text)
	fmt.Fprintln(&text, "Per-Car Metrics")
	for _, car := range snapshot.Metrics.Cars {
		fmt.Fprintf(&text, "Car %d: %d trips, %.1f s avg wait, %.1f s avg travel, %.1f s median wait, %.1f s p95 wait, %.1f s median travel, %.1f s p95 travel, %d trips/min, %d peak trips/min\n",
			car.CarID,
			car.CompletedTrips,
			car.AverageWaitSeconds,
			car.AverageTravelSeconds,
			car.MedianWaitSeconds,
			car.P95WaitSeconds,
			car.MedianTravelSeconds,
			car.P95TravelSeconds,
			car.ThroughputTripsPerMinute,
			car.PeakThroughputTripsPerMinute,
		)
	}
	fmt.Fprintln(&text)
	fmt.Fprintln(&text, "Energy (Current 24-Hour Day)")
	fmt.Fprintf(&text, "Day: %d\n", energy.Day)
	fmt.Fprintf(&text, "Total energy used: %.3f kWh\n", energy.TotalKWh)
	fmt.Fprintf(&text, "Energy cost: $%.2f\n", energy.Cost)
	fmt.Fprintf(&text, "Tariff: $0.14/kWh up to 60 kWh; $0.182/kWh above 60 kWh\n")
	for _, car := range energy.Cars {
		fmt.Fprintf(&text, "Car %d energy: %.3f kWh\n", car.CarID, car.EnergyKWh)
	}
	if len(dailyEnergy) > 0 {
		fmt.Fprintln(&text)
		fmt.Fprintln(&text, "Energy by Day")
		for _, day := range dailyEnergy {
			fmt.Fprintf(&text, "Day %d: %.3f kWh, $%.2f\n", day.Day, day.TotalKWh, day.Cost)
			for _, car := range day.Cars {
				fmt.Fprintf(&text, "  Car %d: %.3f kWh\n", car.CarID, car.EnergyKWh)
			}
		}
	}
	fmt.Fprintln(&text)
	fmt.Fprintln(&text, "Energy Assumptions")
	fmt.Fprintln(&text, "ISO 25745-based modeled assumptions: 3 m floor height, 1,200 kg tare mass, 78% motor efficiency, 35% regenerative efficiency for downward travel, 0.35 kW standby load, 0.10 kW door load.")

	reportText := text.String()
	if err := os.WriteFile(filename, []byte(reportText), 0o644); err != nil {
		http.Error(w, "failed to save report", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(reportResponse{
		Timestamp:   timestamp,
		Filename:    filename,
		Text:        reportText,
		Metrics:     snapshot.Metrics,
		Energy:      energy,
		DailyEnergy: dailyEnergy,
	})
}

func (s *Server) handleEmergencyMode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var request emergencyModeRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request payload", http.StatusBadRequest)
		return
	}

	mode := strings.ToLower(strings.TrimSpace(request.Mode))
	switch mode {
	case "none":
		s.sim.ClearEmergencyMode()
	case "fire_recall":
		if !s.sim.SetFireRecallFloor(request.FireRecallFloor) {
			http.Error(w, "fireRecallFloor must be within configured floors", http.StatusBadRequest)
			return
		}
		if !s.sim.ActivateEmergencyMode("fire_recall") {
			http.Error(w, "failed to activate fire recall", http.StatusBadRequest)
			return
		}
	case "power_failure":
		if !s.sim.ActivateEmergencyMode("power_failure") {
			http.Error(w, "failed to activate power failure", http.StatusBadRequest)
			return
		}
	default:
		http.Error(w, "mode must be none, fire_recall, or power_failure", http.StatusBadRequest)
		return
	}

	snapshot := s.sim.Snapshot()
	s.broadcast("emergency_mode_updated", snapshot)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(snapshot)
}

func (s *Server) handleFirefighterCall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var request firefighterDispatchRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request payload", http.StatusBadRequest)
		return
	}
	if request.Floor < 1 {
		http.Error(w, "floor must be >= 1", http.StatusBadRequest)
		return
	}
	snapshot := s.sim.Snapshot()
	if request.Floor > snapshot.NumFloors {
		http.Error(w, "floor must be within configured numFloors", http.StatusBadRequest)
		return
	}
	if !s.sim.CallFirefighterCar(request.Floor) {
		http.Error(w, "firefighter dispatch unavailable in current mode or no eligible designated car", http.StatusConflict)
		return
	}

	snapshot = s.sim.Snapshot()
	s.broadcast("firefighter_dispatch_updated", snapshot)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(snapshot)
}

func (s *Server) handleCarStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	pathPrefix := "/api/cars/"
	if !strings.HasPrefix(r.URL.Path, pathPrefix) {
		http.NotFound(w, r)
		return
	}
	suffix := strings.TrimPrefix(r.URL.Path, pathPrefix)
	parts := strings.Split(strings.Trim(suffix, "/"), "/")
	if len(parts) != 2 || parts[1] != "out-of-order" {
		http.NotFound(w, r)
		return
	}
	carID, err := strconv.Atoi(parts[0])
	if err != nil {
		http.Error(w, "invalid car id", http.StatusBadRequest)
		return
	}
	var request struct {
		OutOfOrder bool `json:"outOfOrder"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request payload", http.StatusBadRequest)
		return
	}
	if !s.sim.SetCarOutOfOrder(carID, request.OutOfOrder) {
		http.Error(w, "invalid car id", http.StatusBadRequest)
		return
	}
	snapshot := s.sim.Snapshot()
	s.broadcast("car_status_updated", snapshot)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(snapshot)
}

func (s *Server) handleCompareConfigurations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var request compareRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request payload", http.StatusBadRequest)
		return
	}
	if request.CompletedTripsTarget < 1 || request.CompletedTripsTarget > 500 {
		http.Error(w, "completedTripsTarget must be between 1 and 500", http.StatusBadRequest)
		return
	}
	if len(request.Scenarios) < 2 {
		http.Error(w, "at least two scenarios are required", http.StatusBadRequest)
		return
	}

	results := make([]compareScenarioResult, 0, len(request.Scenarios))
	for index, scenario := range request.Scenarios {
		if scenario.NumFloors < 2 || scenario.NumCars < 1 {
			http.Error(w, "numFloors must be >= 2 and numCars must be >= 1 for every scenario", http.StatusBadRequest)
			return
		}
		scenario.Zones = normalizeComparisonZones(scenario.Zones, scenario.NumFloors)
		normalizedOccupancy := make([]int, scenario.NumFloors)
		for floorIndex := 0; floorIndex < scenario.NumFloors; floorIndex++ {
			normalizedOccupancy[floorIndex] = 10
			if floorIndex < len(scenario.Occupancy) {
				normalizedOccupancy[floorIndex] = scenario.Occupancy[floorIndex]
			}
		}
		scenario.Occupancy = normalizedOccupancy
		if len(scenario.Occupancy) != scenario.NumFloors {
			http.Error(w, "occupancy must contain one non-negative value per floor for every scenario", http.StatusBadRequest)
			return
		}
		for _, occupancy := range scenario.Occupancy {
			if occupancy < 0 {
				http.Error(w, "occupancy values must be non-negative", http.StatusBadRequest)
				return
			}
		}
		if err := validateZones(scenario.Zones, scenario.NumFloors); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		sim := simulation.NewTransientSim(scenario.NumFloors, scenario.NumCars)
		sim.ConfigureBuilding(scenario.NumFloors, scenario.NumCars, scenario.Zones, scenario.Occupancy)
		sim.ConfigureAutoMode(true, 1, 3)

		maxTicks := request.CompletedTripsTarget * 400
		if maxTicks < 800 {
			maxTicks = 800
		}
		for tick := 0; tick < maxTicks; tick++ {
			sim.AdvanceTick()
			sim.GenerateAutoCalls()
			if sim.Snapshot().Metrics.Aggregate.CompletedTrips >= request.CompletedTripsTarget {
				break
			}
		}

		snapshot := sim.Snapshot()
		name := strings.TrimSpace(scenario.Name)
		if name == "" {
			name = fmt.Sprintf("Scenario %d", index+1)
		}
		results = append(results, compareScenarioResult{
			Name:             name,
			NumFloors:        scenario.NumFloors,
			NumCars:          scenario.NumCars,
			Zones:            append([]simulation.Zone(nil), scenario.Zones...),
			Occupancy:        append([]int(nil), scenario.Occupancy...),
			TicksRun:         snapshot.Tick,
			SimulatedSeconds: simulation.TicksToSeconds(snapshot.Tick),
			Metrics:          snapshot.Metrics,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(compareResponse{
		CompletedTripsTarget: request.CompletedTripsTarget,
		Scenarios:            results,
	})
}

func (s *Server) readPump(conn *websocket.Conn) {
	defer s.removeClient(conn)
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
	}
}

func (s *Server) tickLoop() {
	ticker := time.NewTicker(s.tickInterval)
	defer ticker.Stop()

	for {
		select {
		case speed := <-s.speedChanges:
			interval := time.Duration(float64(s.baseInterval) / speed)
			if interval < time.Millisecond {
				interval = time.Millisecond
			}
			s.tickInterval = interval
			ticker.Reset(interval)
		case <-ticker.C:
			arrivals := s.sim.AdvanceTick()
			autoCalls := s.sim.GenerateAutoCalls()
			snapshot := s.sim.Snapshot()
			s.broadcast("tick", tickEvent{Tick: snapshot.Tick, Cars: snapshot.Cars, Metrics: snapshot.Metrics})
			if len(autoCalls) > 0 {
				s.broadcast("auto_calls", map[string]interface{}{"floors": autoCalls, "tick": snapshot.Tick})
			}
			for _, arrival := range arrivals {
				s.broadcast("car_arrived", arrival)
			}
		}
	}
}

func (s *Server) broadcast(eventType string, data interface{}) {
	envelope := eventEnvelope{
		Type: eventType,
		Data: data,
	}

	s.clientsMu.Lock()
	clients := make([]*websocket.Conn, 0, len(s.clients))
	for conn := range s.clients {
		clients = append(clients, conn)
	}
	s.clientsMu.Unlock()

	for _, conn := range clients {
		s.sendEvent(conn, envelope.Type, envelope.Data)
	}
}

func (s *Server) sendEvent(conn *websocket.Conn, eventType string, data interface{}) {
	s.clientsMu.Lock()
	conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	err := conn.WriteJSON(eventEnvelope{Type: eventType, Data: data})
	s.clientsMu.Unlock()
	if err != nil {
		s.removeClient(conn)
	}
}

func (s *Server) removeClient(conn *websocket.Conn) {
	s.clientsMu.Lock()
	_, exists := s.clients[conn]
	if exists {
		delete(s.clients, conn)
	}
	s.clientsMu.Unlock()

	if exists {
		_ = conn.Close()
	}
}
