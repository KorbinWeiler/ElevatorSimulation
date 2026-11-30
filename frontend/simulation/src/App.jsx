import { useEffect, useRef, useState } from 'react'
import './App.css'

const clamp = (value, min, max) => Math.min(max, Math.max(min, value))
const DEFAULT_FLOORS = 8
const DEFAULT_CARS = 3

const stateToDirection = (state) => {
  if (state === 3) return 'up'
  if (state === 4) return 'down'
  return 'idle'
}

const mapCarStates = (carStates = []) =>
  carStates.map((carState) => ({
    id: carState.id,
    floor: carState.floor,
    doorTimer: carState.state === 1 || carState.state === 2 ? Math.max(carState.counter, 0) : 0,
    direction: stateToDirection(carState.state),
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
  const [apiError, setApiError] = useState('')
  const [shouldConnect, setShouldConnect] = useState(true)
  const [autoMode, setAutoMode] = useState(true)
  const [minAutoCalls, setMinAutoCalls] = useState(1)
  const [maxAutoCalls, setMaxAutoCalls] = useState(3)
  const socketRef = useRef(null)

  const updateMode = async (nextAutoMode, nextMinCalls = minAutoCalls, nextMaxCalls = maxAutoCalls) => {
    const minCalls = Math.min(nextMinCalls, nextMaxCalls)
    const maxCalls = Math.max(nextMinCalls, nextMaxCalls)
    try {
      setApiError('')
      const response = await fetch('/api/mode', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          autoMode: nextAutoMode,
          minAutoCalls: minCalls,
          maxAutoCalls: maxCalls,
        }),
      })
      if (!response.ok) {
        throw new Error(`Failed to update mode (${response.status})`)
      }
      const snapshot = await response.json()
      setAutoMode(snapshot.autoMode)
      setMinAutoCalls(snapshot.minAutoCalls)
      setMaxAutoCalls(snapshot.maxAutoCalls)
    } catch (error) {
      setApiError(error instanceof Error ? error.message : 'Failed to update mode')
    }
  }

  const applyConfiguration = async (event) => {
    event.preventDefault()
    const nextFloors = clamp(Number(event.currentTarget.elements.floors.value) || DEFAULT_FLOORS, 2, 20)
    const nextCars = clamp(Number(event.currentTarget.elements.cars.value) || 3, 1, 8)

    try {
      setApiError('')
      const response = await fetch('/api/config', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
        },
        body: JSON.stringify({ numFloors: nextFloors, numCars: nextCars }),
      })

      if (!response.ok) {
        throw new Error(`Failed to update configuration (${response.status})`)
      }

      const snapshot = await response.json()
      setFloors(snapshot.numFloors)
      setCarCount(snapshot.cars.length)
      setCars(mapCarStates(snapshot.cars))
      setPendingCalls([])
    } catch (error) {
      setApiError(error instanceof Error ? error.message : 'Failed to update configuration')
    }
  }

  const callElevator = async (floor) => {
    try {
      setApiError('')
      const response = await fetch('/api/call', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
        },
        body: JSON.stringify({ floor }),
      })

      if (!response.ok) {
        throw new Error(`Failed to call elevator (${response.status})`)
      }

      setPendingCalls((calls) => (calls.includes(floor) ? calls : [...calls, floor]))
    } catch (error) {
      setApiError(error instanceof Error ? error.message : 'Failed to call elevator')
    }
  }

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
        const { type, data } = payload

        if (type === 'snapshot' || type === 'config_updated' || type === 'mode_updated') {
          setFloors(data.numFloors)
          setCarCount(data.cars.length)
          setCars(mapCarStates(data.cars))
          setAutoMode(data.autoMode)
          setMinAutoCalls(data.minAutoCalls)
          setMaxAutoCalls(data.maxAutoCalls)
          if (type === 'config_updated') {
            setPendingCalls([])
          }
          return
        }

        if (type === 'tick') {
          setCars(mapCarStates(data.cars))
          return
        }

        if (type === 'car_arrived') {
          setPendingCalls((calls) => calls.filter((floor) => floor !== data.floor))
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
        <div>
          <p className="eyebrow">SYSTEM 01</p>
          <h1>Elevator<br />Control</h1>
        </div>

        <form className="config-form" onSubmit={applyConfiguration}>
          <label>
            <span>Elevator cars</span>
            <input name="cars" type="number" min="1" max="8" defaultValue={carCount} />
          </label>
          <label>
            <span>Floors</span>
            <input name="floors" type="number" min="2" max="20" defaultValue={floors} />
          </label>
          <button className="apply-button" type="submit">Apply layout</button>
        </form>

        <div className="mode-controls">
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

          {autoMode && (
            <div className="call-range">
              <label>
                <span>Minimum calls</span>
                <input
                  type="range"
                  min="0"
                  max="8"
                  value={minAutoCalls}
                  onChange={(event) => {
                    const value = Number(event.target.value)
                    const nextMin = Math.min(value, maxAutoCalls)
                    setMinAutoCalls(nextMin)
                    updateMode(true, nextMin, maxAutoCalls)
                  }}
                />
                <strong>{minAutoCalls}</strong>
              </label>
              <label>
                <span>Maximum calls</span>
                <input
                  type="range"
                  min="0"
                  max={floors}
                  value={maxAutoCalls}
                  onChange={(event) => {
                    const value = Number(event.target.value)
                    const nextMax = Math.max(value, minAutoCalls)
                    setMaxAutoCalls(nextMax)
                    updateMode(true, minAutoCalls, nextMax)
                  }}
                />
                <strong>{maxAutoCalls}</strong>
              </label>
            </div>
          )}
        </div>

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
          onClick={() => setShouldConnect((value) => !value)}
        >
          {shouldConnect ? 'Disconnect' : 'Reconnect'}
        </button>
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
          </div>
        </header>

        <div className="building" style={{ '--floors': floors, '--cars': carCount }}>
          <div className="floor-column" aria-label="Floor calls">
            {Array.from({ length: floors }, (_, index) => {
              const floor = floors - index
              const top = ((floors - floor + 0.5) / floors) * 100
              return (
                <div className="floor-call" style={{ top: `${top}%` }} key={floor}>
                  <span>{String(floor).padStart(2, '0')}</span>
                  {!autoMode && (
                    <button
                      type="button"
                      className={pendingCalls.includes(floor) ? 'called' : ''}
                      onClick={() => callElevator(floor)}
                      aria-label={`Call elevator to floor ${floor}`}
                    >{pendingCalls.includes(floor) ? '•' : '+'}</button>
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
                  className={`elevator ${car.direction} ${car.doorTimer > 0 ? 'doors-open' : ''}`}
                  style={{ top: `${((floors - car.floor + 0.5) / floors) * 100}%` }}
                  aria-label={`Elevator ${car.id} at floor ${car.floor}`}
                >
                  <div className="car-top">E{car.id}</div>
                  <div className="door left-door" />
                  <div className="door right-door" />
                  <span className="floor-indicator">{car.floor}</span>
                </div>
              </div>
            ))}
          </div>
        </div>
      </section>
    </main>
  )
}

export default App
