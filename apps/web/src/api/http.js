// Small shared boundary for the cookie-based API. Never display raw server errors.
export class ApiError extends Error {
  constructor(status, message) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

export async function requestJSON(path, options = {}, expectedStatus = 200) {
  let response
  try {
    response = await fetch(path, { credentials: 'same-origin', cache: 'no-store', ...options })
  } catch {
    throw new ApiError(0, options.method === 'POST' && path === '/v1/incident'
      ? 'We could not confirm the request. Check the incident list before submitting again.'
      : 'Unable to reach the service. Please try again later.')
  }

  if (response.status !== expectedStatus) {
    let message = 'The request could not be completed. Please try again later.'
    if (response.status === 401) message = 'Your session has ended. Please log in again.'
    if (response.status === 403) message = 'Access denied. You do not have permission to perform this action.'
    if (response.status === 503) message = 'The service is temporarily unavailable. Please try again later.'
    // Only the existing incident-validation response is suitable for display.
    if (response.status === 400 && path === '/v1/incident' && options.method === 'POST') {
      message = (await response.text()).trim().slice(0, 1000) || 'Please check the incident details.'
    }
    throw new ApiError(response.status, message)
  }
  if (expectedStatus === 204) return null
  try {
    return await response.json()
  } catch {
    throw new ApiError(0, 'The service returned an unreadable response. Please check the incident list before submitting again.')
  }
}
