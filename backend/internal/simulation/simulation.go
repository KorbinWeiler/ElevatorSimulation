package simulation

import (
	"math/rand"
	"sync"
	"time"

	"elevator-sim/internal/elevator"
	"elevator-sim/internal/logger"
	"elevator-sim/internal/models"
)

func init() {
	rand.Seed(time.Now().UnixNano())
}

type CarState struct {
	ID       int                  `json:"id"`
	Floor    int                  `json:"floor"`
	State    models.ElevatorState `json:"state"`
	Counter  int                  `json:"counter"`
	QueueLen int                  `json:"queueLen"`
}

type Zone struct {
	Name       string `json:"name"`
	StartFloor int    `json:"startFloor"`
	EndFloor   int    `json:"endFloor"`
}

type Snapshot struct {
	Tick         int        `json:"tick"`
	NumFloors    int        `json:"numFloors"`
	Cars         []CarState `json:"cars"`
	AutoMode     bool       `json:"autoMode"`
	MinAutoCalls int        `json:"minAutoCalls"`
	MaxAutoCalls int        `json:"maxAutoCalls"`
	Zones        []Zone     `json:"zones"`
	Occupancy    []int      `json:"occupancy"`
	Speed        float64    `json:"speed"`
	TrafficMode  string     `json:"trafficMode"`
}

type ArrivalEvent struct {
	CarID int `json:"carId"`
	Floor int `json:"floor"`
	Tick  int `json:"tick"`
}

type Simulation struct {
	mu           sync.RWMutex
	Cars         []*elevator.Elevator
	NumFloors    int
	Tick         int
	Logger       *logger.Logger
	AutoMode     bool
	MinAutoCalls int
	MaxAutoCalls int
	Zones        []Zone
	Occupancy    []int
	Speed        float64
	TrafficMode  string
}

func TicksToSeconds(curTicks int) int {
	return curTicks * 5
}

func NewSim(floors int, cars int) *Simulation {
	eventLogger, err := logger.New("elevator-events.jsonl")
	if err != nil {
		eventLogger = &logger.Logger{}
	}
	s := &Simulation{
		Logger:       eventLogger,
		AutoMode:     true,
		MinAutoCalls: 1,
		MaxAutoCalls: 3,
		Speed:        1,
		TrafficMode:  "random",
	}
	s.Configure(floors, cars)
	return s
}

func (s *Simulation) makeCars(cars int) []*elevator.Elevator {
	carList := make([]*elevator.Elevator, 0, cars)
	for i := 0; i < cars; i++ {
		carList = append(carList, &elevator.Elevator{
			CurFloor: 1,
			State:    models.Idle,
			Counter:  0,
			Queue:    []models.ElevatorInstruction{},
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
	s.NumFloors = floors
	s.Tick = 0
	s.Cars = s.makeCars(cars)
	s.Zones = append([]Zone(nil), zones...)
	s.Occupancy = append([]int(nil), occupancy...)
	s.Logger.Record(s.Tick, "configuration_changed", map[string]interface{}{
		"numFloors": floors,
		"numCars":   cars,
		"zones":     zones,
		"occupancy": occupancy,
	})
}

func (s *Simulation) AdvanceTick() []ArrivalEvent {
	s.mu.Lock()
	defer s.mu.Unlock()

	arrivals := make([]ArrivalEvent, 0)
	for _, car := range s.Cars {
		if car == nil {
			continue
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
		if car.State == models.DoorsOpening && (prevFloor != car.CurFloor || prevState != models.DoorsOpening || prevCounter > 0) {
			arrivals = append(arrivals, ArrivalEvent{
				CarID: carID(s.Cars, car),
				Floor: car.CurFloor,
				Tick:  s.Tick + 1,
			})
			s.Logger.Record(s.Tick+1, "car_arrived", arrivals[len(arrivals)-1])
		}
	}
	s.Tick += 1
	return arrivals
}

func (s *Simulation) update() {
	s.AdvanceTick()
}

func (s *Simulation) CallCar(newFloor int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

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

	var bestCar *elevator.Elevator
	bestWeight := 0
	for _, car := range s.Cars {
		if car == nil {
			continue
		}
		weight := car.GetWeight(newFloor)
		if bestCar == nil || weight < bestWeight {
			bestCar = car
			bestWeight = weight
		}
	}
	if bestCar == nil {
		s.Logger.Record(s.Tick, "call_rejected", map[string]interface{}{"floor": newFloor, "reason": "no eligible car"})
		return false
	}
	destination := s.addRiderTrip(bestCar, newFloor)
	s.Logger.Record(s.Tick, "call_queued", map[string]interface{}{
		"floor":       newFloor,
		"destination": destination,
		"carId":       carID(s.Cars, bestCar),
	})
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

func (s *Simulation) GenerateAutoCalls() []int {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.AutoMode || s.NumFloors < 1 || s.MinAutoCalls == 0 && s.MaxAutoCalls == 0 {
		return nil
	}
	if s.Tick%5 != 0 {
		return nil
	}

	maxCalls := s.MaxAutoCalls
	if maxCalls > s.NumFloors {
		maxCalls = s.NumFloors
	}
	minCalls := s.MinAutoCalls
	if minCalls > maxCalls {
		minCalls = maxCalls
	}
	callCount := minCalls
	if maxCalls > minCalls {
		callCount += rand.Intn(maxCalls - minCalls + 1)
	}

	called := make([]int, 0, callCount)
	excluded := make(map[int]bool, callCount)
	for len(called) < callCount {
		floor := s.trafficPickupFloor(excluded)
		if floor == 0 {
			break
		}
		excluded[floor] = true
		called = append(called, floor)
		s.callCarLocked(floor)
	}
	return called
}

func (s *Simulation) callCarLocked(newFloor int) bool {
	if newFloor < 1 || s.NumFloors > 0 && newFloor > s.NumFloors || len(s.Cars) == 0 {
		return false
	}

	var bestCar *elevator.Elevator
	bestWeight := 0
	for _, car := range s.Cars {
		if car == nil {
			continue
		}
		weight := car.GetWeight(newFloor)
		if bestCar == nil || weight < bestWeight {
			bestCar = car
			bestWeight = weight
		}
	}
	if bestCar == nil {
		return false
	}
	destination := s.addRiderTrip(bestCar, newFloor)
	s.Logger.Record(s.Tick, "call_queued", map[string]interface{}{
		"floor":       newFloor,
		"destination": destination,
		"carId":       carID(s.Cars, bestCar),
		"source":      "auto",
	})
	return true
}

func (s *Simulation) addRiderTrip(car *elevator.Elevator, pickupFloor int) int {
	if s.NumFloors < 2 {
		return pickupFloor
	}

	destination := s.trafficDestinationFloor(pickupFloor)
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
		models.ElevatorInstruction{NewState: models.DoorsOpening, Floor: pickupFloor, Duration: 2},
		models.ElevatorInstruction{NewState: models.DoorsClosing, Floor: pickupFloor, Duration: 2},
		models.ElevatorInstruction{NewState: models.Idle, Floor: pickupFloor, Duration: 2},
	)
	appendFloorRoute(pickupFloor, destination)
	car.Queue = append(car.Queue,
		models.ElevatorInstruction{NewState: models.DoorsOpening, Floor: destination, Duration: 4},
		models.ElevatorInstruction{NewState: models.DoorsClosing, Floor: destination, Duration: 2},
		models.ElevatorInstruction{NewState: models.Idle, Floor: destination, Duration: 2},
	)
	return destination
}

func (s *Simulation) effectiveTrafficMode() string {
	if s.TrafficMode != "daily" {
		return s.TrafficMode
	}
	switch (s.Tick / 120) % 3 {
	case 0:
		return "up_peak"
	case 1:
		return "lunch"
	default:
		return "down_peak"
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
		excluded = map[int]bool{pickupFloor: true, 1: false}
		if !excluded[1] {
			return 1
		}
	}
	if mode == "up_peak" && pickupFloor == 1 {
		return s.weightedFloor(excluded)
	}
	return s.weightedFloor(excluded)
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

	cars := make([]CarState, 0, len(s.Cars))
	for i, car := range s.Cars {
		if car == nil {
			continue
		}
		cars = append(cars, CarState{
			ID:       i + 1,
			Floor:    car.CurFloor,
			State:    car.State,
			Counter:  car.Counter,
			QueueLen: len(car.Queue),
		})
	}

	return Snapshot{
		Tick:         s.Tick,
		NumFloors:    s.NumFloors,
		Cars:         cars,
		AutoMode:     s.AutoMode,
		MinAutoCalls: s.MinAutoCalls,
		MaxAutoCalls: s.MaxAutoCalls,
		Zones:        append([]Zone(nil), s.Zones...),
		Occupancy:    append([]int(nil), s.Occupancy...),
		Speed:        s.Speed,
		TrafficMode:  s.TrafficMode,
	}
}

func carID(cars []*elevator.Elevator, target *elevator.Elevator) int {
	for i, car := range cars {
		if car == target {
			return i + 1
		}
	}
	return 0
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
