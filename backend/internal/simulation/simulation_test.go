package simulation

import (
	"testing"

	"elevator-sim/internal/elevator"
	"elevator-sim/internal/logger"
	"elevator-sim/internal/models"
)

func TestUpdateWhenCarsEmpty(t *testing.T) {
	s := &Simulation{
		Cars:      []*elevator.Elevator{},
		NumFloors: 10,
		Tick:      0,
	}

	s.update()

	if s.Tick != 1 {
		t.Fatalf("tick = %d, want 1", s.Tick)
	}
	if len(s.Cars) != 0 {
		t.Fatalf("cars length = %d, want 0", len(s.Cars))
	}
}

func TestUpdateOneCarWithQueueItems(t *testing.T) {
	car := &elevator.Elevator{
		CurFloor: 1,
		Counter:  1,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 3, Duration: 4},
		},
	}
	s := &Simulation{Cars: []*elevator.Elevator{car}}

	s.update()

	if s.Tick != 1 {
		t.Fatalf("tick = %d, want 1", s.Tick)
	}
	if car.CurFloor != 3 {
		t.Fatalf("car floor = %d, want 3", car.CurFloor)
	}
	if car.Counter != 4 {
		t.Fatalf("car counter = %d, want 4", car.Counter)
	}
	if len(car.Queue) != 0 {
		t.Fatalf("car queue length = %d, want 0", len(car.Queue))
	}
}

func TestUpdateTwoCarsWithQueueItems(t *testing.T) {
	carOne := &elevator.Elevator{
		CurFloor: 1,
		Counter:  1,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 2, Duration: 3},
		},
	}
	carTwo := &elevator.Elevator{
		CurFloor: 6,
		Counter:  1,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingDown, Floor: 5, Duration: 2},
		},
	}
	s := &Simulation{Cars: []*elevator.Elevator{carOne, carTwo}}

	s.update()

	if s.Tick != 1 {
		t.Fatalf("tick = %d, want 1", s.Tick)
	}
	if carOne.CurFloor != 2 || carOne.Counter != 3 || len(carOne.Queue) != 0 {
		t.Fatalf("carOne update mismatch: %+v", *carOne)
	}
	if carTwo.CurFloor != 5 || carTwo.Counter != 2 || len(carTwo.Queue) != 0 {
		t.Fatalf("carTwo update mismatch: %+v", *carTwo)
	}
}

func TestUpdateOneCarWithoutQueueItems(t *testing.T) {
	car := &elevator.Elevator{
		CurFloor: 4,
		Counter:  0,
		Queue:    []models.ElevatorInstruction{},
	}
	s := &Simulation{Cars: []*elevator.Elevator{car}}

	s.update()

	if s.Tick != 1 {
		t.Fatalf("tick = %d, want 1", s.Tick)
	}
	if car.CurFloor != 4 {
		t.Fatalf("car floor = %d, want 4", car.CurFloor)
	}
	if car.Counter != 0 {
		t.Fatalf("car counter = %d, want 0", car.Counter)
	}
	if len(car.Queue) != 0 {
		t.Fatalf("car queue length = %d, want 0", len(car.Queue))
	}
}

func TestUpdateTwoCarsWithoutQueueItems(t *testing.T) {
	carOne := &elevator.Elevator{CurFloor: 2, Counter: 0, Queue: []models.ElevatorInstruction{}}
	carTwo := &elevator.Elevator{CurFloor: 8, Counter: 0, Queue: []models.ElevatorInstruction{}}
	s := &Simulation{Cars: []*elevator.Elevator{carOne, carTwo}}

	s.update()

	if s.Tick != 1 {
		t.Fatalf("tick = %d, want 1", s.Tick)
	}
	if carOne.CurFloor != 2 || carOne.Counter != 0 || len(carOne.Queue) != 0 {
		t.Fatalf("carOne update mismatch: %+v", *carOne)
	}
	if carTwo.CurFloor != 8 || carTwo.Counter != 0 || len(carTwo.Queue) != 0 {
		t.Fatalf("carTwo update mismatch: %+v", *carTwo)
	}
}

func TestUpdateTwoCarsMixedQueueItems(t *testing.T) {
	carWithQueue := &elevator.Elevator{
		CurFloor: 3,
		Counter:  1,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 6, Duration: 2},
		},
	}
	carWithoutQueue := &elevator.Elevator{
		CurFloor: 9,
		Counter:  0,
		Queue:    []models.ElevatorInstruction{},
	}
	s := &Simulation{Cars: []*elevator.Elevator{carWithQueue, carWithoutQueue}}

	s.update()

	if s.Tick != 1 {
		t.Fatalf("tick = %d, want 1", s.Tick)
	}
	if carWithQueue.CurFloor != 6 || carWithQueue.Counter != 2 || len(carWithQueue.Queue) != 0 {
		t.Fatalf("carWithQueue update mismatch: %+v", *carWithQueue)
	}
	if carWithoutQueue.CurFloor != 9 || carWithoutQueue.Counter != 0 || len(carWithoutQueue.Queue) != 0 {
		t.Fatalf("carWithoutQueue update mismatch: %+v", *carWithoutQueue)
	}
}

func TestCallCarWithNoCars(t *testing.T) {
	s := &Simulation{Cars: []*elevator.Elevator{}}

	s.CallCar(5)

	if len(s.Cars) != 0 {
		t.Fatalf("cars length = %d, want 0", len(s.Cars))
	}
}

func TestCallCarAddsDoorInstructionsToBestCar(t *testing.T) {
	bestCar := &elevator.Elevator{CurFloor: 4, State: models.Idle}
	otherCar := &elevator.Elevator{CurFloor: 9, State: models.Idle}
	s := &Simulation{Cars: []*elevator.Elevator{bestCar, otherCar}, NumFloors: 10}

	s.CallCar(5)

	if len(bestCar.Queue) < 6 {
		t.Fatalf("bestCar queue length = %d, want pickup and destination instructions", len(bestCar.Queue))
	}
	if bestCar.Queue[0].NewState != models.DoorsOpening || bestCar.Queue[0].Floor != 5 {
		t.Fatalf("bestCar queue[0] = %+v, want DoorsOpening at floor 5", bestCar.Queue[0])
	}
	destinationFloor := 0
	for _, instruction := range bestCar.Queue[3:] {
		if instruction.NewState == models.DoorsOpening {
			destinationFloor = instruction.Floor
			break
		}
	}
	if destinationFloor == 0 || destinationFloor == 5 {
		t.Fatalf("destination floor = %d, want a different floor from pickup 5", destinationFloor)
	}
	if bestCar.Queue[1].NewState != models.DoorsClosing || bestCar.Queue[1].Floor != 5 {
		t.Fatalf("bestCar queue[1] = %+v, want DoorsClosing at floor 5", bestCar.Queue[1])
	}
	if bestCar.Queue[2].NewState != models.Idle || bestCar.Queue[2].Floor != 5 {
		t.Fatalf("bestCar queue[2] = %+v, want Idle at floor 5", bestCar.Queue[2])
	}
	if len(otherCar.Queue) != 0 {
		t.Fatalf("otherCar queue length = %d, want 0", len(otherCar.Queue))
	}
}

func TestCallCarTieChoosesFirstCar(t *testing.T) {
	firstCar := &elevator.Elevator{CurFloor: 2, State: models.Idle}
	secondCar := &elevator.Elevator{CurFloor: 2, State: models.Idle}
	s := &Simulation{Cars: []*elevator.Elevator{firstCar, secondCar}, NumFloors: 10}

	s.CallCar(6)

	if len(firstCar.Queue) < 7 {
		t.Fatalf("firstCar queue length = %d, want pickup plus destination", len(firstCar.Queue))
	}
	if firstCar.Queue[0].NewState != models.MovingUp || firstCar.Queue[0].Floor != 3 {
		t.Fatalf("firstCar queue[0] = %+v, want MovingUp at floor 3", firstCar.Queue[0])
	}
	if firstCar.Queue[1].NewState != models.MovingUp || firstCar.Queue[1].Floor != 4 {
		t.Fatalf("firstCar queue[1] = %+v, want MovingUp at floor 4", firstCar.Queue[1])
	}
	if firstCar.Queue[2].NewState != models.MovingUp || firstCar.Queue[2].Floor != 5 {
		t.Fatalf("firstCar queue[2] = %+v, want MovingUp at floor 5", firstCar.Queue[2])
	}
	if firstCar.Queue[3].NewState != models.DoorsOpening || firstCar.Queue[3].Floor != 6 {
		t.Fatalf("firstCar queue[3] = %+v, want DoorsOpening at floor 6", firstCar.Queue[3])
	}
	if len(secondCar.Queue) != 0 {
		t.Fatalf("secondCar queue length = %d, want 0", len(secondCar.Queue))
	}
}

func TestCallCarRejectedInAutoMode(t *testing.T) {
	car := &elevator.Elevator{CurFloor: 1, State: models.Idle}
	s := &Simulation{Cars: []*elevator.Elevator{car}, NumFloors: 8, AutoMode: true}

	if s.CallCar(5) {
		t.Fatal("CallCar returned true while auto mode is enabled")
	}
	if len(car.Queue) != 0 {
		t.Fatalf("car queue length = %d, want 0", len(car.Queue))
	}
}

func TestWeightedFloorSkipsUnoccupiedFloors(t *testing.T) {
	s := &Simulation{NumFloors: 4, Occupancy: []int{0, 0, 0, 12}}

	for index := 0; index < 20; index++ {
		if floor := s.weightedFloor(nil); floor != 4 {
			t.Fatalf("weighted floor = %d, want only occupied floor 4", floor)
		}
	}
}

func TestGenerateAutoCallsAtFiveTickIntervals(t *testing.T) {
	s := &Simulation{
		Cars:         []*elevator.Elevator{{CurFloor: 1, State: models.Idle}},
		NumFloors:    8,
		Tick:         5,
		AutoMode:     true,
		MinAutoCalls: 2,
		MaxAutoCalls: 2,
		Logger:       &logger.Logger{},
	}

	calls := s.GenerateAutoCalls()
	if len(calls) != 2 {
		t.Fatalf("generated calls = %d, want 2", len(calls))
	}
}
