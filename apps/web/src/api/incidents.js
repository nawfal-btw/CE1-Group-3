import { ApiError, requestJSON } from './http.js'

// Relative paths keep the browser on the Go application's HTTPS origin.
export function getIncidentOptions() {
  return requestJSON('/v1/incident/options')
}

export async function getIncidents() {
  const incidents = await requestJSON('/v1/incident')
  if (!Array.isArray(incidents)) throw new ApiError(0, 'The incident list could not be read.')
  return incidents
}

// Preserve Paula's payload; only a confirmed 201 constitutes successful creation.
export function createIncident(incident) {
  return requestJSON('/v1/incident', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(incident),
  }, 201)
}
