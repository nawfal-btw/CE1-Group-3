import test from 'node:test'
import assert from 'node:assert/strict'
import { getCurrentSession, logout } from './auth.js'
import { createIncident, getIncidents, getIncidentOptions } from './incidents.js'
import { ApiError } from './http.js'

function json(value, status = 200) {
  return new Response(JSON.stringify(value), { status, headers: { 'Content-Type': 'application/json' } })
}

test('session bootstrap reads me with same-origin cookies and no stored credentials', async (t) => {
  const identity = { identityId: 'test-identity', roles: ['dispatcher'] }
  t.mock.method(globalThis, 'fetch', async (path, options) => {
    assert.equal(path, '/auth/me')
    assert.equal(options.credentials, 'same-origin')
    assert.equal(options.cache, 'no-store')
    assert.equal(options.headers, undefined)
    return json(identity)
  })
  assert.deepEqual(await getCurrentSession(), identity)
})

test('session bootstrap preserves unprivileged roles without inventing dispatcher permission', async (t) => {
  t.mock.method(globalThis, 'fetch', async () => json({ identityId: 'test-identity', roles: ['operator'] }))
  assert.deepEqual((await getCurrentSession()).roles, ['operator'])
})

test('malformed identity fails closed', async (t) => {
  t.mock.method(globalThis, 'fetch', async () => json({ roles: 'dispatcher' }))
  await assert.rejects(getCurrentSession(), ApiError)
})

for (const status of [401, 403, 503, 500]) {
  test(`HTTP ${status} remains distinguishable and hides internal response details`, async (t) => {
    t.mock.method(globalThis, 'fetch', async () => new Response('sensitive internal diagnostic', { status }))
    await assert.rejects(getIncidents(), (error) => {
      assert.equal(error.status, status)
      assert.ok(!error.message.includes('sensitive internal diagnostic'))
      return true
    })
  })
}

test('list returns every incident from the API and supports an empty array', async (t) => {
  const incidents = [{ id: 'first-fixture' }, { id: 'second-fixture' }, { id: 'third-fixture' }]
  let count = 0
  t.mock.method(globalThis, 'fetch', async (path, options) => {
    assert.equal(path, '/v1/incident')
    assert.equal(options.credentials, 'same-origin')
    return json(count++ === 0 ? incidents : [])
  })
  assert.deepEqual(await getIncidents(), incidents)
  assert.deepEqual(await getIncidents(), [])
})

test('a non-array list is an explicit error', async (t) => {
  t.mock.method(globalThis, 'fetch', async () => json({ incidents: [] }))
  await assert.rejects(getIncidents(), /could not be read/)
})

test('creation preserves the payload and accepts only confirmed 201', async (t) => {
  const payload = { type: 1, priority: 2, description: 'test fixture', location: { latitude: 0, longitude: 0 } }
  let calls = 0
  t.mock.method(globalThis, 'fetch', async (path, options) => {
    assert.equal(path, '/v1/incident')
    assert.equal(options.method, 'POST')
    assert.equal(options.credentials, 'same-origin')
    assert.equal(options.headers['Content-Type'], 'application/json')
    assert.deepEqual(JSON.parse(options.body), payload)
    assert.equal(options.headers.Origin, undefined) // The browser supplies Origin.
    return json({ id: 'created-fixture', ...payload }, calls++ === 0 ? 201 : 200)
  })
  assert.equal((await createIncident(payload)).id, 'created-fixture')
  await assert.rejects(createIncident(payload), ApiError)
})

test('creation displays backend validation failures without retrying', async (t) => {
  let calls = 0
  t.mock.method(globalThis, 'fetch', async () => {
    calls++
    return new Response('invalid incident\nunknown incident type', { status: 400 })
  })
  await assert.rejects(createIncident({ type: 999, priority: 1, location: {} }), /invalid incident\nunknown incident type/)
  assert.equal(calls, 1)
})

test('network failure is sanitized and writes are never automatically retried', async (t) => {
  let calls = 0
  t.mock.method(globalThis, 'fetch', async () => { calls++; throw new Error('sensitive transport detail') })
  await assert.rejects(createIncident({}), (error) => {
    assert.equal(error.status, 0)
    assert.ok(!error.message.includes('sensitive transport detail'))
    assert.match(error.message, /Check the incident list/)
    return true
  })
  assert.equal(calls, 1)
})

test('logout posts with cookies and confirms 204 only', async (t) => {
  let calls = 0
  t.mock.method(globalThis, 'fetch', async (path, options) => {
    assert.equal(path, '/auth/logout')
    assert.equal(options.method, 'POST')
    assert.equal(options.credentials, 'same-origin')
    return calls++ === 0 ? new Response(null, { status: 204 }) : new Response('internal database detail', { status: 503 })
  })
  assert.equal(await logout(), null)
  await assert.rejects(logout(), (error) => error.status === 503 && !error.message.includes('database detail'))
})

test('catalogue remains the existing public API contract', async (t) => {
  const catalogue = { version: 1, types: [{ code: 1, label: 'Type 1' }], priorities: [{ code: 2, label: 'Priority 2' }] }
  t.mock.method(globalThis, 'fetch', async (path) => {
    assert.equal(path, '/v1/incident/options')
    return json(catalogue)
  })
  assert.deepEqual(await getIncidentOptions(), catalogue)
})

test('an unreadable success response is reported as an error', async (t) => {
  t.mock.method(globalThis, 'fetch', async () => new Response('<html>not JSON</html>', { status: 200 }))
  await assert.rejects(getIncidents(), ApiError)
})
