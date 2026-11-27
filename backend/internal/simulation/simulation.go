package simulation

import (
	"sync"

	"elevator-sim/internal/elevator"
	"elevator-sim/internal/models"
)

type CarState struct {
	ID       int                  `json:"id"`
	Floor    int                  `json:"floor"`
	State    models.ElevatorState `json:"state"`
	Counter  int                  `json:"counter"`
	QueueLen int                  `json:"queueLen"`
}

type Snapshot struct {
	Tick      int        `json:"tick"`
	NumFloors int        `json:"numFloors"`
	Cars      []CarState `json:"cars"`
}

type ArrivalEvent struct {
	CarID int `json:"carId"`
	Floor int `json:"floor"`
	Tick  int `json:"tick"`
}

type Simulation struct {
	mu        sync.RWMutex
	Cars      []*elevator.Elevator
	NumFloors int
	Tick      int
}

func TicksToSeconds(curTicks int) int {
	return curTicks * 5
}

func NewSim(floors int, cars int) *Simulation {
	s := &Simulation{}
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
	if floors < 2 {
		floors = 2
	}
	if cars < 1 {
		cars = 1
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.NumFloors = floors
	s.Tick = 0
	s.Cars = s.makeCars(cars)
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
		if car.State == models.DoorsOpening && (prevFloor != car.CurFloor || prevState != models.DoorsOpening || prevCounter > 0) {
			arrivals = append(arrivals, ArrivalEvent{
				CarID: carID(s.Cars, car),
				Floor: car.CurFloor,
				Tick:  s.Tick + 1,
			})
		}
	}
	s.Tick += 1
	return arrivals
}

func (s *Simulation) update() {
	s.AdvanceTick()
}

func (s *Simulation) CallCar(newFloor int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if newFloor < 1 {
		return
	}
	if s.NumFloors > 0 && newFloor > s.NumFloors {
		return
	}

	if len(s.Cars) == 0 {
		return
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
		return
	}
	// Add the instruction to the best car
	bestCar.AddInstruction([]models.ElevatorInstruction{
		{
			NewState: models.DoorsOpening,
			Floor:    newFloor,
			Duration: 2,
		},
		{
			NewState: models.DoorsClosing,
			Floor:    newFloor,
			Duration: 2,
		},
		{
			NewState: models.Idle,
			Floor:    newFloor,
			Duration: 2,
		},
	})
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
		Tick:      s.Tick,
		NumFloors: s.NumFloors,
		Cars:      cars,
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
