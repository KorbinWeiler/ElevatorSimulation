package elevator

import (
	"elevator-sim/internal/algorithms"
	"elevator-sim/internal/models"
)

const movingInstructionDuration = 1

type Elevator struct {
	CurFloor        int
	State           models.ElevatorState
	Counter         int //Tracks the number of ticks until state change
	Queue           []models.ElevatorInstruction
	LastInstruction models.ElevatorInstruction
	RatedLoad       int
	CurrentLoad     int
	OverloadTicks   int
	LastError       string
	ErrorTicks      int
	OutOfOrder      bool
}

func (e *Elevator) AddInstruction(instructions []models.ElevatorInstruction) {
	if e == nil {
		return
	}

	if len(instructions) == 0 {
		return
	}

	if len(e.Queue) == 0 {
		targetFloor := instructions[0].Floor
		if targetFloor > e.CurFloor {
			for floor := e.CurFloor + 1; floor < targetFloor; floor++ {
				e.Queue = append(e.Queue, models.ElevatorInstruction{NewState: models.MovingUp, Floor: floor, Duration: movingInstructionDuration})
			}
		} else if targetFloor < e.CurFloor {
			for floor := e.CurFloor - 1; floor > targetFloor; floor-- {
				e.Queue = append(e.Queue, models.ElevatorInstruction{NewState: models.MovingDown, Floor: floor, Duration: movingInstructionDuration})
			}
		}
		e.Queue = append(e.Queue, instructions...)
		return
	}

	index := algorithms.BinarySearch(e.Queue, instructions[0].Floor)

	if index != -1 {
		if e.Queue[index].NewState != models.MovingDown && e.Queue[index].NewState != models.MovingUp {
			return
		}
		if index == 0 {
			e.Queue = append(instructions, e.Queue[1:]...)
		} else if index == len(e.Queue)-1 {
			e.Queue = append(e.Queue[:index], instructions...)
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
			intermediateFloors = append(intermediateFloors, models.ElevatorInstruction{NewState: models.MovingUp, Floor: i, Duration: movingInstructionDuration})
		}
	} else {
		for i := lastFloor - 1; i > instructions[0].Floor; i-- {
			intermediateFloors = append(intermediateFloors, models.ElevatorInstruction{NewState: models.MovingDown, Floor: i, Duration: movingInstructionDuration})
		}
	}
	e.Queue = append(e.Queue, intermediateFloors...)
	e.Queue = append(e.Queue, instructions...)
}

func (e *Elevator) UpdateElevator() {
	if e == nil {
		return
	}

	if len(e.Queue) == 0 {
		if e.Counter > 0 {
			e.Counter -= 1
		}
		return
	}

	e.Counter -= 1
	if e.Counter > 0 {
		return
	}

	next := e.Queue[0]
	e.CurFloor = next.Floor
	e.State = next.NewState
	e.Counter = next.Duration
	e.Queue = e.Queue[1:]
	e.LastInstruction = next
}

func (e *Elevator) GetWeight(newFloor int) int {
	if e == nil {
		return 0
	}

	// Distance between the elevators current position and the new requested floor
	weight := 0
	weight += algorithms.Abs(e.CurFloor - newFloor)

	// Checks if the elevator is stopped/stopping
	if e.Queue == nil || len(e.Queue) == 0 {
		return weight
	}

	// Check if the elevator is moving against the direction of the the new request
	isAscending := e.CurFloor <= e.Queue[len(e.Queue)-1].Floor
	if (isAscending && e.State == models.MovingDown) || (!isAscending && e.State == models.MovingUp) {
		weight += algorithms.Abs(e.CurFloor - e.Queue[len(e.Queue)-1].Floor)
		weight += algorithms.Abs(newFloor - e.Queue[len(e.Queue)-1].Floor)
	}

	lastFloor := 0
	for i := 0; i < len(e.Queue); i++ {
		instr := e.Queue[i]
		if instr.Floor == newFloor {
			break
		}
		if instr.Floor == lastFloor {
			weight += 1
			// Multiple instructions for a floor come in counts of 3
			// Since we have a match this is instruction 2, so if we skip the next one we should
			// Get a new floor
			i += 1
		}
		lastFloor = instr.Floor
	}
	return weight + 1 // Slightly penalize busy elevators (idle elevators return earlier)
}
