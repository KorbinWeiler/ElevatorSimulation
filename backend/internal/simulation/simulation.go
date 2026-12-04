package simulation

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"sort"
	"sync"
	"time"

	"elevator-sim/internal/algorithms"
	"elevator-sim/internal/elevator"
	"elevator-sim/internal/logger"
	"elevator-sim/internal/models"
)

func init() {
	rand.Seed(time.Now().UnixNano())
}

type CarState struct {
	ID                int                  `json:"id"`
	Floor             int                  `json:"floor"`
	State             models.ElevatorState `json:"state"`
	Counter           int                  `json:"counter"`
	QueueLen          int                  `json:"queueLen"`
	ActiveAssignments int                  `json:"activeAssignments"`
	Destinations      []ElevatorStop       `json:"destinations"`
	NextPickupFloor   int                  `json:"nextPickupFloor"`
	CurrentLoad       int                  `json:"currentLoad"`
	RatedLoad         int                  `json:"ratedLoad"`
	Overloaded        bool                 `json:"overloaded"`
	LastError         string               `json:"lastError"`
	ErrorTicks        int                  `json:"errorTicks"`
	OutOfOrder        bool                 `json:"outOfOrder"`
}

type ElevatorStop struct {
	Floor int    `json:"floor"`
	Type  string `json:"type"`
}

type Zone struct {
	Name       string `json:"name"`
	StartFloor int    `json:"startFloor"`
	EndFloor   int    `json:"endFloor"`
}

type Snapshot struct {
	Tick                  int             `json:"tick"`
	NumFloors             int             `json:"numFloors"`
	Cars                  []CarState      `json:"cars"`
	Metrics               MetricsSnapshot `json:"metrics"`
	AveragePersonWeight   float64         `json:"averagePersonWeight"`
	AutoMode              bool            `json:"autoMode"`
	MinAutoCalls          int             `json:"minAutoCalls"`
	MaxAutoCalls          int             `json:"maxAutoCalls"`
	Zones                 []Zone          `json:"zones"`
	Occupancy             []int           `json:"occupancy"`
	Speed                 float64         `json:"speed"`
	TrafficMode           string          `json:"trafficMode"`
	EffectiveTrafficMode  string          `json:"effectiveTrafficMode"`
	TrafficCallInterval   int             `json:"trafficCallInterval"`
	TrafficBurstSize      int             `json:"trafficBurstSize"`
	TrafficDescription    string          `json:"trafficDescription"`
	QueuedDoorObstruction bool            `json:"queuedDoorObstruction"`
	QueuedOverload        bool            `json:"queuedOverload"`
	EmergencyMode         string          `json:"emergencyMode"`
	FireRecallFloor       int             `json:"fireRecallFloor"`
}

type ArrivalEvent struct {
	CarID int `json:"carId"`
	Floor int `json:"floor"`
	Tick  int `json:"tick"`
}

type Simulation struct {
	mu                  sync.RWMutex
	Cars                []*elevator.Elevator
	NumFloors           int
	Tick                int
	Logger              *logger.Logger
	AutoMode            bool
	MinAutoCalls        int
	MaxAutoCalls        int
	Zones               []Zone
	Occupancy           []int
	Speed               float64
	TrafficMode         string
	metricsPath         string
	pendingTrips        []pendingTrip
	waitingCalls        []waitingCall
	completedTrips      []completedTrip
	totalCompletedTrips map[int]int
	peakByCar           map[int]int
	nextTripID          int
	overloadReassignAge int
	nextDoorObstruction bool
	nextOverload        bool
	emergencyMode       string
	fireRecallFloor     int
	powerFailureActive  int
	powerFailureDone    map[int]bool
	powerFailureStandby int
	fireServiceAccess   map[int]bool
	averagePersonWeight float64
	dailyEnergy         map[int]map[int]float64
}

const (
	defaultCarRatedLoad          = 12
	defaultOverloadAge           = 4
	movingInstructionDuration    = 1
	idleCarWeightBias            = 1
	emergencyModeNone            = "none"
	emergencyModeFire            = "fire_recall"
	emergencyModePower           = "power_failure"
	assumedFloorHeight           = 10
	highRiseThresholdFt          = 120
	averagePersonWeightDefaultKg = 75
	simulatedSecondsPerTick      = 5
	simulatedTicksPerDay         = 24 * 60 * 60 / simulatedSecondsPerTick
	energyTareKg                 = 1200
	energyFloorHeightMeters      = 3
	energyMotorEfficiency        = 0.78
	energyStandbyKw              = 0.35
	energyDoorKw                 = 0.10
	energyRegenerationEfficiency = 0.35
	energyOverageThresholdKWh    = 60.0
)

type waitingCall struct {
	CarID        int
	PickupFloor  int
	Destination  int
	Direction    string
	AssignedTick int
	PickupTripID int
	PickedUp     bool
}

type pendingTrip struct {
	CarID        int
	PickupFloor  int
	DropFloor    int
	RequestTick  int
	PickupTick   int
	Boarded      bool
	TripID       int
	PickupTripID int
	Direction    string
}

type completedTrip struct {
	CarID       int `json:"carId"`
	PickupFloor int `json:"pickupFloor"`
	DropFloor   int `json:"dropFloor"`
	RequestTick int `json:"requestTick"`
	PickupTick  int `json:"pickupTick"`
	DropoffTick int `json:"dropoffTick"`
	TripID      int `json:"tripId"`
}

type MetricSummary struct {
	CompletedTrips               int     `json:"completedTrips"`
	AverageWaitSeconds           float64 `json:"averageWaitSeconds"`
	AverageTravelSeconds         float64 `json:"averageTravelSeconds"`
	MedianWaitSeconds            float64 `json:"medianWaitSeconds"`
	P95WaitSeconds               float64 `json:"p95WaitSeconds"`
	MedianTravelSeconds          float64 `json:"medianTravelSeconds"`
	P95TravelSeconds             float64 `json:"p95TravelSeconds"`
	ThroughputTripsPerMinute     int     `json:"throughputTripsPerMinute"`
	PeakThroughputTripsPerMinute int     `json:"peakThroughputTripsPerMinute"`
}

type CarMetrics struct {
	CarID int `json:"carId"`
	MetricSummary
}

type MetricsSnapshot struct {
	Aggregate MetricSummary `json:"aggregate"`
	Cars      []CarMetrics  `json:"cars"`
}

type CarEnergySnapshot struct {
	CarID     int     `json:"carId"`
	EnergyKWh float64 `json:"energyKWh"`
}

type EnergySnapshot struct {
	Day             int                 `json:"day"`
	TotalKWh        float64             `json:"totalKWh"`
	Cost            float64             `json:"cost"`
	Cars            []CarEnergySnapshot `json:"cars"`
	AveragePersonKg float64             `json:"averagePersonKg"`
}

type DailyEnergySnapshot struct {
	Day      int                 `json:"day"`
	TotalKWh float64             `json:"totalKWh"`
	Cost     float64             `json:"cost"`
	Cars     []CarEnergySnapshot `json:"cars"`
}

func TicksToSeconds(curTicks int) int {
	return curTicks * 5
}

func NewSim(floors int, cars int) *Simulation {
	s := NewSimWithMetrics(floors, cars, "elevator-metrics.jsonl")
	s.overloadReassignAge = defaultOverloadAge
	return s
}

func NewSimWithMetrics(floors int, cars int, metricsPath string) *Simulation {
	eventLogger, err := logger.New("elevator-events.jsonl")
	if err != nil {
		eventLogger = &logger.Logger{}
	}
	s := &Simulation{
		Logger:              eventLogger,
		AutoMode:            true,
		MinAutoCalls:        1,
		MaxAutoCalls:        3,
		Speed:               1,
		TrafficMode:         "random",
		metricsPath:         metricsPath,
		peakByCar:           make(map[int]int),
		totalCompletedTrips: make(map[int]int),
		overloadReassignAge: defaultOverloadAge,
		emergencyMode:       emergencyModeNone,
		fireRecallFloor:     1,
		powerFailureDone:    make(map[int]bool),
		fireServiceAccess:   make(map[int]bool),
		averagePersonWeight: averagePersonWeightDefaultKg,
		dailyEnergy:         make(map[int]map[int]float64),
	}
	s.Configure(floors, cars)
	return s
}

func NewTransientSim(floors int, cars int) *Simulation {
	s := &Simulation{
		Logger:              &logger.Logger{},
		AutoMode:            true,
		MinAutoCalls:        1,
		MaxAutoCalls:        3,
		Speed:               1,
		TrafficMode:         "random",
		metricsPath:         "",
		peakByCar:           make(map[int]int),
		overloadReassignAge: defaultOverloadAge,
		emergencyMode:       emergencyModeNone,
		fireRecallFloor:     1,
		powerFailureDone:    make(map[int]bool),
		fireServiceAccess:   make(map[int]bool),
		averagePersonWeight: averagePersonWeightDefaultKg,
		dailyEnergy:         make(map[int]map[int]float64),
	}
	s.Configure(floors, cars)
	return s
}

func (s *Simulation) makeCars(cars int) []*elevator.Elevator {
	carList := make([]*elevator.Elevator, 0, cars)
	for i := 0; i < cars; i++ {
		carList = append(carList, &elevator.Elevator{
			CurFloor:    1,
			State:       models.Idle,
			Counter:     0,
			Queue:       []models.ElevatorInstruction{},
			RatedLoad:   defaultCarRatedLoad,
			CurrentLoad: 0,
		})
	}
	return carList
}

func (s *Simulation) Configure(floors int, cars int) {
	occupancy := make([]int, floors)
	for floor := range occupancy {
		occupancy[floor] = 10
	}
	zones := []Zone{{Name: "All floors", StartFloor: 1, EndFloor: floors}}
	s.ConfigureBuilding(floors, cars, zones, occupancy)
}

func (s *Simulation) ConfigureBuilding(floors int, cars int, zones []Zone, occupancy []int) {
	if floors < 2 {
		floors = 2
	}
	if cars < 1 {
		cars = 1
	}
	if len(zones) == 0 {
		zones = []Zone{{Name: "All floors", StartFloor: 1, EndFloor: floors}}
	}
	if len(occupancy) != floors {
		occupancy = make([]int, floors)
		for floor := range occupancy {
			occupancy[floor] = 10
		}
	}
	for index := range occupancy {
		if occupancy[index] < 0 {
			occupancy[index] = 0
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	reconfiguring := len(s.Cars) > 0
	s.NumFloors = floors
	s.Tick = 0
	s.Cars = s.makeCars(cars)
	s.pendingTrips = nil
	s.waitingCalls = nil
	s.nextTripID = 0
	s.emergencyMode = emergencyModeNone
	s.fireRecallFloor = 1
	s.powerFailureActive = 0
	s.powerFailureDone = make(map[int]bool)
	s.powerFailureStandby = 0
	s.fireServiceAccess = make(map[int]bool)
	s.dailyEnergy = make(map[int]map[int]float64)
	if reconfiguring {
		s.completedTrips = nil
		s.totalCompletedTrips = make(map[int]int)
		s.peakByCar = make(map[int]int)
		if s.metricsPath != "" {
			_ = os.WriteFile(s.metricsPath, nil, 0o644)
		}
	}
	s.Zones = append([]Zone(nil), zones...)
	s.Occupancy = append([]int(nil), occupancy...)
	s.ensureFireServiceAccessDesignationLocked()
	if s.isHighRiseConfiguredLocked() && !s.hasFireServiceAccessCarLocked() {
		s.recordComplianceEventLocked("violation", map[string]interface{}{
			"requirement": "IBC_403.6.1_3007",
			"rule":        "fsae_required_for_highrise",
			"numFloors":   s.NumFloors,
		})
	}
	s.Logger.Record(s.Tick, "configuration_changed", map[string]interface{}{
		"numFloors": floors,
		"numCars":   cars,
		"zones":     zones,
		"occupancy": occupancy,
	})
}

func (s *Simulation) isHighRiseConfiguredLocked() bool {
	if s.NumFloors <= 1 {
		return false
	}
	return (s.NumFloors-1)*assumedFloorHeight > highRiseThresholdFt
}

func (s *Simulation) hasFireServiceAccessCarLocked() bool {
	for id := range s.fireServiceAccess {
		if id < 1 || id > len(s.Cars) {
			continue
		}
		if s.Cars[id-1] != nil {
			return true
		}
	}
	return false
}

func (s *Simulation) fireServiceAccessCarIDsLocked() []int {
	ids := make([]int, 0, len(s.fireServiceAccess))
	for id := range s.fireServiceAccess {
		if id < 1 || id > len(s.Cars) {
			continue
		}
		if s.Cars[id-1] != nil {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	return ids
}

func (s *Simulation) ensureFireServiceAccessDesignationLocked() {
	if s.hasFireServiceAccessCarLocked() {
		return
	}
	for i, car := range s.Cars {
		if car == nil {
			continue
		}
		if s.fireServiceAccess == nil {
			s.fireServiceAccess = make(map[int]bool)
		}
		s.fireServiceAccess[i+1] = true
		s.recordComplianceEventLocked("info", map[string]interface{}{
			"requirement": "IBC_403.6.1_3007",
			"rule":        "designated_fsae_car",
			"carIds":      s.fireServiceAccessCarIDsLocked(),
		})
		return
	}
}

func (s *Simulation) SetFireServiceAccessCars(carIDs []int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	selected := make(map[int]bool)
	for _, id := range carIDs {
		if id < 1 || id > len(s.Cars) || s.Cars[id-1] == nil {
			return false
		}
		selected[id] = true
	}
	if s.isHighRiseConfiguredLocked() && len(selected) == 0 {
		s.recordComplianceEventLocked("violation", map[string]interface{}{
			"requirement": "IBC_403.6.1_3007",
			"rule":        "fsae_required_for_highrise",
			"numFloors":   s.NumFloors,
		})
		return false
	}
	s.fireServiceAccess = selected
	s.recordComplianceEventLocked("info", map[string]interface{}{
		"requirement": "IBC_403.6.1_3007",
		"rule":        "designated_fsae_car",
		"carIds":      s.fireServiceAccessCarIDsLocked(),
	})
	return true
}

func (s *Simulation) isFireServiceAccessCarLocked(id int) bool {
	if id < 1 || id > len(s.Cars) {
		return false
	}
	return s.fireServiceAccess[id]
}

func (s *Simulation) recordComplianceEventLocked(status string, details map[string]interface{}) {
	payload := map[string]interface{}{
		"status": status,
	}
	for key, value := range details {
		payload[key] = value
	}
	s.Logger.Record(s.Tick, "compliance_event", payload)
}

func (s *Simulation) ConfigureAveragePersonWeight(weightKg float64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if weightKg < 20 || weightKg > 250 {
		return false
	}
	s.averagePersonWeight = weightKg
	return true
}

func (s *Simulation) carFloorsLocked() map[int]int {
	floors := make(map[int]int)
	for index, car := range s.Cars {
		if car != nil {
			floors[index+1] = car.CurFloor
		}
	}
	return floors
}

func (s *Simulation) currentEnergyDayLocked() int {
	if s.Tick < 0 {
		return 1
	}
	return s.Tick/simulatedTicksPerDay + 1
}

func (s *Simulation) recordEnergyTickLocked(floorsBefore map[int]int) {
	if s.dailyEnergy == nil {
		s.dailyEnergy = make(map[int]map[int]float64)
	}
	day := s.currentEnergyDayLocked()
	dayEnergy := s.dailyEnergy[day]
	if dayEnergy == nil {
		dayEnergy = make(map[int]float64)
		s.dailyEnergy[day] = dayEnergy
	}

	averageWeight := s.averagePersonWeight
	if averageWeight <= 0 {
		averageWeight = averagePersonWeightDefaultKg
	}

	for index, car := range s.Cars {
		if car == nil {
			continue
		}
		carID := index + 1
		seconds := float64(simulatedSecondsPerTick)
		kWh := energyStandbyKw * seconds / 3600

		if car.State == models.DoorsOpening || car.State == models.DoorsClosing {
			kWh += energyDoorKw * seconds / 3600
		}

		if beforeFloor, ok := floorsBefore[carID]; ok && beforeFloor != car.CurFloor {
			floorDeltaSigned := car.CurFloor - beforeFloor
			floorDelta := floorDeltaSigned
			if floorDelta < 0 {
				floorDelta = -floorDelta
			}
			passengerKg := float64(car.CurrentLoad) * averageWeight
			massKg := float64(energyTareKg) + passengerKg
			potentialJoules := massKg * 9.81 * float64(floorDelta*energyFloorHeightMeters)
			if floorDeltaSigned < 0 {
				potentialJoules *= 1 - energyRegenerationEfficiency
			} else {
				potentialJoules /= energyMotorEfficiency
			}
			kWh += potentialJoules / 3600000
		}

		dayEnergy[carID] += kWh
	}
}

func (s *Simulation) EnergySnapshot() EnergySnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	day := s.currentEnergyDayLocked()
	return s.energySnapshotLocked(day)
}

func (s *Simulation) DailyEnergySnapshots() []DailyEnergySnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	days := make([]int, 0, len(s.dailyEnergy))
	for day := range s.dailyEnergy {
		days = append(days, day)
	}
	sort.Ints(days)
	snapshots := make([]DailyEnergySnapshot, 0, len(days))
	for _, day := range days {
		energy := s.energySnapshotLocked(day)
		snapshots = append(snapshots, DailyEnergySnapshot{
			Day:      day,
			TotalKWh: energy.TotalKWh,
			Cost:     energy.Cost,
			Cars:     energy.Cars,
		})
	}
	return snapshots
}

func (s *Simulation) energySnapshotLocked(day int) EnergySnapshot {
	dayEnergy := s.dailyEnergy[day]
	cars := make([]CarEnergySnapshot, 0, len(s.Cars))
	total := 0.0
	for index := range s.Cars {
		if s.Cars[index] == nil {
			continue
		}
		carID := index + 1
		kWh := dayEnergy[carID]
		cars = append(cars, CarEnergySnapshot{CarID: carID, EnergyKWh: kWh})
		total += kWh
	}
	rate := 0.14
	if total > energyOverageThresholdKWh {
		rate = 0.182
	}
	averageWeight := s.averagePersonWeight
	if averageWeight <= 0 {
		averageWeight = averagePersonWeightDefaultKg
	}
	return EnergySnapshot{
		Day:             day,
		TotalKWh:        total,
		Cost:            total * rate,
		Cars:            cars,
		AveragePersonKg: averageWeight,
	}
}

func (s *Simulation) AdvanceTick() []ArrivalEvent {
	s.mu.Lock()
	defer s.mu.Unlock()

	arrivals := make([]ArrivalEvent, 0)
	floorsBefore := s.carFloorsLocked()
	if s.isEmergencyModeActive() {
		s.advanceEmergencyTick()
		s.recordEnergyTickLocked(floorsBefore)
		s.Tick += 1
		return arrivals
	}
	for _, car := range s.Cars {
		if car == nil {
			continue
		}
		if car.OutOfOrder {
			s.continueOutOfOrderEvacuation(car)
			continue
		}
		if s.isCarOverloaded(car) {
			if car.LastError == "" {
				car.LastError = "overloaded"
			}
			car.OverloadTicks++
			if car.OverloadTicks >= s.overloadReassignAge {
				s.reassignOverloadedCar(car)
			}
			continue
		}
		if car.LastError != "" && car.LastError != "overloaded" {
			if car.ErrorTicks > 0 {
				car.ErrorTicks--
			}
			if car.ErrorTicks == 0 {
				car.LastError = ""
			} else {
				continue
			}
		}

		prevFloor := car.CurFloor
		prevState := car.State
		prevCounter := car.Counter
		prevQueueLen := len(car.Queue)
		car.UpdateElevator()
		stopped := prevFloor != car.CurFloor || prevState != car.State
		if stopped && (car.State == models.DoorsOpening || car.State == models.DoorsClosing) {
			if s.nextDoorObstruction {
				s.nextDoorObstruction = false
				s.triggerDoorObstructionNow(car)
			}
			if s.nextOverload {
				s.nextOverload = false
				s.triggerOverloadNow(car)
			}
		}
		if prevFloor != car.CurFloor || prevState != car.State {
			s.Logger.Record(s.Tick+1, "car_state_changed", map[string]interface{}{
				"carId":       carID(s.Cars, car),
				"fromFloor":   prevFloor,
				"toFloor":     car.CurFloor,
				"fromState":   elevatorStateName(prevState),
				"toState":     elevatorStateName(car.State),
				"fromCounter": prevCounter,
				"counter":     car.Counter,
			})
		}
		if car.State == models.DoorsOpening && (prevFloor != car.CurFloor || prevState != models.DoorsOpening || prevCounter > 0) {
			arrivals = append(arrivals, ArrivalEvent{
				CarID: carID(s.Cars, car),
				Floor: car.CurFloor,
				Tick:  s.Tick + 1,
			})
			s.Logger.Record(s.Tick+1, "car_arrived", arrivals[len(arrivals)-1])
		}

		if car.State == models.DoorsOpening {
			carID := carID(s.Cars, car)
			eventTick := s.Tick + 1
			tripID := car.LastInstruction.TripID
			phase := car.LastInstruction.Phase

			// Complete trips only when the matching dropoff trip ID reaches doors-open at destination.
			for i := range s.pendingTrips {
				trip := &s.pendingTrips[i]
				if phase == "dropoff" && trip.TripID == tripID && trip.CarID == carID && trip.Boarded {
					s.completeTrip(*trip, eventTick)
					s.pendingTrips = append(s.pendingTrips[:i], s.pendingTrips[i+1:]...)
					break
				}
			}
			if phase == "pickup" {
				s.processWaitingCallsAtPickup(car, tripID, eventTick)
			}
		}

		if prevQueueLen > 0 && len(car.Queue) == 0 {
			s.reassignWaitingCallToBetterIdleCar(car)
		}
	}
	s.recordEnergyTickLocked(floorsBefore)
	s.Tick += 1
	return arrivals
}

func (s *Simulation) reassignWaitingCallToBetterIdleCar(idleCar *elevator.Elevator) {
	if idleCar == nil || len(idleCar.Queue) != 0 || idleCar.OutOfOrder || s.isCarOverloaded(idleCar) {
		return
	}
	idleCarID := carID(s.Cars, idleCar)
	if idleCarID == 0 {
		return
	}

	assignmentsByCar := s.activeAssignmentsByCar()
	idleAssignments := assignmentsByCar[idleCarID]
	seenTrips := make(map[int]bool)
	selectedIndex := -1
	bestIdleWeight := 0
	bestCurrentWeight := 0
	bestCurrentAssignments := 0

	for i := range s.waitingCalls {
		call := s.waitingCalls[i]
		if call.PickedUp || call.CarID == 0 || call.CarID == idleCarID {
			continue
		}
		if seenTrips[call.PickupTripID] {
			continue
		}
		seenTrips[call.PickupTripID] = true
		if !s.canCarTakeDirectionalCall(idleCar, call.PickupFloor, call.Direction, 0, false) {
			continue
		}
		currentCarID := call.CarID
		if currentCarID < 1 || currentCarID > len(s.Cars) {
			continue
		}
		currentCar := s.Cars[currentCarID-1]
		if currentCar == nil {
			continue
		}

		idleWeight := s.dispatchWeight(idleCar, call.PickupFloor)
		currentWeight := s.dispatchWeight(currentCar, call.PickupFloor)
		currentAssignments := assignmentsByCar[currentCarID]
		betterFit := idleWeight < currentWeight ||
			(idleWeight == currentWeight && idleAssignments < currentAssignments)
		if !betterFit {
			continue
		}

		if selectedIndex == -1 ||
			idleWeight < bestIdleWeight ||
			(idleWeight == bestIdleWeight && currentWeight > bestCurrentWeight) ||
			(idleWeight == bestIdleWeight && currentWeight == bestCurrentWeight && currentAssignments > bestCurrentAssignments) {
			selectedIndex = i
			bestIdleWeight = idleWeight
			bestCurrentWeight = currentWeight
			bestCurrentAssignments = currentAssignments
		}
	}

	if selectedIndex == -1 {
		return
	}

	call := s.waitingCalls[selectedIndex]
	currentCarID := call.CarID
	if currentCarID < 1 || currentCarID > len(s.Cars) {
		return
	}
	currentCar := s.Cars[currentCarID-1]
	if currentCar == nil {
		return
	}

	s.removePickupRouteFromCar(currentCar, call.PickupTripID)
	s.addPickupRoute(idleCar, call.PickupFloor, call.PickupTripID)

	for i := range s.waitingCalls {
		if s.waitingCalls[i].CarID == currentCarID &&
			s.waitingCalls[i].PickupTripID == call.PickupTripID &&
			!s.waitingCalls[i].PickedUp {
			s.waitingCalls[i].CarID = idleCarID
		}
	}

	s.Logger.Record(s.Tick+1, "call_reassigned", map[string]interface{}{
		"pickupFloor": call.PickupFloor,
		"direction":   call.Direction,
		"fromCarId":   currentCarID,
		"toCarId":     idleCarID,
		"pickupTrip":  call.PickupTripID,
	})
}

func (s *Simulation) removePickupRouteFromCar(car *elevator.Elevator, pickupTripID int) {
	if car == nil {
		return
	}
	filteredQueue := make([]models.ElevatorInstruction, 0, len(car.Queue))
	for _, instruction := range car.Queue {
		if instruction.TripID == pickupTripID && instruction.Phase == "pickup" {
			continue
		}
		filteredQueue = append(filteredQueue, instruction)
	}
	car.Queue = normalizeElevatorQueue(filteredQueue, car.CurFloor)
}

func (s *Simulation) update() {
	s.AdvanceTick()
}

func (s *Simulation) currentEmergencyMode() string {
	if s.emergencyMode == "" {
		return emergencyModeNone
	}
	return s.emergencyMode
}

func (s *Simulation) isEmergencyModeActive() bool {
	mode := s.currentEmergencyMode()
	return mode == emergencyModeFire || mode == emergencyModePower
}

func (s *Simulation) SetFireRecallFloor(floor int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if floor < 1 || floor > s.NumFloors {
		return false
	}
	s.fireRecallFloor = floor
	return true
}

func (s *Simulation) ActivateEmergencyMode(mode string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if mode != emergencyModeFire && mode != emergencyModePower {
		return false
	}
	s.ensureFireServiceAccessDesignationLocked()
	if mode == emergencyModeFire && s.isHighRiseConfiguredLocked() && !s.hasFireServiceAccessCarLocked() {
		s.recordComplianceEventLocked("violation", map[string]interface{}{
			"requirement": "IBC_403.6.1_3007",
			"rule":        "fsae_required_for_highrise",
			"numFloors":   s.NumFloors,
		})
		return false
	}

	s.emergencyMode = mode
	s.powerFailureActive = 0
	s.powerFailureDone = make(map[int]bool)
	s.powerFailureStandby = 0
	s.waitingCalls = nil
	s.pendingTrips = nil
	s.nextDoorObstruction = false
	s.nextOverload = false
	for _, car := range s.Cars {
		if car == nil {
			continue
		}
		car.Queue = nil
		car.Counter = 0
		car.OverloadTicks = 0
		car.CurrentLoad = 0
	}
	s.Logger.Record(s.Tick, "operation_error", map[string]interface{}{
		"error": "emergency_mode_activated",
		"mode":  mode,
		"floor": s.fireRecallFloor,
	})
	if mode == emergencyModeFire {
		s.recordComplianceEventLocked("info", map[string]interface{}{
			"requirement": "IBC_403.6.1_3007",
			"rule":        "recall_to_designated_floor",
			"floor":       s.fireRecallFloor,
			"carIds":      s.fireServiceAccessCarIDsLocked(),
		})
	}
	return true
}

func (s *Simulation) ClearEmergencyMode() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.isEmergencyModeActive() {
		return
	}
	previous := s.currentEmergencyMode()
	s.emergencyMode = emergencyModeNone
	s.powerFailureActive = 0
	s.powerFailureDone = make(map[int]bool)
	s.powerFailureStandby = 0
	for _, car := range s.Cars {
		if car == nil {
			continue
		}
		car.Queue = nil
		car.Counter = 0
		car.State = models.Idle
		car.LastError = ""
		car.ErrorTicks = 0
	}
	s.Logger.Record(s.Tick, "operation_error", map[string]interface{}{
		"error": "emergency_mode_cleared",
		"mode":  previous,
	})
}

func (s *Simulation) advanceEmergencyTick() {
	switch s.currentEmergencyMode() {
	case emergencyModeFire:
		s.advanceFireRecallTick()
	case emergencyModePower:
		s.advancePowerFailureTick()
	}
}

func (s *Simulation) advanceFireRecallTick() {
	for index, car := range s.Cars {
		if car == nil {
			continue
		}
		carID := index + 1
		if s.isFireServiceAccessCarLocked(carID) && carHasQueuedPhase(car, "firefighter") {
			s.advanceCarQueue(car)
			continue
		}
		s.advanceCarToRecallFloor(car, s.fireRecallFloor, "fire_recall")
	}
}

func (s *Simulation) advancePowerFailureTick() {
	if s.powerFailureDone == nil {
		s.powerFailureDone = make(map[int]bool)
	}
	if s.powerFailureStandby == 0 {
		s.powerFailureStandby = s.selectPowerFailureStandbyCarLocked()
		if s.powerFailureStandby != 0 {
			s.recordComplianceEventLocked("info", map[string]interface{}{
				"requirement": "IBC_3003.1.3_3007.8",
				"rule":        "standby_power_operable_car",
				"carId":       s.powerFailureStandby,
			})
		}
	}
	landingFloor := s.powerFailureLandingFloorLocked()
	if s.powerFailureActive == 0 {
		s.powerFailureActive = s.nextPowerFailureCar(landingFloor)
	}
	for index, car := range s.Cars {
		if car == nil {
			continue
		}
		carID := index + 1
		if s.powerFailureDone[carID] {
			if carID == s.powerFailureStandby {
				s.advancePowerFailureStandbyCar(car, landingFloor)
				continue
			}
			s.holdCarDoorsOpen(car, landingFloor, "power_failure")
			continue
		}
		if carID != s.powerFailureActive {
			car.State = models.Idle
			car.Queue = nil
			car.Counter = 0
			continue
		}
		s.advanceCarToRecallFloor(car, landingFloor, "power_failure")
		if car.CurFloor == landingFloor && car.State == models.DoorsOpening {
			s.powerFailureDone[carID] = true
			if carID == s.powerFailureStandby {
				car.State = models.Idle
				car.Counter = 0
				car.Queue = nil
			}
			s.powerFailureActive = 0
		}
	}
}

func (s *Simulation) nextPowerFailureCar(landingFloor int) int {
	for index, car := range s.Cars {
		if car == nil {
			continue
		}
		carID := index + 1
		if s.powerFailureDone[carID] {
			continue
		}
		if car.CurFloor == landingFloor {
			s.powerFailureDone[carID] = true
			if carID == s.powerFailureStandby {
				car.State = models.Idle
				car.Counter = 0
				car.Queue = nil
			} else {
				s.holdCarDoorsOpen(car, landingFloor, "power_failure")
			}
			continue
		}
		return carID
	}
	return 0
}

func (s *Simulation) powerFailureLandingFloorLocked() int {
	if s.fireRecallFloor >= 1 && s.fireRecallFloor <= s.NumFloors {
		return s.fireRecallFloor
	}
	return 1
}

func (s *Simulation) selectPowerFailureStandbyCarLocked() int {
	for _, carID := range s.fireServiceAccessCarIDsLocked() {
		car := s.Cars[carID-1]
		if car == nil || car.OutOfOrder || s.isCarOverloaded(car) {
			continue
		}
		return carID
	}
	for index, car := range s.Cars {
		if car == nil || car.OutOfOrder || s.isCarOverloaded(car) {
			continue
		}
		return index + 1
	}
	return 0
}

func (s *Simulation) advancePowerFailureStandbyCar(car *elevator.Elevator, landingFloor int) {
	if car == nil {
		return
	}
	if len(car.Queue) == 0 {
		if car.CurFloor == landingFloor {
			car.State = models.Idle
			car.Counter = 0
			return
		}
		s.advanceCarToRecallFloor(car, landingFloor, "power_failure")
		return
	}
	s.advanceCarQueue(car)
}

func carHasQueuedPhase(car *elevator.Elevator, phase string) bool {
	if car == nil {
		return false
	}
	for _, instruction := range car.Queue {
		if instruction.Phase == phase {
			return true
		}
	}
	return false
}

func (s *Simulation) advanceCarQueue(car *elevator.Elevator) {
	if car == nil {
		return
	}
	prevFloor := car.CurFloor
	prevState := car.State
	prevCounter := car.Counter
	car.UpdateElevator()
	if prevFloor != car.CurFloor || prevState != car.State {
		s.Logger.Record(s.Tick+1, "car_state_changed", map[string]interface{}{
			"carId":       carID(s.Cars, car),
			"fromFloor":   prevFloor,
			"toFloor":     car.CurFloor,
			"fromState":   elevatorStateName(prevState),
			"toState":     elevatorStateName(car.State),
			"fromCounter": prevCounter,
			"counter":     car.Counter,
		})
	}
}

func (s *Simulation) advanceCarToRecallFloor(car *elevator.Elevator, targetFloor int, phase string) {
	if car == nil {
		return
	}
	if car.CurFloor == targetFloor {
		s.holdCarDoorsOpen(car, targetFloor, phase)
		return
	}
	if len(car.Queue) == 0 {
		s.appendFloorRoute(car, car.CurFloor, targetFloor)
		car.Queue = append(car.Queue, models.ElevatorInstruction{
			NewState: models.DoorsOpening,
			Floor:    targetFloor,
			Duration: 4,
			Phase:    phase,
		})
	}
	prevFloor := car.CurFloor
	prevState := car.State
	prevCounter := car.Counter
	car.UpdateElevator()
	if prevFloor != car.CurFloor || prevState != car.State {
		s.Logger.Record(s.Tick+1, "car_state_changed", map[string]interface{}{
			"carId":       carID(s.Cars, car),
			"fromFloor":   prevFloor,
			"toFloor":     car.CurFloor,
			"fromState":   elevatorStateName(prevState),
			"toState":     elevatorStateName(car.State),
			"fromCounter": prevCounter,
			"counter":     car.Counter,
		})
	}
	if car.CurFloor == targetFloor && car.State == models.DoorsOpening {
		car.Queue = nil
	}
}

func (s *Simulation) holdCarDoorsOpen(car *elevator.Elevator, floor int, phase string) {
	if car == nil {
		return
	}
	car.CurFloor = floor
	car.State = models.DoorsOpening
	car.Counter = 1
	car.Queue = nil
	car.LastInstruction = models.ElevatorInstruction{
		NewState: models.DoorsOpening,
		Floor:    floor,
		Duration: 1,
		Phase:    phase,
	}
}

func (s *Simulation) SetCarOutOfOrder(carID int, outOfOrder bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if carID < 1 || carID > len(s.Cars) || s.Cars[carID-1] == nil {
		return false
	}
	car := s.Cars[carID-1]
	if car.OutOfOrder == outOfOrder {
		return true
	}
	car.OutOfOrder = outOfOrder
	if outOfOrder {
		car.LastError = "out_of_order"
		car.ErrorTicks = 0
		s.beginOutOfOrderEvacuation(car, carID)
		s.Logger.Record(s.Tick, "operation_error", map[string]interface{}{
			"carId": carID,
			"error": "out_of_order",
			"floor": car.CurFloor,
		})
	} else {
		car.LastError = ""
		car.ErrorTicks = 0
		car.State = models.Idle
		car.Counter = 0
		car.Queue = nil
		car.OverloadTicks = 0
		if car.RatedLoad > 0 && car.CurrentLoad > car.RatedLoad {
			car.CurrentLoad = car.RatedLoad
		}
		s.Logger.Record(s.Tick, "operation_error", map[string]interface{}{
			"carId": carID,
			"error": "back_in_service",
			"floor": car.CurFloor,
		})
	}
	return true
}

func (s *Simulation) beginOutOfOrderEvacuation(car *elevator.Elevator, carID int) {
	if car == nil {
		return
	}
	nextFloor := car.CurFloor
	if car.State == models.MovingUp {
		nextFloor = car.CurFloor + 1
	} else if car.State == models.MovingDown {
		nextFloor = car.CurFloor - 1
	}
	if nextFloor < 1 {
		nextFloor = 1
	}
	if nextFloor > s.NumFloors {
		nextFloor = s.NumFloors
	}

	route := []models.ElevatorInstruction{}
	s.appendFloorRouteForList(&route, car.CurFloor, nextFloor, 0, "evacuation")
	route = append(route,
		models.ElevatorInstruction{NewState: models.DoorsOpening, Floor: nextFloor, Duration: 4, TripID: 0, Phase: "evacuation"},
		models.ElevatorInstruction{NewState: models.DoorsClosing, Floor: nextFloor, Duration: 2, TripID: 0, Phase: "evacuation"},
		models.ElevatorInstruction{NewState: models.Idle, Floor: nextFloor, Duration: 2, TripID: 0, Phase: "evacuation"},
	)
	car.Queue = normalizeElevatorQueue(route, car.CurFloor)
	car.State = models.Idle
	car.Counter = 0
	s.removeWaitingCallsAndTripsForCar(carID)
}

func (s *Simulation) continueOutOfOrderEvacuation(car *elevator.Elevator) {
	if car == nil {
		return
	}
	if len(car.Queue) > 0 {
		prevFloor := car.CurFloor
		prevState := car.State
		prevCounter := car.Counter
		car.UpdateElevator()
		if prevFloor != car.CurFloor || prevState != car.State {
			s.Logger.Record(s.Tick+1, "car_state_changed", map[string]interface{}{
				"carId":       carID(s.Cars, car),
				"fromFloor":   prevFloor,
				"toFloor":     car.CurFloor,
				"fromState":   elevatorStateName(prevState),
				"toState":     elevatorStateName(car.State),
				"fromCounter": prevCounter,
				"counter":     car.Counter,
			})
		}
		if car.State == models.DoorsOpening {
			s.recallPassengersFromCar(car)
		}
	}
}

func (s *Simulation) recallPassengersFromCar(car *elevator.Elevator) {
	if car == nil {
		return
	}
	car.CurrentLoad = 0
	s.Logger.Record(s.Tick+1, "passengers_recalled", map[string]interface{}{
		"carId": carID(s.Cars, car),
		"floor": car.CurFloor,
	})
}

func (s *Simulation) removeWaitingCallsAndTripsForCar(carID int) {
	retainedCalls := make([]waitingCall, 0, len(s.waitingCalls))
	for _, call := range s.waitingCalls {
		if call.CarID != carID {
			retainedCalls = append(retainedCalls, call)
		}
	}
	s.waitingCalls = retainedCalls

	retainedTrips := make([]pendingTrip, 0, len(s.pendingTrips))
	for _, trip := range s.pendingTrips {
		if trip.CarID != carID {
			retainedTrips = append(retainedTrips, trip)
		}
	}
	s.pendingTrips = retainedTrips
}

func (s *Simulation) TriggerNextDoorObstruction() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.nextDoorObstruction {
		return false
	}
	s.nextDoorObstruction = true
	s.Logger.Record(s.Tick, "safety_test_queued", map[string]interface{}{"error": "door_obstruction"})
	return true
}

func (s *Simulation) TriggerNextOverload() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.nextOverload {
		return false
	}
	s.nextOverload = true
	s.Logger.Record(s.Tick, "safety_test_queued", map[string]interface{}{"error": "overloaded"})
	return true
}

func (s *Simulation) isCarOverloaded(car *elevator.Elevator) bool {
	if car == nil {
		return false
	}
	return car.RatedLoad > 0 && car.CurrentLoad > car.RatedLoad
}

func (s *Simulation) reassignOverloadedCar(car *elevator.Elevator) {
	if car == nil {
		return
	}
	carID := carID(s.Cars, car)
	if carID == 0 {
		return
	}
	trip, found := s.removeLastDropoffForCar(car, carID)
	if !found {
		s.restoreLoadAfterNoDestination(car)
		return
	}

	direction := "up"
	if trip.DropFloor < car.CurFloor {
		direction = "down"
	}
	reassigned := s.assignDirectionalCallLocked(car.CurFloor, direction, carID, true, "overload_reassignment")
	if !reassigned {
		s.restoreDroppedTrip(car, trip)
		car.OverloadTicks = s.overloadReassignAge - 1
		s.markCarError(car, "overload_reassignment_failed")
		s.Logger.Record(s.Tick+1, "operation_error", map[string]interface{}{
			"carId":  carID,
			"error":  "overload_reassignment_failed",
			"floor":  car.CurFloor,
			"tripId": trip.TripID,
		})
		return
	}

	car.CurrentLoad = car.RatedLoad
	car.OverloadTicks = 0
	s.markCarError(car, "overload_reassignment")
	s.Logger.Record(s.Tick+1, "operation_error", map[string]interface{}{
		"carId":         carID,
		"error":         "overload_reassignment",
		"floor":         car.CurFloor,
		"reassignedTo":  direction,
		"removedTripId": trip.TripID,
	})
}

func (s *Simulation) removeLastDropoffForCar(car *elevator.Elevator, carID int) (pendingTrip, bool) {
	for idx := len(s.pendingTrips) - 1; idx >= 0; idx-- {
		trip := s.pendingTrips[idx]
		if trip.CarID != carID || !trip.Boarded {
			continue
		}
		s.pendingTrips = append(s.pendingTrips[:idx], s.pendingTrips[idx+1:]...)
		filteredQueue := make([]models.ElevatorInstruction, 0, len(car.Queue))
		for _, instruction := range car.Queue {
			if instruction.TripID == trip.TripID && instruction.Phase == "dropoff" {
				continue
			}
			filteredQueue = append(filteredQueue, instruction)
		}
		car.Queue = normalizeElevatorQueue(filteredQueue, car.CurFloor)
		return trip, true
	}
	return pendingTrip{}, false
}

func (s *Simulation) restoreDroppedTrip(car *elevator.Elevator, trip pendingTrip) {
	if car == nil {
		return
	}
	s.pendingTrips = append(s.pendingTrips, trip)
	startFloor := car.CurFloor
	if len(car.Queue) > 0 {
		startFloor = car.Queue[len(car.Queue)-1].Floor
	}
	s.appendFloorRoute(car, startFloor, trip.DropFloor)
	car.Queue = append(car.Queue,
		models.ElevatorInstruction{NewState: models.DoorsOpening, Floor: trip.DropFloor, Duration: 4, TripID: trip.TripID, Phase: "dropoff"},
		models.ElevatorInstruction{NewState: models.DoorsClosing, Floor: trip.DropFloor, Duration: 2, TripID: trip.TripID, Phase: "dropoff"},
		models.ElevatorInstruction{NewState: models.Idle, Floor: trip.DropFloor, Duration: 2, TripID: trip.TripID, Phase: "dropoff"},
	)
}

func (s *Simulation) restoreLoadAfterNoDestination(car *elevator.Elevator) {
	if car == nil {
		return
	}
	car.CurrentLoad = car.RatedLoad
	car.OverloadTicks = 0
	s.markCarError(car, "overload_cleared")
}

func (s *Simulation) markCarError(car *elevator.Elevator, errorName string) {
	if car == nil {
		return
	}
	car.LastError = errorName
	car.ErrorTicks = 20
}

func (s *Simulation) triggerDoorObstructionNow(car *elevator.Elevator) {
	if car == nil {
		return
	}
	car.State = models.DoorsOpening
	reset := []models.ElevatorInstruction{
		{NewState: models.DoorsOpening, Floor: car.CurFloor, Duration: 4, TripID: car.LastInstruction.TripID, Phase: "safety"},
		{NewState: models.DoorsClosing, Floor: car.CurFloor, Duration: 2, TripID: car.LastInstruction.TripID, Phase: "safety"},
		{NewState: models.Idle, Floor: car.CurFloor, Duration: 2, TripID: car.LastInstruction.TripID, Phase: "safety"},
	}
	car.Queue = append(reset, car.Queue...)
	s.markCarError(car, "door_obstruction")
	s.Logger.Record(s.Tick+1, "operation_error", map[string]interface{}{
		"carId":   carID(s.Cars, car),
		"error":   "door_obstruction",
		"floor":   car.CurFloor,
		"trigger": "frontend",
	})
}

func (s *Simulation) triggerOverloadNow(car *elevator.Elevator) {
	if car == nil {
		return
	}
	car.CurrentLoad = car.RatedLoad + 1
	car.OverloadTicks = 0
	s.markCarError(car, "overloaded")
	s.Logger.Record(s.Tick+1, "operation_error", map[string]interface{}{
		"carId":       carID(s.Cars, car),
		"error":       "overloaded",
		"floor":       car.CurFloor,
		"currentLoad": car.CurrentLoad,
		"ratedLoad":   car.RatedLoad,
		"trigger":     "frontend",
	})
}

func (s *Simulation) CallCar(newFloor int) bool {
	direction := "up"
	if s.NumFloors > 0 && newFloor == s.NumFloors {
		direction = "down"
	}
	return s.CallCarDirectional(newFloor, direction)
}

func (s *Simulation) CallCarDirectional(newFloor int, direction string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.isEmergencyModeActive() {
		s.Logger.Record(s.Tick, "operation_error", map[string]interface{}{
			"error":  "call_rejected_emergency_mode",
			"mode":   s.currentEmergencyMode(),
			"floor":  newFloor,
			"reason": "new calls are stopped during emergency mode",
		})
		if s.currentEmergencyMode() == emergencyModeFire {
			s.recordComplianceEventLocked("info", map[string]interface{}{
				"requirement": "IBC_403.6.1_3007",
				"rule":        "block_normal_calls_in_emergency",
				"floor":       newFloor,
			})
		}
		return false
	}

	if s.AutoMode {
		s.Logger.Record(s.Tick, "call_rejected", map[string]interface{}{"floor": newFloor, "reason": "manual calls disabled while auto mode is enabled"})
		return false
	}

	if newFloor < 1 {
		s.Logger.Record(s.Tick, "call_rejected", map[string]interface{}{"floor": newFloor, "reason": "floor must be >= 1"})
		return false
	}
	if s.NumFloors > 0 && newFloor > s.NumFloors {
		s.Logger.Record(s.Tick, "call_rejected", map[string]interface{}{"floor": newFloor, "reason": "floor exceeds configured numFloors"})
		return false
	}

	if len(s.Cars) == 0 {
		s.Logger.Record(s.Tick, "call_rejected", map[string]interface{}{"floor": newFloor, "reason": "simulation has no cars"})
		return false
	}

	if !s.assignDirectionalCallLocked(newFloor, direction, 0, false, "manual") {
		s.Logger.Record(s.Tick, "call_rejected", map[string]interface{}{"floor": newFloor, "reason": "no eligible car"})
		return false
	}
	return true
}

func (s *Simulation) CallFirefighterCar(targetFloor int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.callFirefighterCarLocked(targetFloor)
}

func (s *Simulation) callFirefighterCarLocked(targetFloor int) bool {
	mode := s.currentEmergencyMode()
	if mode != emergencyModeFire && mode != emergencyModePower {
		s.recordComplianceEventLocked("warning", map[string]interface{}{
			"requirement": "IBC_403.6.1_3007",
			"rule":        "firefighter_priority_dispatch",
			"reason":      "firefighter dispatch is only allowed during fire recall or emergency power modes",
			"floor":       targetFloor,
		})
		return false
	}
	if targetFloor < 1 || s.NumFloors > 0 && targetFloor > s.NumFloors {
		return false
	}
	s.ensureFireServiceAccessDesignationLocked()
	if !s.hasFireServiceAccessCarLocked() {
		s.recordComplianceEventLocked("violation", map[string]interface{}{
			"requirement": "IBC_403.6.1_3007",
			"rule":        "fsae_required_for_highrise",
			"numFloors":   s.NumFloors,
		})
		return false
	}

	var car *elevator.Elevator
	carID := 0
	if mode == emergencyModePower {
		if s.powerFailureStandby == 0 {
			s.powerFailureStandby = s.selectPowerFailureStandbyCarLocked()
		}
		carID = s.powerFailureStandby
		if carID > 0 && carID <= len(s.Cars) {
			car = s.Cars[carID-1]
		}
		if !s.isFireServiceAccessCarLocked(carID) {
			car = nil
		}
	} else {
		car, carID = s.findBestFireServiceAccessCarLocked(targetFloor)
	}
	if car == nil {
		s.recordComplianceEventLocked("warning", map[string]interface{}{
			"requirement": "IBC_403.6.1_3007",
			"rule":        "firefighter_priority_dispatch",
			"reason":      "no eligible designated fire service access elevator",
			"floor":       targetFloor,
		})
		return false
	}

	instructions := make([]models.ElevatorInstruction, 0, len(car.Queue)+3)
	instructions = append(instructions, car.Queue...)
	instructions = append(instructions,
		models.ElevatorInstruction{NewState: models.DoorsOpening, Floor: targetFloor, Duration: 4, Phase: "firefighter"},
		models.ElevatorInstruction{NewState: models.DoorsClosing, Floor: targetFloor, Duration: 2, Phase: "firefighter"},
		models.ElevatorInstruction{NewState: models.Idle, Floor: targetFloor, Duration: 2, Phase: "firefighter"},
	)
	car.Queue = normalizeElevatorQueue(instructions, car.CurFloor)

	if mode == emergencyModePower {
		s.recordComplianceEventLocked("info", map[string]interface{}{
			"requirement": "IBC_3003.1.3_3007.8",
			"rule":        "standby_power_operable_car",
			"carId":       carID,
			"floor":       targetFloor,
		})
	} else {
		s.recordComplianceEventLocked("info", map[string]interface{}{
			"requirement": "IBC_403.6.1_3007",
			"rule":        "firefighter_priority_dispatch",
			"carId":       carID,
			"floor":       targetFloor,
		})
	}
	return true
}

func (s *Simulation) RecordRejectedCall(reason string, data interface{}) {
	s.mu.RLock()
	tick := s.Tick
	s.mu.RUnlock()
	s.Logger.Record(tick, "call_rejected", map[string]interface{}{
		"reason": reason,
		"data":   data,
	})
}

func (s *Simulation) ConfigureAutoMode(enabled bool, minCalls int, maxCalls int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if minCalls < 0 {
		minCalls = 0
	}

	if maxCalls < minCalls {
		maxCalls = minCalls
	}
	s.AutoMode = enabled
	s.MinAutoCalls = minCalls
	s.MaxAutoCalls = maxCalls
	s.Logger.Record(s.Tick, "auto_mode_changed", map[string]interface{}{
		"enabled":  enabled,
		"minCalls": minCalls,
		"maxCalls": maxCalls,
	})
}

func (s *Simulation) ConfigureSpeed(speed float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Speed = speed
	s.Logger.Record(s.Tick, "speed_changed", map[string]interface{}{"speed": speed})
}

func (s *Simulation) ConfigureTrafficMode(mode string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.TrafficMode = mode
	s.Logger.Record(s.Tick, "traffic_mode_changed", map[string]interface{}{
		"trafficMode": mode,
	})
}

func (s *Simulation) waitLoadIsAtLimit() bool {
	const maxWaitTicks = 60
	const maxActiveWork = 12

	// Protect the simulation from building a backlog that inflates wait metrics beyond a recoverable range.
	activeWork := len(s.waitingCalls) + len(s.pendingTrips)
	if activeWork >= maxActiveWork {
		return true
	}
	for _, call := range s.waitingCalls {
		if s.Tick-call.AssignedTick >= maxWaitTicks {
			return true
		}
	}
	return false
}

func (s *Simulation) GenerateAutoCalls() []int {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.AutoMode || s.NumFloors < 1 {
		return nil
	}
	if s.waitLoadIsAtLimit() {
		return nil
	}

	interval := s.steadyCallInterval()
	if interval <= 0 || s.Tick%interval != 0 {
		return nil
	}

	targetCallCount := s.trafficBaseCallCount()
	calls := make([]int, 0, targetCallCount)
	excluded := make(map[int]bool)
	for len(calls) < targetCallCount {
		pickupExclusions := excluded
		// During directional rush periods, repeated lobby/top calls are expected, so allow reusing floors.
		if s.effectiveTrafficMode() == "up_peak" || s.effectiveTrafficMode() == "down_peak" {
			pickupExclusions = nil
		}
		floor := s.trafficPickupFloor(pickupExclusions)
		if floor == 0 {
			break
		}
		excluded[floor] = true
		if s.callCarLocked(floor) {
			calls = append(calls, floor)
		}
		if len(calls) > 0 && s.waitLoadIsAtLimit() {
			break
		}
	}
	return calls
}

func (s *Simulation) steadyCallInterval() int {
	switch s.effectiveTrafficMode() {
	case "low":
		return 8
	case "random":
		return 5
	case "lunch":
		return 3
	case "up_peak", "down_peak":
		return 2
	default:
		return 5
	}
}

func (s *Simulation) callCarLocked(newFloor int) bool {
	if s.isEmergencyModeActive() {
		return false
	}
	if newFloor < 1 || s.NumFloors > 0 && newFloor > s.NumFloors || len(s.Cars) == 0 {
		return false
	}
	direction := s.directionForAutoCall(newFloor)
	return s.assignDirectionalCallLocked(newFloor, direction, 0, false, "auto")
}

func (s *Simulation) assignDirectionalCallLocked(newFloor int, direction string, excludedCarID int, forceDifferentCar bool, source string) bool {
	bestCar := s.findBestCarForDirection(newFloor, direction, excludedCarID, forceDifferentCar)
	if bestCar == nil {
		return false
	}

	destination := s.directionalDestinationFloor(newFloor, direction)
	if destination == 0 {
		return false
	}
	if existing := s.findWaitingCallAssignment(bestCar, newFloor, direction); existing != nil {
		car := s.Cars[existing.CarID-1]
		s.waitingCalls = append(s.waitingCalls, waitingCall{
			CarID: existing.CarID, PickupFloor: newFloor, Destination: destination,
			Direction: direction, AssignedTick: s.Tick,
			PickupTripID: existing.PickupTripID,
		})
		payload := map[string]interface{}{
			"floor": newFloor, "destination": destination,
			"carId": existing.CarID, "assignedTick": s.Tick, "grouped": true,
			"carCurrentFloor": car.CurFloor,
			"queueLength":     len(car.Queue),
		}
		if source != "" {
			payload["source"] = source
		}
		s.Logger.Record(s.Tick, "call_queued", payload)
		return true
	}

	s.nextTripID++
	pickupTripID := s.nextTripID
	s.addPickupRoute(bestCar, newFloor, pickupTripID)
	s.waitingCalls = append(s.waitingCalls, waitingCall{
		CarID: carID(s.Cars, bestCar), PickupFloor: newFloor,
		Destination: destination, Direction: direction,
		AssignedTick: s.Tick, PickupTripID: pickupTripID,
	})
	payload := map[string]interface{}{
		"floor":           newFloor,
		"destination":     destination,
		"carId":           carID(s.Cars, bestCar),
		"carCurrentFloor": bestCar.CurFloor,
		"queueLength":     len(bestCar.Queue),
		"grouped":         false,
	}
	if source != "" {
		payload["source"] = source
	}
	s.Logger.Record(s.Tick, "call_queued", payload)
	return true
}

func (s *Simulation) findBestCarForDirection(newFloor int, direction string, excludedCarID int, forceDifferentCar bool) *elevator.Elevator {
	var bestCar *elevator.Elevator
	bestWeight := 0
	bestAssignments := 0
	assignmentsByCar := s.activeAssignmentsByCar()

	for _, car := range s.Cars {
		if !s.canCarTakeDirectionalCall(car, newFloor, direction, excludedCarID, forceDifferentCar) {
			continue
		}
		carAssignmentCount := assignmentsByCar[carID(s.Cars, car)]
		weight := s.dispatchWeight(car, newFloor)
		if bestCar == nil ||
			weight < bestWeight ||
			(weight == bestWeight && carAssignmentCount < bestAssignments) {
			bestCar = car
			bestWeight = weight
			bestAssignments = carAssignmentCount
		}
	}
	return bestCar
}

func (s *Simulation) isCarRoutingTowardPickup(car *elevator.Elevator, pickupFloor int) bool {
	if car == nil {
		return false
	}
	switch car.State {
	case models.MovingUp:
		return pickupFloor >= car.CurFloor
	case models.MovingDown:
		return pickupFloor <= car.CurFloor
	default:
		return false
	}
}

func (s *Simulation) findBestFireServiceAccessCarLocked(targetFloor int) (*elevator.Elevator, int) {
	var bestCar *elevator.Elevator
	bestCarID := 0
	bestWeight := 0
	bestAssignments := 0
	assignmentsByCar := s.activeAssignmentsByCar()

	for index, car := range s.Cars {
		id := index + 1
		if !s.isFireServiceAccessCarLocked(id) {
			continue
		}
		if car == nil || car.OutOfOrder || s.isCarOverloaded(car) {
			continue
		}
		carAssignmentCount := assignmentsByCar[id]
		weight := s.dispatchWeight(car, targetFloor)
		if bestCar == nil ||
			carAssignmentCount < bestAssignments ||
			(carAssignmentCount == bestAssignments && weight < bestWeight) {
			bestCar = car
			bestWeight = weight
			bestAssignments = carAssignmentCount
			bestCarID = id
		}
	}

	return bestCar, bestCarID
}

func (s *Simulation) dispatchWeight(car *elevator.Elevator, newFloor int) int {
	weight := car.GetWeight(newFloor)
	if car == nil {
		return weight
	}

	switch car.State {
	case models.Idle:
		if weight > 0 {
			weight -= idleCarWeightBias
		}
	case models.MovingUp:
		if newFloor >= car.CurFloor {
			weight += s.stopCountAhead(car, car.CurFloor, newFloor)
			weight -= idleCarWeightBias
		} else {
			weight += 20 + algorithms.Abs(car.CurFloor-newFloor)
		}
	case models.MovingDown:
		if newFloor <= car.CurFloor {
			weight += s.stopCountAhead(car, newFloor, car.CurFloor)
			weight -= idleCarWeightBias
		} else {
			weight += 20 + algorithms.Abs(car.CurFloor-newFloor)
		}
	}
	return weight
}

func (s *Simulation) stopCountAhead(car *elevator.Elevator, lowFloor int, highFloor int) int {
	if car == nil {
		return 0
	}
	count := 0
	seen := make(map[int]bool)
	for _, instruction := range car.Queue {
		if instruction.NewState != models.DoorsOpening {
			continue
		}
		if instruction.Floor >= lowFloor && instruction.Floor <= highFloor && !seen[instruction.Floor] {
			seen[instruction.Floor] = true
			count++
		}
	}
	return count
}

func (s *Simulation) canCarTakeDirectionalCall(car *elevator.Elevator, newFloor int, direction string, excludedCarID int, forceDifferentCar bool) bool {
	if car == nil {
		return false
	}
	if car.OutOfOrder {
		return false
	}
	id := carID(s.Cars, car)
	if excludedCarID != 0 && id == excludedCarID && forceDifferentCar {
		return false
	}
	if !carCanServeDirection(car, newFloor, direction) {
		return false
	}
	if s.isCarOverloaded(car) {
		return false
	}
	return true
}

func (s *Simulation) carHasPendingPickupForDirection(car *elevator.Elevator, pickupFloor int, direction string) bool {
	id := carID(s.Cars, car)
	if id == 0 {
		return false
	}
	for _, call := range s.waitingCalls {
		if call.CarID == id &&
			call.PickupFloor == pickupFloor &&
			call.Direction == direction &&
			!call.PickedUp {
			return true
		}
	}
	return false
}

func (s *Simulation) addRiderTrip(car *elevator.Elevator, pickupFloor int, directionsAndTrip ...interface{}) int {
	if s.NumFloors < 2 {
		return pickupFloor
	}

	direction := "up"
	tripID := 0
	if len(directionsAndTrip) > 0 {
		if value, ok := directionsAndTrip[0].(string); ok {
			direction = value
		}
	}
	if len(directionsAndTrip) > 1 {
		if value, ok := directionsAndTrip[1].(int); ok {
			tripID = value
		}
	}
	if len(directionsAndTrip) == 0 && pickupFloor == s.NumFloors {
		direction = "down"
	}
	destination := s.directionalDestinationFloor(pickupFloor, direction)
	if destination == 0 {
		return pickupFloor
	}

	startFloor := car.CurFloor
	if len(car.Queue) > 0 {
		startFloor = car.Queue[len(car.Queue)-1].Floor
	}

	appendFloorRoute := func(fromFloor int, toFloor int) {
		if toFloor == fromFloor {
			return
		}
		state := models.MovingUp
		step := 1
		if toFloor < fromFloor {
			state = models.MovingDown
			step = -1
		}
		for floor := fromFloor + step; ; floor += step {
			car.Queue = append(car.Queue, models.ElevatorInstruction{
				NewState: state,
				Floor:    floor,
				Duration: 2,
			})
			if floor == toFloor {
				break
			}
		}
	}

	appendFloorRoute(startFloor, pickupFloor)
	car.Queue = append(car.Queue,
		models.ElevatorInstruction{NewState: models.DoorsOpening, Floor: pickupFloor, Duration: 2, TripID: tripID, Phase: "pickup"},
		models.ElevatorInstruction{NewState: models.DoorsClosing, Floor: pickupFloor, Duration: 2, TripID: tripID, Phase: "pickup"},
		models.ElevatorInstruction{NewState: models.Idle, Floor: pickupFloor, Duration: 2, TripID: tripID, Phase: "pickup"},
	)
	appendFloorRoute(pickupFloor, destination)
	car.Queue = append(car.Queue,
		models.ElevatorInstruction{NewState: models.DoorsOpening, Floor: destination, Duration: 4, TripID: tripID, Phase: "dropoff"},
		models.ElevatorInstruction{NewState: models.DoorsClosing, Floor: destination, Duration: 2, TripID: tripID, Phase: "dropoff"},
		models.ElevatorInstruction{NewState: models.Idle, Floor: destination, Duration: 2, TripID: tripID, Phase: "dropoff"},
	)
	return destination
}

func (s *Simulation) effectiveTrafficMode() string {
	if s.TrafficMode != "daily" {
		return s.TrafficMode
	}
	switch (s.Tick / 120) % 6 {
	case 0:
		return "up_peak"
	case 1:
		return "low"
	case 2:
		return "lunch"
	case 3:
		return "low"
	case 4:
		return "down_peak"
	default:
		return "low"
	}
}

func (s *Simulation) trafficDescription(mode string) string {
	switch mode {
	case "up_peak":
		return "Lobby-to-upper-floor demand: fast, coordinated arrivals."
	case "down_peak":
		return "Upper-floor-to-lobby demand: fast, coordinated departures."
	case "lunch":
		return "Balanced mid-rise two-way trips at a steady lunch cadence."
	case "low":
		return "Sparse random demand with a slower call cadence."
	case "random":
		return "Random floors and destinations with moderate burst volume."
	default:
		return "Traffic pattern active."
	}
}

func (s *Simulation) trafficBaseCallCount() int {
	mode := s.effectiveTrafficMode()
	switch mode {
	case "low":
		return 1
	case "random":
		return 3
	case "lunch":
		return 4
	case "up_peak", "down_peak":
		return 5
	default:
		return 3
	}
}

func (s *Simulation) directionForAutoCall(pickupFloor int) string {
	mode := s.effectiveTrafficMode()
	if mode == "up_peak" {
		return "up"
	}
	if mode == "down_peak" {
		return "down"
	}
	if pickupFloor == 1 {
		return "up"
	}
	if pickupFloor == s.NumFloors {
		return "down"
	}
	if rand.Intn(2) == 0 {
		return "up"
	}
	return "down"
}

func carCanServeDirection(car *elevator.Elevator, pickupFloor int, direction string) bool {
	if car == nil {
		return false
	}
	if car.CurFloor == pickupFloor {
		return true
	}
	switch car.State {
	case models.Idle:
		return true
	case models.MovingUp:
		return pickupFloor >= car.CurFloor
	case models.MovingDown:
		return pickupFloor <= car.CurFloor
	default:
		return false
	}
}

func (s *Simulation) trafficPickupFloor(excluded map[int]bool) int {
	mode := s.effectiveTrafficMode()
	if mode == "up_peak" {
		if !excluded[1] {
			return 1
		}
		excluded = copyExcluded(excluded)
		excluded[1] = true
	}
	if mode == "down_peak" && s.NumFloors > 1 {
		eligible := make(map[int]bool)
		for floor := 2; floor <= s.NumFloors; floor++ {
			if !excluded[floor] {
				eligible[floor] = true
			}
		}
		if len(eligible) > 0 {
			return s.weightedFloorExcluding(excluded, eligible)
		}
	}
	return s.weightedFloor(excluded)
}

func copyExcluded(excluded map[int]bool) map[int]bool {
	result := make(map[int]bool, len(excluded))
	for floor, value := range excluded {
		result[floor] = value
	}
	return result
}

func (s *Simulation) weightedFloorExcluding(excluded map[int]bool, eligibleFloors map[int]bool) int {
	eligible := make([]int, 0, len(eligibleFloors))
	totalWeight := 0
	for floor := range eligibleFloors {
		if excluded[floor] {
			continue
		}
		weight := 1
		if len(s.Occupancy) == s.NumFloors {
			weight = s.Occupancy[floor-1]
		}
		if weight > 0 {
			eligible = append(eligible, floor)
			totalWeight += weight
		}
	}
	if totalWeight == 0 {
		return 0
	}
	pick := rand.Intn(totalWeight)
	for _, floor := range eligible {
		weight := 1
		if len(s.Occupancy) == s.NumFloors {
			weight = s.Occupancy[floor-1]
		}
		if pick < weight {
			return floor
		}
		pick -= weight
	}
	return eligible[len(eligible)-1]
}

func (s *Simulation) trafficDestinationFloor(pickupFloor int) int {
	mode := s.effectiveTrafficMode()
	excluded := map[int]bool{pickupFloor: true}
	if mode == "down_peak" && s.NumFloors > 1 {
		if pickupFloor != 1 {
			return 1
		}
		excluded = map[int]bool{1: true}
	}
	if mode == "up_peak" && pickupFloor == 1 {
		return s.weightedFloor(excluded)
	}
	return s.weightedFloor(excluded)
}

func (s *Simulation) directionalDestinationFloor(pickupFloor int, direction string) int {
	eligible := make(map[int]bool)
	if direction == "down" {
		for floor := 1; floor < pickupFloor; floor++ {
			eligible[floor] = true
		}
	} else {
		for floor := pickupFloor + 1; floor <= s.NumFloors; floor++ {
			eligible[floor] = true
		}
	}
	if len(eligible) == 0 {
		return 0
	}
	excluded := map[int]bool{pickupFloor: true}
	return s.weightedFloorExcluding(excluded, eligible)
}

func (s *Simulation) weightedFloor(excluded map[int]bool) int {
	eligible := make([]int, 0, s.NumFloors)
	totalWeight := 0
	for floor := 1; floor <= s.NumFloors; floor++ {
		if excluded[floor] {
			continue
		}
		weight := 1
		if len(s.Occupancy) == s.NumFloors {
			weight = s.Occupancy[floor-1]
		}
		if weight > 0 {
			eligible = append(eligible, floor)
			totalWeight += weight
		}
	}
	if totalWeight == 0 {
		return 0
	}

	pick := rand.Intn(totalWeight)
	for _, floor := range eligible {
		weight := 1
		if len(s.Occupancy) == s.NumFloors {
			weight = s.Occupancy[floor-1]
		}
		if pick < weight {
			return floor
		}
		pick -= weight
	}
	return eligible[len(eligible)-1]
}

func (s *Simulation) Events() []logger.Event {
	return s.Logger.Events()
}

func (s *Simulation) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()

	activeAssignments := s.activeAssignmentsByCar()
	cars := make([]CarState, 0, len(s.Cars))
	for i, car := range s.Cars {
		if car == nil {
			continue
		}
		destinations := make([]ElevatorStop, 0)
		seenDestinations := make(map[string]bool)
		addDestination := func(floor int, stopType string) {
			key := fmt.Sprintf("%d-%s", floor, stopType)
			if floor >= 1 && floor <= s.NumFloors && !seenDestinations[key] {
				seenDestinations[key] = true
				destinations = append(destinations, ElevatorStop{Floor: floor, Type: stopType})
			}
		}
		nextPickupFloor := 0
		for _, instruction := range car.Queue {
			if instruction.NewState == models.DoorsOpening {
				stopType := "dropoff"
				if instruction.Phase == "pickup" {
					stopType = "pickup"
					if nextPickupFloor == 0 {
						nextPickupFloor = instruction.Floor
					}
				}
				addDestination(instruction.Floor, stopType)
			}
		}
		if car.State == models.DoorsOpening {
			stopType := "dropoff"
			if car.LastInstruction.Phase == "pickup" {
				stopType = "pickup"
				if nextPickupFloor == 0 {
					nextPickupFloor = car.CurFloor
				}
			}
			addDestination(car.CurFloor, stopType)
		}
		cars = append(cars, CarState{
			ID:                i + 1,
			Floor:             car.CurFloor,
			State:             car.State,
			Counter:           car.Counter,
			QueueLen:          len(car.Queue),
			ActiveAssignments: activeAssignments[i+1],
			Destinations:      destinations,
			NextPickupFloor:   nextPickupFloor,
			CurrentLoad:       car.CurrentLoad,
			RatedLoad:         car.RatedLoad,
			Overloaded:        s.isCarOverloaded(car),
			LastError:         car.LastError,
			ErrorTicks:        car.ErrorTicks,
			OutOfOrder:        car.OutOfOrder,
		})
	}
	effectiveTrafficMode := s.effectiveTrafficMode()

	return Snapshot{
		Tick:                  s.Tick,
		NumFloors:             s.NumFloors,
		Cars:                  cars,
		Metrics:               s.metricsSnapshot(),
		AveragePersonWeight:   s.averagePersonWeight,
		AutoMode:              s.AutoMode,
		MinAutoCalls:          s.MinAutoCalls,
		MaxAutoCalls:          s.MaxAutoCalls,
		Zones:                 append([]Zone(nil), s.Zones...),
		Occupancy:             append([]int(nil), s.Occupancy...),
		Speed:                 s.Speed,
		TrafficMode:           s.TrafficMode,
		EffectiveTrafficMode:  effectiveTrafficMode,
		TrafficCallInterval:   s.steadyCallInterval(),
		TrafficBurstSize:      s.trafficBaseCallCount(),
		TrafficDescription:    s.trafficDescription(effectiveTrafficMode),
		QueuedDoorObstruction: s.nextDoorObstruction,
		QueuedOverload:        s.nextOverload,
		EmergencyMode:         s.currentEmergencyMode(),
		FireRecallFloor:       s.fireRecallFloor,
	}
}

func (s *Simulation) activeAssignmentsByCar() map[int]int {
	counts := make(map[int]int)
	for _, call := range s.waitingCalls {
		if call.CarID > 0 && !call.PickedUp {
			counts[call.CarID]++
		}
	}
	for _, trip := range s.pendingTrips {
		if trip.CarID > 0 {
			counts[trip.CarID]++
		}
	}
	return counts
}

func carID(cars []*elevator.Elevator, target *elevator.Elevator) int {
	for i, car := range cars {
		if car == target {
			return i + 1
		}
	}
	return 0
}

func (s *Simulation) findWaitingCallAssignment(car *elevator.Elevator, pickupFloor int, direction string) *waitingCall {
	carID := carID(s.Cars, car)
	for i := range s.waitingCalls {
		call := &s.waitingCalls[i]
		if call.CarID == carID &&
			call.PickupFloor == pickupFloor &&
			call.Direction == direction &&
			!call.PickedUp {
			return call
		}
	}
	return nil
}

func (s *Simulation) addPickupRoute(car *elevator.Elevator, pickupFloor int, pickupTripID int) {
	startFloor := car.CurFloor
	if len(car.Queue) > 0 {
		startFloor = car.Queue[len(car.Queue)-1].Floor
	}

	pickupRoute := []models.ElevatorInstruction{
		{NewState: models.DoorsOpening, Floor: pickupFloor, Duration: 2, TripID: pickupTripID, Phase: "pickup"},
		{NewState: models.DoorsClosing, Floor: pickupFloor, Duration: 2, TripID: pickupTripID, Phase: "pickup"},
		{NewState: models.Idle, Floor: pickupFloor, Duration: 2, TripID: pickupTripID, Phase: "pickup"},
	}

	insertIndex := len(car.Queue)
	if car.State == models.MovingUp {
		for index, instruction := range car.Queue {
			if instruction.Floor >= pickupFloor {
				insertIndex = index
				break
			}
		}
	} else if car.State == models.MovingDown {
		for index, instruction := range car.Queue {
			if instruction.Floor <= pickupFloor {
				insertIndex = index
				break
			}
		}
	} else {
		s.appendFloorRoute(car, startFloor, pickupFloor)
		car.Queue = append(car.Queue, pickupRoute...)
		return
	}

	if insertIndex < len(car.Queue) {
		updated := make([]models.ElevatorInstruction, 0, len(car.Queue)+len(pickupRoute))
		updated = append(updated, car.Queue[:insertIndex]...)
		updated = append(updated, pickupRoute...)
		updated = append(updated, car.Queue[insertIndex:]...)
		car.Queue = normalizeElevatorQueue(updated, car.CurFloor)
		return
	}

	s.appendFloorRoute(car, startFloor, pickupFloor)
	car.Queue = append(car.Queue, pickupRoute...)
	car.Queue = normalizeElevatorQueue(car.Queue, car.CurFloor)
}

func (s *Simulation) processWaitingCallsAtPickup(car *elevator.Elevator, pickupTripID int, pickupTick int) {
	carID := carID(s.Cars, car)
	pickupFloor := car.CurFloor
	retained := make([]waitingCall, 0, len(s.waitingCalls))
	lastDropFloor := pickupFloor
	pickupInsertIndex := s.pickupInsertionIndex(car, pickupFloor, pickupTripID)
	dropoffSegment := make([]models.ElevatorInstruction, 0)
	var matchingCalls int

	for i := range s.waitingCalls {
		call := s.waitingCalls[i]
		if call.CarID == carID &&
			call.PickupFloor == pickupFloor &&
			call.PickupTripID == pickupTripID &&
			!call.PickedUp {
			call.PickedUp = true
			s.nextTripID++
			dropTripID := s.nextTripID
			// Each boarded rider gets a separate dropoff trip so wait/travel samples stay correctly paired.
			s.appendFloorRouteForList(&dropoffSegment, lastDropFloor, call.Destination, dropTripID, "dropoff")
			dropoffSegment = append(dropoffSegment,
				models.ElevatorInstruction{NewState: models.DoorsOpening, Floor: call.Destination, Duration: 4, TripID: dropTripID, Phase: "dropoff"},
				models.ElevatorInstruction{NewState: models.DoorsClosing, Floor: call.Destination, Duration: 2, TripID: dropTripID, Phase: "dropoff"},
				models.ElevatorInstruction{NewState: models.Idle, Floor: call.Destination, Duration: 2, TripID: dropTripID, Phase: "dropoff"},
			)
			lastDropFloor = call.Destination
			s.pendingTrips = append(s.pendingTrips, pendingTrip{
				CarID: carID, PickupFloor: pickupFloor, DropFloor: call.Destination,
				RequestTick: call.AssignedTick, PickupTick: pickupTick,
				Boarded: true, TripID: dropTripID,
				PickupTripID: pickupTripID, Direction: call.Direction,
			})
			matchingCalls++
			continue
		}
		retained = append(retained, call)
	}
	s.waitingCalls = retained
	if matchingCalls > 0 {
		insertIndex := s.dropoffInsertionIndex(car, pickupInsertIndex)
		updatedQueue := make([]models.ElevatorInstruction, 0, len(car.Queue)+len(dropoffSegment))
		updatedQueue = append(updatedQueue, car.Queue[:insertIndex]...)
		updatedQueue = append(updatedQueue, dropoffSegment...)
		updatedQueue = append(updatedQueue, car.Queue[insertIndex:]...)
		car.Queue = normalizeElevatorQueue(updatedQueue, car.CurFloor)
	}
}

func normalizeElevatorQueue(queue []models.ElevatorInstruction, startFloor int) []models.ElevatorInstruction {
	normalized := make([]models.ElevatorInstruction, 0, len(queue)*2)
	lastFloor := startFloor

	appendRouteToStop := func(stop models.ElevatorInstruction) {
		// Rebuild movement steps from stop instructions so queue insertions cannot create floor "jumps".
		if stop.Floor != lastFloor {
			state := models.MovingUp
			step := 1
			if stop.Floor < lastFloor {
				state = models.MovingDown
				step = -1
			}
			for floor := lastFloor + step; ; floor += step {
				normalized = append(normalized, models.ElevatorInstruction{
					NewState: state,
					Floor:    floor,
					Duration: movingInstructionDuration,
					TripID:   stop.TripID,
					Phase:    stop.Phase,
				})
				if floor == stop.Floor {
					break
				}
			}
			lastFloor = stop.Floor
		}
		normalized = append(normalized, stop)
		lastFloor = stop.Floor
	}

	for _, instruction := range queue {
		if instruction.NewState == models.MovingUp || instruction.NewState == models.MovingDown {
			continue
		}

		appendRouteToStop(instruction)
	}
	return normalized
}

func (s *Simulation) pickupInsertionIndex(car *elevator.Elevator, pickupFloor int, pickupTripID int) int {
	for i := range car.Queue {
		instruction := car.Queue[i]
		if instruction.Floor == pickupFloor &&
			instruction.TripID == pickupTripID &&
			instruction.Phase == "pickup" &&
			instruction.NewState == models.Idle {
			return i + 1
		}
	}
	for i := range car.Queue {
		instruction := car.Queue[i]
		if instruction.Floor == pickupFloor &&
			instruction.TripID == pickupTripID &&
			instruction.Phase == "pickup" {
			return i + 1
		}
	}
	return len(car.Queue)
}

func (s *Simulation) dropoffInsertionIndex(car *elevator.Elevator, startIndex int) int {
	if car == nil {
		return 0
	}
	if startIndex < 0 {
		startIndex = 0
	}
	if startIndex >= len(car.Queue) {
		return len(car.Queue)
	}
	for i := startIndex; i < len(car.Queue); i++ {
		if car.Queue[i].Phase == "dropoff" {
			return i
		}
	}
	return len(car.Queue)
}

func (s *Simulation) appendFloorRouteForList(route *[]models.ElevatorInstruction, fromFloor int, toFloor int, tripID int, phase string) {
	if toFloor == fromFloor {
		return
	}
	state := models.MovingUp
	step := 1
	if toFloor < fromFloor {
		state = models.MovingDown
		step = -1
	}
	for floor := fromFloor + step; ; floor += step {
		*route = append(*route, models.ElevatorInstruction{
			NewState: state,
			Floor:    floor,
			Duration: movingInstructionDuration,
			TripID:   tripID,
			Phase:    phase,
		})
		if floor == toFloor {
			break
		}
	}
}

func (s *Simulation) appendFloorRoute(car *elevator.Elevator, fromFloor int, toFloor int) {
	if toFloor == fromFloor {
		return
	}
	state := models.MovingUp
	step := 1
	if toFloor < fromFloor {
		state = models.MovingDown
		step = -1
	}
	for floor := fromFloor + step; ; floor += step {
		car.Queue = append(car.Queue, models.ElevatorInstruction{
			NewState: state,
			Floor:    floor,
			Duration: movingInstructionDuration,
		})
		if floor == toFloor {
			break
		}
	}
}

func (s *Simulation) completeTrip(trip pendingTrip, dropoffTick int) {
	completed := completedTrip{
		CarID:       trip.CarID,
		PickupFloor: trip.PickupFloor,
		DropFloor:   trip.DropFloor,
		RequestTick: trip.RequestTick,
		PickupTick:  trip.PickupTick,
		DropoffTick: dropoffTick,
		TripID:      trip.TripID,
	}
	s.completedTrips = append(s.completedTrips, completed)
	if s.totalCompletedTrips == nil {
		s.totalCompletedTrips = make(map[int]int)
	}
	s.totalCompletedTrips[trip.CarID]++
	s.totalCompletedTrips[0]++
	perCarCount := make(map[int]int)
	retained := make([]completedTrip, 0, len(s.completedTrips))
	for i := len(s.completedTrips) - 1; i >= 0; i-- {
		trip := s.completedTrips[i]
		perCarCount[trip.CarID]++
		if perCarCount[trip.CarID] <= 100 {
			retained = append([]completedTrip{trip}, retained...)
		}
	}
	s.completedTrips = retained
	s.updatePeakThroughputs()

	if s.metricsPath == "" {
		return
	}
	file, err := os.OpenFile(s.metricsPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer file.Close()
	_ = json.NewEncoder(file).Encode(completed)
}

func (s *Simulation) loadMetrics() {
	if s.metricsPath == "" {
		return
	}
	file, err := os.Open(s.metricsPath)
	if err != nil {
		return
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	for {
		var trip completedTrip
		if err := decoder.Decode(&trip); err != nil {
			break
		}
		s.completedTrips = append(s.completedTrips, trip)
	}
	s.updatePeakThroughputs()
}

func (s *Simulation) rollingThroughput(carID int, tick int) int {
	count := 0
	start := tick - 12
	for _, trip := range s.completedTrips {
		if carID == 0 || trip.CarID == carID {
			if trip.DropoffTick >= start && trip.DropoffTick <= tick {
				count++
			}
		}
	}
	return count
}

func (s *Simulation) updatePeakThroughputs() {
	if s.peakByCar == nil {
		s.peakByCar = make(map[int]int)
	}
	for _, trip := range s.completedTrips {
		s.peakByCar[trip.CarID] = max(s.peakByCar[trip.CarID], s.rollingThroughput(trip.CarID, trip.DropoffTick))
		s.peakByCar[0] = max(s.peakByCar[0], s.rollingThroughput(0, trip.DropoffTick))
	}
}

func (s *Simulation) metricSummary(carID int) MetricSummary {
	waitTicks := 0
	travelTicks := 0
	count := 0
	waitSamples := make([]int, 0)
	travelSamples := make([]int, 0)
	// Rolling stats use the latest 10 simulated minutes (120 ticks at 5s/tick).
	windowStart := s.Tick - 120
	for _, trip := range s.completedTrips {
		if carID != 0 && trip.CarID != carID {
			continue
		}
		if trip.DropoffTick < windowStart || trip.DropoffTick > s.Tick {
			continue
		}
		if trip.PickupTick < trip.RequestTick || trip.DropoffTick < trip.PickupTick {
			continue
		}
		waitSample := trip.PickupTick - trip.RequestTick
		travelSample := trip.DropoffTick - trip.PickupTick
		waitTicks += waitSample
		travelTicks += travelSample
		waitSamples = append(waitSamples, waitSample)
		travelSamples = append(travelSamples, travelSample)
		count++
	}

	summary := MetricSummary{
		// CompletedTrips remains all-time monotonic; averages/percentiles are rolling-window values.
		CompletedTrips:               s.allTimeCompletedTrips(carID),
		ThroughputTripsPerMinute:     s.rollingThroughput(carID, s.Tick),
		PeakThroughputTripsPerMinute: s.peakByCar[carID],
	}
	if count > 0 {
		summary.AverageWaitSeconds = float64(waitTicks*5) / float64(count)
		summary.AverageTravelSeconds = float64(travelTicks*5) / float64(count)
		summary.MedianWaitSeconds = medianSeconds(waitSamples)
		summary.P95WaitSeconds = percentileSeconds(waitSamples, 95)
		summary.MedianTravelSeconds = medianSeconds(travelSamples)
		summary.P95TravelSeconds = percentileSeconds(travelSamples, 95)
	}
	return summary
}

func medianSeconds(samples []int) float64 {
	if len(samples) == 0 {
		return 0
	}
	sort.Ints(samples)
	middle := len(samples) / 2
	if len(samples)%2 == 1 {
		return float64(samples[middle] * 5)
	}
	return float64(samples[middle-1]+samples[middle]) * 2.5
}

func percentileSeconds(samples []int, percentile int) float64 {
	if len(samples) == 0 {
		return 0
	}
	sort.Ints(samples)
	index := (percentile*len(samples)+99)/100 - 1
	if index < 0 {
		index = 0
	}
	if index >= len(samples) {
		index = len(samples) - 1
	}
	return float64(samples[index] * 5)
}

func (s *Simulation) allTimeCompletedTrips(carID int) int {
	if s.totalCompletedTrips != nil && s.totalCompletedTrips[carID] > 0 {
		return s.totalCompletedTrips[carID]
	}
	count := 0
	for _, trip := range s.completedTrips {
		if carID == 0 || trip.CarID == carID {
			if trip.PickupTick >= trip.RequestTick && trip.DropoffTick >= trip.PickupTick {
				count++
			}
		}
	}
	return count
}

func (s *Simulation) metricsSnapshot() MetricsSnapshot {
	cars := make([]CarMetrics, 0, len(s.Cars))
	for i := range s.Cars {
		carID := i + 1
		cars = append(cars, CarMetrics{
			CarID:         carID,
			MetricSummary: s.metricSummary(carID),
		})
	}

	aggregate := s.metricSummary(0)
	waitSum := 0.0
	travelSum := 0.0
	carsWithTrips := 0
	for i := range cars {
		if cars[i].CompletedTrips == 0 {
			continue
		}
		waitSum += cars[i].AverageWaitSeconds
		travelSum += cars[i].AverageTravelSeconds
		carsWithTrips++
	}
	if carsWithTrips > 0 {
		aggregate.AverageWaitSeconds = waitSum / float64(carsWithTrips)
		aggregate.AverageTravelSeconds = travelSum / float64(carsWithTrips)
	} else {
		aggregate.AverageWaitSeconds = 0
		aggregate.AverageTravelSeconds = 0
	}

	return MetricsSnapshot{
		Aggregate: aggregate,
		Cars:      cars,
	}
}

func elevatorStateName(state models.ElevatorState) string {
	switch state {
	case models.Idle:
		return "idle"
	case models.DoorsOpening:
		return "doors_opening"
	case models.DoorsClosing:
		return "doors_closing"
	case models.MovingUp:
		return "moving_up"
	case models.MovingDown:
		return "moving_down"
	default:
		return "unknown"
	}
}
