package elevator

import (
	"elevator-sim/internal/algorithms"
	"elevator-sim/internal/models"
)

type Elevator struct {
	CurFloor int
	State    models.ElevatorState
	Counter  int //Tracks the number of ticks until state change
	Queue    []models.ElevatorInstruction
}

func (e *Elevator) AddInstruction(instructions []models.ElevatorInstruction) {
	if e == nil {
		return
	}

	if len(instructions) == 0 {
		return
	}

	if len(e.Queue) == 0 {
		e.Queue = append(e.Queue, instructions...)
		return
	}

	index := algorithms.BinarySearch(e.Queue, instructions[0].Floor)

	if index != -1 {
		if e.Queue[index].NewState != models.MovingDown && e.Queue[index].NewState != models.MovingUp {
			return
		}
		if index == 0 {
			e.Queue = append(instructions, e.Queue[:len(e.Queue)-1]...)
		} else if index == len(e.Queue)-1 {
			e.Queue = append(e.Queue[1:], instructions...)
		} else {
			updated := append([]models.ElevatorInstruction{}, e.Queue[:index]...)
			updated = append(updated, instructions...)
			updated = append(updated, e.Queue[index+1:]...)
			e.Queue = updated
		}
		return
	}

	ascending := e.Queue[0].Floor <= e.Queue[len(e.Queue)-1].Floor
	lastFloor := e.Queue[len(e.Queue)-1].Floor
	intermediateFloors := []models.ElevatorInstruction{}

	//remove magic number from instructions
	if ascending {
		for i := lastFloor + 1; i < instructions[0].Floor; i++ {
			intermediateFloors = append(intermediateFloors, models.ElevatorInstruction{models.MovingUp, i, 2})
		}
	} else {
		for i := lastFloor - 1; i > instructions[0].Floor; i-- {
			intermediateFloors = append(intermediateFloors, models.ElevatorInstruction{models.MovingDown, i, 2})
		}
	}
	e.Queue = append(e.Queue, intermediateFloors...)
	e.Queue = append(e.Queue, instructions...)
}

func (e *Elevator) UpdateElevator() {
	if e == nil {
		return
	}

	if len(e.Queue) == 0 && e.Counter == 0 {
		return
	}
	e.Counter -= 1
	if e.Counter == 0 {
		e.CurFloor = e.Queue[0].Floor
		e.Counter = e.Queue[0].Duration
		e.Queue = e.Queue[1:]
	}
}
