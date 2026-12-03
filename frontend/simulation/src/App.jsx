import { useEffect, useRef, useState } from 'react'
import './App.css'

const clamp = (value, min, max) => Math.min(max, Math.max(min, value))
const DEFAULT_FLOORS = 8
const DEFAULT_CARS = 3
const DEFAULT_OCCUPANCY = Array.from({ length: DEFAULT_FLOORS }, () => 10)
const DEFAULT_ZONES = [{ name: 'All floors', startFloor: 1, endFloor: DEFAULT_FLOORS }]
const toPrettyJson = (value) => JSON.stringify(value, null, 2)

const normalizeZonesForFloors = (zones, floorCount) => {
  if (!Array.isArray(zones) || zones.length === 0) {
    return [{ name: 'All floors', startFloor: 1, endFloor: floorCount }]
  }

  const normalized = []
  let nextStart = 1
  const orderedZones = [...zones].sort((left, right) =>
    (Number(left.startFloor) || 1) - (Number(right.startFloor) || 1))

  for (const zone of orderedZones) {
    if (nextStart > floorCount) break
    const sourceStart = clamp(Number(zone.startFloor) || 1, 1, floorCount)
    const sourceEnd = clamp(Number(zone.endFloor) || sourceStart, 1, floorCount)
    const startFloor = Math.max(nextStart, sourceStart)
    const endFloor = Math.max(startFloor, sourceEnd)
    if (startFloor > floorCount || endFloor < startFloor) continue

    const clampedEnd = Math.min(floorCount, endFloor)
    normalized.push({
      name: String(zone.name || `Zone ${normalized.length + 1}`),
      startFloor,
      endFloor: clampedEnd,
    })
    nextStart = clampedEnd + 1
  }

  if (normalized.length === 0) {
    return [{ name: 'All floors', startFloor: 1, endFloor: floorCount }]
  }

  if (normalized[0].startFloor > 1) {
    normalized.unshift({ name: 'Zone 1', startFloor: 1, endFloor: normalized[0].startFloor - 1 })
  }
  normalized[normalized.length - 1].endFloor = floorCount
  return normalized
}

const createScenarioDraft = (name, numFloors = DEFAULT_FLOORS, numCars = DEFAULT_CARS, zones = DEFAULT_ZONES, occupancy = DEFAULT_OCCUPANCY) => ({
  name,
  numFloors,
  numCars,
  zonesText: toPrettyJson(zones),
  occupancyText: toPrettyJson(occupancy),
})

const stateToDirection = (state) => {
  if (state === 3) return 'up'
  if (state === 4) return 'down'
  return 'idle'
}

const mapCarStates = (carStates = []) =>
  carStates.map((carState) => ({
    id: carState.id,
    floor: carState.floor,
    doorTimer: carState.state === 1 ? Math.max(carState.counter, 0) : 0,
    direction: stateToDirection(carState.state),
    activeAssignments: carState.activeAssignments ?? 0,
    currentLoad: carState.currentLoad ?? 0,
    ratedLoad: carState.ratedLoad ?? 0,
    overloaded: Boolean(carState.overloaded),
    lastError: carState.lastError ?? '',
    errorTicks: carState.errorTicks ?? 0,
    outOfOrder: Boolean(carState.outOfOrder),
  }))

const buildWsUrl = () => {
  if (import.meta.env.DEV) {
    return 'ws://localhost:8080/ws'
  }
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  return `${protocol}//${window.location.host}/ws`
}

function App() {
  const [floors, setFloors] = useState(DEFAULT_FLOORS)
  const [carCount, setCarCount] = useState(DEFAULT_CARS)
  const [pendingCalls, setPendingCalls] = useState([])
  const [running, setRunning] = useState(false)
  const [cars, setCars] = useState([])
  const [metrics, setMetrics] = useState({
    aggregate: {
      completedTrips: 0,
      averageWaitSeconds: 0,
      averageTravelSeconds: 0,
      throughputTripsPerMinute: 0,
      peakThroughputTripsPerMinute: 0,
    },
    cars: [],
  })
  const [apiError, setApiError] = useState('')
  const [shouldConnect, setShouldConnect] = useState(true)
  const [autoMode, setAutoMode] = useState(true)
  const [zones, setZones] = useState(DEFAULT_ZONES)
  const [occupancy, setOccupancy] = useState(DEFAULT_OCCUPANCY)
  const [draftFloors, setDraftFloors] = useState(DEFAULT_FLOORS)
  const [draftFloorsInput, setDraftFloorsInput] = useState(String(DEFAULT_FLOORS))
  const [averagePersonWeight, setAveragePersonWeight] = useState(75)
  const [averagePersonWeightInput, setAveragePersonWeightInput] = useState('75')
  const [zoneCount, setZoneCount] = useState(2)
  const [speed, setSpeed] = useState(1)
  const [trafficMode, setTrafficMode] = useState('random')
  const [comparisonTargetTrips, setComparisonTargetTrips] = useState(30)
  const [comparisonScenarios, setComparisonScenarios] = useState([
    createScenarioDraft('Scenario A'),
    createScenarioDraft('Scenario B', DEFAULT_FLOORS, clamp(DEFAULT_CARS + 1, 1, 8)),
  ])
  const [comparisonResults, setComparisonResults] = useState([])
  const [comparisonModalOpen, setComparisonModalOpen] = useState(false)
  const [comparing, setComparing] = useState(false)
  const [report, setReport] = useState(null)
  const [reportModalOpen, setReportModalOpen] = useState(false)
  const [generatingReport, setGeneratingReport] = useState(false)
  const [queuedDoorTrigger, setQueuedDoorTrigger] = useState(false)
  const [queuedOverloadTrigger, setQueuedOverloadTrigger] = useState(false)
  const [emergencyMode, setEmergencyMode] = useState('none')
  const [fireRecallFloor, setFireRecallFloor] = useState(1)
  const [fireRecallFloorInput, setFireRecallFloorInput] = useState('1')
  const [firefighterTargetFloor, setFirefighterTargetFloor] = useState(2)
  const [firefighterTargetFloorInput, setFirefighterTargetFloorInput] = useState('2')
  const [comparisonTargetTripsInput, setComparisonTargetTripsInput] = useState('30')
  const socketRef = useRef(null)

  const updateTrafficMode = async (nextMode) => {
    try {
      setApiError('')
      const response = await fetch('/api/traffic', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ trafficMode: nextMode }),
      })
      if (!response.ok) {
        throw new Error(`Failed to update traffic mode (${response.status})`)
      }
      const snapshot = await response.json()
      setTrafficMode(snapshot.trafficMode)
    } catch (error) {
      setApiError(error instanceof Error ? error.message : 'Failed to update traffic mode')
    }
  }

  const updateSpeed = async (nextSpeed) => {
    try {
      setApiError('')
      const response = await fetch('/api/speed', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ speed: nextSpeed }),
      })
      if (!response.ok) {
        throw new Error(`Failed to update speed (${response.status})`)
      }
      const snapshot = await response.json()
      setSpeed(snapshot.speed)
    } catch (error) {
      setApiError(error instanceof Error ? error.message : 'Failed to update speed')
    }
  }

  const updateMode = async (nextAutoMode) => {
    try {
      setApiError('')
      const response = await fetch('/api/mode', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          autoMode: nextAutoMode,
          minAutoCalls: 0,
          maxAutoCalls: 0,
        }),
      })
      if (!response.ok) {
        throw new Error(`Failed to update mode (${response.status})`)
      }
      const snapshot = await response.json()
      setAutoMode(snapshot.autoMode)
    } catch (error) {
      setApiError(error instanceof Error ? error.message : 'Failed to update mode')
    }
  }

  const triggerSafetyEvent = async (eventType) => {
    try {
      setApiError('')
      const response = await fetch(`/api/trigger/${eventType}`, { method: 'POST' })
      if (!response.ok) {
        const message = await response.text()
        throw new Error(message || `Failed to trigger ${eventType}`)
      }
      const result = await response.json()
      const snapshot = result.snapshot
      if (snapshot) {
        setCars(mapCarStates(snapshot.cars))
        setQueuedDoorTrigger(Boolean(snapshot.queuedDoorObstruction))
        setQueuedOverloadTrigger(Boolean(snapshot.queuedOverload))
      }
      if (eventType === 'door-obstruction') setQueuedDoorTrigger(true)
      if (eventType === 'overload') setQueuedOverloadTrigger(true)
    } catch (error) {
      setApiError(error instanceof Error ? error.message : `Failed to trigger ${eventType}`)
    }
  }

  const updateEmergencyMode = async (mode) => {
    try {
      setApiError('')
      const recallFloor = Math.max(1, Math.min(floors, Number(fireRecallFloorInput) || fireRecallFloor || 1))
      const payload = {
        mode,
        fireRecallFloor: recallFloor,
      }
      const response = await fetch('/api/emergency', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      })
      if (!response.ok) {
        const message = await response.text()
        throw new Error(message || `Failed to update emergency mode (${response.status})`)
      }
      const snapshot = await response.json()
      setCars(mapCarStates(snapshot.cars))
      setEmergencyMode(snapshot.emergencyMode ?? 'none')
      setFireRecallFloor(snapshot.fireRecallFloor ?? 1)
      setFireRecallFloorInput(String(snapshot.fireRecallFloor ?? 1))
    } catch (error) {
      setApiError(error instanceof Error ? error.message : 'Failed to update emergency mode')
    }
  }

  const dispatchFirefighterCar = async () => {
    try {
      setApiError('')
      const targetFloor = Math.max(1, Math.min(floors, Number(firefighterTargetFloorInput) || firefighterTargetFloor || 1))
      const response = await fetch('/api/firefighter-call', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ floor: targetFloor }),
      })
      if (!response.ok) {
        const message = await response.text()
        throw new Error(message || `Failed to dispatch firefighter car (${response.status})`)
      }
      const snapshot = await response.json()
      setCars(mapCarStates(snapshot.cars))
      setEmergencyMode(snapshot.emergencyMode ?? 'none')
      setFireRecallFloor(snapshot.fireRecallFloor ?? 1)
      setFireRecallFloorInput(String(snapshot.fireRecallFloor ?? 1))
      setFirefighterTargetFloor(targetFloor)
      setFirefighterTargetFloorInput(String(targetFloor))
    } catch (error) {
      setApiError(error instanceof Error ? error.message : 'Failed to dispatch firefighter car')
    }
  }

  const toggleCarOutOfOrder = async (carId, nextOutOfOrder) => {
    try {
      setApiError('')
      const response = await fetch(`/api/cars/${carId}/out-of-order`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ outOfOrder: nextOutOfOrder }),
      })
      if (!response.ok) {
        const message = await response.text()
        throw new Error(message || `Failed to update elevator ${carId}`)
      }
      const snapshot = await response.json()
      setCars(mapCarStates(snapshot.cars))
    } catch (error) {
      setApiError(error instanceof Error ? error.message : `Failed to update elevator ${carId}`)
    }
  }


  const applyConfiguration = async (event) => {
    event.preventDefault()
    const nextFloors = Math.max(2, Number(event.currentTarget.elements.floors.value) || DEFAULT_FLOORS)
    const nextCars = clamp(Number(event.currentTarget.elements.cars.value) || 3, 1, 8)

    try {
      setApiError('')
      const response = await fetch('/api/config', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
        },
        body: JSON.stringify({
          numFloors: nextFloors,
          numCars: nextCars,
          zones,
          occupancy,
          averagePersonWeight: Math.max(20, Math.min(250, Number(averagePersonWeightInput) || averagePersonWeight)),
        }),
      })

      if (!response.ok) {
        throw new Error(`Failed to update configuration (${response.status})`)
      }

      const snapshot = await response.json()
      setFloors(snapshot.numFloors)
      setCarCount(snapshot.cars.length)
      setCars(mapCarStates(snapshot.cars))
      setZones(snapshot.zones)
      setOccupancy(snapshot.occupancy)
      setDraftFloors(snapshot.numFloors)
      setAveragePersonWeight(snapshot.averagePersonWeight ?? 75)
      setAveragePersonWeightInput(String(snapshot.averagePersonWeight ?? 75))
      setPendingCalls([])
    } catch (error) {
      setApiError(error instanceof Error ? error.message : 'Failed to update configuration')
    }
  }

  const callElevator = async (floor, direction) => {
    try {
      setApiError('')
      const response = await fetch('/api/call', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
        },
        body: JSON.stringify({ floor, direction }),
      })

      if (!response.ok) {
        throw new Error(`Failed to call elevator (${response.status})`)
      }

      setPendingCalls((calls) => {
        const key = `${floor}-${direction}`
        return calls.includes(key) ? calls : [...calls, key]
      })
    } catch (error) {
      setApiError(error instanceof Error ? error.message : 'Failed to call elevator')
    }
  }

  const resizeFloorConfig = (nextFloors) => {
    const floorCount = Math.max(2, Number(nextFloors) || DEFAULT_FLOORS)
    setDraftFloors(floorCount)
    setDraftFloorsInput(String(floorCount))
    setOccupancy((current) => Array.from({ length: floorCount }, (_, index) => current[index] ?? 10))
    setZones((current) => current.map((zone, index) => ({
      ...zone,
      startFloor: Math.min(zone.startFloor, floorCount),
      endFloor: index === current.length - 1 ? floorCount : Math.min(zone.endFloor, floorCount),
    })))
  }

  const generateZones = () => {
    const count = clamp(zoneCount, 1, draftFloors)
    const generated = []
    let startFloor = 1
    for (let index = 0; index < count; index += 1) {
      const remainingFloors = draftFloors - startFloor + 1
      const remainingZones = count - index
      const endFloor = startFloor + Math.ceil(remainingFloors / remainingZones) - 1
      generated.push({ name: `Zone ${index + 1}`, startFloor, endFloor })
      startFloor = endFloor + 1
    }
    setZones(generated)
  }

  const updateZone = (index, field, value) => {
    setZones((current) => current.map((zone, zoneIndex) =>
      zoneIndex === index ? { ...zone, [field]: value } : zone))
  }

  const updateComparisonScenario = (index, field, value) => {
    setComparisonScenarios((current) => current.map((scenario, scenarioIndex) =>
      scenarioIndex === index ? { ...scenario, [field]: value } : scenario))
  }

  const addComparisonScenario = () => {
    setComparisonScenarios((current) => [
      ...current,
      createScenarioDraft(`Scenario ${String.fromCharCode(65 + current.length)}`, draftFloors, carCount, zones, occupancy),
    ])
  }

  const removeComparisonScenario = (index) => {
    setComparisonScenarios((current) => current.filter((_, scenarioIndex) => scenarioIndex !== index))
  }

  const runComparison = async () => {
    if (comparisonScenarios.length < 2) {
      setApiError('Add at least two comparison scenarios')
      return
    }

    try {
      const payloadScenarios = comparisonScenarios.map((scenario) => {
        const numFloors = Math.max(2, Number(scenario.numFloors) || DEFAULT_FLOORS)
        let parsedZones
        let parsedOccupancy
        try {
          parsedZones = JSON.parse(scenario.zonesText)
        } catch {
          throw new Error(`Scenario "${scenario.name}" has invalid zones JSON`)
        }
        try {
          parsedOccupancy = JSON.parse(scenario.occupancyText)
        } catch {
          throw new Error(`Scenario "${scenario.name}" has invalid occupancy JSON`)
        }
        parsedZones = normalizeZonesForFloors(parsedZones, numFloors)
        if (!Array.isArray(parsedOccupancy) || parsedOccupancy.length !== numFloors) {
          parsedOccupancy = Array.from({ length: numFloors }, (_, index) => {
            const existing = Array.isArray(parsedOccupancy) ? parsedOccupancy[index] : undefined
            return existing === undefined ? 10 : Math.max(0, Number(existing) || 0)
          })
        }
        return {
          name: scenario.name,
          numFloors,
          numCars: clamp(Number(scenario.numCars) || DEFAULT_CARS, 1, 8),
          zones: parsedZones,
          occupancy: parsedOccupancy,
        }
      })

      setApiError('')
      setComparing(true)
      const response = await fetch('/api/compare', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          completedTripsTarget: Math.max(1, Number(comparisonTargetTrips) || 30),
          scenarios: payloadScenarios,
        }),
      })
      if (!response.ok) {
        const message = await response.text()
        throw new Error(message || `Failed to compare configurations (${response.status})`)
      }

      const result = await response.json()
      setComparisonResults(result.scenarios ?? [])
      setComparisonModalOpen(true)
    } catch (error) {
      setApiError(error instanceof Error ? error.message : 'Failed to compare configurations')
    } finally {
      setComparing(false)
    }
  }

  const generateReport = async () => {
    try {
      setGeneratingReport(true)
      setApiError('')
      const response = await fetch('/api/report', { method: 'POST' })
      if (!response.ok) {
        const message = await response.text()
        throw new Error(message || `Failed to generate report (${response.status})`)
      }
      const result = await response.json()
      setReport(result)
      setReportModalOpen(true)

      const blob = new Blob([result.text], { type: 'text/plain;charset=utf-8' })
      const url = URL.createObjectURL(blob)
      const link = document.createElement('a')
      link.href = url
      link.download = result.filename
      document.body.appendChild(link)
      link.click()
      link.remove()
      URL.revokeObjectURL(url)
    } catch (error) {
      setApiError(error instanceof Error ? error.message : 'Failed to generate report')
    } finally {
      setGeneratingReport(false)
    }
  }

  useEffect(() => {
    if (!comparisonModalOpen) return undefined

    const handleEsc = (event) => {
      if (event.key === 'Escape') {
        setComparisonModalOpen(false)
      }
    }

    window.addEventListener('keydown', handleEsc)
    return () => window.removeEventListener('keydown', handleEsc)
  }, [comparisonModalOpen])

  useEffect(() => {
    if (queuedDoorTrigger && cars.some((car) => car.lastError === 'door_obstruction')) {
      setQueuedDoorTrigger(false)
    }
  }, [cars, queuedDoorTrigger])

  useEffect(() => {
    if (queuedOverloadTrigger && cars.some((car) => car.lastError === 'overloaded' || car.overloaded)) {
      setQueuedOverloadTrigger(false)
    }
  }, [cars, queuedOverloadTrigger])

  useEffect(() => {
    setFireRecallFloorInput(String(fireRecallFloor))
  }, [fireRecallFloor])

  useEffect(() => {
    setFirefighterTargetFloorInput(String(firefighterTargetFloor))
  }, [firefighterTargetFloor])

  useEffect(() => {
    setComparisonTargetTripsInput(String(comparisonTargetTrips))
  }, [comparisonTargetTrips])

  useEffect(() => {
    if (!shouldConnect) {
      socketRef.current?.close()
      return undefined
    }

    const socket = new WebSocket(buildWsUrl())
    socketRef.current = socket

    socket.onopen = () => {
      setRunning(true)
      setApiError('')
    }

    socket.onmessage = (event) => {
      try {
        const payload = JSON.parse(event.data)
        if (!payload || typeof payload !== 'object' || typeof payload.type !== 'string') {
          throw new Error('Invalid WebSocket envelope')
        }
        const { type, data } = payload

        if (type === 'snapshot' || type === 'config_updated' || type === 'mode_updated' || type === 'speed_updated' || type === 'traffic_updated' || type === 'car_status_updated' || type === 'safety_trigger_updated' || type === 'emergency_mode_updated' || type === 'firefighter_dispatch_updated') {
          setFloors(data.numFloors)
          setCarCount(data.cars.length)
          setCars(mapCarStates(data.cars))
          setQueuedDoorTrigger(Boolean(data.queuedDoorObstruction))
          setQueuedOverloadTrigger(Boolean(data.queuedOverload))
          setEmergencyMode(data.emergencyMode ?? 'none')
          setFireRecallFloor(data.fireRecallFloor ?? 1)
          if (data.metrics) setMetrics(data.metrics)
          setAutoMode(data.autoMode)
          setZones(data.zones)
          setOccupancy(data.occupancy)
          setDraftFloors(data.numFloors)
          setDraftFloorsInput(String(data.numFloors))
          setAveragePersonWeight(data.averagePersonWeight ?? 75)
          setAveragePersonWeightInput(String(data.averagePersonWeight ?? 75))
          setSpeed(data.speed ?? 1)
          setTrafficMode(data.trafficMode ?? 'random')
          setFirefighterTargetFloor((current) => Math.max(1, Math.min(data.numFloors, current || 1)))
          setFirefighterTargetFloorInput((current) => {
            const parsed = Number(current)
            return String(Math.max(1, Math.min(data.numFloors, parsed || 1)))
          })
          if (type === 'config_updated') {
            setPendingCalls([])
          }
          return
        }

        if (type === 'tick') {
          setCars(mapCarStates(data.cars))
          if (data.metrics) setMetrics(data.metrics)
          return
        }

        if (type === 'car_arrived') {
          setPendingCalls((calls) => calls.filter((call) =>
            typeof call === 'number' ? call !== data.floor : !call.startsWith(`${data.floor}-`)
          ))
        }

        if (type === 'auto_calls') {
          setPendingCalls((calls) => {
            const nextCalls = [...calls]
            data.floors.forEach((floor) => {
              if (!nextCalls.includes(floor)) nextCalls.push(floor)
            })
            return nextCalls
          })
        }
      } catch {
        setApiError('Received invalid WebSocket data')
      }
    }

    socket.onclose = () => {
      setRunning(false)
      socketRef.current = null
    }

    socket.onerror = () => {
      setApiError('WebSocket connection error')
    }

    return () => {
      socket.close()
      setRunning(false)
      socketRef.current = null
    }
  }, [shouldConnect])

  return (
    <main className="app-shell">
      <aside className="control-panel">
        <div className="control-panel-header">
          <p className="eyebrow">SYSTEM 01</p>
          <h1>Elevator<br />Control</h1>
        </div>
        <div className="control-sections">
          <form className="config-form control-card" onSubmit={applyConfiguration}>
            <h3 className="control-card-title">Building setup</h3>
            <label>
              <span>Elevator cars</span>
              <input name="cars" type="number" min="1" max="8" defaultValue={carCount} />
            </label>
            <label>
              <span>Floors</span>
              <input
                name="floors"
                type="number"
                min="2"
                value={draftFloorsInput}
                onChange={(event) => setDraftFloorsInput(event.target.value)}
                onBlur={(event) => resizeFloorConfig(event.target.value)}
              />
            </label>
            <label>
              <span>Average person weight (kg)</span>
              <input
                name="averagePersonWeight"
                type="number"
                min="20"
                max="250"
                value={averagePersonWeightInput}
                onChange={(event) => setAveragePersonWeightInput(event.target.value)}
                onBlur={(event) => {
                  const value = Math.max(20, Math.min(250, Number(event.target.value) || 75))
                  setAveragePersonWeight(value)
                  setAveragePersonWeightInput(String(value))
                }}
              />
            </label>
            <details className="building-config">
              <summary>Zones & occupancy</summary>
              <div className="zone-helper">
                <label>
                  <span>Auto-create zones</span>
                  <input
                    type="number"
                    min="1"
                    max={draftFloors}
                    value={zoneCount}
                    onChange={(event) => setZoneCount(Number(event.target.value))}
                  />
                </label>
                <button type="button" onClick={generateZones}>Generate ranges</button>
              </div>

              <div className="zone-list">
                {zones.map((zone, index) => (
                  <div className="zone-row" key={`${index}-${zone.startFloor}`}>
                    <input
                      aria-label={`Zone ${index + 1} name`}
                      value={zone.name}
                      onChange={(event) => updateZone(index, 'name', event.target.value)}
                    />
                    <input
                      aria-label={`Zone ${index + 1} start floor`}
                      type="number"
                      min="1"
                      max={draftFloors}
                      value={zone.startFloor}
                      onChange={(event) => updateZone(index, 'startFloor', Number(event.target.value))}
                    />
                    <span>–</span>
                    <input
                      aria-label={`Zone ${index + 1} end floor`}
                      type="number"
                      min="1"
                      max={draftFloors}
                      value={zone.endFloor}
                      onChange={(event) => updateZone(index, 'endFloor', Number(event.target.value))}
                    />
                  </div>
                ))}
              </div>

              <div className="occupancy-list">
                <p>People per floor</p>
                {occupancy.map((people, index) => (
                  <label key={index}>
                    <span>Floor {index + 1}</span>
                    <input
                      type="number"
                      min="0"
                      value={people}
                      onChange={(event) => setOccupancy((current) => current.map((value, floorIndex) =>
                        floorIndex === index ? Math.max(0, Number(event.target.value)) : value))}
                    />
                  </label>
                ))}
              </div>
            </details>

            <button className="apply-button" type="submit">Apply layout</button>
          </form>

          <div className="mode-controls control-card">
            <h3 className="control-card-title">Traffic control</h3>
            <label className="mode-toggle">
              <span>
                <strong>Auto mode</strong>
                <small>{autoMode ? 'Calls generated automatically' : 'Manual call buttons enabled'}</small>
              </span>
              <input
                type="checkbox"
                checked={autoMode}
                onChange={(event) => updateMode(event.target.checked)}
              />
              <span className="toggle-track" aria-hidden="true"><span /></span>
            </label>
          </div>

          <div className="traffic-controls control-card">
            <label htmlFor="traffic-mode">Traffic model</label>
            <select
              id="traffic-mode"
              value={trafficMode}
              onChange={(event) => updateTrafficMode(event.target.value)}
            >
              <option value="random">Complete Random</option>
              <option value="up_peak">Morning Up-Peak</option>
              <option value="lunch">Lunch</option>
              <option value="down_peak">Evening Down-Peak</option>
              <option value="daily">Daily Cycle</option>
            </select>
            {trafficMode === 'daily' && <small>10 simulated minutes per phase</small>}
          </div>

          <div className="speed-controls control-card">
            <span>Simulation speed</span>
            <div className="speed-options" aria-label="Simulation speed">
              {[0.25, 0.5, 1, 2, 5].map((option) => (
                <button
                  type="button"
                  key={option}
                  className={speed === option ? 'selected' : ''}
                  aria-pressed={speed === option}
                  onClick={() => updateSpeed(option)}
                >
                  {option}x
                </button>
              ))}
            </div>
            <small className="speed-time-label" aria-live="polite">
              {(5 * speed).toLocaleString(undefined, { maximumFractionDigits: 2 })} simulated seconds per real second
            </small>
          </div>

          <details className="safety-controls control-card collapsible-card">
            <summary className="control-card-title">Safety triggers</summary>
            <div className="collapsible-content">
              <small>Apply to the next car that stops</small>
              <button
                type="button"
                className={queuedDoorTrigger ? 'queued' : ''}
                onClick={() => triggerSafetyEvent('door-obstruction')}
                aria-pressed={queuedDoorTrigger}
              >
                {queuedDoorTrigger ? 'Door obstruction queued' : 'Trigger door obstruction'}
              </button>
              {cars.some((car) => car.lastError === 'door_obstruction') && (
                <span className="active-safety-status">Door obstruction active</span>
              )}
              <button
                type="button"
                className={queuedOverloadTrigger ? 'queued' : ''}
                onClick={() => triggerSafetyEvent('overload')}
                aria-pressed={queuedOverloadTrigger}
              >
                {queuedOverloadTrigger ? 'Overload queued' : 'Trigger overload'}
              </button>
              {cars.some((car) => car.overloaded || car.lastError === 'overloaded') && (
                <span className="active-safety-status">Overload active</span>
              )}
            </div>
          </details>

          <details className="emergency-controls control-card collapsible-card">
            <summary className="control-card-title">Emergency modes</summary>
            <div className="collapsible-content">
              <small>Manual only · last activated mode wins</small>
              <label>
                <span>Fire recall floor</span>
                <input
                  type="number"
                  min="1"
                  max={floors}
                  value={fireRecallFloorInput}
                  onChange={(event) => setFireRecallFloorInput(event.target.value)}
                  onBlur={(event) => {
                    const value = Math.max(1, Math.min(floors, Number(event.target.value) || 1))
                    setFireRecallFloor(value)
                    setFireRecallFloorInput(String(value))
                  }}
                />
              </label>
              <button
                type="button"
                className={emergencyMode === 'fire_recall' ? 'active' : ''}
                onClick={() => updateEmergencyMode(emergencyMode === 'fire_recall' ? 'none' : 'fire_recall')}
              >
                {emergencyMode === 'fire_recall' ? 'Clear fire recall' : 'Activate fire recall'}
              </button>
              <button
                type="button"
                className={emergencyMode === 'power_failure' ? 'active' : ''}
                onClick={() => updateEmergencyMode(emergencyMode === 'power_failure' ? 'none' : 'power_failure')}
              >
                {emergencyMode === 'power_failure' ? 'Clear power failure' : 'Activate power failure'}
              </button>
              {emergencyMode !== 'none' && (
                <span className="active-safety-status">
                  Active mode: {emergencyMode === 'fire_recall' ? `Fire recall (floor ${fireRecallFloor})` : 'Power failure'}
                </span>
              )}
              <label>
                <span>Firefighter dispatch floor</span>
                <input
                  type="number"
                  min="1"
                  max={floors}
                  value={firefighterTargetFloorInput}
                  onChange={(event) => setFirefighterTargetFloorInput(event.target.value)}
                  onBlur={(event) => {
                    const value = Math.max(1, Math.min(floors, Number(event.target.value) || 1))
                    setFirefighterTargetFloor(value)
                    setFirefighterTargetFloorInput(String(value))
                  }}
                />
              </label>
              <button
                type="button"
                onClick={dispatchFirefighterCar}
                disabled={emergencyMode === 'none'}
              >
                Dispatch firefighter car
              </button>
            </div>
          </details>

          <details className="compare-controls control-card collapsible-card">
            <summary className="control-card-title">Configuration compare</summary>
            <div className="collapsible-content">
              <div className="compare-header">
                <button type="button" onClick={addComparisonScenario}>Add scenario</button>
              </div>
              <label>
                <span>Run until completed trips</span>
                <input
                  type="number"
                  min="1"
                  value={comparisonTargetTripsInput}
                  onChange={(event) => setComparisonTargetTripsInput(event.target.value)}
                  onBlur={(event) => {
                    const value = Math.max(1, Number(event.target.value) || 1)
                    setComparisonTargetTrips(value)
                    setComparisonTargetTripsInput(String(value))
                  }}
                />
              </label>

              <div className="compare-scenarios">
                {comparisonScenarios.map((scenario, index) => (
                  <details key={index} open className="compare-scenario">
                    <summary>{scenario.name || `Scenario ${index + 1}`}</summary>
                    <label>
                      <span>Name</span>
                      <input
                        type="text"
                        value={scenario.name}
                        onChange={(event) => updateComparisonScenario(index, 'name', event.target.value)}
                      />
                    </label>
                    <label>
                      <span>Cars</span>
                      <input
                        type="number"
                        min="1"
                        max="8"
                        value={scenario.numCars}
                        onChange={(event) => updateComparisonScenario(index, 'numCars', event.target.value)}
                      />
                    </label>
                    <label>
                      <span>Floors</span>
                      <input
                        type="number"
                        min="2"
                        value={scenario.numFloors}
                        onChange={(event) => updateComparisonScenario(index, 'numFloors', event.target.value)}
                      />
                    </label>
                    <label>
                      <span>Zones JSON</span>
                      <textarea
                        value={scenario.zonesText}
                        onChange={(event) => updateComparisonScenario(index, 'zonesText', event.target.value)}
                      />
                    </label>
                    <label>
                      <span>Occupancy JSON</span>
                      <textarea
                        value={scenario.occupancyText}
                        onChange={(event) => updateComparisonScenario(index, 'occupancyText', event.target.value)}
                      />
                    </label>
                    {comparisonScenarios.length > 2 && (
                      <button type="button" onClick={() => removeComparisonScenario(index)}>Remove</button>
                    )}
                  </details>
                ))}
              </div>

              <button type="button" className="apply-button" onClick={runComparison} disabled={comparing}>
                {comparing ? 'Comparing…' : 'Run comparison'}
              </button>
              {comparisonResults.length > 0 && (
                <button type="button" className="run-button" onClick={() => setComparisonModalOpen(true)}>
                  View last comparison
                </button>
              )}
            </div>
          </details>
        </div>

        <div className="panel-footer">
          <div className="status-card">
            <div>
              <span className={`status-dot ${running ? 'active' : ''}`} />
              <span>{running ? 'Backend connected' : 'Backend disconnected'}</span>
            </div>
            <strong>{pendingCalls.length} calls</strong>
            {apiError && <small>{apiError}</small>}
          </div>
          <button
            className="run-button"
            type="button"
            onClick={generateReport}
            disabled={generatingReport}
          >
            {generatingReport ? 'Generating…' : 'Generate report'}
          </button>
          <button
            className="run-button"
            type="button"
            onClick={() => setShouldConnect((value) => !value)}
          >
            {shouldConnect ? 'Disconnect' : 'Reconnect'}
          </button>
        </div>
      </aside>

      <section className="visualization" aria-label="Elevator simulation">
        <header className="visual-header">
          <div>
            <p className="eyebrow">LIVE OVERVIEW</p>
            <h2>Building A</h2>
          </div>
          <div className="metrics">
            <span><strong>{floors}</strong> floors</span>
            <span><strong>{carCount}</strong> cars</span>
            <span><strong>{zones.length}</strong> zones</span>
          </div>
        </header>

        <section className="monitoring-strip" aria-label="Elevator monitoring">
          <div className="aggregate-metrics">
            <span><strong>{metrics.aggregate.completedTrips}</strong> trips</span>
            <span><strong>{metrics.aggregate.averageWaitSeconds.toFixed(1)}s</strong> avg wait</span>
            <span><strong>{metrics.aggregate.averageTravelSeconds.toFixed(1)}s</strong> avg travel</span>
            <span><strong>{metrics.aggregate.throughputTripsPerMinute}</strong> trips/min</span>
            <span><strong>{metrics.aggregate.peakThroughputTripsPerMinute}</strong> peak/min</span>
          </div>
          <div className="car-metrics">
            {metrics.cars.map((car) => (
              <span key={car.carId}>
                E{car.carId}: <strong>{car.throughputTripsPerMinute}/min</strong>
                {' · '}{car.averageWaitSeconds.toFixed(1)}s wait
              </span>
            ))}
          </div>
        </section>

        {reportModalOpen && report && (
          <div
            className="report-modal-backdrop"
            onClick={() => setReportModalOpen(false)}
            aria-hidden="true"
          >
            <section
              className="report-modal"
              role="dialog"
              aria-modal="true"
              aria-label="Elevator report"
              onClick={(event) => event.stopPropagation()}
            >
              <header className="report-modal-header">
                <div>
                  <p className="eyebrow">GENERATED REPORT</p>
                  <h3>{report.filename}</h3>
                </div>
                <button type="button" onClick={() => setReportModalOpen(false)} aria-label="Close report">
                  Close
                </button>
              </header>
              <pre className="report-content">{report.text}</pre>
            </section>
          </div>
        )}

        {comparisonModalOpen && comparisonResults.length > 0 && (
          <div
            className="comparison-modal-backdrop"
            onClick={() => setComparisonModalOpen(false)}
            aria-hidden="true"
          >
            <section
              className="comparison-modal"
              role="dialog"
              aria-modal="true"
              aria-label="Comparison results"
              onClick={(event) => event.stopPropagation()}
            >
              <header className="comparison-modal-header">
                <h3>Comparison results</h3>
                <button type="button" onClick={() => setComparisonModalOpen(false)} aria-label="Close comparison results">
                  Close
                </button>
              </header>
              <div className="comparison-results">
                {comparisonResults.map((scenario) => (
                  <article key={scenario.name} className="comparison-card">
                    <h3>{scenario.name}</h3>
                    <p>{scenario.numCars} cars · {scenario.numFloors} floors · {scenario.simulatedSeconds}s simulated</p>
                    <div className="comparison-metrics">
                      <span><strong>{scenario.metrics.aggregate.averageWaitSeconds.toFixed(1)}s</strong> avg wait</span>
                      <span><strong>{scenario.metrics.aggregate.averageTravelSeconds.toFixed(1)}s</strong> avg travel</span>
                      <span><strong>{scenario.metrics.aggregate.throughputTripsPerMinute}</strong> trips/min</span>
                      <span><strong>{scenario.metrics.aggregate.peakThroughputTripsPerMinute}</strong> peak/min</span>
                    </div>
                    <div className="comparison-cars">
                      {scenario.metrics.cars.map((car) => (
                        <span key={car.carId}>
                          E{car.carId}: {car.averageWaitSeconds.toFixed(1)}s wait · {car.averageTravelSeconds.toFixed(1)}s travel
                        </span>
                      ))}
                    </div>
                  </article>
                ))}
              </div>
            </section>
          </div>
        )}

        <div className="building" style={{ '--floors': floors, '--cars': carCount }}>
          <div className="floor-column" aria-label="Floor calls">
            {Array.from({ length: floors }, (_, index) => {
              const floor = floors - index
              const top = ((floors - floor + 0.5) / floors) * 100
              const zone = zones.find((item) => floor >= item.startFloor && floor <= item.endFloor)
              return (
                <div
                  className="floor-call"
                  style={{ top: `${top}%` }}
                  key={floor}
                  title={`${zone?.name ?? 'Unassigned'} · ${occupancy[floor - 1] ?? 0} people`}
                >
                  <span className="floor-meta">
                    <strong>{String(floor).padStart(2, '0')}</strong>
                    <small>{occupancy[floor - 1] ?? 0}p</small>
                  </span>
                  {!autoMode && (
                    <div className="direction-buttons">
                      {floor < floors && (
                        <button
                          type="button"
                          className={pendingCalls.includes(`${floor}-up`) ? 'called' : ''}
                          onClick={() => callElevator(floor, 'up')}
                          aria-label={`Call elevator up from floor ${floor}`}
                        >{pendingCalls.includes(`${floor}-up`) ? '•' : '▲'}</button>
                      )}
                      {floor > 1 && (
                        <button
                          type="button"
                          className={pendingCalls.includes(`${floor}-down`) ? 'called' : ''}
                          onClick={() => callElevator(floor, 'down')}
                          aria-label={`Call elevator down from floor ${floor}`}
                        >{pendingCalls.includes(`${floor}-down`) ? '•' : '▼'}</button>
                      )}
                    </div>
                  )}
                </div>
              )
            })}
          </div>

          <div className="shaft-grid">
            {cars.map((car) => (
              <div className="shaft" key={car.id}>
                {Array.from({ length: floors }, (_, index) => (
                  <div className="floor-line" key={index} />
                ))}
                <div
                  className={`elevator ${car.direction} ${car.doorTimer > 0 ? 'doors-open' : ''} ${car.lastError || car.overloaded || car.outOfOrder ? 'car-error' : ''}`}
                  style={{ top: `${((floors - car.floor + 0.5) / floors) * 100}%` }}
                  aria-label={`Elevator ${car.id} at floor ${car.floor}${car.lastError ? `, error ${car.lastError}` : ''}${car.overloaded ? ', overloaded' : ''}`}
                >
                  <div className="car-top">
                    E{car.id}
                    <span className="assignment-indicator" title={`Elevator ${car.id} active assignments`}>
                      A{car.activeAssignments}
                    </span>
                    {(car.lastError || car.overloaded) && <span className="car-error-badge" title={car.lastError || 'overloaded'}>!</span>}
                  </div>
                  <div className="door left-door" />
                  <div className="door right-door" />
                  <span className="floor-indicator">{car.floor}</span>
                  {(car.currentLoad > 0 || car.ratedLoad > 0) && (
                    <span className={`load-indicator ${car.overloaded ? 'overloaded' : ''}`}>
                      {car.currentLoad}/{car.ratedLoad}
                    </span>
                  )}
                </div>
                {car.outOfOrder && (
                  <div className="shaft-out-of-order-banner">OUT OF ORDER · E{car.id}</div>
                )}
                <button
                  type="button"
                  className={`shaft-status-button ${car.outOfOrder ? 'out-of-order' : ''}`}
                  onClick={() => toggleCarOutOfOrder(car.id, !car.outOfOrder)}
                  aria-pressed={car.outOfOrder}
                >
                  {car.outOfOrder ? `E${car.id} out of order` : `Mark E${car.id} out of order`}
                </button>
              </div>
            ))}
          </div>
        </div>
      </section>
    </main>
  )
}

export default App
