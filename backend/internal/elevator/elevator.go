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

func AddInstruction(elevator *Elevator, instructions []models.ElevatorInstruction) {
	if elevator == nil {
		return
	}

	if len(instructions) == 0 {
		return
	}

	if len(elevator.Queue) == 0 {
		elevator.Queue = append(elevator.Queue, instructions...)
		return
	}

	index := algorithms.BinarySearch(elevator.Queue, instructions[0].Floor)

	if index != -1{
		if elevator.Queue[index].NewState != models.MovingDown && elevator.Queue[index].NewState != models.MovingUp{
			return
		}
		if index == 0{
			elevator.Queue = append(instructions, elevator.Queue[:len(elevator.Queue) - 1]...)
		} else if index == len(elevator.Queue) - 1{
			elevator.Queue = append(elevator.Queue[1:], instructions...)
		} else {
			updated := append([]models.ElevatorInstruction{}, elevator.Queue[:index]...)
			updated = append(updated, instructions...)
			updated = append(updated, elevator.Queue[index+1:]...)
			elevator.Queue = updated
		}
		return
	}

	ascending := elevator.Queue[0].Floor <= elevator.Queue[len(elevator.Queue)-1].Floor
	lastFloor := elevator.Queue[len(elevator.Queue) - 1].Floor
	intermediateFloors := []models.ElevatorInstruction{}

	//remove magic number from instructions
	if ascending{
		for i := lastFloor + 1; i < instructions[0].Floor; i++{
			intermediateFloors = append(intermediateFloors, models.ElevatorInstruction{models.MovingUp, i, 2})
		}
	} else {
		for i := lastFloor - 1; i > instructions[0].Floor; i--{
			intermediateFloors = append(intermediateFloors, models.ElevatorInstruction{models.MovingDown, i, 2})
		}
	}
	elevator.Queue = append(elevator.Queue, intermediateFloors...)
	elevator.Queue = append(elevator.Queue, instructions...)
}

func updateElevator(elevator *Elevator) {
	if len(elevator.Queue) == 0 && elevator.Counter == 0{
		return
	}
	elevator.Counter -= 1
	if elevator.Counter == 0 {
		elevator.CurFloor = elevator.Queue[0].Floor
		elevator.Counter = elevator.Queue[0].Duration
		elevator.Queue = elevator.Queue[1:]
	}
}
