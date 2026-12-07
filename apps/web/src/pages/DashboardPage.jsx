import { useEffect, useState } from 'react'
import { getIncidents } from '../api/incidents.js'

export default function DashboardPage({ notification, onDismissNotification, onNewIncident, onFailure }) {
  const [list, setList] = useState({ status: 'loading', incidents: [] })
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    let active = true
    setList({ status: 'loading', incidents: [] })
    getIncidents()
      .then((incidents) => { if (active) setList({ status: 'loaded', incidents }) })
      .catch((error) => {
        if (active && !onFailure(error)) setList({ status: 'error', incidents: [], message: error.message })
      })
    return () => { active = false }
  }, [attempt, onFailure])

  return (
    <main className="page">
      <h1>Dispatcher dashboard</h1>
      {notification && (
        <div className="notification success" role="status">
          <span>{notification}</span>
          <button type="button" className="link" onClick={onDismissNotification}>Dismiss</button>
        </div>
      )}
      <div className="actions">
        <button type="button" onClick={() => setAttempt((value) => value + 1)} disabled={list.status === 'loading'}>Refresh list</button>
        <button type="button" className="primary" onClick={onNewIncident}>Create new incident</button>
      </div>
      <h2>Incidents</h2>
      {list.status === 'loading' && <p role="status">Loading incidents...</p>}
      {list.status === 'error' && <p role="alert" className="notification error">{list.message}</p>}
      {list.status === 'loaded' && list.incidents.length === 0 && <p className="muted">No incidents have been created yet.</p>}
      {list.status === 'loaded' && (
        <div className="incident-list">
          {list.incidents.map((incident) => (
            <article className="incident" key={incident.id}>
              <h3>Incident {incident.id}</h3>
              <dl>
                <dt>Type</dt><dd>{incident.type ?? 'Not provided'}</dd>
                <dt>Priority</dt><dd>{incident.priority ?? 'Not provided'}</dd>
                <dt>Status</dt><dd>{incident.status ?? 'Not provided'}</dd>
                <dt>Description</dt><dd>{incident.description || 'Not provided'}</dd>
                <dt>Address</dt><dd>{incident.location?.address || 'Not provided'}</dd>
                <dt>Location</dt><dd>{incident.location?.locationDescription || 'Not provided'}</dd>
                <dt>Coordinates</dt><dd>{incident.location?.latitude != null && incident.location?.longitude != null
                  ? `${incident.location.latitude}, ${incident.location.longitude}` : 'Not provided'}</dd>
              </dl>
            </article>
          ))}
        </div>
      )}
    </main>
  )
}
