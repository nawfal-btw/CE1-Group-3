import { useCallback, useEffect, useState } from 'react'
import { listAssignments } from '../api/assignments.js'
import AssignmentsTable, { shortId } from '../components/AssignmentsTable.jsx'
import { can, hasRole } from '../permissions.js'
import ErrorMessage from '../components/ErrorMessage.jsx'

// Dashboard for dispatchers and operators. Dispatchers create incidents; both see every
// assignment that still needs attention (GET /ops/assignments returns the active ones) and get
// the buttons their role allows.
export default function DashboardPage({ user, onNewIncident, onOpenIncident, recentIncidents }) {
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
      <h1>{hasRole(user, 'dispatcher') ? 'Dispatcher' : 'Operator'} dashboard</h1>

      {can.createIncident(user) && (
        <>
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
        </>
      )}

      <div className="section-header">
        <h2>Active assignments</h2>
        <button type="button" onClick={reload}>
          Refresh
        </button>
      </div>
      {hasRole(user, 'operator') && (
        <p className="muted">You can answer requests for {user.agencyName} resources. Click an incident to see or edit its description.</p>
      )}
      <ErrorMessage message={error} onDismiss={() => setError('')} />
      <AssignmentsTable user={user} assignments={assignments} onChanged={reload} onOpenIncident={onOpenIncident} />
    </main>
  )
}
