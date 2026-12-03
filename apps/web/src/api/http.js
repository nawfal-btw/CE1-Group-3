// Shared helper for every call to the Go API. Paths start with /api: Vite forwards them to the
// API (see vite.config.js), so the browser never makes a cross-origin request.
//
// The user chosen on the login page. DEVELOPMENT ONLY: the API trusts this header
// (see internal/transport/http/dev_auth.go); real login will use a Keycloak session cookie instead.
let devUserId = null

export function setDevUser(userId) {
  devUserId = userId
}

// request() sends the request, and on success returns the parsed JSON.
// On failure it throws an Error whose message is the API's {"error": "..."} text.
export async function request(method, path, body) {
  const options = { method, headers: {} }
  if (devUserId) {
    options.headers['X-Dev-User'] = devUserId
  }
  if (body !== undefined) {
    options.headers['Content-Type'] = 'application/json'
    options.body = JSON.stringify(body)
  }
  const response = await fetch(path, options)
  if (!response.ok) {
    throw new Error(await errorMessage(response))
  }
  return response.json()
}

// The API answers errors as JSON, e.g. {"error": "resource already has an active assignment"}.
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
