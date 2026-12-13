// All communication with the assignment API lives here, so pages never call fetch() directly.
// Every function returns the JSON the API sends back; list endpoints return { assignments: [...] }.
import { request } from './http.js'

const OPS = '/api/v1/ops'

// POST /ops/incidents/{incidentId}/assignments — the dispatcher asks for a resource.
export function requestAssignment(incidentId, resourceId) {
  return request('POST', `${OPS}/incidents/${incidentId}/assignments`, { resourceId })
}

// GET /ops/incidents/{incidentId}/assignments — every assignment of one incident.
export function listIncidentAssignments(incidentId) {
  return request('GET', `${OPS}/incidents/${incidentId}/assignments`)
}

// GET /ops/assignments — the active ones (requested or accepted): what needs attention now.
export function listAssignments() {
  return request('GET', `${OPS}/assignments`)
}

// GET /ops/assignments/{assignmentId} — one assignment with all its details.
export function getAssignment(assignmentId) {
  return request('GET', `${OPS}/assignments/${assignmentId}`)
}

// POST /ops/assignments/{assignmentId}/accept — eta is an ISO date string, or null for no ETA.
export function acceptAssignment(assignmentId, eta) {
  return request('POST', `${OPS}/assignments/${assignmentId}/accept`, eta ? { eta } : {})
}

// POST /ops/assignments/{assignmentId}/reject | /cancel | /complete — no body needed.
export function rejectAssignment(assignmentId) {
  return request('POST', `${OPS}/assignments/${assignmentId}/reject`)
}

export function cancelAssignment(assignmentId) {
  return request('POST', `${OPS}/assignments/${assignmentId}/cancel`)
}

export function completeAssignment(assignmentId) {
  return request('POST', `${OPS}/assignments/${assignmentId}/complete`)
}
