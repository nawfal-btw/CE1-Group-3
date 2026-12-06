import { useCallback, useEffect, useState } from 'react'
import { getIncident, getIncidentOptions, patchIncident } from '../api/incidents.js'
import { listIncidentAssignments, requestAssignment } from '../api/assignments.js'
import AssignmentsTable from '../components/AssignmentsTable.jsx'
import EditIncidentForm from '../components/EditIncidentForm.jsx'
import ErrorMessage from '../components/ErrorMessage.jsx'
import { can, editableIncidentFields } from '../permissions.js'

// Resources created by db/seed.sql, offered as suggestions in the resource box.
// TODO: replace with a dropdown filled from GET /api/v1/ops/resources once that endpoint exists.
const SEED_RESOURCES = [
  { id: 'b0000000-0000-0000-0000-000000000001', name: 'Fire Engine 1 (Fire Aalborg)' },
  { id: 'b0000000-0000-0000-0000-000000000002', name: 'Fire Engine 2 (Fire Aalborg)' },
  { id: 'b0000000-0000-0000-0000-000000000003', name: 'Ambulance 12 (Region Nord EMS)' },
  { id: 'b0000000-0000-0000-0000-000000000004', name: 'Ambulance 14 (Region Nord EMS)' },
  { id: 'b0000000-0000-0000-0000-000000000005', name: 'Patrol Car 7 (North Jutland Police)' },
]

// One incident: its details, the edit form (every field for a dispatcher, only the description
// for an operator), the form to request a resource (dispatcher only) and its assignments.
export default function IncidentPage({ user, incidentId, onBack }) {
  const [incident, setIncident] = useState(null)
  const [options, setOptions] = useState(null) // type and priority catalogues, for labels and dropdowns
  const [assignments, setAssignments] = useState([])
  const [resourceId, setResourceId] = useState('')
  const [error, setError] = useState('')
  const [requesting, setRequesting] = useState(false)
  const [editing, setEditing] = useState(false)

  const editableFields = editableIncidentFields(user)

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
    getIncidentOptions()
      .then(setOptions)
      .catch((err) => setError(`Could not load type and priority labels: ${err.message}`))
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

  async function handleSave(changes) {
    setError('')
    try {
      setIncident(await patchIncident(incidentId, changes))
      setEditing(false)
    } catch (err) {
      // e.g. 400 with every validation problem, or 403 if the user may not change a field.
      setError(err.message)
    }
  }

  return (
    <main className="page wide">
      <button type="button" className="link" onClick={onBack}>
        ← Back to dashboard
      </button>
      <div className="section-header">
        <h1>Incident</h1>
        {incident && !editing && editableFields.length > 0 && (
          <button type="button" onClick={() => setEditing(true)}>
            {editableFields.length === 1 ? 'Edit description' : 'Edit incident'}
          </button>
        )}
      </div>

      <ErrorMessage message={error} onDismiss={() => setError('')} />

      {incident && editing && (
        <EditIncidentForm
          incident={incident}
          options={options}
          fields={editableFields}
          onSave={handleSave}
          onCancel={() => {
            setEditing(false)
            setError('')
          }}
        />
      )}

      {incident && !editing && <IncidentDetails incident={incident} options={options} />}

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

function IncidentDetails({ incident, options }) {
  const { location } = incident
  const coordinates = location.latitude !== null && location.longitude !== null ? `${location.latitude}, ${location.longitude}` : null
  return (
    <dl className="details">
      <dt>ID</dt>
      <dd className="mono">{incident.id}</dd>
      <dt>Type</dt>
      <dd>{labelFor(options?.types, incident.type)}</dd>
      <dt>Priority</dt>
      <dd>{labelFor(options?.priorities, incident.priority)}</dd>
      <dt>Status</dt>
      <dd>{incident.status ?? '—'}</dd>
      <dt>Description</dt>
      <dd>{incident.description ?? '—'}</dd>
      <dt>Address</dt>
      <dd>{location.address ?? '—'}</dd>
      <dt>Location description</dt>
      <dd>{location.locationDescription ?? '—'}</dd>
      <dt>Coordinates</dt>
      <dd>{coordinates ?? '—'}</dd>
    </dl>
  )
}

// The label of a catalogue code, e.g. 2 -> "Priority 2". Falls back to the code itself if the
// catalogue has not loaded yet or does not contain it.
function labelFor(entries, code) {
  if (code === null || code === undefined) return '—'
  return entries?.find((entry) => entry.code === code)?.label ?? String(code)
}
