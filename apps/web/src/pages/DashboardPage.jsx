import { useCallback, useEffect, useState } from 'react'
import { listAssignments } from '../api/assignments.js'
import AssignmentsTable, { shortId } from '../components/AssignmentsTable.jsx'

// Dispatcher dashboard: create incidents, open the ones created in this session, and act on every
// assignment that still needs attention (GET /ops/assignments returns the active ones).
export default function DashboardPage({ notification, onDismissNotification, onNewIncident, onOpenIncident, recentIncidents }) {
  const [assignments, setAssignments] = useState([])
  const [error, setError] = useState('')

  const reload = useCallback(async () => {
    try {
      const list = await listAssignments()
      setAssignments(list.assignments)
      setError('')
    } catch (err) {
      setError(err.message)
    }
  }, [])

  useEffect(() => {
    reload()
  }, [reload])

  return (
    <main className="page wide">
      <h1>Dispatcher dashboard</h1>

      {notification && (
        <div className="notification success" role="status">
          <span>{notification}</span>
          <button type="button" className="link" onClick={onDismissNotification}>
            Dismiss
          </button>
        </div>
      )}

      <button type="button" className="primary" onClick={onNewIncident}>
        Create new incident
      </button>

      <h2>Incidents created in this session</h2>
      {/* TODO: list incidents from GET /api/v1/ops/incidents once that endpoint exists. */}
      {recentIncidents.length === 0 ? (
        <p className="muted">None yet.</p>
      ) : (
        <ul className="plain-list">
          {recentIncidents.map((incident) => (
            <li key={incident.id}>
              <button type="button" className="link" onClick={() => onOpenIncident(incident.id)}>
                <span className="mono">{shortId(incident.id)}</span> — {incident.description ?? 'no description'}
              </button>
            </li>
          ))}
        </ul>
      )}

      <div className="section-header">
        <h2>Active assignments</h2>
        <button type="button" onClick={reload}>
          Refresh
        </button>
      </div>
      {error && (
        <div className="notification error" role="alert">
          {error}
        </div>
      )}
      <AssignmentsTable assignments={assignments} onChanged={reload} onOpenIncident={onOpenIncident} />
    </main>
  )
}
