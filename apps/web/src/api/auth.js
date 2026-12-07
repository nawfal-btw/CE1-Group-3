import { ApiError, requestJSON } from './http.js'

export async function getCurrentSession() {
  const identity = await requestJSON('/auth/me')
  if (!identity || typeof identity.identityId !== 'string' || !identity.identityId ||
      !Array.isArray(identity.roles) || identity.roles.some((role) => typeof role !== 'string')) {
    throw new ApiError(0, 'The authentication service returned an unreadable response.')
  }
  return identity
}

// Login deliberately uses a browser form, not a redirect-following fetch call.
export function logout() {
  return requestJSON('/auth/logout', { method: 'POST' }, 204)
}
