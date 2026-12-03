# Simulator Assumptions

This is an educational elevator-operation simulator. It is intended to demonstrate dispatch, emergency, and basic safety behavior; it is not an engineering sizing tool or code-compliance certification.

## Default Configuration

| Setting | Default | Rationale |
|---|---|---|
| Floors | 8 | Provides enough floors to demonstrate peak-direction, zoning, recall, and inter-floor movement without making the visualization crowded. |
| Elevators | 3 | Demonstrates dispatch competition and sequential emergency transfer while remaining easy for stakeholders to follow. |
| Start floor | 1 | Floor 1 is the conventional lobby/primary exit level used as the default recall and destination baseline. |
| Default zones | All floors in one zone | Keeps the initial configuration simple and avoids implying a zone plan that has not been specified. |
| Default occupancy weight | 10 people per floor | Supplies a neutral, equal weight for occupancy-based floor selection rather than asserting a building-specific population. |
| Car rated load | 12 passengers | Provides a small, stable overload threshold for demonstrations; it is not a manufacturer or code-rated capacity. |
| Car starting load | 0 | Starts every simulation in a known, unoccupied state so traffic effects are attributable to generated calls. |
| Simulation speed | 1x | Uses a one-second backend tick at normal speed, balancing visible movement with real-time demonstration. |
| Auto-call mode | Enabled | Shows traffic behavior immediately after startup and allows the differences between traffic models to remain visible. |
| Traffic mode | Random | Avoids directional bias when no stakeholder-selected peak or lunch scenario is active. |
| Fire recall floor | 1 | Uses the conventional lobby/exit level while allowing the UI to set a valid alternate floor in the configured building. |
| High-rise height approximation | 10 ft per floor, threshold 120 ft | Uses a fixed, visible approximation because the simulator does not collect measured building elevations. It is not a final IBC height determination. |
| Average person weight | 75 kg | Provides a configurable, repeatable ISO 25745-based passenger-load input; it is a modeling default, not a local demographic measurement. |

The UI accepts 2 or more floors and 1 to 8 cars. A building is estimated to be high-rise when `(floors - 1) * 10 ft > 120 ft`. The floor-count approximation makes the distinction selectable and testable in a demo; it does not replace an architectural elevation calculation.

## Movement and Timing

- Floors are discrete; the simulator does not model physical distances or acceleration. **Rationale:** visualizing state transitions and call dispatch is the supported purpose; continuous kinematics would require ride, motor, and building data that the project does not collect.
- Route movements use 2-tick intermediate-floor instructions. **Rationale:** 2 ticks provide an observable move between adjacent floors and keep test durations predictable.
- Pickup doors open for 2 ticks. **Rationale:** a short fixed boarding interval makes it possible to distinguish pickup phases from drop-off phases.
- Drop-off doors open for 4 ticks. **Rationale:** a longer passenger-alighting interval creates a visibly distinct destination stop.
- Door closing and idle instructions commonly use 2 ticks. **Rationale:** fixed close/idle intervals simplify queue progression while preserving state transitions.
- Wall-clock tick output reports 5 simulated seconds per tick through `TicksToSeconds`. **Rationale:** this conversion makes event logs and metrics easier to read without claiming real-time kinematic accuracy.
- `1x` speed is the backend's base one-second ticker. UI speed changes from 0.25x to 5x adjust the ticker frequency. **Rationale:** the range lets stakeholders slow the demo for inspection or accelerate it for throughput comparisons.
- The UI displays simulated seconds per real second as `5 x speed`, because each tick represents 5 simulated seconds. **Rationale:** this explicitly explains the difference between ticker rate and simulation-time advancement so stakeholders can interpret duration and metrics correctly.

## Traffic Models

The backend may generate an auto-call burst on the configured cadence:

| Mode | Calls per burst | Cadence | Rationale |
|---|---:|---:|---|
| Low | 1 | Every 8 ticks | Represents sparse demand and creates a clearly lower-volume comparison. |
| Random | 3 | Every 5 ticks | Provides a neutral moderate baseline with varied floors and directions. |
| Lunch | 4 | Every 3 ticks | Creates visible bidirectional midday activity with more volume than random traffic. |
| Up peak | 5 | Every 2 ticks | Creates a fast, concentrated lobby-arrival surge, making upward traffic obvious. |
| Down peak | 5 | Every 2 ticks | Creates a fast, concentrated upper-floor-to-lobby flow, making downward traffic obvious. |

Daily mode cycles through:
1. Up peak
2. Low
3. Lunch
4. Low
5. Down peak
6. Low

Each daily phase is 120 ticks. **Rationale:** 120 ticks creates a repeatable phase long enough to observe, while six phases keep a demo cycle short.

- Up peak favors lobby-floor pickups and upward trips. **Rationale:** it distinguishes arrival activity from normal random demand.
- Down peak favors upper-floor pickups and lobby destinations. **Rationale:** it distinguishes departure activity and creates a recognizable downward pattern.
- Lunch uses mid-rise/inter-floor routing patterns. **Rationale:** it demonstrates two-way movement rather than a lobby-only peak.
- Random uses occupancy-weighted floor selection. **Rationale:** occupancy weights show one input affects demand while still preserving variability.
- Low demand uses sparse random calls. **Rationale:** it provides a contrast with generated peak surges.

The UI snapshot exposes the effective mode, call interval, burst size, and a short description. **Rationale:** visible status makes the generated pattern understandable instead of requiring stakeholders to infer it from car movement.

- Calls grouped onto the same elevator pickup keep a separate request/assignment tick for each call, while sharing the pickup arrival tick. **Rationale:** this prevents a later grouped passenger's wait-time metric from inheriting the wait started by an earlier call.
- Dispatch prioritizes eligible cars by active assignment count, then directional reachability and pickup distance. **Rationale:** this balances calls across cars while favoring a nearby car rather than an elevator with an extra wait queue.
- Auto-call generation stops when total active work—waiting calls plus pending trips—reaches 12, regardless of car count. **Rationale:** a fixed active-work cap prevents increasing car count from permitting a larger backlog and keeps demand generation comparable across scenarios.

## Emergency Behavior

### Fire Recall

- Normal hall calls are rejected while fire recall is active. **Rationale:** preventing ordinary calls demonstrates the override behavior of emergency recall.
- Cars are cleared and routed to the selected recall floor. **Rationale:** clearing existing service calls makes recall state unambiguous in both logs and the UI.
- The selected recall floor must be within the configured floor range. **Rationale:** this validation prevents impossible route targets.
- Cars open their doors at the recall floor. **Rationale:** open doors provide a visible end state for recall completion.
- The current implementation does not model alternate recall floors, smoke detectors, or alarm-floor selection. **Rationale:** those inputs and physical systems are outside the current data model and would create unsupported compliance claims.

### Firefighter Dispatch

- A UI/API firefighter call is accepted only during fire recall or emergency power mode. **Rationale:** these are the modes in which emergency priority dispatch is explicitly demonstrated.
- A designated fire-service-access elevator (FSAE) car receives the firefighter route. **Rationale:** reservation of one or more designated cars makes FSAE routing visible and testable.
- During fire recall, a designated car can execute its firefighter queue instead of continuing recall movement. **Rationale:** this demonstrates that firefighter priority supersedes ordinary recall queue execution.
- Eligibility also excludes out-of-order and overloaded cars. **Rationale:** unavailable or unsafe cars must not receive a dispatch in the demo.

### Emergency Power

- Cars transfer and return to the configured fire recall floor in sequence. **Rationale:** sequential recall makes the limited-capacity behavior easy to observe and test.
- Non-standby cars park with doors open. **Rationale:** this gives every recalled car a stable, visible safe-state demonstration.
- One eligible designated FSAE car is preferred as the operable standby car. **Rationale:** prioritizes the concept of emergency power remaining available to a designated FSAE car.
- If no eligible FSAE is available, the implementation selects one other eligible car. **Rationale:** the fallback keeps the power-loss state usable while avoiding selection of an out-of-order or overloaded car.
- The model does not calculate generator capacity, electrical load, transfer equipment, battery duration, or code-required wiring protection. **Rationale:** none of this electrical or equipment data is collected, so modeling it would be speculative.

## FSAE and High-Rise Logic

- The model maintains a set of designated FSAE car IDs. **Rationale:** an explicit designation makes which car can receive priority dispatch easy to inspect.
- For high-rise configurations, removing all FSAE designations is rejected. **Rationale:** it demonstrates that the configured high-rise scenario requires at least one designated candidate and prevents an invalid UI state.
- Configuration and emergency activation record compliance events for audit/display purposes. **Rationale:** event logging gives stakeholders traceable evidence of activation and designation decisions.
- These events are operational indicators, not proof of physical IBC 403.6.1 or IBC 3007 compliance. **Rationale:** the software cannot verify fielded equipment, construction, or authority-approved design.

## Safety Behavior

- A car at or above its rated load is considered full, and standard boarding stops or reassigns load. **Rationale:** a simple passenger-count limit demonstrates capacity handling without pretending to measure weight.
- Exceeding rated load marks the car overloaded. **Rationale:** an overload indicator provides a clear safety state for UI and dispatch testing.
- Overload and door-obstruction triggers can be queued for the next applicable car. **Rationale:** scripted triggers allow repeatable safety demonstrations.
- Out-of-order cars stop and begin evacuation behavior for queued passengers. **Rationale:** unavailable cars need to follow a deterministic state transition instead of silently stopping in an unspecified state.
- Emergency modes clear waiting calls and pending trips before recall or power-failure behavior begins. **Rationale:** emergency precedence must be unambiguous and must not leave normal service requests as active assignments.

The model does not simulate passenger weights or individual passenger decisions, physical interlocks, braking, ropes, governors, smoke spread, seismic operation, hoistway construction, lobbies, or emergency communications. **Rationale:** these are physical or human factors that require additional inputs and domain-specific models, and excluding them keeps the assumptions document within observable code behavior.

## Energy Calculation

- A 24-hour simulation day is 17,280 ticks because each tick represents 5 seconds. **Rationale:** this creates a deterministic daily reset independent of wall-clock processing speed.
- Energy is calculated per car and reported for the current day and all simulated days. **Rationale:** day-by-day tracking avoids presenting lifetime energy as a 24-hour demand.
- ISO 25745 modeling assumptions include 3 m between floors, 1,200 kg car tare mass, 75 kg default average person weight, 78% motor efficiency, and 35% regenerative efficiency for downward travel. **Rationale:** these standardized-class estimation inputs provide a transparent approximation where no project-specific elevator data is configured.
- Base standby load is 0.35 kW and door operation adds 0.10 kW while the car is opening or closing. **Rationale:** these fixed operating loads keep idle, door, and movement energy distinguishable in a software model.
- Vertical movement energy is based on potential energy: `(tare mass + occupied passenger mass) x 9.81 x floor distance / efficiency`. **Rationale:** this is a physically grounded estimate suitable for relative per-car comparison.
- Energy cost is $0.14/kWh for total daily usage up to 60 kWh. Above 60 kWh, the modeled daily rate is $0.182/kWh, the $0.14 rate plus 30%, applied to the usage according to the selected tariff interpretation. **Rationale:** 60 kWh is roughly the daily average for assume 20000 kWh yearly usage. $0.14 is roughly the U.S. national average commercial energy cost.
- Energy does not appear in the live frontend metrics. **Rationale:** it is report-focused information rather than a continuously visible elevator operating metric.

## Code-Reference Scope

The source contains operational references to:

- IBC 403.6.1.
- IBC 3003.
- IBC 3007. 
- ASME A17.1 2.27.2.
- ISO 25745

These references describe selected modeled behaviors only. The simulator does not certify compliance. **Rationale:** it has no measured building, equipment, electrical, or construction inputs with which to perform a code determination. Local code editions and amendments require review by a licensed professional and the authority having jurisdiction. **Rationale:** adopted requirements and project conditions control actual compliance beyond the defaults in this simulator.
