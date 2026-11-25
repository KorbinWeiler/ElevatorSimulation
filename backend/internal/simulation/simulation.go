package simulation

import (
	"elevator-sim/internal/elevator"
	"elevator-sim/internal/models"
)

type Simulation struct {
	Cars      []*elevator.Elevator
	NumFloors int
	Tick      int
}

func TicksToSeconds(CurTicks int) int {
	return CurTicks * 5
}

func (s *Simulation) update() {
	for _, car := range s.Cars {
		if car == nil {
			continue
		}
		car.UpdateElevator()
	}
	s.Tick += 1
}

func (s *Simulation) CallCar(newFloor int) {
	if len(s.Cars) == 0 {
		return
	}

	bestCar := s.Cars[0]
	bestWeight := bestCar.GetWeight(newFloor)
	for _, car := range s.Cars[1:] {
		weight := car.GetWeight(newFloor)
		if weight < bestWeight {
			bestCar = car
			bestWeight = weight
		}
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
