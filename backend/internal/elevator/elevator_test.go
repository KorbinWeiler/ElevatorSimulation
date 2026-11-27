package elevator_test

import (
	"testing"

	"elevator-sim/internal/elevator"
	"elevator-sim/internal/models"
)

func instruction(floor int) models.ElevatorInstruction {
	return models.ElevatorInstruction{
		NewState: models.MovingUp,
		Floor:    floor,
		Duration: 2,
	}
}

func TestAddInstructionToEmptyQueue(t *testing.T) {
	e := &elevator.Elevator{}

	e.AddInstruction([]models.ElevatorInstruction{instruction(3)})

	if len(e.Queue) != 3 {
		t.Fatalf("queue length = %d, want 3", len(e.Queue))
	}
	if e.Queue[0].Floor != 1 || e.Queue[1].Floor != 2 || e.Queue[2].Floor != 3 {
		t.Fatalf("queue floors = [%d, %d, %d], want [1, 2, 3]", e.Queue[0].Floor, e.Queue[1].Floor, e.Queue[2].Floor)
	}
	if e.Queue[0].NewState != models.MovingUp || e.Queue[1].NewState != models.MovingUp {
		t.Fatalf("expected intermediate instructions to be MovingUp, got %+v", e.Queue)
	}
}

func TestAddInstructionAppendsSameFloorStates(t *testing.T) {
	e := &elevator.Elevator{
		Queue: []models.ElevatorInstruction{
			instruction(1),
			instruction(5),
			instruction(7),
		},
	}
	open := models.ElevatorInstruction{NewState: models.DoorsOpening, Floor: 5, Duration: 2}
	close := models.ElevatorInstruction{NewState: models.DoorsClosing, Floor: 5, Duration: 2}

	e.AddInstruction([]models.ElevatorInstruction{open, close})

	if len(e.Queue) != 4 {
		t.Fatalf("queue length = %d, want 4", len(e.Queue))
	}
	if e.Queue[1].Floor != 5 || e.Queue[1] != open || e.Queue[2] != close {
		t.Fatalf("floor 5 instructions wrong order: %+v", e.Queue)
	}
}

func TestAddInstructionToNilElevator(t *testing.T) {
	var e *elevator.Elevator
	e.AddInstruction([]models.ElevatorInstruction{instruction(3)})
}

func TestAddInstructionAscendingAppendsIntermediateFloors(t *testing.T) {
	e := &elevator.Elevator{
		Queue: []models.ElevatorInstruction{
			instruction(1),
			instruction(3),
		},
	}

	e.AddInstruction([]models.ElevatorInstruction{instruction(6)})

	want := []int{1, 3, 4, 5, 6}
	if len(e.Queue) != len(want) {
		t.Fatalf("queue length = %d, want %d", len(e.Queue), len(want))
	}
	for i := range want {
		if e.Queue[i].Floor != want[i] {
			t.Fatalf("queue floors = %+v, want %v", e.Queue, want)
		}
	}
	if e.Queue[2].NewState != models.MovingUp || e.Queue[3].NewState != models.MovingUp {
		t.Fatalf("intermediate floors should be MovingUp, got %+v", e.Queue)
	}
}

func TestAddInstructionDescendingAppendsIntermediateFloors(t *testing.T) {
	e := &elevator.Elevator{
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingDown, Floor: 7, Duration: 2},
			{NewState: models.MovingDown, Floor: 5, Duration: 2},
		},
	}

	e.AddInstruction([]models.ElevatorInstruction{{
		NewState: models.MovingDown,
		Floor:    2,
		Duration: 2,
	}})

	want := []int{7, 5, 4, 3, 2}
	if len(e.Queue) != len(want) {
		t.Fatalf("queue length = %d, want %d", len(e.Queue), len(want))
	}
	for i := range want {
		if e.Queue[i].Floor != want[i] {
			t.Fatalf("queue floors = %+v, want %v", e.Queue, want)
		}
	}
	if e.Queue[2].NewState != models.MovingDown || e.Queue[3].NewState != models.MovingDown {
		t.Fatalf("intermediate floors should be MovingDown, got %+v", e.Queue)
	}
}

func TestAddInstructionReplacesHeadPositionWhenIndexIsZero(t *testing.T) {
	e := &elevator.Elevator{
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 1, Duration: 2},
			{NewState: models.MovingUp, Floor: 3, Duration: 2},
			{NewState: models.MovingUp, Floor: 5, Duration: 2},
		},
	}
	replacement := models.ElevatorInstruction{
		NewState: models.DoorsOpening,
		Floor:    1,
		Duration: 1,
	}

	e.AddInstruction([]models.ElevatorInstruction{replacement})

	if len(e.Queue) != 3 {
		t.Fatalf("queue length = %d, want 3", len(e.Queue))
	}
	if e.Queue[0] != replacement {
		t.Fatalf("queue[0] = %+v, want %+v", e.Queue[0], replacement)
	}
}

func TestAddInstructionReplacesTailPositionWhenIndexIsLast(t *testing.T) {
	e := &elevator.Elevator{
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 1, Duration: 2},
			{NewState: models.MovingUp, Floor: 3, Duration: 2},
			{NewState: models.MovingUp, Floor: 5, Duration: 2},
		},
	}
	replacement := models.ElevatorInstruction{
		NewState: models.DoorsClosing,
		Floor:    5,
		Duration: 1,
	}

	e.AddInstruction([]models.ElevatorInstruction{replacement})

	if len(e.Queue) != 3 {
		t.Fatalf("queue length = %d, want 3", len(e.Queue))
	}
	if e.Queue[2] != replacement {
		t.Fatalf("queue[2] = %+v, want %+v", e.Queue[2], replacement)
	}
}

func TestGetWeightStationary(t *testing.T) {
	e := &elevator.Elevator{
		CurFloor: 3,
		State:    models.Idle,
	}

	if got := e.GetWeight(7); got != 4 {
		t.Fatalf("GetWeight(7) = %d, want 4", got)
	}
}

func TestGetWeightMovingInRequestDirection(t *testing.T) {
	e := &elevator.Elevator{
		CurFloor: 2,
		State:    models.MovingUp,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 3, Duration: 2},
			{NewState: models.MovingUp, Floor: 4, Duration: 2},
			{NewState: models.DoorsOpening, Floor: 5, Duration: 2},
			{NewState: models.DoorsClosing, Floor: 5, Duration: 2},
			{NewState: models.MovingUp, Floor: 5, Duration: 2},
		},
	}

	if got := e.GetWeight(4); got != 3 {
		t.Fatalf("GetWeight(4) = %d, want 3", got)
	}
}

func TestGetWeightMovingOppositeDirection(t *testing.T) {
	e := &elevator.Elevator{
		CurFloor: 4,
		State:    models.MovingUp,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 5, Duration: 2},
			{NewState: models.MovingUp, Floor: 6, Duration: 2},
			{NewState: models.DoorsOpening, Floor: 6, Duration: 2},
			{NewState: models.DoorsClosing, Floor: 6, Duration: 2},
		},
	}

	if got := e.GetWeight(1); got != 5 {
		t.Fatalf("GetWeight(1) = %d, want 5", got)
	}
}

func TestGetWeightMovingWithStopBeforeRequestedFloor(t *testing.T) {
	e := &elevator.Elevator{
		CurFloor: 2,
		State:    models.MovingUp,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 2, Duration: 2},
			{NewState: models.MovingUp, Floor: 3, Duration: 2},
			{NewState: models.DoorsOpening, Floor: 3, Duration: 2},
			{NewState: models.DoorsClosing, Floor: 3, Duration: 2},
			{NewState: models.MovingUp, Floor: 4, Duration: 2},
			{NewState: models.MovingUp, Floor: 5, Duration: 2},
			{NewState: models.DoorsOpening, Floor: 5, Duration: 2},
			{NewState: models.DoorsClosing, Floor: 5, Duration: 2},
		},
	}

	if got := e.GetWeight(4); got != 4 {
		t.Fatalf("GetWeight(4) = %d, want 4", got)
	}
}
