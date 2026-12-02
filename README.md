# ElevatorSimulation

## Backend API

Run the backend from [backend/main.go](backend/main.go). It starts an HTTP server on `:8080`.

- `POST /api/config` updates simulation layout.
  - JSON body: `{ "numFloors": 8, "numCars": 3 }`
- `POST /api/call` enqueues a floor call.
  - JSON body: `{ "floor": 6, "direction": "up" }`
- `POST /api/emergency` manually controls emergency modes.
  - Fire recall: `{ "mode": "fire_recall", "fireRecallFloor": 1 }`
  - Power failure: `{ "mode": "power_failure" }`
  - Clear active mode: `{ "mode": "none" }`
  - In fire recall mode, normal hall calls are blocked and the simulator reserves designated fire-service-access car assignments for firefighter-priority dispatch logic.
  - In power failure mode, cars transfer in sequence to the designated landing (`fireRecallFloor`), non-standby cars stay parked with doors open, and one designated fire-service-access car remains operable on standby power.
- `POST /api/firefighter-call` queues a firefighter-priority dispatch request to a designated car while fire recall or power failure mode is active.
  - JSON body: `{ "floor": 9 }`
- `GET /api/log` returns the backend event log, including each event's simulation tick and `simulationTime` formatted as `HH:MM:SS`.
- Events are also appended as JSON Lines to `elevator-events.jsonl` in the backend working directory.
- `GET /api/metrics` returns aggregate and per-car monitoring metrics.
- `POST /api/compare` runs a configuration comparison until each scenario reaches a completed-trip target.
  - JSON body: `{ "completedTripsTarget": 30, "scenarios": [{ "name": "A", "numFloors": 8, "numCars": 3, "zones": [...], "occupancy": [...] }, { "name": "B", ... }] }`
- Metric averages and history reset when the simulation layout/configuration changes.
- `GET /ws` opens a WebSocket stream for live simulation events.
  - `snapshot`: full state when connecting
  - `tick`: emitted each simulation tick with car states
  - `car_arrived`: emitted when a car reaches a requested floor and opens doors
  - `operation_error`: emitted when door obstruction or overload safety logic triggers
- Car state snapshots now include `activeAssignments`, `currentLoad`, `ratedLoad`, and `overloaded` safety fields.

The Vite frontend is configured to proxy `/api` to `http://localhost:8080` in dev mode.  
For WebSocket in dev, the frontend connects directly to `ws://localhost:8080/ws`.