<script>
  import { onMount } from 'svelte'
  import { EventsOn } from '../wailsjs/runtime/runtime'
  import ResourcePicker from './ResourcePicker.svelte'
  import AssignmentsTable from './AssignmentsTable.svelte'
  import IncidentMap from './IncidentMap.svelte'
  import { byCode, groups, typeName, typePath } from './catalogue.js'
  import { distanceKm, formatDistance, incidentOrigin, relative } from './format.js'

  const bridge = () => window.go?.app?.App
  let profile = null, options = { types: [], priorities: [] }, ready = false, busy = false, error = '', notice = ''
  let operatorNames = {}, agencyNames = {}
  let visibleAgencies = []
  let terminalResourceId = ''
  let incidents = [], selected = null, assignments = [], history = [], incidentCollection = ''
  let queue = []
  let dispatchers = [], resources = [], terminalResource = null
  let view = 'operations', adminTab = 'agency', agency = null, adminResources = [], adminOperators = []
  let includeArchivedResources = false, includeArchivedOperators = false, selectedResource = null, selectedOperator = null
  let create = { ownerUserId: '', type: '', priority: '', description: '', address: '', locationDescription: '', latitude: '', longitude: '' }
  let editingIncident = false, incidentEdit = { type: '', priority: '', description: '', address: '', locationDescription: '', latitude: '', longitude: '' }
  let requestForm = { agencyId: '', types: [], resourceId: '', note: '' }
  let resourceForm = { displayName: '', canonicalType: '', isOperational: true, attributes: '{}' }
  let operatorForm = { username: '', pin: '', name: '', role: 'responder' }, agencyForm = { name: '', description: '', agencyType: '' }
  let incidentStream = null, streamRefreshTimer = null

  function query(values) {
    const out = {}
    for (const [key, value] of Object.entries(values)) {
      const valuesArray = Array.isArray(value) ? value : [value]
      const kept = valuesArray.filter(v => v !== '' && v != null)
      if (kept.length) out[key] = kept.map(String)
    }
    return out
  }
  // Wails may deserialize json.RawMessage before it reaches JavaScript. During
  // browser-only development it can instead arrive as its original JSON string.
  // Accept both bridge representations.
  function decode(response) {
    if (response == null || response === '') return null
    return typeof response === 'string' ? JSON.parse(response) : response
  }
  async function api(method, path, params = {}, body) {
    if (!bridge()) throw new Error('Wails bridge is unavailable. Start the desktop client through Wails.')
    const response = await bridge().Request(method, path, query(params), body === undefined ? null : JSON.stringify(body))
    return decode(response)
  }
  async function perform(work, success = '') {
    busy = true; error = ''; notice = ''
    try { const value = await work(); if (success) notice = success; return value }
    catch (e) {
      error = String(e?.message || e).replace(/^Error:\s*/, '')
      if (/authentication required|not signed in/i.test(error)) { profile = null; selected = null }
      return null
    } finally { busy = false }
  }
  function nullable(value) { return String(value ?? '').trim() || null }
  function updateIncident(local) { if (!local) return; selected = local; incidents = incidents.map(x => x.id === local.id ? local : x) }
  async function startIncidentStream(incidentId = '') {
    const key = incidentId || 'dispatcher'
    if (incidentStream === key || !bridge()?.StartIncidentStream) return
    await bridge().StartIncidentStream(incidentId)
    incidentStream = key
  }
  async function stopIncidentStream() {
    if (bridge()?.StopIncidentStream) await bridge().StopIncidentStream()
    incidentStream = null
  }
  function handleIncidentStream(event) {
    if (!event) return
    const refreshIncidentId = event.incidentId || selected?.id
    // Changes made by someone else are kept until the reload below, which tells whether they concern this user.
    if (event.type === 'incident-invalidated' && event.incidentId && event.actorUserId !== profile?.userID) pendingChanges.push(event)
    clearTimeout(streamRefreshTimer)
    streamRefreshTimer = setTimeout(async () => {
      const changes = pendingChanges; pendingChanges = []
      const known = involvedIncidentIds(), knownQueue = new Set(queue.map(a => a.id))
      await loadIncidents()
      if (refreshIncidentId && selected?.id === refreshIncidentId) await selectIncident({ id: refreshIncidentId })
      if (profile?.role === 'responder') await loadQueue()
      announce(changes, known, knownQueue)
    }, 150)
  }

  // Notification pop-up: only for incidents this user is involved in, never for their own changes.
  let toast = null, pendingChanges = []
  const changeText = { updated: 'was updated', resolve: 'was resolved', cancel: 'was cancelled', close: 'was closed', assignment_requested: 'has new resource requests', assignment_accept: 'a resource accepted its assignment', assignment_reject: 'a resource rejected its assignment', assignment_complete: 'a resource completed its assignment', assignment_cancel: 'a resource allocation was cancelled' }
  function involvedIncidentIds() { return new Set([...incidents.map(i => i.id), ...queue.map(a => a.incidentId)]) }
  function announce(changes, known, knownQueue) {
    if (!changes.length) return
    const involved = involvedIncidentIds()
    const newRequest = queue.find(a => a.status === 'requested' && !knownQueue.has(a.id))
    const messages = []
    for (const change of changes) {
      if (!involved.has(change.incidentId)) continue  // someone else's incident
      const incident = incidents.find(i => i.id === change.incidentId) || Object.values(queueIncidents).find(i => i?.id === change.incidentId)
      const label = `${incident ? typeName(incidentTypesByCode, incident.type) + ' ' : ''}#${change.incidentId.slice(0, 8)}`
      if (newRequest && newRequest.incidentId === change.incidentId) messages.push({ title: 'New assignment request', text: `Your vehicle has been requested for incident ${label}.` })
      else if (!known.has(change.incidentId)) messages.push({ title: 'New incident assigned to you', text: `Incident ${label} is now yours.` })
      else if (change.change?.startsWith('assignment_') && change.change !== 'assignment_requested') messages.push({ title: 'Incident update', text: `Incident ${label}: ${changeText[change.change] || 'an assignment changed'}.` })
      else messages.push({ title: 'Incident update', text: `Incident ${label} ${changeText[change.change] || 'changed'}.` })
    }
    if (!messages.length) return
    const last = messages[messages.length - 1]
    toast = messages.length === 1 ? last : { title: `${messages.length} incident updates`, text: last.text }
  }

  // Clicking the map fills in the address, unless the call-taker typed their own.
  let autoAddress = ''
  async function pickLocation(point) {
    create.latitude = point.lat.toFixed(5); create.longitude = point.lng.toFixed(5)
    if (create.address && create.address !== autoAddress) return
    const picked = `${create.latitude},${create.longitude}`
    try {
      const address = await bridge()?.ReverseGeocode?.(point.lat, point.lng)
      // Only apply it if this is still the last point picked and nobody typed in the meantime.
      if (address && picked === `${create.latitude},${create.longitude}` && (!create.address || create.address === autoAddress)) { create.address = address; autoAddress = address }
    } catch (_) { /* no address: the call-taker types it */ }
  }

  async function start() {
    const me = await perform(() => api('GET', '/me'))
    if (!me) return
    profile = { ...me, role: normalizeRole(me.role) }
	incidentCollection = ''
    const [opt, resourceOpt] = await Promise.all([perform(() => api('GET', '/opt/incident')), perform(() => api('GET', '/opt/resource'))])
    if (opt) options = opt
    if (resourceOpt) resourceTypes = resourceOpt.types
    if (profile.role === 'site-admin') await loadAdmin()
    else {
      if (profile.role === 'call-taker') {
        incidentCollection = '/created'
        await Promise.all([loadIncidents(), loadDispatchers()])
        await startIncidentStream()
      }
      if (profile.role === 'dispatcher') {
        incidentCollection = '/owned'
        await Promise.all([loadIncidents(), loadResources()])
        await startIncidentStream()
      }
      if (profile.role === 'responder') {
		incidentCollection = '/assigned'
        terminalResourceId = await bridge().TerminalResourceID?.() || ''
        if (terminalResourceId) await claimConfiguredTerminal()
		await loadIncidents()
        await loadQueue()
      }
    }
  }
  async function login() { await perform(async () => { await bridge().Login(); await start() }) }
  async function logout() { await stopIncidentStream(); await perform(() => bridge().Logout()); profile = null; selected = null; seen = null; toast = null; pendingChanges = []; view = 'operations' }

  async function loadIncidents() {
    const result = await perform(() => api('GET', `/ops/incidents${incidentCollection}`))
    if (!result) return
    seen ??= Object.fromEntries(result.incidents.map(i => [i.id, i.updatedAtUtc]))  // first load: nothing is new
    incidents = result.incidents
    if (profile.role !== 'dispatcher') return
    // Active assignments of every live incident: they decide "open" vs "in progress" and fill the center table.
    const live = incidents.filter(i => ['open', 'in_progress'].includes(i.status))
    active = (await Promise.all(live.map(i => api('GET', `/ops/incidents/${i.id}/assignments`, { status: ['requested', 'accepted'] }).then(r => r.assignments, () => [])))).flat()
  }
  // Dispatcher console. Phase: open = live without resources, progress = live with resources, then resolved / cancelled.
  let queueIncidents = {}, vehicle = null  // responder: assignment id -> incident; own vehicle
  $: accepted = queue.filter(a => a.status === 'accepted')  // responder phases: idle (no queue) -> requested -> tracking (accepted)
  let seen = null, active = [], picking = false, search = { mode: 'text', text: '', priority: '' }, mapShow = { open: true, progress: true, resolved: true, cancelled: true }
  const phaseNames = { open: 'Open · no resources', progress: 'In progress', resolved: 'Resolved', cancelled: 'Cancelled' }
  const phaseOf = (i, withResources) => ['open', 'in_progress'].includes(i.status) ? (withResources.has(i.id) || i.status === 'in_progress' ? 'progress' : 'open') : i.status === 'cancelled' || i.cancelledAtUtc ? 'cancelled' : 'resolved'
  $: phases = ((withResources) => Object.fromEntries([...incidents, ...Object.values(queueIncidents).filter(Boolean)].map(i => [i.id, phaseOf(i, withResources)])))(new Set(active.map(a => a.incidentId)))
  $: fresh = seen ? new Set(incidents.filter(i => seen[i.id] !== i.updatedAtUtc).map(i => i.id)) : new Set()  // new or changed since last looked at
  $: waiting = incidents.filter(i => phases[i.id] === 'open').length
  $: shown = incidents.filter(i => (!search.priority || i.priority === search.priority) && (!search.text || (search.mode === 'id' ? i.id : search.mode === 'type' ? typePath(incidentTypesByCode, i.type) : `${i.description || ''} ${i.location?.address || ''} ${i.location?.locationDescription || ''}`).toLowerCase().includes(search.text.trim().toLowerCase())))
  $: isConsole = ['dispatcher', 'call-taker'].includes(profile?.role)  // dispatcher and call-taker share the console layout
  $: incidentsById = Object.fromEntries(incidents.map(i => [i.id, i]))
  async function selectIncident(item) {
    if (item.id !== selected?.id) picking = false
    selected = item
    await perform(async () => {
      const detail = await api('GET', `/ops/incidents/${item.id}`)
      if (seen) seen[detail.id] = detail.updatedAtUtc
      const active = profile.role === 'call-taker' ? { assignments: [] } : await api('GET', `/ops/incidents/${item.id}/assignments`, { status: ['requested', 'accepted'] })
      updateIncident(detail); assignments = active.assignments; history = []; editingIncident = false
      incidentEdit = { type: detail.type, priority: detail.priority, description: detail.description || '', address: detail.location?.address || '', locationDescription: detail.location?.locationDescription || '', latitude: detail.location?.latitude ?? '', longitude: detail.location?.longitude ?? '' }
      await resolveOwnerName(detail.ownerUserId)
      if (profile.role === 'dispatcher' && detail.ownerUserId === profile.userID && ['open', 'in_progress'].includes(detail.status)) await loadResources()
    })
  }
  async function resolveIncidentNames(incident) { /* Global operator and agency browsing is intentionally unavailable. */ }
  async function resolveOwnerName(ownerID) { /* Dispatcher names are selected from the directory at creation time. */ }
  async function loadAssignmentHistory() {
    if (!selected || profile.role === 'call-taker') return
    const result = await perform(() => api('GET', `/ops/incidents/${selected.id}/assignments`, { status: ['rejected', 'cancelled', 'completed', 'freed'] }))
    if (result) history = result.assignments
  }
  async function incidentAction(action) {
    if (!selected) return
    const result = await perform(() => api('POST', `/ops/incidents/${selected.id}/transition`, {}, { action }), `Incident ${action}d.`)
    if (result) { updateIncident(result); await selectIncident(result) }
  }
  async function saveIncident() {
    if (!selected) return
    const lat = nullable(incidentEdit.latitude), lng = nullable(incidentEdit.longitude)
    if (!!lat !== !!lng || (lat && (Number(lat) < -90 || Number(lat) > 90 || Number(lng) < -180 || Number(lng) > 180))) { error = 'Coordinates must be supplied together and be valid.'; return }
    const body = {}
    if (incidentEdit.type !== selected.type) body.type = incidentEdit.type
    if (incidentEdit.priority !== selected.priority) body.priority = incidentEdit.priority
    if (incidentEdit.description !== (selected.description || '')) body.description = nullable(incidentEdit.description)
    const location = {}
    if (String(incidentEdit.latitude) !== String(selected.location?.latitude ?? '')) location.latitude = lat ? Number(lat) : null
    if (String(incidentEdit.longitude) !== String(selected.location?.longitude ?? '')) location.longitude = lng ? Number(lng) : null
    if (incidentEdit.address !== (selected.location?.address || '')) location.address = nullable(incidentEdit.address)
    if (incidentEdit.locationDescription !== (selected.location?.locationDescription || '')) location.locationDescription = nullable(incidentEdit.locationDescription)
    if (Object.keys(location).length) body.location = location
    if (!Object.keys(body).length) { editingIncident = false; return }
    const result = await perform(() => api('PATCH', `/ops/incidents/${selected.id}`, {}, body), 'Incident updated.')
    if (result) { updateIncident(result); await selectIncident(result) }
  }
  async function createIncident() {
    const lat = nullable(create.latitude), lng = nullable(create.longitude)
    if (!create.ownerUserId || !create.type || !create.priority || (!!lat !== !!lng) || (lat && (Number(lat) < -90 || Number(lat) > 90 || Number(lng) < -180 || Number(lng) > 180))) {
      error = 'Select an owner, type and priority. Coordinates must be supplied together and be valid.'; return
    }
    const result = await perform(() => api('POST', '/ops/incidents', {}, { ownerUserId: create.ownerUserId, type: create.type, priority: create.priority, description: nullable(create.description), location: { latitude: lat ? Number(lat) : null, longitude: lng ? Number(lng) : null, address: nullable(create.address), locationDescription: nullable(create.locationDescription) } }), 'Incident created.')
    if (result) { create = { ...create, type: '', priority: '', description: '', address: '', locationDescription: '', latitude: '', longitude: '' }; await loadIncidents(); await selectIncident(result) }
  }
  async function loadDispatchers() {
    const result = await perform(() => api('GET', '/ops/dispatchers'))
    if (result) dispatchers = result.dispatchers
  }
  function editMapPoint(event) { const box = event.currentTarget.getBoundingClientRect(); incidentEdit.longitude = ((event.clientX - box.left) / box.width * 360 - 180).toFixed(5); incidentEdit.latitude = (90 - (event.clientY - box.top) / box.height * 180).toFixed(5) }

  async function loadResources() {
    const result = await perform(() => api('GET', '/ops/resources', { agencyId: requestForm.agencyId, type: requestForm.types }))
    if (result) resources = result.resources
  }
  // One POST per resource selected in the ResourcePicker, so one failure does not stop the others.
  // Returns the failures ([{ id, message }]); the picker keeps those selected and shows why.
  async function requestResources(items) {
    const failures = []
    await perform(async () => {
      for (const { resource, note } of items) {
        try { await api('POST', `/ops/incidents/${selected.id}/assignments`, {}, { resourceId: resource.id, requestNote: nullable(note) }) }
        catch (e) { failures.push({ id: resource.id, message: String(e?.message || e).replace(/^Error:\s*/, '') }) }
      }
    })
    await refreshAfterAssignment()
    if (failures.length) error = `${failures.length} of ${items.length} requests failed: see the selected resources.`
    else notice = `${items.length} resource${items.length === 1 ? '' : 's'} requested.`
    return failures
  }
  let resourceTypes = []
  $: incidentTypesByCode = byCode(options.types)
  $: resourceTypesByCode = byCode(resourceTypes)
  // Choosing an incident type fills in its suggested priority; the call-taker can still change it.
  function chooseCreateType(code) { create.type = code; create.priority = incidentTypesByCode[code]?.defaultPriority || create.priority }
  $: resourcesById = Object.fromEntries(resources.map(resource => [resource.id, resource]))
  async function assignmentAction(assignment, action) {
    const result = await perform(() => api('POST', `/ops/assignments/${assignment.id}/transition`, {}, { action }), `Assignment ${action}ed.`)
    if (result) await refreshAfterAssignment()
  }
  async function refreshAfterAssignment() { await loadIncidents(); if (profile.role === 'responder') await loadQueue(); if (selected) await selectIncident(selected) }

  async function loadQueue() {
    const result = await perform(() => api('GET', '/ops/assignments/owned'))
    if (result) {
      queue = result.assignments
      await startIncidentStream()  // every incident change reloads the queue, so new requests show up at once
      // Each queued assignment's incident, and the vehicle this responder is in (name + last position).
      queueIncidents = Object.fromEntries(await Promise.all(queue.map(a => api('GET', `/ops/incidents/${a.incidentId}`).then(i => [a.id, i], () => [a.id, null]))))
      vehicle = await api('GET', '/ops/resources/mine').catch(() => null)
    }
  }
  async function claimConfiguredTerminal() {
    const item = await perform(() => api('PUT', `/ops/resources/${terminalResourceId}/manning`), 'Vehicle terminal session started.')
    if (item) terminalResource = item
  }
  async function releaseConfiguredTerminal() {
    if (!terminalResource) return
    const item = await perform(() => api('DELETE', `/ops/resources/${terminalResource.id}/manning`), 'Vehicle terminal session ended.')
    if (item) terminalResource = null
  }
  async function loadAdmin() { await Promise.all([loadAgency(), loadAdminResources(), loadAdminOperators()]) }
  async function loadAgency() { const value = await perform(() => api('GET', '/site-admin/agency')); if (value) { agency = value; agencyForm = { name: value.name, description: value.description || '', agencyType: value.agencyType } } }
  async function saveAgency() { const body = {}; if (agencyForm.name !== agency.name) body.name = nullable(agencyForm.name); if (agencyForm.description !== (agency.description || '')) body.description = nullable(agencyForm.description); if (agencyForm.agencyType !== agency.agencyType) body.agencyType = nullable(agencyForm.agencyType); if (!Object.keys(body).length) return; const value = await perform(() => api('PATCH', '/site-admin/agency', {}, body), 'Agency updated.'); if (value) { agency = value; agencyForm = { name: value.name, description: value.description || '', agencyType: value.agencyType } } }
  async function loadAdminResources() { const result = await perform(() => api('GET', '/site-admin/agency/resources', { includeArchived: includeArchivedResources })); if (result) adminResources = result.resources }
  async function pickResource(item) { const value = await perform(() => api('GET', `/site-admin/agency/resources/${item.id}`)); if (value) { selectedResource = value; resourceForm = { displayName: value.displayName, canonicalType: value.canonicalType, isOperational: value.operationalStatus === 'operational', attributes: JSON.stringify(value.attributes ?? {}, null, 2) } } }
  function parseAttributes() { try { return JSON.parse(resourceForm.attributes) } catch (_) { error = 'Attributes must be valid JSON.'; return undefined } }
  async function saveResource() { const attributes = parseAttributes(); if (attributes === undefined) return; if (!selectedResource) { const value = await perform(() => api('POST', '/site-admin/agency/resources', {}, { ...resourceForm, attributes }), 'Resource created.'); if (value) { await loadAdminResources(); await pickResource(value) }; return } const body = {}; if (resourceForm.displayName !== selectedResource.displayName) body.displayName = nullable(resourceForm.displayName); if (resourceForm.canonicalType !== selectedResource.canonicalType) body.canonicalType = nullable(resourceForm.canonicalType); if (JSON.stringify(attributes) !== JSON.stringify(selectedResource.attributes ?? {})) body.attributes = attributes; if (resourceForm.isOperational !== (selectedResource.operationalStatus === 'operational')) body.isOperational = resourceForm.isOperational; const value = await perform(() => api('PATCH', `/site-admin/agency/resources/${selectedResource.id}`, {}, body), 'Resource updated.'); if (value) { await loadAdminResources(); await pickResource(value) } }
  async function resourceAction(action) { if (!selectedResource) return; const body = action === 'operational-status' ? { isOperational: resourceForm.isOperational } : undefined; const value = await perform(() => api('POST', `/site-admin/agency/resources/${selectedResource.id}/${action}`, {}, body), 'Resource updated.'); if (value) { await loadAdminResources(); await pickResource(value) } }
  function newResource() { selectedResource = null; resourceForm = { displayName: '', canonicalType: '', isOperational: true, attributes: '{}' } }
  async function loadAdminOperators() { const result = await perform(() => api('GET', '/site-admin/agency/operators', { includeArchived: includeArchivedOperators })); if (result) adminOperators = result.operators }
  async function pickOperator(item) { const value = await perform(() => api('GET', `/site-admin/agency/operators/${item.id}`)); if (value) { selectedOperator = value; operatorForm = { username: '', pin: '', name: value.name, role: value.role } } }
  async function saveOperator() { if (!selectedOperator) { const value = await perform(() => api('POST', '/site-admin/agency/operators', {}, operatorForm), 'Operator created.'); if (value) { await loadAdminOperators(); await pickOperator(value) }; return } const value = await perform(() => api('PATCH', `/site-admin/agency/operators/${selectedOperator.id}`, {}, { name: nullable(operatorForm.name) }), 'Operator updated.'); if (value) { await loadAdminOperators(); await pickOperator(value) } }
  async function operatorAction(action) { if (!selectedOperator) return; const value = await perform(() => api('POST', `/site-admin/agency/operators/${selectedOperator.id}/${action}`), 'Operator updated.'); if (value) { await loadAdminOperators(); await pickOperator(value) } }
  function newOperator() { selectedOperator = null; operatorForm = { username: '', pin: '', name: '', role: 'responder' } }
  function fmt(value) { return value ? new Date(value).toLocaleString() : '—' }
  function normalizeRole(role) { return ({ call_taker: 'call-taker', site_administrator: 'site-admin' })[role] || role }
  function title(role) { return role?.replace(/[_-]/g, ' ') }
  function fieldLabel(key) { return ({ id: 'Incident ID', ownerUserId: 'Owner', ownerAgencyId: 'Owner agency', createdAtUtc: 'Created', updatedAtUtc: 'Updated', resolvedAtUtc: 'Resolved', cancelledAtUtc: 'Cancelled', closedAtUtc: 'Closed', locationDescription: 'Location description', latitude: 'Latitude', longitude: 'Longitude' })[key] || key.replace(/([A-Z])/g, ' $1').replace(/^./, x => x.toUpperCase()) }
  function fieldValue(key, value) { if (value == null) return '—'; if (key.endsWith('AtUtc')) return fmt(value); if (key === 'ownerUserId') return value === profile?.userID ? `${profile.userName} (you)` : operatorNames[value] || dispatchers.find(d => d.id === value)?.name || 'Dispatcher name unavailable'; if (key === 'type') return typePath(incidentTypesByCode, value); if (key === 'ownerAgencyId') return value === profile?.agencyID ? profile.agencyName : agencyNames[value] || 'Assigned agency'; return value }
  $: ownsSelected = selected && profile && selected.ownerUserId === profile.userID
  onMount(() => {
    const unsubscribe = EventsOn('incident-stream', handleIncidentStream)
    start().finally(() => { ready = true })
    return () => { unsubscribe(); clearTimeout(streamRefreshTimer); stopIncidentStream() }
  })
</script>

{#if !ready}<main class="signin"><h1>Emergency Coordination</h1><p>Opening secure desktop workspace…</p></main>
{:else if !profile}<main class="signin"><p class="eyebrow">COORDINATION SYSTEM</p><h1>Emergency Coordination</h1><p>Sign in to open your assigned operational workspace.</p><button on:click={login} disabled={busy}>{busy ? 'Connecting…' : 'Sign in securely'}</button>{#if error}<p class="alert error">{error}</p>{/if}</main>
{:else}<header><div><p class="eyebrow">EMERGENCY COORDINATION</p><strong>{profile.userName}</strong><span>{title(profile.role)} · {profile.agencyName}</span></div><button class="quiet" on:click={logout}>Sign out</button></header>
  <nav>{#if profile.role !== 'site-admin'}{:else}<button class:active={adminTab==='agency'} on:click={()=>adminTab='agency'}>Agency</button><button class:active={adminTab==='resources'} on:click={()=>adminTab='resources'}>Resources</button><button class:active={adminTab==='operators'} on:click={()=>adminTab='operators'}>Operators</button>{/if}</nav>
  {#if error}<p class="alert error">{error}</p>{/if}{#if notice}<p class="alert notice">{notice}</p>{/if}
  {#if toast}<div class="toast" role="status"><div><b>{toast.title}</b><span>{toast.text}</span></div><button class="close" title="Close" aria-label="Close notification" on:click={()=>toast=null}>✕</button></div>{/if}
  {#if profile.role === 'site-admin'}
    <main class="admin">{#if adminTab==='agency'}<section class="card form"><h2>Agency profile</h2><label>Name<input bind:value={agencyForm.name}/></label><label>Description<textarea bind:value={agencyForm.description}></textarea></label><label>Agency type<input bind:value={agencyForm.agencyType}/></label><button on:click={saveAgency}>Save agency</button></section>
    {:else if adminTab==='resources'}<section class="list card"><div class="bar"><h2>Resources</h2><label class="toggle"><input type="checkbox" bind:checked={includeArchivedResources} on:change={()=>loadAdminResources()}/> Include archived</label><button on:click={newResource}>New resource</button></div>{#each adminResources as item}<button class:selected={selectedResource?.id===item.id} class:off={item.operationalStatus!=='operational' || item.availability!=='available'} class="row" on:click={()=>pickResource(item)}><b>{item.displayName}</b><span>{typeName(resourceTypesByCode, item.canonicalType)} · {item.availability} · {item.operationalStatus}</span></button>{/each}</section><section class="card form"><h2>{selectedResource ? 'Edit resource' : 'Create resource'}</h2><label>Display name<input bind:value={resourceForm.displayName}/></label><label>Resource type<select bind:value={resourceForm.canonicalType}><option value="">Select type</option>{#each groups(resourceTypes) as group}<optgroup label={group.label}>{#each group.options as type}<option value={type.code}>{type.name}</option>{/each}</optgroup>{/each}</select></label><label class="toggle"><input type="checkbox" bind:checked={resourceForm.isOperational}/> Operational</label><label>Attributes (JSON)<textarea bind:value={resourceForm.attributes}></textarea></label><button on:click={saveResource}>{selectedResource ? 'Save changes' : 'Create resource'}</button>{#if selectedResource}<div class="actions"><button on:click={()=>resourceAction('operational-status')}>Set operational status</button><button class="danger" on:click={()=>resourceAction('archive')}>Archive</button><button on:click={()=>resourceAction('restore')}>Restore</button></div>{/if}</section>
    {:else}<section class="list card"><div class="bar"><h2>Operators</h2><label class="toggle"><input type="checkbox" bind:checked={includeArchivedOperators} on:change={()=>loadAdminOperators()}/> Include archived</label><button on:click={newOperator}>New operator</button></div>{#each adminOperators as item}<button class:selected={selectedOperator?.id===item.id} class="row" on:click={()=>pickOperator(item)}><b>{item.name}</b><span>{title(item.role)} · {item.availability} · {item.agencyId}</span></button>{/each}</section><section class="card form"><h2>{selectedOperator ? 'Edit operator' : 'Create operator'}</h2>{#if !selectedOperator}<label>Username<input bind:value={operatorForm.username}/></label><label>PIN<input type="password" bind:value={operatorForm.pin}/></label><label>Role<select bind:value={operatorForm.role}><option value="call_taker">call taker</option><option value="dispatcher">dispatcher</option><option value="responder">responder</option><option value="site_administrator">site administrator</option></select></label>{/if}<label>Name<input bind:value={operatorForm.name}/></label><button on:click={saveOperator}>{selectedOperator ? 'Save name' : 'Create operator'}</button>{#if selectedOperator}<div class="actions"><button class="danger" on:click={()=>operatorAction('archive')}>Archive</button><button on:click={()=>operatorAction('restore')}>Restore</button></div>{/if}</section>{/if}</main>
  {:else if profile.role==='responder'}<main class="workspace console responder" class:idle={!queue.length} class:tracking-on={accepted.length}>{#snippet job(a, i, tone)}<div class="job {tone}" class:selected={selected?.id===a.incidentId} on:click={()=>selected = selected?.id===i?.id ? null : i} role="presentation">{#if i}<b>{typeName(incidentTypesByCode, i.type)} · {i.priority}</b><small>#{i.id.slice(0,8)} · {i.location?.address || 'No address'} {#if distanceKm(incidentOrigin(i), vehicle?.location) != null} · {formatDistance(distanceKm(incidentOrigin(i), vehicle.location))} away{/if}</small>{#if i.description}<p>{i.description}</p>{/if}{#if i.location?.locationDescription}<small>{i.location.locationDescription}</small>{/if}{:else}<b>Incident #{a.incidentId.slice(0,8)}</b>{/if}{#if a.requestNote}<p class="note">Dispatcher note: {a.requestNote}</p>{/if}{#if a.status==='requested'}<div class="actions"><button disabled={busy} on:click|stopPropagation={()=>assignmentAction(a,'accept')}>Accept</button><button class="danger" disabled={busy} on:click|stopPropagation={()=>assignmentAction(a,'reject')}>Reject</button></div>{:else}<small class="go">Accepted {relative(a.acceptedAtUtc)} · tracking below</small>{/if}</div>{/snippet}
    <div class="youarein">{#if vehicle}You are in <b>{vehicle.displayName}</b><span>{typeName(resourceTypesByCode, vehicle.canonicalType)} · {vehicle.agencyName}</span>{:else}You are not manning any vehicle{/if}{#if terminalResourceId}{#if terminalResource}<button class="quiet" on:click={releaseConfiguredTerminal}>End terminal session</button>{:else}<button on:click={claimConfiguredTerminal}>Start terminal session</button>{/if}{/if}</div>
    {#if queue.length}<section class="requested"><h2 class="colhead">Requested incident</h2>{#each queue as a (a.id)}{@render job(a, queueIncidents[a.id], a.status==='requested' ? 'open' : 'progress')}{/each}</section>{/if}
    {#if accepted.length}<section class="tracking"><h2 class="colhead">Tracking incident</h2>{#each accepted as a (a.id)}{@const i = queueIncidents[a.id]}<div class="job progress"><b>{i ? typeName(incidentTypesByCode, i.type) : 'Incident'} · #{a.incidentId.slice(0,8)}</b><small>Incident status: {i?.status || '—'} · accepted {relative(a.acceptedAtUtc)}{#if distanceKm(incidentOrigin(i), vehicle?.location) != null} · {formatDistance(distanceKm(incidentOrigin(i), vehicle.location))} to the incident{/if}</small><div class="actions"><button disabled={busy} on:click={()=>assignmentAction(a,'complete')}>Complete</button><button class="danger" disabled={busy} on:click={()=>assignmentAction(a,'cancel')}>Cancel the allocation</button></div></div>{/each}</section>{/if}
    <section class="center"><h2 class="colhead">Map</h2><div class="mapbox"><IncidentMap incidents={[...new Map([...Object.values(queueIncidents), selected].filter(Boolean).map(i=>[i.id,i])).values()]} {phases} selectedId={selected?.id} onSelect={(i)=>selected=i} pin={vehicle?.location ? [vehicle.location.latitude, vehicle.location.longitude] : null}/></div></section>
    <aside class="history"><h2 class="colhead">Incidents</h2>{#each incidents as incident (incident.id)}<button class="incident {phases[incident.id]}" class:selected={selected?.id===incident.id} on:click={()=>selected = selected?.id===incident.id ? null : incident}><b>{typeName(incidentTypesByCode, incident.type)} · {incident.priority}</b><small>#{incident.id.slice(0,8)} · {incident.status} · {incident.location?.address || 'No address'} · {fmt(incident.updatedAtUtc)}</small></button>{:else}<p class="muted">No incidents yet.</p>{/each}</aside></main>
  {:else}<main class="workspace" class:console={isConsole} class:calltaker={profile.role==='call-taker'}>{#if isConsole}<aside><h2 class="colhead">Incidents</h2>
    <div class="search"><select bind:value={search.mode} title="Search by"><option value="text">Description / address</option><option value="type">Type</option><option value="id">ID</option></select><input placeholder="Search…" bind:value={search.text}/><select bind:value={search.priority}><option value="">Any priority</option>{#each options.priorities as priority}<option>{priority}</option>{/each}</select></div>
    <div class="totals"><span><b>{incidents.filter(i=>['open','in_progress'].includes(i.status)).length}</b> active</span><span><b>{incidents.length}</b> total</span><span class="ball" class:ping={fresh.size} title="Incidents still waiting for resources">{waiting}</span></div>
    {#each [['open',['open']],['progress',['progress']],['closed',['resolved','cancelled']]] as [key, members]}{@const list = shown.filter(i=>members.includes(phases[i.id]))}<h3 class="section {key}">{key==='closed' ? 'Closed · resolved / cancelled' : phaseNames[key]}<small>{list.length}</small></h3>{#each list as incident (incident.id)}<button class="incident {phases[incident.id]}" class:selected={selected?.id===incident.id} on:click={()=>selected?.id===incident.id ? (selected=null) : selectIncident(incident)}><b>{typeName(incidentTypesByCode, incident.type)} · {incident.priority}{#if fresh.has(incident.id)}<i class="new">{seen[incident.id] ? 'UPDATED' : 'NEW'}</i>{/if}</b><small>#{incident.id.slice(0,8)} · {incident.location?.address || incident.location?.locationDescription || 'No location'} · {fmt(incident.updatedAtUtc)}</small></button>{/each}{/each}</aside>
    <section class="center"><h2 class="colhead">Map</h2><div class="chips">{#each Object.keys(mapShow) as key}<label class="chip {key}"><input type="checkbox" bind:checked={mapShow[key]}/>{phaseNames[key]}</label>{/each}</div><div class="mapbox"><IncidentMap incidents={incidents.filter(i=>mapShow[phases[i.id]])} {phases} selectedId={selected?.id} onSelect={selectIncident} pin={profile.role==='call-taker' && create.latitude && create.longitude ? [create.latitude, create.longitude] : null} onPick={profile.role==='call-taker' ? pickLocation : null}/></div>
    {#if profile.role==='dispatcher'}<h2 class="colhead">Active assignments</h2><div class="all-assignments">{#each active as a (a.id)}<button class="arow" class:selected={selected?.id===a.incidentId} on:click={()=>selectIncident({id:a.incidentId})}><b>{resourcesById[a.resourceId]?.displayName || a.resourceId.slice(0,8)}</b><span>{typeName(incidentTypesByCode, incidentsById[a.incidentId]?.type || '')} · #{a.incidentId.slice(0,8)}</span><em class={a.status}>{a.status}</em></button>{:else}<p class="muted">No active assignments.</p>{/each}</div>{/if}</section>
  {/if}<section class="detail {isConsole && selected ? `framed ${phases[selected.id] || ''}` : ''}">{#if isConsole}<h2 class="colhead">{selected ? `Incident #${selected.id.slice(0,8)} details` : 'Selected incident details'}</h2>{/if}{#if selected}<div class="info"><div class="bar"><h1>{typeName(incidentTypesByCode, selected.type)} <em>{selected.priority}</em></h1><span class="badge">{selected.status}</span></div><div class="facts">{#each Object.entries(selected) as [key,value]}{#if key !== 'location' && key !== 'createdByUserId'}<div class:wide={key==='description'}><b>{fieldLabel(key)}</b><span>{value && typeof value === 'object' ? JSON.stringify(value) : fieldValue(key, value)}</span></div>{/if}{/each}{#each Object.entries(selected.location || {}) as [key,value]}<div class:wide={key==='locationDescription'}><b>{fieldLabel(key)}</b><span>{fieldValue(key,value)}</span></div>{/each}</div>{#if ownsSelected && selected.status !== 'closed'}<div class="actions"><button class="quiet" on:click={()=>editingIncident=!editingIncident}>{editingIncident ? 'Discard edits' : 'Edit incident'}</button>{#if profile.role==='dispatcher'}{#if selected.status==='open'}<button class="danger" on:click={()=>incidentAction('cancel')}>Cancel incident</button>{:else if selected.status==='in_progress'}<button on:click={()=>incidentAction('resolve')}>Resolve incident</button><button class="danger" on:click={()=>incidentAction('cancel')}>Cancel incident</button>{:else if ['resolved','cancelled'].includes(selected.status)}<button on:click={()=>incidentAction('close')}>Close incident</button>{/if}{/if}</div>{#if editingIncident}<section class="subform edit-incident"><h3>Edit incident</h3><div class="two"><label>Type<select bind:value={incidentEdit.type}>{#each groups(options.types) as group}<optgroup label={group.label}>{#each group.options as type}<option value={type.code}>{type.name}</option>{/each}</optgroup>{/each}</select></label><label>Priority<select bind:value={incidentEdit.priority}>{#each options.priorities as priority}<option>{priority}</option>{/each}</select></label></div><label>Description<textarea bind:value={incidentEdit.description}></textarea></label><label>Address<input bind:value={incidentEdit.address}/></label><label>Location description<input bind:value={incidentEdit.locationDescription}/></label><div class="two"><label>Latitude<input type="number" min="-90" max="90" bind:value={incidentEdit.latitude}/></label><label>Longitude<input type="number" min="-180" max="180" bind:value={incidentEdit.longitude}/></label></div><button class="mapcanvas edit-map" on:click={editMapPoint}><span>Click map to set coordinates</span>{#if incidentEdit.latitude && incidentEdit.longitude}<b style={`left:${(Number(incidentEdit.longitude)+180)/3.6}%;top:${(90-Number(incidentEdit.latitude))/1.8}%`}>●</b>{/if}</button><button on:click={saveIncident}>Save incident</button></section>{/if}{/if}{#if profile.role!=='call-taker'}<section><div class="bar"><h3>Active assignments</h3></div><AssignmentsTable {resourceTypesByCode} {assignments} {resourcesById} incident={selected} role={profile.role} canCancel={ownsSelected} canControl={assignment=>queue.some(item=>item.id===assignment.id)} {busy} onAction={assignmentAction}/></section><section><h3>Assignment history</h3>{#if !history.length}<button on:click={loadAssignmentHistory}>Load assignment history</button>{:else}<AssignmentsTable {resourceTypesByCode} assignments={history} {resourcesById} incident={selected} showActions={false}/>{/if}</section>{/if}</div>{#if profile.role==='dispatcher' && ownsSelected && ['open','in_progress'].includes(selected.status)}<div class="assign"><button class="create-assignment" class:nudge={phases[selected.id]==='open'} on:click={()=>picking=!picking}>{picking ? 'Hide resource picker' : 'Create an assignment'}</button>{#if picking}<section class="subform"><h3>Request resource</h3><div class="two"><label>Agency<select bind:value={requestForm.agencyId} on:change={()=>loadResources()}><option value="">All visible agencies</option>{#each visibleAgencies as agency}<option value={agency.id}>{agency.name}</option>{/each}</select></label><label>Resource type<select value={requestForm.types[0] || ''} on:change={(event)=>{requestForm.types=event.currentTarget.value?[event.currentTarget.value]:[];loadResources()}}><option value="">All resource types</option>{#each [...new Set(resources.map(resource=>resource.canonicalType))] as type}<option value={type}>{typeName(resourceTypesByCode, type)}</option>{/each}</select></label></div><ResourcePicker {resources} {resourceTypesByCode} incident={selected} ownAgencyName={profile.agencyName} {busy} onRequest={requestResources}/></section>{/if}</div>{/if}{:else}<div class="empty">Select an incident to inspect its full details and assignments.</div>{/if}</section>{#if profile.role==='call-taker'}<section class="create-col form"><h2 class="colhead">Create new incident</h2><label>Dispatcher owner<select bind:value={create.ownerUserId}><option value="">Select dispatcher</option>{#each dispatchers as operator}<option value={operator.id}>{operator.name} · {operator.agencyId} · {operator.availability}</option>{/each}</select></label><label>Type<select value={create.type} on:change={(event)=>chooseCreateType(event.currentTarget.value)}><option value="">Select type</option>{#each groups(options.types) as group}<optgroup label={group.label}>{#each group.options as type}<option value={type.code}>{type.name}</option>{/each}</optgroup>{/each}</select></label><label>Priority<select bind:value={create.priority}><option value="">Select priority</option>{#each options.priorities as priority}<option>{priority}</option>{/each}</select>{#if create.priority && create.priority===incidentTypesByCode[create.type]?.defaultPriority}<small class="suggested">suggested for this type</small>{/if}</label><label>Description<textarea bind:value={create.description}></textarea></label><label>Address<input bind:value={create.address}/></label><label>Location description<input bind:value={create.locationDescription}/></label><div class="two"><label>Latitude<input type="number" min="-90" max="90" bind:value={create.latitude}/></label><label>Longitude<input type="number" min="-180" max="180" bind:value={create.longitude}/></label></div><p class="muted">{create.latitude && create.longitude ? `Location ${create.latitude}, ${create.longitude}` : 'Click the map to set the location.'}</p><button on:click={createIncident} disabled={busy}>Create incident</button></section>{/if}</main>{/if}
{/if}
