package simulation

import (
	"elevator-sim/internal/elevator"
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
