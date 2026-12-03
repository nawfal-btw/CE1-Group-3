import { Fragment, useState } from 'react'
import {
  acceptAssignment,
  cancelAssignment,
  completeAssignment,
  getAssignment,
  rejectAssignment,
} from '../api/assignments.js'

// Which buttons each status shows. It mirrors allowedTransitions in internal/domain/assignments.go.
// The backend still checks every action (and answers 409 if it is not allowed): hiding a button
// here only avoids offering actions that would fail.
const ACTIONS_BY_STATUS = {
  requested: ['accept', 'reject', 'cancel'],
  accepted: ['complete', 'cancel'],
  rejected: [],
  cancelled: [],
  completed: [],
}

// Shows a list of assignments with one row each, and the buttons for the allowed actions.
// After an action succeeds, onChanged(updatedAssignment) is called so the page can reload its list.
export default function AssignmentsTable({ assignments, onChanged, onOpenIncident }) {
  const [busyId, setBusyId] = useState(null) // the assignment whose action is running
  const [error, setError] = useState('')
  const [etaMinutes, setEtaMinutes] = useState({}) // assignment id -> minutes typed in its ETA box
  const [details, setDetails] = useState(null) // the assignment shown in the details panel

  async function run(assignmentId, action) {
    setBusyId(assignmentId)
    setError('')
    try {
      const updated = await action()
      if (details?.id === updated.id) setDetails(updated)
      onChanged(updated)
    } catch (err) {
      // e.g. 409 "cannot change from accepted to rejected" if someone else changed it meanwhile.
      setError(err.message)
    } finally {
      setBusyId(null)
    }
  }

  function accept(assignment) {
    const minutes = etaMinutes[assignment.id]
    const eta = minutes ? new Date(Date.now() + Number(minutes) * 60_000).toISOString() : null
    return run(assignment.id, () => acceptAssignment(assignment.id, eta))
  }

  async function showDetails(assignmentId) {
    if (details?.id === assignmentId) {
      setDetails(null) // clicking again closes the panel
      return
    }
    setError('')
    try {
      setDetails(await getAssignment(assignmentId))
    } catch (err) {
      setError(err.message)
    }
  }

  if (assignments.length === 0) {
    return <p className="muted">No assignments.</p>
  }

  return (
    <>
      {error && (
        <div className="notification error" role="alert">
          <span>{error}</span>
          <button type="button" className="link" onClick={() => setError('')}>
            Dismiss
          </button>
        </div>
      )}

      <table className="table">
        <thead>
          <tr>
            <th>Resource</th>
            {onOpenIncident && <th>Incident</th>}
            <th>Status</th>
            <th>ETA</th>
            <th>Actions</th>
          </tr>
        </thead>
        <tbody>
          {assignments.map((assignment) => {
            const actions = ACTIONS_BY_STATUS[assignment.status] ?? []
            const busy = busyId === assignment.id
            return (
              <Fragment key={assignment.id}>
                <tr>
                  <td className="mono">{shortId(assignment.resourceId)}</td>
                  {onOpenIncident && (
                    <td>
                      <button type="button" className="link mono" onClick={() => onOpenIncident(assignment.incidentId)}>
                        {shortId(assignment.incidentId)}
                      </button>
                    </td>
                  )}
                  <td>
                    <span className={`badge ${assignment.status}`}>{assignment.status}</span>
                  </td>
                  <td>{formatTime(assignment.eta)}</td>
                  <td className="actions-cell">
                    {actions.includes('accept') && (
                      <>
                        <input
                          className="eta-input"
                          type="number"
                          min="1"
                          placeholder="ETA min"
                          title="Optional: minutes until the resource arrives"
                          value={etaMinutes[assignment.id] ?? ''}
                          onChange={(e) => setEtaMinutes({ ...etaMinutes, [assignment.id]: e.target.value })}
                          disabled={busy}
                        />
                        <button type="button" className="primary" disabled={busy} onClick={() => accept(assignment)}>
                          Accept
                        </button>
                      </>
                    )}
                    {actions.includes('reject') && (
                      <button type="button" disabled={busy} onClick={() => run(assignment.id, () => rejectAssignment(assignment.id))}>
                        Reject
                      </button>
                    )}
                    {actions.includes('complete') && (
                      <button type="button" className="primary" disabled={busy} onClick={() => run(assignment.id, () => completeAssignment(assignment.id))}>
                        Complete
                      </button>
                    )}
                    {actions.includes('cancel') && (
                      <button type="button" className="danger" disabled={busy} onClick={() => run(assignment.id, () => cancelAssignment(assignment.id))}>
                        Cancel
                      </button>
                    )}
                    <button type="button" className="link" onClick={() => showDetails(assignment.id)}>
                      {details?.id === assignment.id ? 'Hide' : 'Details'}
                    </button>
                  </td>
                </tr>
                {details?.id === assignment.id && (
                  <tr className="details-row">
                    <td colSpan={onOpenIncident ? 5 : 4}>
                      <AssignmentDetails assignment={details} />
                    </td>
                  </tr>
                )}
              </Fragment>
            )
          })}
        </tbody>
      </table>
    </>
  )
}

// The full record returned by GET /ops/assignments/{id}: who did what and when.
function AssignmentDetails({ assignment }) {
  return (
    <dl className="details">
      <dt>Assignment</dt>
      <dd className="mono">{assignment.id}</dd>
      <dt>Incident</dt>
      <dd className="mono">{assignment.incidentId}</dd>
      <dt>Resource</dt>
      <dd className="mono">{assignment.resourceId}</dd>
      <dt>Requested</dt>
      <dd>
        {formatTime(assignment.requestedAt)} by <span className="mono">{shortId(assignment.requestedBy)}</span>
      </dd>
      <dt>Responded</dt>
      <dd>
        {assignment.respondedAt ? (
          <>
            {formatTime(assignment.respondedAt)} by <span className="mono">{shortId(assignment.respondedBy)}</span>
          </>
        ) : (
          '—'
        )}
      </dd>
      <dt>Ended</dt>
      <dd>{formatTime(assignment.endedAt)}</dd>
    </dl>
  )
}

// The first 8 characters of a UUID are enough to tell rows apart on screen.
export function shortId(id) {
  return id ? id.slice(0, 8) : '—'
}

function formatTime(iso) {
  return iso ? new Date(iso).toLocaleString() : '—'
}
