package models

//every instruction has a floor tied to it. when a new instruction is added, it will find the floor for the new
//instruction and replace it.
type ElevatorInstruction struct {
	NewState ElevatorState
	Floor    int
	Duration int
	TripID   int
	Phase    string
}
