<script>
  // Map of the dispatcher's incidents: one circle per incident, coloured by its phase
  // (same colours as the incident list). Clicking a circle selects the incident.
  import { onMount } from 'svelte'
  import L from 'leaflet'
  import 'leaflet/dist/leaflet.css'

  export let incidents = []      // only those with coordinates are drawn
  export let phases = {}         // incident id -> 'open' | 'progress' | 'resolved' | 'cancelled'
  export let selectedId = null
  export let onSelect = (_incident) => {}
  export let pin = null          // [lat, lng] in yellow: the incident being created (call-taker) or the own vehicle (responder)
  export let onPick = null       // when set, clicking the map picks a location: onPick({ lat, lng })

  const colours = { open: '#f97316', progress: '#3b82f6', resolved: '#22c55e', cancelled: '#94a3b8' }
  const home = [57.04, 9.92]  // Aalborg
  let element, map, layer, panned = null

  onMount(() => {
    map = L.map(element, { zoomControl: false }).setView(home, 13)
    L.tileLayer('https://tile.openstreetmap.org/{z}/{x}/{y}.png', { maxZoom: 19, attribution: '© OpenStreetMap' }).addTo(map)
    layer = L.layerGroup().addTo(map)
    map.on('click', e => onPick?.(e.latlng))
    const resize = new ResizeObserver(() => map.invalidateSize())  // redraw tiles when the panel changes size
    resize.observe(element)
    return () => { resize.disconnect(); map.remove() }
  })

  // Redraw every circle when the incidents, their phases or the selection change.
  $: if (layer) draw(incidents, phases, selectedId, pin)
  function draw(list, phaseOf, chosen, yellow) {
    layer.clearLayers()
    const drawPin = () => yellow && L.circleMarker(yellow, { radius: 9, color: '#111827', weight: 3, fillColor: '#facc15', fillOpacity: 1 }).addTo(layer)  // drawn last, on top
    const located = list.filter(i => i.location?.latitude != null && i.location?.longitude != null)
    for (const incident of located) {
      const isChosen = incident.id === chosen
      L.circleMarker([incident.location.latitude, incident.location.longitude], { radius: isChosen ? 11 : 7, color: isChosen ? '#111827' : colours[phaseOf[incident.id]], weight: isChosen ? 3 : 1, fillColor: colours[phaseOf[incident.id]], fillOpacity: .85 })
        .on('click', () => onSelect(incident)).addTo(layer)
    }
    drawPin()
    const target = located.find(i => i.id === chosen)
    if (target && chosen !== panned) { map.setView([target.location.latitude, target.location.longitude], Math.max(map.getZoom(), 14)); panned = chosen }
    if (!chosen && panned) { map.setView(home, 13); panned = null }  // deselected: back to the overview
  }
</script>

<div class="incident-map" bind:this={element}></div>

<style>
  .incident-map { height: 100%; min-height: 260px; border-radius: 8px; background: #0b1220 }
</style>
