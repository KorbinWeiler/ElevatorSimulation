package main

import (
	"log"
	"time"

	"elevator-sim/internal/api"
	"elevator-sim/internal/simulation"
)

func main() {
	elevatorSim := simulation.NewSim(8, 3)
	server := api.NewServer(elevatorSim, 250 * time.Millisecond)

	if err := server.Start(":8080"); err != nil {
		log.Fatalf("server exited: %v", err)
	}
}
