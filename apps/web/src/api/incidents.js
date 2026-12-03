// All communication with the incident API lives here, so pages never call fetch() directly.
import { request } from './http.js'

// GET /api/v1/ops/incidents/options -> { version, types: [{code, label}], priorities: [{code, label}] }
export function getIncidentOptions() {
  return request('GET', '/api/v1/ops/incidents/options')
}

// POST /api/v1/ops/incidents -> the created incident (with its new id) on 201 Created.
export function createIncident(incident) {
  return request('POST', '/api/v1/ops/incidents', incident)
}

// GET /api/v1/ops/incidents/{incidentId} -> one incident.
export function getIncident(incidentId) {
  return request('GET', `/api/v1/ops/incidents/${incidentId}`)
}

// PATCH /api/v1/ops/incidents/{incidentId} — only the fields in `changes` are modified.
export function patchIncident(incidentId, changes) {
  return request('PATCH', `/api/v1/ops/incidents/${incidentId}`, changes)
}
