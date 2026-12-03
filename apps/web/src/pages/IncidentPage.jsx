import { useCallback, useEffect, useState } from 'react'
import { getIncident, patchIncident } from '../api/incidents.js'
import { listIncidentAssignments, requestAssignment } from '../api/assignments.js'
import AssignmentsTable from '../components/AssignmentsTable.jsx'
import { can } from '../permissions.js'

// Resources created by db/seed.sql, offered as suggestions in the resource box.
// TODO: replace with a dropdown filled from GET /api/v1/ops/resources once that endpoint exists.
const SEED_RESOURCES = [
  { id: 'b0000000-0000-0000-0000-000000000001', name: 'Fire Engine 1 (Fire Aalborg)' },
  { id: 'b0000000-0000-0000-0000-000000000002', name: 'Fire Engine 2 (Fire Aalborg)' },
  { id: 'b0000000-0000-0000-0000-000000000003', name: 'Ambulance 12 (Region Nord EMS)' },
  { id: 'b0000000-0000-0000-0000-000000000004', name: 'Ambulance 14 (Region Nord EMS)' },
  { id: 'b0000000-0000-0000-0000-000000000005', name: 'Patrol Car 7 (North Jutland Police)' },
]

// One incident: its details, the description editor (dispatcher and operator), the form to request
// a resource (dispatcher only) and its assignments.
export default function IncidentPage({ user, incidentId, onBack }) {
  const [incident, setIncident] = useState(null)
  const [assignments, setAssignments] = useState([])
  const [resourceId, setResourceId] = useState('')
  const [error, setError] = useState('')
  const [requesting, setRequesting] = useState(false)
  const [editingDescription, setEditingDescription] = useState(null) // text being edited, or null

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

  async function saveDescription(event) {
    event.preventDefault()
    setError('')
    try {
      // Only the description is sent, so an operator is allowed to make this change.
      setIncident(await patchIncident(incidentId, { description: editingDescription }))
      setEditingDescription(null)
    } catch (err) {
      setError(err.message)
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
          <dd>
            {editingDescription === null ? (
              <>
                {incident.description ?? '—'}{' '}
                {can.editIncidentDescription(user) && (
                  <button type="button" className="link" onClick={() => setEditingDescription(incident.description ?? '')}>
                    Edit
                  </button>
                )}
              </>
            ) : (
              <form onSubmit={saveDescription} className="inline-form">
                <input value={editingDescription} onChange={(e) => setEditingDescription(e.target.value)} autoFocus />
                <button type="submit" className="primary">
                  Save
                </button>
                <button type="button" onClick={() => setEditingDescription(null)}>
                  Cancel
                </button>
              </form>
            )}
          </dd>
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

      {can.requestAssignment(user) && (
        <>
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
        </>
      )}

      <h2>Assignments</h2>
      <AssignmentsTable user={user} assignments={assignments} onChanged={reload} />
    </main>
  )
}
