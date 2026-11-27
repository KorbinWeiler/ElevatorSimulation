package api

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"elevator-sim/internal/simulation"

	"github.com/gorilla/websocket"
)

type Server struct {
	sim          *simulation.Simulation
	tickInterval time.Duration
	httpServer   *http.Server

	clients   map[*websocket.Conn]struct{}
	clientsMu sync.Mutex
}

type configRequest struct {
	NumFloors int `json:"numFloors"`
	NumCars   int `json:"numCars"`
}

type callRequest struct {
	Floor int `json:"floor"`
}

type eventEnvelope struct {
	Type string      `json:"type"`
	Data interface{} `json:"data"`
}

type tickEvent struct {
	Tick int                   `json:"tick"`
	Cars []simulation.CarState `json:"cars"`
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true
		}
		return origin == "http://"+r.Host || origin == "https://"+r.Host
	},
}

func NewServer(sim *simulation.Simulation, tickInterval time.Duration) *Server {
	if tickInterval <= 0 {
		tickInterval = time.Second
	}

	server := &Server{
		sim:          sim,
		tickInterval: tickInterval,
		clients:      make(map[*websocket.Conn]struct{}),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/config", server.handleUpdateConfig)
	mux.HandleFunc("/api/call", server.handleCallElevator)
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

func (s *Server) handleUpdateConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var request configRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request payload", http.StatusBadRequest)
		return
	}

	if request.NumFloors < 2 || request.NumCars < 1 {
		http.Error(w, "numFloors must be >= 2 and numCars must be >= 1", http.StatusBadRequest)
		return
	}

	s.sim.Configure(request.NumFloors, request.NumCars)
	snapshot := s.sim.Snapshot()
	s.broadcast("config_updated", snapshot)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(snapshot)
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

	s.sim.CallCar(request.Floor)
	w.WriteHeader(http.StatusAccepted)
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

	for range ticker.C {
		arrivals := s.sim.AdvanceTick()
		snapshot := s.sim.Snapshot()
		s.broadcast("tick", tickEvent{Tick: snapshot.Tick, Cars: snapshot.Cars})
		for _, arrival := range arrivals {
			s.broadcast("car_arrived", arrival)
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
