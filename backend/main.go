package main

import (
	"log"
	"time"

	"elevator-sim/internal/api"
	"elevator-sim/internal/simulation"
)

func main() {
	elevatorSim := simulation.NewSim(8, 3)
	server := api.NewServer(elevatorSim, time.Second)

	if err := server.Start(":8080"); err != nil {
		log.Fatalf("server exited: %v", err)
	}
}
