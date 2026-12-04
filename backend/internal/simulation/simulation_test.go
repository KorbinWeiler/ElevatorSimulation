package simulation

import (
	"path/filepath"
	"testing"

	"elevator-sim/internal/elevator"
	"elevator-sim/internal/logger"
	"elevator-sim/internal/models"
)

func TestCompletedTripMetrics(t *testing.T) {
	metricsPath := filepath.Join(t.TempDir(), "metrics.jsonl")
	s := NewSimWithMetrics(8, 1, metricsPath)
	s.ConfigureAutoMode(false, 0, 0)
	s.ConfigureTrafficMode("down_peak")

	s.CallCar(2)
	for i := 0; i < 40; i++ {
		s.AdvanceTick()
	}

	snapshot := s.Snapshot()
	metrics := snapshot.Metrics.Aggregate
	if metrics.CompletedTrips != 1 {
		t.Fatalf("completed trips = %d, want 1 (tick=%d pending=%d)", metrics.CompletedTrips, s.Tick, len(s.pendingTrips))
	}
	if metrics.AverageWaitSeconds <= 0 {
		t.Fatalf("average wait = %v, want > 0", metrics.AverageWaitSeconds)
	}
	if metrics.AverageTravelSeconds <= 0 {
		t.Fatalf("average travel = %v, want > 0", metrics.AverageTravelSeconds)
	}

	reloaded := NewSimWithMetrics(8, 1, metricsPath)
	reloadedMetrics := reloaded.Snapshot().Metrics.Aggregate
	if reloadedMetrics.CompletedTrips != 0 {
		t.Fatalf("reloaded completed trips = %d, want a fresh session with 0", reloadedMetrics.CompletedTrips)
	}
}

func TestSnapshotIncludesActiveAssignmentsByCar(t *testing.T) {
	s := &Simulation{
		Cars: []*elevator.Elevator{
			{CurFloor: 1, State: models.Idle},
			{CurFloor: 2, State: models.Idle},
		},
		waitingCalls: []waitingCall{
			{CarID: 1, PickupFloor: 3, Direction: "up", AssignedTick: 2},
			{CarID: 1, PickupFloor: 3, Direction: "up", AssignedTick: 2, PickedUp: true},
			{CarID: 2, PickupFloor: 5, Direction: "down", AssignedTick: 4},
		},
		pendingTrips: []pendingTrip{
			{CarID: 1, PickupFloor: 3, DropFloor: 7, TripID: 9, Boarded: true},
			{CarID: 2, PickupFloor: 5, DropFloor: 1, TripID: 10, Boarded: true},
		},
	}

	snapshot := s.Snapshot()
	if len(snapshot.Cars) != 2 {
		t.Fatalf("snapshot cars = %d, want 2", len(snapshot.Cars))
	}
	if snapshot.Cars[0].ActiveAssignments != 2 {
		t.Fatalf("car 1 active assignments = %d, want 2", snapshot.Cars[0].ActiveAssignments)
	}
	if snapshot.Cars[1].ActiveAssignments != 2 {
		t.Fatalf("car 2 active assignments = %d, want 2", snapshot.Cars[1].ActiveAssignments)
	}
}

func TestSnapshotIncludesElevatorDestinations(t *testing.T) {
	s := &Simulation{
		NumFloors: 8,
		Cars: []*elevator.Elevator{
			{
				CurFloor: 4,
				State:    models.MovingUp,
				Queue: []models.ElevatorInstruction{
					{NewState: models.MovingUp, Floor: 5},
					{NewState: models.DoorsOpening, Floor: 5, Phase: "pickup"},
					{NewState: models.MovingUp, Floor: 7},
					{NewState: models.DoorsOpening, Floor: 7, Phase: "dropoff"},
				},
			},
		},
	}

	snapshot := s.Snapshot()
	if len(snapshot.Cars) != 1 {
		t.Fatalf("snapshot cars = %d, want 1", len(snapshot.Cars))
	}
	destinations := snapshot.Cars[0].Destinations
	if len(destinations) != 2 ||
		destinations[0].Floor != 5 || destinations[0].Type != "pickup" ||
		destinations[1].Floor != 7 || destinations[1].Type != "dropoff" {
		t.Fatalf("car destinations = %v, want [5 7]", destinations)
	}
	if snapshot.Cars[0].NextPickupFloor != 5 {
		t.Fatalf("next pickup floor = %d, want 5", snapshot.Cars[0].NextPickupFloor)
	}
}

func TestAggregateWaitAndTravelAreAverageOfCarAverages(t *testing.T) {
	s := NewSimWithMetrics(8, 2, "")
	s.Tick = 12
	s.completedTrips = []completedTrip{
		{CarID: 1, RequestTick: 0, PickupTick: 2, DropoffTick: 6},
		{CarID: 1, RequestTick: 0, PickupTick: 4, DropoffTick: 12},
		{CarID: 2, RequestTick: 0, PickupTick: 6, DropoffTick: 10},
	}

	snapshot := s.metricsSnapshot()
	if snapshot.Cars[0].AverageWaitSeconds != 15 {
		t.Fatalf("car 1 average wait = %v, want 15", snapshot.Cars[0].AverageWaitSeconds)
	}
	if snapshot.Cars[1].AverageWaitSeconds != 30 {
		t.Fatalf("car 2 average wait = %v, want 30", snapshot.Cars[1].AverageWaitSeconds)
	}
	if snapshot.Aggregate.AverageWaitSeconds != 22.5 {
		t.Fatalf("aggregate average wait = %v, want 22.5", snapshot.Aggregate.AverageWaitSeconds)
	}
	if snapshot.Cars[0].AverageTravelSeconds != 30 {
		t.Fatalf("car 1 average travel = %v, want 30", snapshot.Cars[0].AverageTravelSeconds)
	}
	if snapshot.Cars[1].AverageTravelSeconds != 20 {
		t.Fatalf("car 2 average travel = %v, want 20", snapshot.Cars[1].AverageTravelSeconds)
	}
	if snapshot.Aggregate.AverageTravelSeconds != 25 {
		t.Fatalf("aggregate average travel = %v, want 25", snapshot.Aggregate.AverageTravelSeconds)
	}
}

func TestMetricAveragesDivideSamplesInsteadOfSummingThem(t *testing.T) {
	s := NewSimWithMetrics(8, 1, "")
	s.Tick = 17
	s.completedTrips = []completedTrip{
		{CarID: 1, RequestTick: 0, PickupTick: 3, DropoffTick: 7},
		{CarID: 1, RequestTick: 10, PickupTick: 13, DropoffTick: 17},
	}

	snapshot := s.metricsSnapshot()
	if snapshot.Cars[0].AverageWaitSeconds != 15 {
		t.Fatalf("average wait = %v, want 15", snapshot.Cars[0].AverageWaitSeconds)
	}
	if snapshot.Cars[0].AverageTravelSeconds != 20 {
		t.Fatalf("average travel = %v, want 20", snapshot.Cars[0].AverageTravelSeconds)
	}
}

func TestMetricSummaryIgnoresInvalidAndNegativeTripSamples(t *testing.T) {
	s := NewSimWithMetrics(8, 1, "")
	s.Tick = 30
	s.completedTrips = []completedTrip{
		{CarID: 1, RequestTick: 10, PickupTick: 12, DropoffTick: 16},
		{CarID: 1, RequestTick: 20, PickupTick: 18, DropoffTick: 30},
	}

	snapshot := s.metricsSnapshot()
	if snapshot.Cars[0].AverageWaitSeconds != 10 {
		t.Fatalf("average wait = %v, want 10", snapshot.Cars[0].AverageWaitSeconds)
	}
	if snapshot.Cars[0].AverageTravelSeconds != 20 {
		t.Fatalf("average travel = %v, want 20", snapshot.Cars[0].AverageTravelSeconds)
	}
	if snapshot.Cars[0].CompletedTrips != 1 {
		t.Fatalf("completed trips = %d, want 1 valid trip", snapshot.Cars[0].CompletedTrips)
	}
}

func TestMetricWindowKeepsLatest100TripsPerCar(t *testing.T) {
	s := NewSimWithMetrics(8, 1, "")
	s.Tick = 103
	for i := 0; i < 101; i++ {
		s.completeTrip(pendingTrip{
			CarID:       1,
			RequestTick: i,
			PickupTick:  i + 1,
		}, i+2)
	}

	snapshot := s.metricsSnapshot()
	if snapshot.Cars[0].CompletedTrips != 101 {
		t.Fatalf("completedTrips = %d, want monotonic all-time 101-trip count", snapshot.Cars[0].CompletedTrips)
	}
}

func TestCompletedTripCountNeverDecreases(t *testing.T) {
	s := NewSimWithMetrics(8, 1, "")
	s.Tick = 10
	s.completeTrip(pendingTrip{CarID: 1, RequestTick: 0, PickupTick: 2}, 5)
	firstCount := s.metricsSnapshot().Cars[0].CompletedTrips

	s.Tick = 200
	secondCount := s.metricsSnapshot().Cars[0].CompletedTrips

	if secondCount != firstCount {
		t.Fatalf("completed trip count decreased from %d to %d", firstCount, secondCount)
	}
	if secondCount != 1 {
		t.Fatalf("completed trip count = %d, want 1", secondCount)
	}
}

func TestMetricSummaryUsesTenMinuteWindowAndPercentiles(t *testing.T) {
	s := NewSimWithMetrics(8, 1, "")
	s.Tick = 200
	s.completedTrips = []completedTrip{
		{CarID: 1, RequestTick: 60, PickupTick: 62, DropoffTick: 70},
		{CarID: 1, RequestTick: 80, PickupTick: 82, DropoffTick: 100},
		{CarID: 1, RequestTick: 180, PickupTick: 182, DropoffTick: 190},
	}

	snapshot := s.metricsSnapshot()
	if snapshot.Cars[0].CompletedTrips != 3 {
		t.Fatalf("completed trips = %d, want monotonic all-time 3-trip count", snapshot.Cars[0].CompletedTrips)
	}
	if snapshot.Cars[0].AverageWaitSeconds != 10 {
		t.Fatalf("average wait = %v, want 10", snapshot.Cars[0].AverageWaitSeconds)
	}
	if snapshot.Cars[0].MedianWaitSeconds != 10 {
		t.Fatalf("median wait = %v, want 10", snapshot.Cars[0].MedianWaitSeconds)
	}
	if snapshot.Cars[0].P95WaitSeconds != 10 {
		t.Fatalf("P95 wait = %v, want 10", snapshot.Cars[0].P95WaitSeconds)
	}
	if snapshot.Cars[0].MedianTravelSeconds != 65 {
		t.Fatalf("median travel = %v, want 65", snapshot.Cars[0].MedianTravelSeconds)
	}
}

func TestAutoCallsRemainUncappedByPendingTrips(t *testing.T) {
	s := NewSimWithMetrics(8, 3, "")
	s.ConfigureAutoMode(true, 1, 3)
	s.Tick = 5
	s.pendingTrips = []pendingTrip{
		{CarID: 1}, {CarID: 1}, {CarID: 1},
		{CarID: 2}, {CarID: 2}, {CarID: 2},
		{CarID: 3}, {CarID: 3},
	}

	calls := s.GenerateAutoCalls()
	if len(calls) < 1 {
		t.Fatal("GenerateAutoCalls returned no calls; pending trips must not cap throughput")
	}
}

func TestAutoCallDemandThrottlesAtWaitLimit(t *testing.T) {
	s := NewSimWithMetrics(8, 3, "")
	s.ConfigureAutoMode(true, 1, 3)
	s.Tick = 100
	s.waitingCalls = []waitingCall{
		{CarID: 1, AssignedTick: 40},
	}

	if calls := s.GenerateAutoCalls(); len(calls) != 0 {
		t.Fatalf("generated calls = %d, want 0 while wait exceeds limit", len(calls))
	}

	s.waitingCalls = []waitingCall{
		{CarID: 1, AssignedTick: 90},
	}
	if calls := s.GenerateAutoCalls(); len(calls) < 1 {
		t.Fatal("GenerateAutoCalls should resume when waiting calls are below the limit")
	}
}

func TestGenerateAutoCallsWaitForIntervalWhenNoCallsAreActive(t *testing.T) {
	s := NewSimWithMetrics(8, 3, "")
	s.ConfigureAutoMode(true, 1, 3)
	s.Tick = 1
	s.waitingCalls = nil
	s.pendingTrips = nil

	if calls := s.GenerateAutoCalls(); len(calls) != 0 {
		t.Fatalf("generated calls = %d, want 0 outside interval", len(calls))
	}
}

func TestDailyTrafficIncludesLowDemandWindows(t *testing.T) {
	s := NewSimWithMetrics(8, 3, "")
	s.TrafficMode = "daily"

	s.Tick = 120
	if mode := s.effectiveTrafficMode(); mode != "low" {
		t.Fatalf("daily mode at tick 120 = %q, want low", mode)
	}
	s.Tick = 0
	if mode := s.effectiveTrafficMode(); mode != "up_peak" {
		t.Fatalf("daily mode at tick 0 = %q, want up_peak", mode)
	}
	s.Tick = 240
	if mode := s.effectiveTrafficMode(); mode != "lunch" {
		t.Fatalf("daily mode at tick 240 = %q, want lunch", mode)
	}
	s.Tick = 480
	if mode := s.effectiveTrafficMode(); mode != "down_peak" {
		t.Fatalf("daily mode at tick 480 = %q, want down_peak", mode)
	}
}

func TestAutoCallCadenceIsSteadyByTrafficMode(t *testing.T) {
	s := NewSimWithMetrics(8, 3, "")

	s.TrafficMode = "low"
	if interval := s.steadyCallInterval(); interval != 8 {
		t.Fatalf("low traffic interval = %d, want 8", interval)
	}
	s.TrafficMode = "random"
	if interval := s.steadyCallInterval(); interval != 5 {
		t.Fatalf("random traffic interval = %d, want 5", interval)
	}
	s.TrafficMode = "up_peak"
	if interval := s.steadyCallInterval(); interval != 2 {
		t.Fatalf("peak traffic interval = %d, want 2", interval)
	}
	if burst := s.trafficBaseCallCount(); burst != 5 {
		t.Fatalf("up-peak burst = %d, want 5", burst)
	}
	s.TrafficMode = "lunch"
	if burst := s.trafficBaseCallCount(); burst != 4 {
		t.Fatalf("lunch burst = %d, want 4", burst)
	}
	s.TrafficMode = "down_peak"
	if burst := s.trafficBaseCallCount(); burst != 5 {
		t.Fatalf("down-peak burst = %d, want 5", burst)
	}
}

func TestWaitLoadAllowsHigherRandomBursts(t *testing.T) {
	s := NewSimWithMetrics(8, 3, "")
	s.Tick = 100
	s.waitingCalls = make([]waitingCall, 6)
	for i := range s.waitingCalls {
		s.waitingCalls[i].AssignedTick = 95
	}
	if s.waitLoadIsAtLimit() {
		t.Fatal("six waiting calls should remain below the fixed active-work limit")
	}
	s.waitingCalls = make([]waitingCall, 12)
	for i := range s.waitingCalls {
		s.waitingCalls[i].AssignedTick = 95
	}
	if !s.waitLoadIsAtLimit() {
		t.Fatal("12 active assignments should reach the wait-load limit")
	}
}

func TestWaitLoadUsesPendingTripsAndIsNotCarScaled(t *testing.T) {
	for _, cars := range []int{3, 4} {
		s := NewSimWithMetrics(8, cars, "")
		s.Tick = 100
		s.waitingCalls = make([]waitingCall, 6)
		s.pendingTrips = make([]pendingTrip, 6)
		for i := range s.waitingCalls {
			s.waitingCalls[i].AssignedTick = 95
		}
		if !s.waitLoadIsAtLimit() {
			t.Fatalf("%d cars should reach the fixed 12 active-work limit", cars)
		}
	}
}

func TestConfigureBuildingResetsMetrics(t *testing.T) {
	metricsPath := filepath.Join(t.TempDir(), "metrics.jsonl")
	s := NewSimWithMetrics(8, 2, metricsPath)
	s.completedTrips = []completedTrip{
		{CarID: 1, RequestTick: 0, PickupTick: 2, DropoffTick: 6},
	}
	s.peakByCar[1] = 3

	s.ConfigureBuilding(10, 3, nil, nil)

	snapshot := s.Snapshot()
	if snapshot.Metrics.Aggregate.CompletedTrips != 0 {
		t.Fatalf("completed trips after reconfigure = %d, want 0", snapshot.Metrics.Aggregate.CompletedTrips)
	}
	if snapshot.Metrics.Aggregate.AverageWaitSeconds != 0 {
		t.Fatalf("average wait after reconfigure = %v, want 0", snapshot.Metrics.Aggregate.AverageWaitSeconds)
	}
	if snapshot.Metrics.Aggregate.AverageTravelSeconds != 0 {
		t.Fatalf("average travel after reconfigure = %v, want 0", snapshot.Metrics.Aggregate.AverageTravelSeconds)
	}
	if len(s.completedTrips) != 0 {
		t.Fatalf("completed trip history after reconfigure = %d, want 0", len(s.completedTrips))
	}
}

func TestNewSimulationDoesNotReloadPersistedMetrics(t *testing.T) {
	metricsPath := filepath.Join(t.TempDir(), "metrics.jsonl")
	s := NewSimWithMetrics(8, 1, metricsPath)
	s.completeTrip(pendingTrip{CarID: 1, RequestTick: 0, PickupTick: 2}, 6)

	reloaded := NewSimWithMetrics(8, 1, metricsPath)
	if reloaded.Snapshot().Metrics.Aggregate.CompletedTrips != 0 {
		t.Fatalf("reloaded metrics should start with a fresh session")
	}
}

func TestUpdateWhenCarsEmpty(t *testing.T) {
	s := &Simulation{
		Cars:      []*elevator.Elevator{},
		NumFloors: 10,
		Tick:      0,
	}

	s.update()

	if s.Tick != 1 {
		t.Fatalf("tick = %d, want 1", s.Tick)
	}
	if len(s.Cars) != 0 {
		t.Fatalf("cars length = %d, want 0", len(s.Cars))
	}
}

func TestUpdateOneCarWithQueueItems(t *testing.T) {
	car := &elevator.Elevator{
		CurFloor: 1,
		Counter:  1,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 3, Duration: 4},
		},
	}
	s := &Simulation{Cars: []*elevator.Elevator{car}}

	s.update()

	if s.Tick != 1 {
		t.Fatalf("tick = %d, want 1", s.Tick)
	}
	if car.CurFloor != 3 {
		t.Fatalf("car floor = %d, want 3", car.CurFloor)
	}
	if car.Counter != 4 {
		t.Fatalf("car counter = %d, want 4", car.Counter)
	}
	if len(car.Queue) != 0 {
		t.Fatalf("car queue length = %d, want 0", len(car.Queue))
	}
}

func TestOverloadedCarStallsUntilLoadReduced(t *testing.T) {
	car := &elevator.Elevator{
		CurFloor:    4,
		Counter:     1,
		State:       models.DoorsOpening,
		RatedLoad:   10,
		CurrentLoad: 12,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 5, Duration: 2},
		},
	}
	s := &Simulation{
		Cars:                []*elevator.Elevator{car},
		Logger:              &logger.Logger{},
		overloadReassignAge: 4,
	}

	s.AdvanceTick()

	if car.CurFloor != 4 {
		t.Fatalf("car floor = %d, want 4 while overloaded", car.CurFloor)
	}
	if car.State != models.DoorsOpening {
		t.Fatalf("car state = %v, want DoorsOpening while overloaded", car.State)
	}
	if len(car.Queue) != 1 {
		t.Fatalf("car queue len = %d, want 1 while overloaded", len(car.Queue))
	}
}

func TestDoorObstructionReopensDoorAndLogsOperationError(t *testing.T) {
	car := &elevator.Elevator{
		CurFloor:  1,
		Counter:   1,
		State:     models.MovingUp,
		RatedLoad: 10,
		Queue: []models.ElevatorInstruction{
			{NewState: models.DoorsOpening, Floor: 3, Duration: 2, TripID: 9, Phase: "pickup"},
		},
	}
	s := &Simulation{
		Cars:   []*elevator.Elevator{car},
		Logger: &logger.Logger{},
	}

	if !s.TriggerNextDoorObstruction() {
		t.Fatal("door trigger should be queued")
	}

	s.AdvanceTick()

	if len(car.Queue) < 3 {
		t.Fatalf("queue len = %d, want at least 3 safety instructions", len(car.Queue))
	}
	if car.Queue[0].NewState != models.DoorsOpening || car.Queue[0].Phase != "safety" {
		t.Fatalf("queue[0] = %+v, want safety door reopen", car.Queue[0])
	}
	events := s.Events()
	if len(events) == 0 {
		t.Fatal("expected logged operation_error event")
	}
	foundOperationError := false
	for _, event := range events {
		if event.Type == "operation_error" {
			foundOperationError = true
			break
		}
	}
	if !foundOperationError {
		t.Fatal("expected operation_error event in log")
	}
}

func TestNextDoorObstructionTriggerTargetsStoppingCar(t *testing.T) {
	car := &elevator.Elevator{
		CurFloor:  1,
		Counter:   1,
		State:     models.MovingUp,
		RatedLoad: 10,
		Queue: []models.ElevatorInstruction{
			{NewState: models.DoorsOpening, Floor: 3, Duration: 2},
		},
	}
	s := &Simulation{
		Cars:   []*elevator.Elevator{car},
		Logger: &logger.Logger{},
	}

	if !s.TriggerNextDoorObstruction() {
		t.Fatal("door trigger should be queued")
	}
	if s.TriggerNextDoorObstruction() {
		t.Fatal("duplicate door trigger should be rejected")
	}

	s.AdvanceTick()

	if car.LastError != "door_obstruction" {
		t.Fatalf("last error = %q, want door_obstruction", car.LastError)
	}
	if car.State != models.DoorsOpening {
		t.Fatalf("state = %v, want DoorsOpening", car.State)
	}
}

func TestNextOverloadTriggerTargetsStoppingCar(t *testing.T) {
	car := &elevator.Elevator{
		CurFloor:  1,
		Counter:   1,
		State:     models.MovingUp,
		RatedLoad: 10,
		Queue: []models.ElevatorInstruction{
			{NewState: models.DoorsOpening, Floor: 3, Duration: 2},
		},
	}
	s := &Simulation{
		Cars:   []*elevator.Elevator{car},
		Logger: &logger.Logger{},
	}

	if !s.TriggerNextOverload() {
		t.Fatal("overload trigger should be queued")
	}

	s.AdvanceTick()

	if car.CurrentLoad != 11 {
		t.Fatalf("current load = %d, want 11", car.CurrentLoad)
	}
	if !s.isCarOverloaded(car) {
		t.Fatal("triggered car should be overloaded")
	}
	if car.LastError != "overloaded" {
		t.Fatalf("last error = %q, want overloaded", car.LastError)
	}
}

func TestCarWithDoorErrorStallsMovement(t *testing.T) {
	car := &elevator.Elevator{
		CurFloor:  2,
		State:     models.Idle,
		Counter:   1,
		RatedLoad: 10,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 5, Duration: 2},
		},
		LastError:  "door_obstruction",
		ErrorTicks: 20,
	}
	s := &Simulation{
		Cars:   []*elevator.Elevator{car},
		Logger: &logger.Logger{},
	}

	s.AdvanceTick()

	if car.CurFloor != 2 {
		t.Fatalf("cur floor = %d, want 2 while in error state", car.CurFloor)
	}
	if len(car.Queue) != 1 {
		t.Fatalf("queue len = %d, want movement queue retained", len(car.Queue))
	}
}

func TestOverloadReassignsPickupToDifferentCar(t *testing.T) {
	carOne := &elevator.Elevator{
		CurFloor: 3,
		Counter:  1,
		Queue: []models.ElevatorInstruction{
			{NewState: models.DoorsOpening, Floor: 3, Duration: 2, TripID: 30, Phase: "pickup"},
			{NewState: models.MovingUp, Floor: 4, Duration: 2, TripID: 31, Phase: "dropoff"},
			{NewState: models.MovingUp, Floor: 5, Duration: 2, TripID: 31, Phase: "dropoff"},
			{NewState: models.DoorsOpening, Floor: 5, Duration: 4, TripID: 31, Phase: "dropoff"},
			{NewState: models.DoorsClosing, Floor: 5, Duration: 2, TripID: 31, Phase: "dropoff"},
			{NewState: models.Idle, Floor: 5, Duration: 2, TripID: 31, Phase: "dropoff"},
		},
		RatedLoad: 8,
	}
	carTwo := &elevator.Elevator{
		CurFloor:  1,
		State:     models.Idle,
		RatedLoad: 8,
	}
	s := &Simulation{
		Cars:                []*elevator.Elevator{carOne, carTwo},
		NumFloors:           8,
		Occupancy:           []int{1, 1, 1, 1, 1, 1, 1, 1},
		Logger:              &logger.Logger{},
		overloadReassignAge: 2,
		pendingTrips: []pendingTrip{
			{CarID: 1, PickupFloor: 3, DropFloor: 5, RequestTick: 0, PickupTick: 1, Boarded: true, TripID: 31, Direction: "up"},
		},
	}

	if !s.TriggerNextOverload() {
		t.Fatal("overload trigger should be queued")
	}

	s.AdvanceTick()
	if carOne.CurrentLoad <= carOne.RatedLoad {
		t.Fatalf("carOne load = %d, want overload above %d", carOne.CurrentLoad, carOne.RatedLoad)
	}

	s.AdvanceTick()
	s.AdvanceTick()

	if carOne.CurrentLoad != carOne.RatedLoad {
		t.Fatalf("carOne load = %d, want reduced to rated load %d", carOne.CurrentLoad, carOne.RatedLoad)
	}
	if len(s.pendingTrips) != 0 {
		t.Fatalf("pending trips = %d, want reassigned dropoff removed from overloaded car", len(s.pendingTrips))
	}
	if len(s.waitingCalls) != 1 {
		t.Fatalf("waiting calls = %d, want 1 reassigned pickup", len(s.waitingCalls))
	}
	if s.waitingCalls[0].CarID != 2 {
		t.Fatalf("reassigned car id = %d, want 2", s.waitingCalls[0].CarID)
	}
	if len(carTwo.Queue) == 0 {
		t.Fatal("expected second car to receive reassigned pickup queue")
	}

	events := s.Events()
	foundOverload := false
	foundReassign := false
	for _, event := range events {
		if event.Type != "operation_error" {
			continue
		}
		payload, ok := event.Data.(map[string]interface{})
		if !ok {
			continue
		}
		if payload["error"] == "overloaded" {
			foundOverload = true
		}
		if payload["error"] == "overload_reassignment" {
			foundReassign = true
		}
	}
	if !foundOverload {
		t.Fatal("expected overloaded operation_error log")
	}
	if !foundReassign {
		t.Fatal("expected overload_reassignment operation_error log")
	}
}

func TestIdleCarReassignsBetterWaitingCallFromAnotherCar(t *testing.T) {
	busyCar := &elevator.Elevator{
		CurFloor: 7,
		State:    models.MovingUp,
		Counter:  1,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 8, Duration: 1, TripID: 11, Phase: "dropoff"},
		},
		RatedLoad: 10,
	}
	idleFinishingCar := &elevator.Elevator{
		CurFloor: 4,
		State:    models.Idle,
		Counter:  1,
		Queue: []models.ElevatorInstruction{
			{NewState: models.Idle, Floor: 4, Duration: 1},
		},
		RatedLoad: 10,
	}
	s := &Simulation{
		Cars:      []*elevator.Elevator{busyCar, idleFinishingCar},
		NumFloors: 8,
		Logger:    &logger.Logger{},
		waitingCalls: []waitingCall{
			{CarID: 1, PickupFloor: 2, Destination: 1, Direction: "down", AssignedTick: 10, PickupTripID: 70},
		},
	}
	s.addPickupRoute(busyCar, 2, 70)

	s.AdvanceTick()

	if len(s.waitingCalls) != 1 {
		t.Fatalf("waiting calls = %d, want 1", len(s.waitingCalls))
	}
	if s.waitingCalls[0].CarID != 2 {
		t.Fatalf("reassigned car id = %d, want 2", s.waitingCalls[0].CarID)
	}

	busyStillHasPickup := false
	for _, instruction := range busyCar.Queue {
		if instruction.TripID == 70 && instruction.Phase == "pickup" {
			busyStillHasPickup = true
			break
		}
	}
	if busyStillHasPickup {
		t.Fatalf("busy car queue should remove reassigned pickup route: %+v", busyCar.Queue)
	}

	idleHasPickup := false
	for _, instruction := range idleFinishingCar.Queue {
		if instruction.TripID == 70 && instruction.Phase == "pickup" {
			idleHasPickup = true
			break
		}
	}
	if !idleHasPickup {
		t.Fatalf("idle car queue should receive reassigned pickup route: %+v", idleFinishingCar.Queue)
	}
}

func TestUpdateTwoCarsWithQueueItems(t *testing.T) {
	carOne := &elevator.Elevator{
		CurFloor: 1,
		Counter:  1,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 2, Duration: 3},
		},
	}
	carTwo := &elevator.Elevator{
		CurFloor: 6,
		Counter:  1,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingDown, Floor: 5, Duration: 2},
		},
	}
	s := &Simulation{Cars: []*elevator.Elevator{carOne, carTwo}}

	s.update()

	if s.Tick != 1 {
		t.Fatalf("tick = %d, want 1", s.Tick)
	}
	if carOne.CurFloor != 2 || carOne.Counter != 3 || len(carOne.Queue) != 0 {
		t.Fatalf("carOne update mismatch: %+v", *carOne)
	}
	if carTwo.CurFloor != 5 || carTwo.Counter != 2 || len(carTwo.Queue) != 0 {
		t.Fatalf("carTwo update mismatch: %+v", *carTwo)
	}
}

func TestUpdateOneCarWithoutQueueItems(t *testing.T) {
	car := &elevator.Elevator{
		CurFloor: 4,
		Counter:  0,
		Queue:    []models.ElevatorInstruction{},
	}
	s := &Simulation{Cars: []*elevator.Elevator{car}}

	s.update()

	if s.Tick != 1 {
		t.Fatalf("tick = %d, want 1", s.Tick)
	}
	if car.CurFloor != 4 {
		t.Fatalf("car floor = %d, want 4", car.CurFloor)
	}
	if car.Counter != 0 {
		t.Fatalf("car counter = %d, want 0", car.Counter)
	}
	if len(car.Queue) != 0 {
		t.Fatalf("car queue length = %d, want 0", len(car.Queue))
	}
}

func TestUpdateTwoCarsWithoutQueueItems(t *testing.T) {
	carOne := &elevator.Elevator{CurFloor: 2, Counter: 0, Queue: []models.ElevatorInstruction{}}
	carTwo := &elevator.Elevator{CurFloor: 8, Counter: 0, Queue: []models.ElevatorInstruction{}}
	s := &Simulation{Cars: []*elevator.Elevator{carOne, carTwo}}

	s.update()

	if s.Tick != 1 {
		t.Fatalf("tick = %d, want 1", s.Tick)
	}
	if carOne.CurFloor != 2 || carOne.Counter != 0 || len(carOne.Queue) != 0 {
		t.Fatalf("carOne update mismatch: %+v", *carOne)
	}
	if carTwo.CurFloor != 8 || carTwo.Counter != 0 || len(carTwo.Queue) != 0 {
		t.Fatalf("carTwo update mismatch: %+v", *carTwo)
	}
}

func TestUpdateTwoCarsMixedQueueItems(t *testing.T) {
	carWithQueue := &elevator.Elevator{
		CurFloor: 3,
		Counter:  1,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 6, Duration: 2},
		},
	}
	carWithoutQueue := &elevator.Elevator{
		CurFloor: 9,
		Counter:  0,
		Queue:    []models.ElevatorInstruction{},
	}
	s := &Simulation{Cars: []*elevator.Elevator{carWithQueue, carWithoutQueue}}

	s.update()

	if s.Tick != 1 {
		t.Fatalf("tick = %d, want 1", s.Tick)
	}
	if carWithQueue.CurFloor != 6 || carWithQueue.Counter != 2 || len(carWithQueue.Queue) != 0 {
		t.Fatalf("carWithQueue update mismatch: %+v", *carWithQueue)
	}
	if carWithoutQueue.CurFloor != 9 || carWithoutQueue.Counter != 0 || len(carWithoutQueue.Queue) != 0 {
		t.Fatalf("carWithoutQueue update mismatch: %+v", *carWithoutQueue)
	}
}

func TestCallCarWithNoCars(t *testing.T) {
	s := &Simulation{Cars: []*elevator.Elevator{}}

	s.CallCar(5)

	if len(s.Cars) != 0 {
		t.Fatalf("cars length = %d, want 0", len(s.Cars))
	}
}

func TestDirectionalCallUsesMatchingCar(t *testing.T) {
	s := &Simulation{
		Cars: []*elevator.Elevator{
			{CurFloor: 2, State: models.MovingDown},
			{CurFloor: 3, State: models.MovingUp},
		},
		NumFloors: 8,
		AutoMode:  false,
		Logger:    &logger.Logger{},
	}

	if !s.CallCarDirectional(6, "up") {
		t.Fatal("up call should find the elevator moving up")
	}
	if len(s.Cars[0].Queue) != 0 {
		t.Fatal("down-moving elevator should not serve an up call")
	}
	if len(s.Cars[1].Queue) == 0 {
		t.Fatal("up-moving elevator should be assigned")
	}
}

func TestMovingDownCarCanServeUpCallBelowForBalancedDispatch(t *testing.T) {
	s := &Simulation{
		Cars: []*elevator.Elevator{
			{
				CurFloor: 6,
				State:    models.MovingDown,
				Queue: []models.ElevatorInstruction{
					{NewState: models.MovingDown, Floor: 5, Duration: 2},
					{NewState: models.MovingDown, Floor: 4, Duration: 2},
				},
			},
		},
		NumFloors: 8,
		AutoMode:  false,
		Logger:    &logger.Logger{},
	}

	if !s.CallCarDirectional(1, "up") {
		t.Fatal("up call below a down-moving car should be assignable")
	}
	if len(s.Cars[0].Queue) == 0 {
		t.Fatal("down-moving car should receive pickup route")
	}
}

func TestForwardMovingCarGetsPickupPreferenceOverIdleCar(t *testing.T) {
	idleCar := &elevator.Elevator{CurFloor: 2, State: models.Idle}
	movingCar := &elevator.Elevator{
		CurFloor: 4,
		State:    models.MovingUp,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 5, Duration: 2},
		},
	}
	s := &Simulation{
		Cars:      []*elevator.Elevator{idleCar, movingCar},
		NumFloors: 8,
		AutoMode:  false,
		Logger:    &logger.Logger{},
	}

	if !s.CallCarDirectional(5, "up") {
		t.Fatal("call should be assigned")
	}
	if len(s.waitingCalls) != 1 {
		t.Fatalf("waiting calls = %d, want 1", len(s.waitingCalls))
	}
	if s.waitingCalls[0].CarID != 2 {
		t.Fatalf("assigned car id = %d, want forward moving car 2", s.waitingCalls[0].CarID)
	}
}

func TestPickupAheadOfMovingCarIsInsertedBeforeExistingStop(t *testing.T) {
	car := &elevator.Elevator{
		CurFloor: 4,
		State:    models.MovingUp,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 5, Duration: 2},
			{NewState: models.MovingUp, Floor: 6, Duration: 2},
			{NewState: models.MovingUp, Floor: 7, Duration: 2},
			{NewState: models.DoorsOpening, Floor: 7, Duration: 4, Phase: "dropoff"},
		},
	}
	s := &Simulation{Cars: []*elevator.Elevator{car}, NumFloors: 8}

	s.addPickupRoute(car, 6, 42)

	pickupIndex := -1
	stopIndex := -1
	for index, instruction := range car.Queue {
		if instruction.NewState == models.DoorsOpening &&
			instruction.Floor == 6 &&
			instruction.Phase == "pickup" {
			pickupIndex = index
		}
		if instruction.NewState == models.DoorsOpening &&
			instruction.Floor == 7 &&
			instruction.Phase == "dropoff" {
			stopIndex = index
		}
	}
	if pickupIndex == -1 {
		t.Fatal("pickup at floor 6 was not added")
	}
	if stopIndex == -1 {
		t.Fatal("existing floor 7 stop was removed")
	}
	if pickupIndex > stopIndex {
		t.Fatalf("pickup index = %d, existing stop index = %d; pickup should come first", pickupIndex, stopIndex)
	}
}

func TestDispatchPrefersCloserCarInCallDirection(t *testing.T) {
	upCar := &elevator.Elevator{
		CurFloor: 2,
		State:    models.MovingUp,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 3, Duration: 2},
			{NewState: models.MovingUp, Floor: 4, Duration: 2},
		},
	}
	downCar := &elevator.Elevator{
		CurFloor: 7,
		State:    models.MovingDown,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingDown, Floor: 6, Duration: 2},
			{NewState: models.MovingDown, Floor: 5, Duration: 2},
		},
	}
	s := &Simulation{
		Cars:      []*elevator.Elevator{upCar, downCar},
		NumFloors: 8,
		AutoMode:  false,
		Logger:    &logger.Logger{},
	}

	if !s.CallCarDirectional(5, "up") {
		t.Fatal("call should be assigned")
	}
	if s.waitingCalls[0].CarID != 2 {
		t.Fatalf("assigned car id = %d, want closer down-moving car 2", s.waitingCalls[0].CarID)
	}
}

func TestDirectionalDestinationIsInRequestedDirection(t *testing.T) {
	s := NewSimWithMetrics(8, 1, "")
	s.AutoMode = false
	car := s.Cars[0]

	upDestination := s.addRiderTrip(car, 3, "up")
	if upDestination <= 3 {
		t.Fatalf("up destination = %d, want floor above 3", upDestination)
	}

	car.Queue = nil
	car.CurFloor = 7
	downDestination := s.addRiderTrip(car, 6, "down")
	if downDestination >= 6 {
		t.Fatalf("down destination = %d, want floor below 6", downDestination)
	}
}

func TestCallCarAddsDoorInstructionsToBestCar(t *testing.T) {
	bestCar := &elevator.Elevator{CurFloor: 4, State: models.Idle}
	otherCar := &elevator.Elevator{CurFloor: 9, State: models.Idle}
	s := &Simulation{Cars: []*elevator.Elevator{bestCar, otherCar}, NumFloors: 10}

	s.CallCar(5)

	if len(bestCar.Queue) < 4 {
		t.Fatalf("bestCar queue length = %d, want pickup instructions", len(bestCar.Queue))
	}
	if bestCar.Queue[0].NewState != models.MovingUp || bestCar.Queue[0].Floor != 5 {
		t.Fatalf("bestCar queue[0] = %+v, want arrival movement at floor 5", bestCar.Queue[0])
	}
	if bestCar.Queue[1].NewState != models.DoorsOpening || bestCar.Queue[1].Floor != 5 {
		t.Fatalf("bestCar queue[1] = %+v, want DoorsOpening at floor 5", bestCar.Queue[1])
	}
	if bestCar.Queue[2].NewState != models.DoorsClosing || bestCar.Queue[2].Floor != 5 {
		t.Fatalf("bestCar queue[2] = %+v, want DoorsClosing at floor 5", bestCar.Queue[2])
	}
	if bestCar.Queue[3].NewState != models.Idle || bestCar.Queue[3].Floor != 5 {
		t.Fatalf("bestCar queue[3] = %+v, want Idle at floor 5", bestCar.Queue[3])
	}
	if len(otherCar.Queue) != 0 {
		t.Fatalf("otherCar queue length = %d, want 0", len(otherCar.Queue))
	}
}

func TestCallCarTieChoosesFirstCar(t *testing.T) {
	firstCar := &elevator.Elevator{CurFloor: 2, State: models.Idle}
	secondCar := &elevator.Elevator{CurFloor: 2, State: models.Idle}
	s := &Simulation{Cars: []*elevator.Elevator{firstCar, secondCar}, NumFloors: 10}

	s.CallCar(6)

	if len(firstCar.Queue) < 6 {
		t.Fatalf("firstCar queue length = %d, want pickup instructions", len(firstCar.Queue))
	}
	if firstCar.Queue[0].NewState != models.MovingUp || firstCar.Queue[0].Floor != 3 {
		t.Fatalf("firstCar queue[0] = %+v, want MovingUp at floor 3", firstCar.Queue[0])
	}
	if firstCar.Queue[1].NewState != models.MovingUp || firstCar.Queue[1].Floor != 4 {
		t.Fatalf("firstCar queue[1] = %+v, want MovingUp at floor 4", firstCar.Queue[1])
	}
	if firstCar.Queue[2].NewState != models.MovingUp || firstCar.Queue[2].Floor != 5 {
		t.Fatalf("firstCar queue[2] = %+v, want MovingUp at floor 5", firstCar.Queue[2])
	}
	if firstCar.Queue[3].NewState != models.MovingUp || firstCar.Queue[3].Floor != 6 {
		t.Fatalf("firstCar queue[3] = %+v, want MovingUp at floor 6", firstCar.Queue[3])
	}
	if firstCar.Queue[4].NewState != models.DoorsOpening || firstCar.Queue[4].Floor != 6 {
		t.Fatalf("firstCar queue[4] = %+v, want DoorsOpening at floor 6", firstCar.Queue[4])
	}
	if len(secondCar.Queue) != 0 {
		t.Fatalf("secondCar queue length = %d, want 0", len(secondCar.Queue))
	}
}

func TestCallCarRejectedInAutoMode(t *testing.T) {
	car := &elevator.Elevator{CurFloor: 1, State: models.Idle}
	s := &Simulation{Cars: []*elevator.Elevator{car}, NumFloors: 8, AutoMode: true}

	if s.CallCar(5) {
		t.Fatal("CallCar returned true while auto mode is enabled")
	}
	if len(car.Queue) != 0 {
		t.Fatalf("car queue length = %d, want 0", len(car.Queue))
	}
}

func TestDailyTrafficCycleChangesEveryTenMinutes(t *testing.T) {
	s := &Simulation{TrafficMode: "daily", Tick: 0}
	if s.effectiveTrafficMode() != "up_peak" {
		t.Fatalf("tick 0 mode = %s, want up_peak", s.effectiveTrafficMode())
	}
	s.Tick = 120
	if s.effectiveTrafficMode() != "low" {
		t.Fatalf("tick 120 mode = %s, want low", s.effectiveTrafficMode())
	}
	s.Tick = 240
	if s.effectiveTrafficMode() != "lunch" {
		t.Fatalf("tick 240 mode = %s, want lunch", s.effectiveTrafficMode())
	}
	s.Tick = 480
	if s.effectiveTrafficMode() != "down_peak" {
		t.Fatalf("tick 480 mode = %s, want down_peak", s.effectiveTrafficMode())
	}
}

func TestUpPeakPickupUsesLobby(t *testing.T) {
	s := &Simulation{
		TrafficMode: "up_peak",
		NumFloors:   8,
		Occupancy:   []int{1, 10, 10, 10, 10, 10, 10, 10},
	}
	excluded := make(map[int]bool)
	if floor := s.trafficPickupFloor(excluded); floor != 1 {
		t.Fatalf("up-peak pickup = %d, want lobby floor 1", floor)
	}
}

func TestRepeatedDirectionalCallsGroupPickupAndPreserveIndividualWait(t *testing.T) {
	s := NewSimWithMetrics(8, 1, "")
	s.AutoMode = false
	car := s.Cars[0]

	if !s.CallCarDirectional(3, "up") {
		t.Fatal("first call should be queued")
	}
	if len(s.waitingCalls) != 1 {
		t.Fatalf("waiting calls = %d, want 1", len(s.waitingCalls))
	}
	firstAssignedTick := s.waitingCalls[0].AssignedTick

	s.Tick = 7
	s.CallCarDirectional(3, "up")

	if len(s.waitingCalls) != 2 {
		t.Fatalf("waiting calls = %d, want 2 calls grouped at one pickup", len(s.waitingCalls))
	}
	for _, call := range s.waitingCalls {
		if call.PickupFloor != 3 || call.Direction != "up" {
			t.Fatalf("unexpected grouped call: %+v", call)
		}
	}
	if s.waitingCalls[0].AssignedTick != firstAssignedTick {
		t.Fatalf("first assigned tick = %d, want %d", s.waitingCalls[0].AssignedTick, firstAssignedTick)
	}
	if s.waitingCalls[1].AssignedTick != s.Tick {
		t.Fatalf("second assigned tick = %d, want %d", s.waitingCalls[1].AssignedTick, s.Tick)
	}

	pickupCount := 0
	for _, instruction := range car.Queue {
		if instruction.Phase == "pickup" && instruction.NewState == models.DoorsOpening {
			pickupCount++
		}
	}
	if pickupCount != 1 {
		t.Fatalf("pickup door instructions = %d, want 1 grouped pickup", pickupCount)
	}
}

func TestRepeatedDirectionalCallsSpreadAcrossAvailableCars(t *testing.T) {
	s := NewSimWithMetrics(10, 3, "")
	s.AutoMode = false

	if !s.CallCarDirectional(1, "up") {
		t.Fatal("first call should be queued")
	}
	if !s.CallCarDirectional(1, "up") {
		t.Fatal("second call should be queued")
	}
	if !s.CallCarDirectional(1, "up") {
		t.Fatal("third call should be queued")
	}

	assignedCars := make(map[int]bool)
	for _, call := range s.waitingCalls {
		assignedCars[call.CarID] = true
	}
	if len(assignedCars) < 2 {
		t.Fatalf("assigned cars = %d, want calls distributed across multiple cars", len(assignedCars))
	}
}

func TestGroupedCallWaitUsesIndividualCallAndSharedArrivalTick(t *testing.T) {
	s := NewSimWithMetrics(8, 1, "")
	s.AutoMode = false
	s.Tick = 15

	if !s.CallCarDirectional(3, "up") {
		t.Fatal("first call should be queued")
	}
	pickupTripID := s.waitingCalls[0].PickupTripID

	s.Tick = 23
	if !s.CallCarDirectional(3, "up") {
		t.Fatal("second call should group with the first pickup")
	}

	if len(s.waitingCalls) != 2 {
		t.Fatalf("waiting calls = %d, want 2 matching calls", len(s.waitingCalls))
	}
	if s.waitingCalls[0].AssignedTick != 15 {
		t.Fatalf("first assigned tick = %d, want 15", s.waitingCalls[0].AssignedTick)
	}
	if s.waitingCalls[1].AssignedTick != 23 {
		t.Fatalf("second assigned tick = %d, want 23", s.waitingCalls[1].AssignedTick)
	}

	s.Cars[0].CurFloor = 3
	s.processWaitingCallsAtPickup(s.Cars[0], pickupTripID, 30)

	if len(s.pendingTrips) != 2 {
		t.Fatalf("pending trips = %d, want 2 destination trips", len(s.pendingTrips))
	}
	if s.pendingTrips[0].RequestTick != 15 {
		t.Fatalf("first request tick = %d, want 15", s.pendingTrips[0].RequestTick)
	}
	if s.pendingTrips[1].RequestTick != 23 {
		t.Fatalf("second request tick = %d, want 23", s.pendingTrips[1].RequestTick)
	}
	for _, trip := range s.pendingTrips {
		waitTicks := trip.PickupTick - trip.RequestTick
		expectedWaitTicks := 30 - trip.RequestTick
		if waitTicks != expectedWaitTicks {
			t.Fatalf("grouped wait ticks = %d, want %d", waitTicks, expectedWaitTicks)
		}
	}
}

func TestDownPeakDestinationUsesLobby(t *testing.T) {
	s := &Simulation{
		TrafficMode: "down_peak",
		NumFloors:   8,
		Occupancy:   []int{10, 10, 10, 10, 10, 10, 10, 10},
	}
	if floor := s.trafficDestinationFloor(7); floor != 1 {
		t.Fatalf("down-peak destination = %d, want lobby floor 1", floor)
	}
}

func TestWeightedFloorSkipsUnoccupiedFloors(t *testing.T) {
	s := &Simulation{NumFloors: 4, Occupancy: []int{0, 0, 0, 12}}

	for index := 0; index < 20; index++ {
		if floor := s.weightedFloor(nil); floor != 4 {
			t.Fatalf("weighted floor = %d, want only occupied floor 4", floor)
		}
	}
}

func TestRiderDestinationTravelsOneFloorAtATime(t *testing.T) {
	car := &elevator.Elevator{CurFloor: 2, State: models.Idle}
	s := &Simulation{
		Cars:      []*elevator.Elevator{car},
		NumFloors: 6,
		Occupancy: []int{1, 1, 0, 0, 0, 10},
	}

	s.addRiderTrip(car, 2)
	pickupEnd := -1
	for index, instruction := range car.Queue {
		if instruction.NewState == models.Idle && instruction.Floor == 2 {
			pickupEnd = index
			break
		}
	}
	if pickupEnd == -1 {
		t.Fatal("pickup instructions not found")
	}
	for floor := 3; floor <= 6; floor++ {
		instruction := car.Queue[pickupEnd+floor-2]
		if instruction.Floor != floor {
			t.Fatalf("destination queue floor = %d, want %d", instruction.Floor, floor)
		}
		if instruction.NewState != models.MovingUp {
			t.Fatalf("destination state at floor %d = %d, want MovingUp", floor, instruction.NewState)
		}
	}
}

func TestPickupDestinationsDoNotJumpFloors(t *testing.T) {
	car := &elevator.Elevator{
		CurFloor: 3,
		State:    models.DoorsOpening,
		Queue: []models.ElevatorInstruction{
			{NewState: models.DoorsClosing, Floor: 3, Duration: 2, TripID: 10, Phase: "pickup"},
			{NewState: models.Idle, Floor: 3, Duration: 2, TripID: 10, Phase: "pickup"},
			{NewState: models.MovingUp, Floor: 7, Duration: 2},
		},
	}
	s := &Simulation{
		Cars:       []*elevator.Elevator{car},
		NumFloors:  8,
		nextTripID: 10,
		waitingCalls: []waitingCall{
			{CarID: 1, PickupFloor: 3, Destination: 6, Direction: "up", AssignedTick: 15, PickupTripID: 10},
			{CarID: 1, PickupFloor: 3, Destination: 4, Direction: "up", AssignedTick: 15, PickupTripID: 10},
		},
	}

	s.processWaitingCallsAtPickup(car, 10, 30)

	startFloor := car.CurFloor
	for _, instruction := range car.Queue {
		if instruction.NewState != models.MovingUp && instruction.NewState != models.MovingDown {
			continue
		}
		if absInt(instruction.Floor-startFloor) != 1 {
			t.Fatalf("route jumps from floor %d to %d", startFloor, instruction.Floor)
		}
		startFloor = instruction.Floor
	}
}

func TestPickupDropoffInsertionKeepsQueuedPickupsAheadOfNewDropoffs(t *testing.T) {
	car := &elevator.Elevator{
		CurFloor: 3,
		State:    models.DoorsOpening,
		Queue: []models.ElevatorInstruction{
			{NewState: models.DoorsClosing, Floor: 3, Duration: 2, TripID: 10, Phase: "pickup"},
			{NewState: models.Idle, Floor: 3, Duration: 2, TripID: 10, Phase: "pickup"},
			{NewState: models.DoorsOpening, Floor: 5, Duration: 2, TripID: 20, Phase: "pickup"},
			{NewState: models.DoorsClosing, Floor: 5, Duration: 2, TripID: 20, Phase: "pickup"},
			{NewState: models.Idle, Floor: 5, Duration: 2, TripID: 20, Phase: "pickup"},
			{NewState: models.DoorsOpening, Floor: 8, Duration: 4, TripID: 30, Phase: "dropoff"},
			{NewState: models.DoorsClosing, Floor: 8, Duration: 2, TripID: 30, Phase: "dropoff"},
			{NewState: models.Idle, Floor: 8, Duration: 2, TripID: 30, Phase: "dropoff"},
		},
	}
	s := &Simulation{
		Cars:       []*elevator.Elevator{car},
		NumFloors:  8,
		nextTripID: 10,
		waitingCalls: []waitingCall{
			{CarID: 1, PickupFloor: 3, Destination: 7, Direction: "up", AssignedTick: 15, PickupTripID: 10},
		},
	}

	s.processWaitingCallsAtPickup(car, 10, 30)

	pickupIndex := -1
	newDropoffIndex := -1
	for index, instruction := range car.Queue {
		if instruction.NewState != models.DoorsOpening {
			continue
		}
		if instruction.Floor == 5 && instruction.Phase == "pickup" {
			pickupIndex = index
		}
		if instruction.Floor == 7 && instruction.Phase == "dropoff" {
			newDropoffIndex = index
		}
	}
	if pickupIndex == -1 {
		t.Fatal("expected queued pickup stop at floor 5 to remain in queue")
	}
	if newDropoffIndex == -1 {
		t.Fatal("expected new dropoff stop at floor 7 to be added to queue")
	}
	if pickupIndex > newDropoffIndex {
		t.Fatalf("pickup at floor 5 should stay ahead of new dropoff at floor 7, queue=%+v", car.Queue)
	}
}

func TestNormalizeElevatorQueueFixesWrongDirectionMovementState(t *testing.T) {
	queue := []models.ElevatorInstruction{
		{NewState: models.MovingUp, Floor: 4, Duration: 2, TripID: 1, Phase: "dropoff"},
		{NewState: models.DoorsOpening, Floor: 4, Duration: 2, TripID: 1, Phase: "dropoff"},
	}

	normalized := normalizeElevatorQueue(queue, 6)
	if len(normalized) == 0 {
		t.Fatal("normalized queue should not be empty")
	}
	if normalized[0].NewState != models.MovingDown || normalized[0].Floor != 5 {
		t.Fatalf("normalized first instruction = %+v, want MovingDown to floor 5", normalized[0])
	}
	for index := 1; index < len(normalized); index++ {
		instruction := normalized[index]
		previous := normalized[index-1]
		if instruction.NewState != models.MovingUp && instruction.NewState != models.MovingDown {
			continue
		}
		if absInt(instruction.Floor-previous.Floor) != 1 {
			t.Fatalf("normalized route jumps from floor %d to %d", previous.Floor, instruction.Floor)
		}
		if instruction.Floor > previous.Floor && instruction.NewState != models.MovingUp {
			t.Fatalf("instruction moves up from %d to %d but state is %v", previous.Floor, instruction.Floor, instruction.NewState)
		}
		if instruction.Floor < previous.Floor && instruction.NewState != models.MovingDown {
			t.Fatalf("instruction moves down from %d to %d but state is %v", previous.Floor, instruction.Floor, instruction.NewState)
		}
	}
}

func TestRemoveOverloadDropoffDoesNotCreateDirectionTurnaround(t *testing.T) {
	car := &elevator.Elevator{
		CurFloor:  5,
		State:     models.MovingUp,
		RatedLoad: 10,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 6, Duration: 2, TripID: 31, Phase: "dropoff"},
			{NewState: models.MovingDown, Floor: 4, Duration: 2, TripID: 31, Phase: "dropoff"},
			{NewState: models.DoorsOpening, Floor: 4, Duration: 4, TripID: 31, Phase: "dropoff"},
		},
	}
	s := &Simulation{
		Cars:      []*elevator.Elevator{car},
		NumFloors: 8,
		Logger:    &logger.Logger{},
		pendingTrips: []pendingTrip{
			{CarID: 1, PickupFloor: 3, DropFloor: 4, TripID: 31, Boarded: true},
		},
	}

	trip, found := s.removeLastDropoffForCar(car, 1)
	if !found || trip.TripID != 31 {
		t.Fatal("expected overload dropoff removal")
	}

	startFloor := car.CurFloor
	lastDirection := 0
	for _, instruction := range car.Queue {
		if instruction.NewState != models.MovingUp && instruction.NewState != models.MovingDown {
			continue
		}
		direction := 1
		if instruction.Floor < startFloor {
			direction = -1
		}
		if direction == 0 {
			direction = lastDirection
		}
		if lastDirection != 0 && direction != lastDirection {
			t.Fatalf("queue reverses direction from floor %d to %d without a stop", startFloor, instruction.Floor)
		}
		lastDirection = direction
		if absInt(instruction.Floor-startFloor) != 1 {
			t.Fatalf("route jumps from floor %d to %d", startFloor, instruction.Floor)
		}
		startFloor = instruction.Floor
	}
}

func TestNormalizeElevatorQueueDoesNotSynthesizeBareIdle(t *testing.T) {
	queue := []models.ElevatorInstruction{
		{NewState: models.MovingUp, Floor: 6, Duration: 2, TripID: 31, Phase: "dropoff"},
		{NewState: models.MovingDown, Floor: 4, Duration: 2, TripID: 31, Phase: "dropoff"},
	}

	normalized := normalizeElevatorQueue(queue, 5)
	for _, instruction := range normalized {
		if instruction.NewState == models.Idle {
			t.Fatalf("normalizer synthesized bare idle instruction: %+v", instruction)
		}
	}
}

func TestRiderTripDoesNotSpliceBackIntoExistingQueue(t *testing.T) {
	car := &elevator.Elevator{
		CurFloor: 5,
		State:    models.MovingUp,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 8, Duration: 2},
		},
	}
	s := &Simulation{
		Cars:      []*elevator.Elevator{car},
		NumFloors: 8,
		Occupancy: []int{10, 0, 0, 0, 1, 0, 0, 0},
	}

	s.addRiderTrip(car, 5)

	if car.Queue[0].Floor != 8 {
		t.Fatalf("existing queue floor = %d, want 8", car.Queue[0].Floor)
	}
	for index := 1; index < len(car.Queue); index++ {
		instruction := car.Queue[index]
		if instruction.NewState != models.MovingUp && instruction.NewState != models.MovingDown {
			continue
		}
		previous := car.Queue[index-1]
		if previous.NewState != models.MovingUp && previous.NewState != models.MovingDown {
			continue
		}
		if absInt(instruction.Floor-previous.Floor) != 1 {
			t.Fatalf("route jumps from floor %d to %d", previous.Floor, instruction.Floor)
		}
	}
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func TestGenerateAutoCallsDispatchesUpPeakBurst(t *testing.T) {
	s := &Simulation{
		Cars: []*elevator.Elevator{
			{CurFloor: 1, State: models.Idle},
			{CurFloor: 1, State: models.Idle},
			{CurFloor: 1, State: models.Idle},
		},
		NumFloors:    8,
		Tick:         2,
		AutoMode:     true,
		MinAutoCalls: 2,
		MaxAutoCalls: 2,
		TrafficMode:  "up_peak",
		Logger:       &logger.Logger{},
	}

	firstTickCalls := s.GenerateAutoCalls()
	if len(firstTickCalls) != 5 {
		t.Fatalf("tick 2 calls = %d, want 5 up-peak burst calls", len(firstTickCalls))
	}

	s.Tick = 3
	nextTickCalls := s.GenerateAutoCalls()
	if len(nextTickCalls) != 0 {
		t.Fatalf("tick 3 calls = %d, want 0 calls between steady intervals", len(nextTickCalls))
	}
}

func TestOutOfOrderCarStopsAtNextFloorAndEvacuatesPassengers(t *testing.T) {
	car := &elevator.Elevator{
		CurFloor: 3,
		State:    models.MovingUp,
		Counter:  1,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingUp, Floor: 4, Duration: 2},
			{NewState: models.DoorsOpening, Floor: 4, Duration: 4, TripID: 40, Phase: "dropoff"},
		},
		CurrentLoad: 6,
		RatedLoad:   10,
	}
	s := &Simulation{
		Cars:      []*elevator.Elevator{car},
		NumFloors: 8,
		Logger:    &logger.Logger{},
		pendingTrips: []pendingTrip{
			{CarID: 1, PickupFloor: 1, DropFloor: 7, Boarded: true, TripID: 40},
		},
		waitingCalls: []waitingCall{
			{CarID: 1, PickupFloor: 5, Destination: 7, PickupTripID: 41},
		},
	}

	if !s.SetCarOutOfOrder(1, true) {
		t.Fatal("expected car to become out of order")
	}
	if car.CurrentLoad != 6 {
		t.Fatalf("load before evacuation = %d, want 6", car.CurrentLoad)
	}
	if len(s.pendingTrips) != 0 || len(s.waitingCalls) != 0 {
		t.Fatal("out-of-order car should clear assigned trips and waiting calls")
	}
	if len(car.Queue) == 0 {
		t.Fatal("out-of-order car should receive an evacuation route")
	}
	foundStop := false
	for _, instruction := range car.Queue {
		if instruction.Floor == 4 {
			foundStop = true
			break
		}
	}
	if !foundStop {
		t.Fatal("out-of-order car should stop at the next floor")
	}

	s.AdvanceTick()
	if car.CurFloor != 4 {
		t.Fatalf("cur floor = %d, want next floor 4", car.CurFloor)
	}
}

func TestOutOfOrderCarRejectsNewCalls(t *testing.T) {
	outOfOrder := &elevator.Elevator{CurFloor: 3, State: models.Idle, RatedLoad: 10}
	inService := &elevator.Elevator{CurFloor: 6, State: models.Idle, RatedLoad: 10}
	s := &Simulation{
		Cars:       []*elevator.Elevator{outOfOrder, inService},
		NumFloors:  8,
		AutoMode:   false,
		Logger:     &logger.Logger{},
		nextTripID: 1,
	}

	if !s.SetCarOutOfOrder(1, true) {
		t.Fatal("first car should accept out-of-order state")
	}
	if !s.CallCarDirectional(5, "up") {
		t.Fatal("call should be assigned to the in-service car")
	}
	if len(outOfOrder.Queue) == 0 {
		t.Fatal("out-of-order car should retain its evacuation queue")
	}
	for _, call := range s.waitingCalls {
		if call.CarID != 2 {
			t.Fatalf("call assigned to car %d, want in-service car 2", call.CarID)
		}
	}
	if s.SetCarOutOfOrder(1, false) && outOfOrder.OutOfOrder {
		t.Fatal("out-of-order state should clear")
	}
}

func TestReturningCarToServiceClearsEvacuationHold(t *testing.T) {
	car := &elevator.Elevator{
		CurFloor:  5,
		State:     models.DoorsClosing,
		Counter:   2,
		RatedLoad: 10,
		Queue: []models.ElevatorInstruction{
			{NewState: models.Idle, Floor: 5, Duration: 2, Phase: "evacuation"},
			{NewState: models.MovingDown, Floor: 4, Duration: 2, Phase: "evacuation"},
		},
	}
	s := &Simulation{
		Cars:      []*elevator.Elevator{car, &elevator.Elevator{CurFloor: 8, State: models.Idle, RatedLoad: 10}},
		NumFloors: 8,
		AutoMode:  false,
		Logger:    &logger.Logger{},
	}

	if !s.SetCarOutOfOrder(1, true) {
		t.Fatal("expected car to enter out-of-order mode")
	}
	if !s.SetCarOutOfOrder(1, false) {
		t.Fatal("expected car to return to in-service mode")
	}
	if car.State != models.Idle {
		t.Fatalf("state = %v, want idle immediately", car.State)
	}
	if car.Counter != 0 {
		t.Fatalf("counter = %d, want 0", car.Counter)
	}
	if len(car.Queue) != 0 {
		t.Fatalf("queue len = %d, want evacuation queue cleared", len(car.Queue))
	}
	if car.OutOfOrder {
		t.Fatal("car should no longer be out of order")
	}

	if !s.CallCarDirectional(5, "down") {
		t.Fatal("call at floor 5 should now be assignable immediately")
	}
	if len(car.Queue) == 0 {
		t.Fatal("car should be available for immediate new call assignment")
	}
}

func TestFireRecallMovesCarsAndRejectsCalls(t *testing.T) {
	first := &elevator.Elevator{CurFloor: 6, State: models.Idle, RatedLoad: 10}
	second := &elevator.Elevator{CurFloor: 2, State: models.Idle, RatedLoad: 10}
	s := &Simulation{
		Cars:      []*elevator.Elevator{first, second},
		NumFloors: 8,
		AutoMode:  false,
		Logger:    &logger.Logger{},
	}

	if !s.SetFireRecallFloor(3) {
		t.Fatal("expected fire recall floor to be set")
	}
	if !s.ActivateEmergencyMode("fire_recall") {
		t.Fatal("expected fire recall mode activation")
	}
	if s.CallCarDirectional(5, "up") {
		t.Fatal("calls should be rejected during emergency mode")
	}

	for i := 0; i < 20; i++ {
		s.AdvanceTick()
	}

	if first.CurFloor != 3 || second.CurFloor != 3 {
		t.Fatalf("cars should be recalled to floor 3, got %d and %d", first.CurFloor, second.CurFloor)
	}
	if first.State != models.DoorsOpening || second.State != models.DoorsOpening {
		t.Fatal("cars should hold doors open at fire recall floor")
	}
}

func TestPowerFailureMovesOneCarAtATime(t *testing.T) {
	first := &elevator.Elevator{CurFloor: 5, State: models.Idle, RatedLoad: 10}
	second := &elevator.Elevator{CurFloor: 7, State: models.Idle, RatedLoad: 10}
	s := &Simulation{
		Cars:      []*elevator.Elevator{first, second},
		NumFloors: 8,
		AutoMode:  false,
		Logger:    &logger.Logger{},
	}

	if !s.ActivateEmergencyMode("power_failure") {
		t.Fatal("expected power failure mode activation")
	}
	startSecond := second.CurFloor
	landingFloor := 1
	for i := 0; i < 20; i++ {
		if first.CurFloor == landingFloor &&
			(first.State == models.DoorsOpening || first.State == models.Idle) {
			break
		}
		s.AdvanceTick()
		if first.CurFloor != landingFloor && second.CurFloor != startSecond {
			t.Fatalf("second car moved before first completed recall: got %d, want %d", second.CurFloor, startSecond)
		}
	}
	if first.CurFloor != landingFloor {
		t.Fatalf("first car should complete recall first, got floor=%d state=%v", first.CurFloor, first.State)
	}
}

func TestPowerFailureUsesDesignatedLandingAndLeavesOneStandbyCarOperable(t *testing.T) {
	first := &elevator.Elevator{CurFloor: 7, State: models.Idle, RatedLoad: 10}
	second := &elevator.Elevator{CurFloor: 9, State: models.Idle, RatedLoad: 10}
	third := &elevator.Elevator{CurFloor: 3, State: models.Idle, RatedLoad: 10}
	s := &Simulation{
		Cars:                []*elevator.Elevator{first, second, third},
		NumFloors:           12,
		AutoMode:            false,
		Logger:              &logger.Logger{},
		fireRecallFloor:     2,
		fireServiceAccess:   map[int]bool{2: true},
		powerFailureDone:    make(map[int]bool),
		powerFailureStandby: 0,
	}

	if !s.ActivateEmergencyMode("power_failure") {
		t.Fatal("expected power failure mode activation")
	}
	for i := 0; i < 80; i++ {
		s.AdvanceTick()
	}

	if first.CurFloor != 2 || second.CurFloor != 2 || third.CurFloor != 2 {
		t.Fatalf("cars should be recalled to designated landing floor 2, got %d, %d, %d", first.CurFloor, second.CurFloor, third.CurFloor)
	}
	if second.State != models.Idle {
		t.Fatalf("designated standby car state = %v, want idle/operable", second.State)
	}
	if first.State != models.DoorsOpening || third.State != models.DoorsOpening {
		t.Fatalf("non-standby cars should stay parked with doors open, got %v and %v", first.State, third.State)
	}
	if !s.CallFirefighterCar(10) {
		t.Fatal("expected firefighter dispatch to be allowed during emergency power mode")
	}
	if len(first.Queue) != 0 || len(third.Queue) != 0 {
		t.Fatal("only standby car should receive emergency power dispatch")
	}
	if len(second.Queue) == 0 {
		t.Fatal("standby car should receive emergency power dispatch instructions")
	}
}

func TestEnergyUsageTracksPerCarAndResetsByDay(t *testing.T) {
	s := NewTransientSim(8, 2)
	s.ConfigureAveragePersonWeight(80)

	s.Cars[0].CurFloor = 1
	s.Cars[1].CurFloor = 1
	for i := 0; i < 10; i++ {
		s.AdvanceTick()
	}
	energy := s.EnergySnapshot()
	if energy.TotalKWh <= 0 {
		t.Fatal("expected standby energy usage")
	}
	if len(energy.Cars) != 2 {
		t.Fatalf("energy car count = %d, want 2", len(energy.Cars))
	}
	if energy.AveragePersonKg != 80 {
		t.Fatalf("average person weight = %.1f, want 80", energy.AveragePersonKg)
	}

	s.Tick = simulatedTicksPerDay
	s.recordEnergyTickLocked(s.carFloorsLocked())
	dayTwo := s.EnergySnapshot()
	if dayTwo.Day != 2 {
		t.Fatalf("energy day = %d, want 2", dayTwo.Day)
	}
}

func TestEnergyCostOverageStartsAbove60KWh(t *testing.T) {
	s := NewTransientSim(8, 1)
	s.dailyEnergy[1] = map[int]float64{1: 60}
	atThreshold := s.energySnapshotLocked(1)
	if atThreshold.Cost != 60*0.14 {
		t.Fatalf("cost at 60 kWh = %.3f, want %.3f", atThreshold.Cost, 60*0.14)
	}

	s.dailyEnergy[1][1] = 60.01
	overThreshold := s.energySnapshotLocked(1)
	wantOverThresholdCost := 60.01 * 0.182
	if overThreshold.Cost < wantOverThresholdCost-0.000001 || overThreshold.Cost > wantOverThresholdCost+0.000001 {
		t.Fatalf("cost at 60.01 kWh = %.3f, want %.3f", overThreshold.Cost, 60.01*0.182)
	}
}

func TestClearEmergencyModeResetsCarsToIdle(t *testing.T) {
	car := &elevator.Elevator{
		CurFloor: 4,
		State:    models.DoorsOpening,
		Counter:  1,
		Queue: []models.ElevatorInstruction{
			{NewState: models.MovingDown, Floor: 3, Duration: 2},
		},
		RatedLoad: 10,
	}
	s := &Simulation{
		Cars:      []*elevator.Elevator{car},
		NumFloors: 8,
		Logger:    &logger.Logger{},
	}
	if !s.ActivateEmergencyMode("fire_recall") {
		t.Fatal("expected emergency mode activation")
	}
	s.ClearEmergencyMode()

	if car.State != models.Idle {
		t.Fatalf("state = %v, want idle", car.State)
	}
	if car.Counter != 0 {
		t.Fatalf("counter = %d, want 0", car.Counter)
	}
	if len(car.Queue) != 0 {
		t.Fatalf("queue len = %d, want 0", len(car.Queue))
	}
}

func TestHighRiseRequiresFireServiceAccessDesignation(t *testing.T) {
	s := NewTransientSim(14, 2)

	if !s.SetFireServiceAccessCars([]int{2}) {
		t.Fatal("expected valid designated FSAE car")
	}
	if s.SetFireServiceAccessCars(nil) {
		t.Fatal("expected high-rise config to reject removing all FSAE designations")
	}
}

func TestFirefighterDispatchUsesDesignatedCarDuringFireRecall(t *testing.T) {
	first := &elevator.Elevator{CurFloor: 5, State: models.Idle, RatedLoad: 10}
	second := &elevator.Elevator{CurFloor: 2, State: models.Idle, RatedLoad: 10}
	s := &Simulation{
		Cars:              []*elevator.Elevator{first, second},
		NumFloors:         14,
		AutoMode:          false,
		Logger:            &logger.Logger{},
		fireServiceAccess: map[int]bool{2: true},
	}

	if !s.ActivateEmergencyMode("fire_recall") {
		t.Fatal("expected fire recall mode activation")
	}
	if s.CallCarDirectional(6, "up") {
		t.Fatal("normal calls should remain blocked in fire recall mode")
	}
	if !s.CallFirefighterCar(9) {
		t.Fatal("expected firefighter call to be accepted during fire recall mode")
	}

	if len(first.Queue) != 0 {
		t.Fatalf("non-designated car queue len = %d, want 0", len(first.Queue))
	}
	foundFirefighterInstruction := false
	for _, instruction := range second.Queue {
		if instruction.Phase == "firefighter" && instruction.Floor == 9 {
			foundFirefighterInstruction = true
			break
		}
	}
	if !foundFirefighterInstruction {
		t.Fatalf("designated car queue missing firefighter route: %+v", second.Queue)
	}

	startFloor := second.CurFloor
	moved := false
	for i := 0; i < 30; i++ {
		s.AdvanceTick()
		if second.CurFloor != startFloor {
			moved = true
			break
		}
	}
	if !moved {
		t.Fatal("designated firefighter car did not move after dispatch")
	}
}

func TestComplianceEventLoggedForBlockedManualCallInFireRecall(t *testing.T) {
	s := &Simulation{
		Cars:              []*elevator.Elevator{{CurFloor: 3, State: models.Idle, RatedLoad: 10}},
		NumFloors:         14,
		AutoMode:          false,
		Logger:            &logger.Logger{},
		fireServiceAccess: map[int]bool{1: true},
	}

	if !s.ActivateEmergencyMode("fire_recall") {
		t.Fatal("expected fire recall mode activation")
	}
	if s.CallCarDirectional(8, "up") {
		t.Fatal("manual call should be rejected in fire recall mode")
	}

	foundComplianceEvent := false
	for _, event := range s.Events() {
		if event.Type != "compliance_event" {
			continue
		}
		payload, ok := event.Data.(map[string]interface{})
		if !ok {
			continue
		}
		if payload["rule"] == "block_normal_calls_in_emergency" {
			foundComplianceEvent = true
			break
		}
	}
	if !foundComplianceEvent {
		t.Fatal("expected compliance_event for blocked manual call during fire recall")
	}
}
