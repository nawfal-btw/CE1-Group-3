import L from 'leaflet'
import 'leaflet/dist/leaflet.css'

const TICK_INTERVAL_MS = 5_000
const MOVE_METERS = 100
const FALLBACK = { latitude: 57.0488, longitude: 9.9217 }

const loginView = document.getElementById('login-view')
const appView = document.getElementById('app-view')
const loginForm = document.getElementById('login-form')
const loginError = document.getElementById('login-error')
const userLabel = document.getElementById('user-label')
const statusEl = document.getElementById('status')
const latEl = document.getElementById('lat')
const lngEl = document.getElementById('lng')
const lastPostEl = document.getElementById('last-post')
const openMapBtn = document.getElementById('open-map-btn')
const logoutBtn = document.getElementById('logout-btn')
const trackingPanel = document.getElementById('tracking-panel')
const mapPanel = document.getElementById('map-panel')

let accessToken = null
let username = null
let current = { ...FALLBACK }
let headingDeg = 40
let tickTimer = null
let map = null
let markers = new Map()
let streamAbort = null
let vehicleIcon = null
let myUserId = null
let routeLine = null
let routePoints = []

function setStatus(text) {
  statusEl.textContent = text
}

function showLoginError(message) {
  loginError.hidden = !message
  loginError.textContent = message || ''
}

function updateCoordsUi() {
  latEl.textContent = current.latitude.toFixed(6)
  lngEl.textContent = current.longitude.toFixed(6)
}

function metersToLatLngDelta(lat, metersNorth, metersEast) {
  const latDelta = metersNorth / 111_320
  const lngDelta = metersEast / (111_320 * Math.cos((lat * Math.PI) / 180))
  return { latDelta, lngDelta }
}

function readNavigatorPosition() {
  return new Promise((resolve) => {
    if (!navigator.geolocation) {
      resolve(null)
      return
    }
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        resolve({
          latitude: pos.coords.latitude,
          longitude: pos.coords.longitude,
        })
      },
      () => resolve(null),
      { enableHighAccuracy: true, timeout: 4000, maximumAge: 2000 },
    )
  })
}

/**
 * Test vehicle drive step: keep a heading, nudge it slightly (like a turn),
 * then move ~MOVE_METERS forward so the marker looks like a driving vehicle.
 * Base position comes from navigator when available, otherwise last simulated point.
 */
function driveVehicleStep(base) {
  // Gentle random steering so the path is not a straight diagonal.
  const steer = (Math.random() * 50) - 25
  headingDeg = (headingDeg + steer + 360) % 360

  const rad = (headingDeg * Math.PI) / 180
  const metersNorth = Math.cos(rad) * MOVE_METERS
  const metersEast = Math.sin(rad) * MOVE_METERS
  const { latDelta, lngDelta } = metersToLatLngDelta(base.latitude, metersNorth, metersEast)

  current = {
    latitude: base.latitude + latDelta,
    longitude: base.longitude + lngDelta,
  }
  updateCoordsUi()
  return current
}

async function login(user, password) {
  const body = new URLSearchParams({
    client_id: 'emergency-api',
    username: user,
    password,
    grant_type: 'password',
  })
  const res = await fetch('/realms/emergency/protocol/openid-connect/token', {
    method: 'POST',
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body,
  })
  if (!res.ok) {
    const text = await res.text()
    throw new Error(text || `Login failed (${res.status})`)
  }
  const data = await res.json()
  if (!data.access_token) {
    throw new Error('No access_token in response')
  }
  return data.access_token
}

async function postLocation() {
  const res = await fetch('/api/v1/ops/locations', {
    method: 'POST',
    headers: {
      Authorization: `Bearer ${accessToken}`,
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      latitude: current.latitude,
      longitude: current.longitude,
    }),
  })
  if (!res.ok) {
    const text = await res.text()
    throw new Error(text || `POST failed (${res.status})`)
  }
  const data = await res.json()
  myUserId = String(data.userId)
  lastPostEl.textContent = new Date().toLocaleTimeString()
  setStatus(`Posted OK · moved ~${MOVE_METERS}m · ${myUserId.slice(0, 8)}…`)
  // Update the map immediately (do not wait only for SSE).
  if (map) {
    upsertMarker(data)
    map.panTo([data.latitude, data.longitude])
  }
  return data
}

async function tickShare() {
  // Call navigator every tick (as requested). Drive continuously from the last
  // simulated point so the marker looks like a vehicle, not GPS jitter.
  const gps = await readNavigatorPosition()
  if (gps && routePoints.length === 1) {
    // Re-anchor once if the first navigator fix arrives late.
    current = gps
  }
  driveVehicleStep(current)
  await postLocation()
}

function stopSharing() {
  if (tickTimer) clearInterval(tickTimer)
  tickTimer = null
}

async function startSharing() {
  stopSharing()
  const gps = await readNavigatorPosition()
  current = gps ?? { ...FALLBACK }
  headingDeg = 40
  routePoints = [[current.latitude, current.longitude]]
  updateCoordsUi()
  setStatus('Sharing started · vehicle sim every 5s')

  try {
    // First fix at navigator (or fallback), then every 5s: navigator + ~100m drive + POST.
    await postLocation()
  } catch (err) {
    setStatus(`POST error: ${err.message}`)
  }

  tickTimer = setInterval(async () => {
    try {
      await tickShare()
    } catch (err) {
      setStatus(`POST error: ${err.message}`)
    }
  }, TICK_INTERVAL_MS)
}

function getVehicleIcon() {
  if (!vehicleIcon) {
    vehicleIcon = L.icon({
      iconUrl: '/vehicle.png',
      iconSize: [48, 48],
      iconAnchor: [24, 24],
      popupAnchor: [0, -20],
    })
  }
  return vehicleIcon
}

function appendRoutePoint(lat, lng) {
  if (!map) return
  routePoints.push([lat, lng])
  if (!routeLine) {
    routeLine = L.polyline(routePoints, {
      color: '#0b6e4f',
      weight: 4,
      opacity: 0.85,
    }).addTo(map)
  } else {
    routeLine.setLatLngs(routePoints)
  }
}

function upsertMarker(loc) {
  const id = String(loc.userId)
  const latLng = [loc.latitude, loc.longitude]
  const existing = markers.get(id)
  if (existing) {
    existing.setLatLng(latLng)
    existing.setPopupContent(
      `user ${id}<br>${loc.latitude.toFixed(5)}, ${loc.longitude.toFixed(5)}<br>heading ${headingDeg.toFixed(0)}°`,
    )
  } else {
    const marker = L.marker(latLng, { icon: getVehicleIcon() }).addTo(map)
    marker.bindPopup(
      `user ${id}<br>${loc.latitude.toFixed(5)}, ${loc.longitude.toFixed(5)}<br>heading ${headingDeg.toFixed(0)}°`,
    )
    markers.set(id, marker)
  }
  if (myUserId && id === myUserId) {
    appendRoutePoint(loc.latitude, loc.longitude)
  }
}

async function loadSnapshot() {
  const res = await fetch('/api/v1/ops/locations', {
    headers: { Authorization: `Bearer ${accessToken}` },
  })
  if (!res.ok) {
    throw new Error(`GET locations failed (${res.status})`)
  }
  const items = await res.json()
  for (const loc of items) {
    upsertMarker(loc)
  }
  if (items.length > 0) {
    const bounds = L.latLngBounds(items.map((l) => [l.latitude, l.longitude]))
    map.fitBounds(bounds.pad(0.35))
  } else {
    map.setView([current.latitude, current.longitude], 15)
  }
}

async function openStream() {
  if (streamAbort) streamAbort.abort()
  streamAbort = new AbortController()

  const res = await fetch('/api/v1/ops/locations/stream', {
    headers: {
      Authorization: `Bearer ${accessToken}`,
      Accept: 'text/event-stream',
    },
    signal: streamAbort.signal,
  })
  if (!res.ok || !res.body) {
    throw new Error(`SSE failed (${res.status})`)
  }

  const reader = res.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''

  ;(async () => {
    try {
      while (true) {
        const { done, value } = await reader.read()
        if (done) break
        buffer += decoder.decode(value, { stream: true })
        const chunks = buffer.split('\n\n')
        buffer = chunks.pop() ?? ''
        for (const chunk of chunks) {
          const line = chunk
            .split('\n')
            .map((l) => l.trim())
            .find((l) => l.startsWith('data:'))
          if (!line) continue
          const json = line.slice(5).trim()
          try {
            const loc = JSON.parse(json)
            upsertMarker(loc)
          } catch {
            // ignore malformed event
          }
        }
      }
    } catch (err) {
      if (err.name !== 'AbortError') {
        setStatus(`Stream error: ${err.message}`)
      }
    }
  })()
}

async function openMap() {
  trackingPanel.hidden = true
  mapPanel.hidden = false
  openMapBtn.disabled = true

  if (!map) {
    map = L.map('map')
    L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png', {
      maxZoom: 19,
      attribution: '&copy; OpenStreetMap',
    }).addTo(map)
  }

  // Leaflet needs a invalidate after becoming visible.
  setTimeout(() => map.invalidateSize(), 0)

  try {
    await loadSnapshot()
    await openStream()
    setStatus('Map open · listening to stream')
  } catch (err) {
    setStatus(`Map error: ${err.message}`)
  }
}

function logout() {
  stopSharing()
  if (streamAbort) streamAbort.abort()
  streamAbort = null
  accessToken = null
  username = null
  markers.forEach((m) => m.remove())
  markers.clear()
  routeLine = null
  routePoints = []
  if (map) {
    map.remove()
    map = null
  }
  openMapBtn.disabled = false
  trackingPanel.hidden = false
  mapPanel.hidden = true
  appView.hidden = true
  loginView.hidden = false
  setStatus('Idle')
  lastPostEl.textContent = '—'
  showLoginError('')
}

loginForm.addEventListener('submit', async (event) => {
  event.preventDefault()
  showLoginError('')
  const user = document.getElementById('username').value.trim()
  const password = document.getElementById('password').value
  try {
    setStatus('Logging in…')
    accessToken = await login(user, password)
    username = user
    userLabel.textContent = `· ${username}`
    loginView.hidden = true
    appView.hidden = false
    await startSharing()
  } catch (err) {
    showLoginError(err.message)
    setStatus('Login failed')
  }
})

openMapBtn.addEventListener('click', () => {
  void openMap()
})

logoutBtn.addEventListener('click', () => {
  logout()
})
