// Small display helpers shared by the resource and assignment tables.

// The incident's coordinates as { lat, lng }, or null when it has none.
export function incidentOrigin(incident) {
  const location = incident?.location
  return location?.latitude != null && location?.longitude != null
    ? { lat: Number(location.latitude), lng: Number(location.longitude) }
    : null
}

// Great-circle distance in km (haversine) from an { lat, lng } origin to a resource location
// ({ latitude, longitude }), or null when either position is unknown.
export function distanceKm(from, to) {
  if (!from || to?.latitude == null || to?.longitude == null) return null
  const rad = x => x * Math.PI / 180
  const dLat = rad(to.latitude - from.lat), dLng = rad(to.longitude - from.lng)
  const a = Math.sin(dLat / 2) ** 2 + Math.cos(rad(from.lat)) * Math.cos(rad(to.latitude)) * Math.sin(dLng / 2) ** 2
  return 6371 * 2 * Math.asin(Math.sqrt(a))
}

export function formatDistance(km) {
  if (km == null) return null
  return km < 1 ? `${Math.round(km * 1000)} m` : `${km.toFixed(km < 10 ? 1 : 0)} km`
}

// "fire_engine" / "doctorOnBoard" -> "Fire engine" / "Doctor on board"
export function words(text) {
  const spaced = String(text).replace(/_/g, ' ').replace(/([a-z])([A-Z])/g, '$1 $2').toLowerCase()
  return spaced.charAt(0).toUpperCase() + spaced.slice(1)
}

// Relative time: "12 min ago", "in 5 min", "3 h ago", "2 days ago".
export function relative(iso) {
  if (!iso) return ''
  const minutes = Math.round((new Date(iso).getTime() - Date.now()) / 60000)
  const size = Math.abs(minutes)
  const text = size < 60 ? `${size} min` : size < 48 * 60 ? `${Math.round(size / 60)} h` : `${Math.round(size / 1440)} days`
  return minutes > 0 ? `in ${text}` : `${text} ago`
}

// Clock time for today, date and time otherwise.
export function clock(iso) {
  if (!iso) return '—'
  const date = new Date(iso)
  const sameDay = date.toDateString() === new Date().toDateString()
  return sameDay
    ? date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
    : date.toLocaleString([], { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })
}
