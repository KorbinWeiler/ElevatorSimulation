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

	elevator.AddInstruction(e, []models.ElevatorInstruction{instruction(3)})

	if len(e.Queue) != 1 {
		t.Fatalf("queue length = %d, want 1", len(e.Queue))
	}
	if e.Queue[0].Floor != 3 {
		t.Fatalf("queue floor = %d, want 3", e.Queue[0].Floor)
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

	elevator.AddInstruction(e, []models.ElevatorInstruction{open, close})

	if len(e.Queue) != 4 {
		t.Fatalf("queue length = %d, want 4", len(e.Queue))
	}
	if e.Queue[1].Floor != 5 || e.Queue[1] != open || e.Queue[2] != close {
		t.Fatalf("floor 5 instructions wrong order: %+v", e.Queue)
	}
}

func TestAddInstructionToNilElevator(t *testing.T) {
	elevator.AddInstruction(nil, []models.ElevatorInstruction{instruction(3)})
}

func TestAddInstructionAscendingAppendsIntermediateFloors(t *testing.T) {
	e := &elevator.Elevator{
		Queue: []models.ElevatorInstruction{
			instruction(1),
			instruction(3),
		},
	}

	elevator.AddInstruction(e, []models.ElevatorInstruction{instruction(6)})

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

	elevator.AddInstruction(e, []models.ElevatorInstruction{{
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

	elevator.AddInstruction(e, []models.ElevatorInstruction{replacement})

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

	elevator.AddInstruction(e, []models.ElevatorInstruction{replacement})

	if len(e.Queue) != 3 {
		t.Fatalf("queue length = %d, want 3", len(e.Queue))
	}
	if e.Queue[2] != replacement {
		t.Fatalf("queue[2] = %+v, want %+v", e.Queue[2], replacement)
	}
}
