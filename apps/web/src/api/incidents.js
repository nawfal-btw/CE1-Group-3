// All communication with the incident API lives here, so pages never call fetch() directly.
// Paths start with /api: Vite forwards them to the Go API (see vite.config.js).

// GET /api/v1/ops/incidents/options -> { version, types: [{code, label}], priorities: [{code, label}] }
export async function getIncidentOptions() {
  const response = await fetch('/api/v1/ops/incidents/options')
  if (!response.ok) {
    throw new Error(await errorMessage(response))
  }
  return response.json()
}

// POST /api/v1/ops/incidents -> the created incident (with its new id) on 201 Created.
export async function createIncident(incident) {
  const response = await fetch('/api/v1/ops/incidents', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(incident),
  })
  if (!response.ok) {
    throw new Error(await errorMessage(response))
  }
  return response.json()
}

// The API answers errors as JSON, e.g. {"error": "invalid incident\nunknown incident type 999"}.
async function errorMessage(response) {
  const text = (await response.text()).trim()
  try {
    const body = JSON.parse(text)
    if (body.error) {
      return body.error
    }
  } catch {
    // Not JSON (e.g. a proxy error page): fall through and show the raw text.
  }
  return text || `Request failed with status ${response.status}`
}
