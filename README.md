# ElevatorSimulation

## Backend API

Run the backend from [backend/main.go](C:/Users/korbi/Desktop/Code/ElevatorSimulation/backend/main.go). It starts an HTTP server on `:8080`.

- `POST /api/config` updates simulation layout.
  - JSON body: `{ "numFloors": 8, "numCars": 3 }`
- `GET /ws` opens a WebSocket stream for live simulation events.
  - `snapshot`: full state when connecting
  - `tick`: emitted each simulation tick with car states
  - `car_arrived`: emitted when a car reaches a requested floor and opens doors