package models

type ElevatorState int

const (
	Idle ElevatorState = iota
	DoorsOpening
	DoorsClosing
	MovingUp
	MovingDown
)