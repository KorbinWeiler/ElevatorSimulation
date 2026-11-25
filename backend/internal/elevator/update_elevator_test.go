package elevator

import (
	"testing"

	"elevator-sim/internal/models"
)

func TestUpdateElevatorCounterRemainsAboveZero(t *testing.T) {
	e := &Elevator{
		CurFloor: 1,
		Counter:  3,
		Queue: []models.ElevatorInstruction{
			{Floor: 2, Duration: 5, NewState: models.MovingUp},
		},
	}

	e.UpdateElevator()

	if e.Counter != 2 {
		t.Fatalf("counter = %d, want 2", e.Counter)
	}
	if e.CurFloor != 1 {
		t.Fatalf("curFloor = %d, want 1", e.CurFloor)
	}
	if len(e.Queue) != 1 {
		t.Fatalf("queue length = %d, want 1", len(e.Queue))
	}
}

func TestUpdateElevatorWhenQueueIsEmpty(t *testing.T) {
	e := &Elevator{
		CurFloor: 4,
		Counter:  2,
		Queue:    []models.ElevatorInstruction{},
	}

	e.UpdateElevator()

	if e.Counter != 1 {
		t.Fatalf("counter = %d, want 1", e.Counter)
	}
	if e.CurFloor != 4 {
		t.Fatalf("curFloor = %d, want 4", e.CurFloor)
	}
	if len(e.Queue) != 0 {
		t.Fatalf("queue length = %d, want 0", len(e.Queue))
	}
}

func TestUpdateElevatorWhenQueueLengthIsOne(t *testing.T) {
	e := &Elevator{
		CurFloor: 1,
		Counter:  1,
		Queue: []models.ElevatorInstruction{
			{Floor: 3, Duration: 4, NewState: models.MovingUp},
		},
	}

	e.UpdateElevator()

	if e.CurFloor != 3 {
		t.Fatalf("curFloor = %d, want 3", e.CurFloor)
	}
	if e.Counter != 4 {
		t.Fatalf("counter = %d, want 4", e.Counter)
	}
	if len(e.Queue) != 0 {
		t.Fatalf("queue length = %d, want 0", len(e.Queue))
	}
}

func TestUpdateElevatorWhenQueueLengthIsTwo(t *testing.T) {
	e := &Elevator{
		CurFloor: 1,
		Counter:  1,
		Queue: []models.ElevatorInstruction{
			{Floor: 3, Duration: 4, NewState: models.MovingUp},
			{Floor: 5, Duration: 2, NewState: models.MovingUp},
		},
	}

	e.UpdateElevator()

	if e.CurFloor != 3 {
		t.Fatalf("curFloor = %d, want 3", e.CurFloor)
	}
	if e.Counter != 4 {
		t.Fatalf("counter = %d, want 4", e.Counter)
	}
	if len(e.Queue) != 1 {
		t.Fatalf("queue length = %d, want 1", len(e.Queue))
	}
	if e.Queue[0].Floor != 5 {
		t.Fatalf("queue[0].floor = %d, want 5", e.Queue[0].Floor)
	}
}
