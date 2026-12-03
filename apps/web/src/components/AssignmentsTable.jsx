import { Fragment, useState } from 'react'
import {
  acceptAssignment,
  cancelAssignment,
  completeAssignment,
  getAssignment,
  rejectAssignment,
} from '../api/assignments.js'
import { can } from '../permissions.js'

// Which actions each status allows. It mirrors allowedTransitions in internal/domain/assignments.go.
// A button is shown only if the status allows the action AND the user may do it (permissions.js).
// The backend still checks both (409 for the status, 403 for the user): hiding a button here only
// avoids offering actions that would fail.
const ACTIONS_BY_STATUS = {
  requested: ['accept', 'reject', 'cancel'],
  accepted: ['complete', 'cancel'],
  rejected: [],
  cancelled: [],
  completed: [],
}

// Shows a list of assignments with one row each, and the buttons for the allowed actions.
// After an action succeeds, onChanged(updatedAssignment) is called so the page can reload its list.
export default function AssignmentsTable({ user, assignments, onChanged, onOpenIncident }) {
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
            const allowedByUser = {
              accept: can.respondToAssignment(user, assignment),
              reject: can.respondToAssignment(user, assignment),
              complete: can.completeAssignment(user, assignment),
              cancel: can.cancelAssignment(user),
            }
            const actions = (ACTIONS_BY_STATUS[assignment.status] ?? []).filter((action) => allowedByUser[action])
            // An active assignment this user cannot act on: say who has to (e.g. another agency's operator).
            const waitingOn = actions.length === 0 && assignment.status === 'requested' ? 'Waiting for the resource agency' : null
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
                    {waitingOn && <span className="muted small">{waitingOn}</span>}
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
