# ElevatorSimulation

## Running the project

### Prerequisites

- Go (for the backend)
- Node.js + npm (for the frontend)

### 1) Run the backend

From [backend/](backend):

```powershell
cd backend
go run .
```

The backend listens on `http://localhost:8080`.

### 2) Run the frontend (dev mode)

From [frontend/simulation/](frontend/simulation):

```powershell
cd frontend/simulation
npm install
npm run dev
```

Open the Vite URL shown in the terminal (typically `http://localhost:5173`).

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

## Prompt Examples

- "i think the current issue is related to riders destination. im assuming that when an elevator is going up, a rider can select a destination that is going down. this will inflate the ride times becuase the elevator will inevitably be going in a direction that will cause another event to be delayed. update elevator calls to be directional. that way a user that wants to go up can get an elevator that is going in that direction and vice versa."
- "jumps still occur. check for occurances where a later calls destination is added. the append might be forgetting to add the intermediate floors"
- "Implement energy usage calculations for each car. This should not be a visible metric on the frontend. Use the ISO 25745 standard for assumed values needed to perform the calculations. The average weight per person should be configurable in building setup along with number of floors and cars. Energy usage should be tracked day by day, not lifetime of the simulation. on the frontend add a "generate report" button. The report should contain all metrics currently gathered (avg wait, avg travel, throughput, etc...) along with the energy used, energy cost, and energy usage per car. This report should be displayed to the user on the frontend as well as saved to a text file name "elevator-report-[timestamp].txt". For energy cost use $0.14/kwh up to 30kwh and then add a 30% overage charge over 30kwh. ask any clarifying questions."