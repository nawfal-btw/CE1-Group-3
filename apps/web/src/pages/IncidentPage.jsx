import { useCallback, useEffect, useState } from 'react'
import { getIncident } from '../api/incidents.js'
import { listIncidentAssignments, requestAssignment } from '../api/assignments.js'
import AssignmentsTable from '../components/AssignmentsTable.jsx'

// Resources created by db/seed.sql, offered as suggestions in the resource box.
// TODO: replace with a dropdown filled from GET /api/v1/ops/resources once that endpoint exists.
const SEED_RESOURCES = [
  { id: 'b0000000-0000-0000-0000-000000000001', name: 'Fire Engine 1 (Fire Aalborg)' },
  { id: 'b0000000-0000-0000-0000-000000000002', name: 'Fire Engine 2 (Fire Aalborg)' },
  { id: 'b0000000-0000-0000-0000-000000000003', name: 'Ambulance 12 (Region Nord EMS)' },
  { id: 'b0000000-0000-0000-0000-000000000004', name: 'Ambulance 14 (Region Nord EMS)' },
  { id: 'b0000000-0000-0000-0000-000000000005', name: 'Patrol Car 7 (North Jutland Police)' },
]

// One incident: its details, the form to request a resource (dispatcher action) and its assignments.
export default function IncidentPage({ incidentId, onBack }) {
  const [incident, setIncident] = useState(null)
  const [assignments, setAssignments] = useState([])
  const [resourceId, setResourceId] = useState('')
  const [error, setError] = useState('')
  const [requesting, setRequesting] = useState(false)

  // useCallback keeps the same function between renders, so useEffect below runs only once.
  const reload = useCallback(async () => {
    try {
      const [loadedIncident, list] = await Promise.all([getIncident(incidentId), listIncidentAssignments(incidentId)])
      setIncident(loadedIncident)
      setAssignments(list.assignments)
    } catch (err) {
      setError(err.message)
    }
  }, [incidentId])

  useEffect(() => {
    reload()
  }, [reload])

  async function handleRequest(event) {
    event.preventDefault()
    setError('')
    setRequesting(true)
    try {
      await requestAssignment(incidentId, resourceId.trim())
      setResourceId('')
      await reload()
    } catch (err) {
      // e.g. 409 "resource already has an active assignment" or 404 "resource not found".
      setError(err.message)
    } finally {
      setRequesting(false)
    }
  }

  return (
    <main className="page wide">
      <button type="button" className="link" onClick={onBack}>
        ← Back to dashboard
      </button>
      <h1>Incident</h1>

      {incident && (
        <dl className="details">
          <dt>ID</dt>
          <dd className="mono">{incident.id}</dd>
          <dt>Type / priority</dt>
          <dd>
            {incident.type ?? '—'} / {incident.priority ?? '—'}
          </dd>
          <dt>Description</dt>
          <dd>{incident.description ?? '—'}</dd>
          <dt>Address</dt>
          <dd>{incident.location.address ?? '—'}</dd>
        </dl>
      )}

      {error && (
        <div className="notification error" role="alert">
          <span>{error}</span>
          <button type="button" className="link" onClick={() => setError('')}>
            Dismiss
          </button>
        </div>
      )}

      <h2>Request a resource</h2>
      <form onSubmit={handleRequest} className="inline-form">
        <input
          list="seed-resources"
          placeholder="Resource ID"
          value={resourceId}
          onChange={(e) => setResourceId(e.target.value)}
          required
        />
        <datalist id="seed-resources">
          {SEED_RESOURCES.map((resource) => (
            <option key={resource.id} value={resource.id}>
              {resource.name}
            </option>
          ))}
        </datalist>
        <button type="submit" className="primary" disabled={requesting}>
          {requesting ? 'Requesting…' : 'Request'}
        </button>
      </form>

      <h2>Assignments</h2>
      <AssignmentsTable assignments={assignments} onChanged={reload} />
    </main>
  )
}
