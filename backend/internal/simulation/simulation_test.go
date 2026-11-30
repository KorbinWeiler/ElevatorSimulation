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
	if bestCar.Queue[0].NewState != models.MovingUp || bestCar.Queue[0].Floor != 5 {
		t.Fatalf("bestCar queue[0] = %+v, want arrival movement at floor 5", bestCar.Queue[0])
	}
	if bestCar.Queue[1].NewState != models.DoorsOpening || bestCar.Queue[1].Floor != 5 {
		t.Fatalf("bestCar queue[1] = %+v, want DoorsOpening at floor 5", bestCar.Queue[1])
	}
	destinationFloor := 0
	for _, instruction := range bestCar.Queue[4:] {
		if instruction.NewState == models.DoorsOpening {
			destinationFloor = instruction.Floor
			break
		}
	}
	if destinationFloor == 0 || destinationFloor == 5 {
		t.Fatalf("destination floor = %d, want a different floor from pickup 5", destinationFloor)
	}
	if bestCar.Queue[2].NewState != models.DoorsClosing || bestCar.Queue[2].Floor != 5 {
		t.Fatalf("bestCar queue[2] = %+v, want DoorsClosing at floor 5", bestCar.Queue[2])
	}
	if bestCar.Queue[3].NewState != models.Idle || bestCar.Queue[3].Floor != 5 {
		t.Fatalf("bestCar queue[3] = %+v, want Idle at floor 5", bestCar.Queue[3])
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
	if firstCar.Queue[3].NewState != models.MovingUp || firstCar.Queue[3].Floor != 6 {
		t.Fatalf("firstCar queue[3] = %+v, want MovingUp at floor 6", firstCar.Queue[3])
	}
	if firstCar.Queue[4].NewState != models.DoorsOpening || firstCar.Queue[4].Floor != 6 {
		t.Fatalf("firstCar queue[4] = %+v, want DoorsOpening at floor 6", firstCar.Queue[4])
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

func TestDailyTrafficCycleChangesEveryTenMinutes(t *testing.T) {
	s := &Simulation{TrafficMode: "daily", Tick: 0}
	if s.effectiveTrafficMode() != "up_peak" {
		t.Fatalf("tick 0 mode = %s, want up_peak", s.effectiveTrafficMode())
	}
	s.Tick = 120
	if s.effectiveTrafficMode() != "lunch" {
		t.Fatalf("tick 120 mode = %s, want lunch", s.effectiveTrafficMode())
	}
	s.Tick = 240
	if s.effectiveTrafficMode() != "down_peak" {
		t.Fatalf("tick 240 mode = %s, want down_peak", s.effectiveTrafficMode())
	}
}

func TestUpPeakPickupUsesLobby(t *testing.T) {
	s := &Simulation{
		TrafficMode: "up_peak",
		NumFloors:   8,
		Occupancy:   []int{1, 10, 10, 10, 10, 10, 10, 10},
	}
	excluded := make(map[int]bool)
	if floor := s.trafficPickupFloor(excluded); floor != 1 {
		t.Fatalf("up-peak pickup = %d, want lobby floor 1", floor)
	}
}

func TestDownPeakDestinationUsesLobby(t *testing.T) {
	s := &Simulation{
		TrafficMode: "down_peak",
		NumFloors:   8,
		Occupancy:   []int{10, 10, 10, 10, 10, 10, 10, 10},
	}
	if floor := s.trafficDestinationFloor(7); floor != 1 {
		t.Fatalf("down-peak destination = %d, want lobby floor 1", floor)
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

func TestRiderDestinationTravelsOneFloorAtATime(t *testing.T) {
	car := &elevator.Elevator{CurFloor: 2, State: models.Idle}
	s := &Simulation{
		Cars:      []*elevator.Elevator{car},
		NumFloors: 6,
		Occupancy: []int{1, 1, 0, 0, 0, 10},
	}

	s.addRiderTrip(car, 2)
	pickupEnd := -1
	for index, instruction := range car.Queue {
		if instruction.NewState == models.Idle && instruction.Floor == 2 {
			pickupEnd = index
			break
		}
	}
	if pickupEnd == -1 {
		t.Fatal("pickup instructions not found")
	}
	for floor := 3; floor <= 6; floor++ {
		instruction := car.Queue[pickupEnd+floor-2]
		if instruction.Floor != floor {
			t.Fatalf("destination queue floor = %d, want %d", instruction.Floor, floor)
		}
		if instruction.NewState != models.MovingUp {
			t.Fatalf("destination state at floor %d = %d, want MovingUp", floor, instruction.NewState)
		}
	}
}

func TestRiderTripDoesNotSpliceBackIntoExistingQueue(t *testing.T) {
	car := &elevator.Elevator{
		CurFloor: 5,
		State:    models.MovingUp,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 8, Duration: 2},
		},
	}
	s := &Simulation{
		Cars:      []*elevator.Elevator{car},
		NumFloors: 8,
		Occupancy: []int{10, 0, 0, 0, 1, 0, 0, 0},
	}

	s.addRiderTrip(car, 5)

	if car.Queue[0].Floor != 8 {
		t.Fatalf("existing queue floor = %d, want 8", car.Queue[0].Floor)
	}
	for index := 1; index < len(car.Queue); index++ {
		instruction := car.Queue[index]
		if instruction.NewState != models.MovingUp && instruction.NewState != models.MovingDown {
			continue
		}
		previous := car.Queue[index-1]
		if previous.NewState != models.MovingUp && previous.NewState != models.MovingDown {
			continue
		}
		if absInt(instruction.Floor-previous.Floor) != 1 {
			t.Fatalf("route jumps from floor %d to %d", previous.Floor, instruction.Floor)
		}
	}
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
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
