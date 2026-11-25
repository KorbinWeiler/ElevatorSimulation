import { useEffect, useState } from 'react'
import './App.css'

const clamp = (value, min, max) => Math.min(max, Math.max(min, value))

function App() {
  const [floors, setFloors] = useState(8)
  const [carCount, setCarCount] = useState(3)
  const [pendingCalls, setPendingCalls] = useState([])
  const [running, setRunning] = useState(true)
  const [cars, setCars] = useState(() =>
    Array.from({ length: 3 }, (_, index) => ({
      id: index + 1,
      floor: 1,
      target: null,
      doorTimer: 0,
      direction: 'idle',
    })),
  )

  const applyConfiguration = (event) => {
    event.preventDefault()
    const nextFloors = clamp(Number(event.currentTarget.elements.floors.value) || 8, 2, 20)
    const nextCars = clamp(Number(event.currentTarget.elements.cars.value) || 3, 1, 8)

    setFloors(nextFloors)
    setCarCount(nextCars)
    setPendingCalls([])
    setCars(Array.from({ length: nextCars }, (_, index) => ({
      id: index + 1,
      floor: 1,
      target: null,
      doorTimer: 0,
      direction: 'idle',
    })))
  }

  const callElevator = (floor) => {
    setPendingCalls((calls) => calls.includes(floor) ? calls : [...calls, floor])
  }

  useEffect(() => {
    if (!running) return undefined

    const timer = window.setInterval(() => {
      setCars((previousCars) => {
        let calls = pendingCalls

        return previousCars.map((car) => {
          if (car.doorTimer > 0) {
            const doorTimer = car.doorTimer - 1
            return doorTimer === 0
              ? { ...car, doorTimer: 0, direction: 'idle', target: null }
              : { ...car, doorTimer }
          }

          let target = car.target
          if (target === null && calls.length > 0) {
            target = calls.reduce((closest, call) =>
              Math.abs(call - car.floor) < Math.abs(closest - car.floor) ? call : closest,
            calls[0])
          }

          if (target !== null && target === car.floor) {
            setPendingCalls((current) => current.filter((call) => call !== target))
            return { ...car, target, doorTimer: 2, direction: 'idle' }
          }

          if (target !== null) {
            const step = target > car.floor ? 1 : -1
            return {
              ...car,
              floor: clamp(car.floor + step, 1, floors),
              target,
              direction: step > 0 ? 'up' : 'down',
            }
          }

          return { ...car, direction: 'idle' }
        })
      })

      // Occasionally create a passenger call while demo mode is active.
      if (Math.random() < 0.15) {
        setPendingCalls((calls) => {
          const floor = 1 + Math.floor(Math.random() * floors)
          return calls.includes(floor) ? calls : [...calls, floor]
        })
      }
    }, 700)

    return () => window.clearInterval(timer)
  }, [running, pendingCalls, floors])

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

        <div className="status-card">
          <div>
            <span className={`status-dot ${running ? 'active' : ''}`} />
            <span>{running ? 'Simulation active' : 'Simulation paused'}</span>
          </div>
          <strong>{pendingCalls.length} calls</strong>
        </div>

        <button
          className="run-button"
          type="button"
          onClick={() => setRunning((value) => !value)}
        >
          {running ? 'Pause simulation' : 'Resume simulation'}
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
                  <button
                    type="button"
                    className={pendingCalls.includes(floor) ? 'called' : ''}
                    onClick={() => callElevator(floor)}
                    aria-label={`Call elevator to floor ${floor}`}
                  >{pendingCalls.includes(floor) ? '•' : '+'}</button>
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
