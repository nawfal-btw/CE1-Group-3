import { request } from './http.js'

// GET /api/v1/me -> { id, name, agencyId, agencyName, roles: ['dispatcher'] }
export function getMe() {
  return request('GET', '/api/v1/me')
}
