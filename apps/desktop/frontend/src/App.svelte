<script>
  import { onMount } from 'svelte'
  import { EventsOn } from '../wailsjs/runtime/runtime'

  const bridge = () => window.go?.app?.App
  const activeStatuses = ['open', 'in_progress', 'cancelled']
  let profile = null, options = { types: [], priorities: [] }, ready = false, busy = false, error = '', notice = ''
  let locked = false, lastActivity = Date.now()
  let operatorNames = {}, agencyNames = {}
  let visibleAgencies = [], filterMenu = null
  let incidents = [], selected = null, assignments = [], history = []
  let incidentFilters = { status: [...activeStatuses], priority: [], type: [], agencyId: '' }
  let queue = [], queueFilters = { incidentId: '', resourceId: '', agencyId: '' }
  let dispatchers = [], resources = [], terminalResources = []
  let view = 'operations', adminTab = 'agency', agency = null, adminResources = [], adminOperators = []
  let includeArchivedResources = false, includeArchivedOperators = false, selectedResource = null, selectedOperator = null
  let create = { ownerUserId: '', type: '', priority: '', description: '', address: '', locationDescription: '', latitude: '', longitude: '' }
  let editingIncident = false, incidentEdit = { type: '', priority: '', description: '', address: '', locationDescription: '', latitude: '', longitude: '' }
  let requestForm = { agencyId: '', types: [], resourceId: '', note: '' }
  let resourceForm = { displayName: '', canonicalType: '', isOperational: true, tailscaleNodeId: '', attributes: '{}' }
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
      if (/session_locked/.test(error)) { stopIncidentStream(); locked = true; profile = null; selected = null; assignments = []; history = []; queue = []; incidents = [] }
      if (/authentication required|not signed in/i.test(error)) { stopIncidentStream(); profile = null; selected = null }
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
    clearTimeout(streamRefreshTimer)
    incidentStream = null
  }
  function handleIncidentStream(event) {
    if (!event || !profile || locked) return
    if (event.type === 'session-locked' || event.type === 'session-ended') {
      locked = event.type === 'session-locked'; profile = null; selected = null; assignments = []; history = []; queue = []; incidents = []
      stopIncidentStream(); return
    }
    if (event.type === 'access-revoked') {
      if (selected?.id === event.incidentId) { selected = null; assignments = []; history = [] }
      stopIncidentStream(); loadQueue()
      return
    }
    const refreshIncidentId = event.incidentId || selected?.id
    clearTimeout(streamRefreshTimer)
    streamRefreshTimer = setTimeout(async () => {
      if (!profile || locked) return
      await loadIncidents()
      if (refreshIncidentId && selected?.id === refreshIncidentId) await selectIncident({ id: refreshIncidentId })
      if (profile?.role === 'responder') await loadQueue()
    }, 150)
  }

  async function start() {
    const me = await perform(() => api('GET', '/me'))
    if (!me) return
    profile = { ...me, role: normalizeRole(me.role) }
    const opt = await perform(() => api('GET', '/opt/incident'))
    if (opt) options = { types: opt.Types, priorities: opt.Priorities }
    if (profile.role === 'site-admin') await loadAdmin()
    else {
      await loadIncidents()
      if (profile.role === 'dispatcher') await startIncidentStream()
      if (profile.role === 'responder') {
        await Promise.all([loadQueue(), loadTerminals()])
      }
    }
  }
  async function login() { await perform(async () => { await bridge().Login(); await start() }) }
  async function unlock() { await perform(async () => { await bridge().Unlock(); locked = false; lastActivity = Date.now(); await start() }) }
  async function logout() { await stopIncidentStream(); if (await perform(async () => { await bridge().Logout(); return true })) { locked = false; profile = null; selected = null; view = 'operations' } }
  function activity(event) {
    if (!event.isTrusted || !profile || locked || Date.now() - lastActivity < 60000) return
    lastActivity = Date.now()
    perform(() => api('POST', '/auth/activity'))
  }

  async function loadIncidents() {
    const result = await perform(() => api('GET', '/ops/incidents', incidentFilters))
    if (result) incidents = result.incidents
  }
  async function selectIncident(item) {
    selected = item
    await perform(async () => {
      const detail = await api('GET', `/ops/incidents/${item.id}`)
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
    if (result) { view = 'operations'; await loadIncidents(); await selectIncident(result) }
  }
  async function loadDispatchers() {
    const result = await perform(() => api('GET', '/ops/dispatchers'))
    if (result) dispatchers = result.dispatchers
  }
  function mapPoint(event) { const box = event.currentTarget.getBoundingClientRect(); create.longitude = ((event.clientX - box.left) / box.width * 360 - 180).toFixed(5); create.latitude = (90 - (event.clientY - box.top) / box.height * 180).toFixed(5) }
  function editMapPoint(event) { const box = event.currentTarget.getBoundingClientRect(); incidentEdit.longitude = ((event.clientX - box.left) / box.width * 360 - 180).toFixed(5); incidentEdit.latitude = (90 - (event.clientY - box.top) / box.height * 180).toFixed(5) }

  async function loadResources() {
    const result = await perform(() => api('GET', '/ops/resources', { agencyId: requestForm.agencyId, type: requestForm.types }))
    if (result) resources = result.resources
  }
  async function requestResource() {
    if (!selected || !requestForm.resourceId) { error = 'Choose an available resource.'; return }
    const result = await perform(() => api('POST', `/ops/incidents/${selected.id}/assignments`, {}, { resourceId: requestForm.resourceId, requestNote: nullable(requestForm.note) }), 'Resource requested.')
    if (result) { requestForm.resourceId = ''; requestForm.note = ''; await selectIncident(selected) }
  }
  async function assignmentAction(assignment, action) {
    const result = await perform(() => api('POST', `/ops/assignments/${assignment.id}/transition`, {}, { action }), `Assignment ${action}ed.`)
    if (result) await refreshAfterAssignment()
  }
  async function refreshAfterAssignment() {
    if (profile.role === 'responder') {
      await loadQueue(); await loadIncidents()
      if (selected && !incidents.some(item => item.id === selected.id)) { selected = null; assignments = []; history = [] }
    }
    if (selected) await selectIncident(selected)
  }

  async function loadQueue() {
    const result = await perform(() => api('GET', '/ops/assignments', { ...queueFilters, status: ['requested', 'accepted', 'completed'] }))
    if (result) {
      queue = result.assignments
      const accepted = queue.find(item => item.status === 'accepted')
      if (accepted) await startIncidentStream(accepted.incidentId)
      else if (incidentStream && incidentStream !== 'dispatcher') await stopIncidentStream()
    }
  }
  async function loadTerminals() {
    terminalResources = []
    const result = await perform(() => api('GET', '/ops/resources/terminal'))
    if (result) terminalResources = [result]
  }
  async function man(resource, on) { const item = await perform(() => api(on ? 'PUT' : 'DELETE', `/ops/resources/${resource.id}/manning`), on ? 'Terminal session started.' : 'Terminal session ended.'); if (item) terminalResources = terminalResources.map(x => x.id === item.id ? item : x) }
  async function loadAdmin() { await Promise.all([loadAgency(), loadAdminResources(), loadAdminOperators()]) }
  async function loadAgency() { const value = await perform(() => api('GET', '/site-admin/agency')); if (value) { agency = value; agencyForm = { name: value.name, description: value.description || '', agencyType: value.agencyType } } }
  async function saveAgency() { const body = {}; if (agencyForm.name !== agency.name) body.name = nullable(agencyForm.name); if (agencyForm.description !== (agency.description || '')) body.description = nullable(agencyForm.description); if (agencyForm.agencyType !== agency.agencyType) body.agencyType = nullable(agencyForm.agencyType); if (!Object.keys(body).length) return; const value = await perform(() => api('PATCH', '/site-admin/agency', {}, body), 'Agency updated.'); if (value) { agency = value; agencyForm = { name: value.name, description: value.description || '', agencyType: value.agencyType } } }
  async function loadAdminResources() { const result = await perform(() => api('GET', '/site-admin/agency/resources', { includeArchived: includeArchivedResources })); if (result) adminResources = result.resources }
  async function pickResource(item) { const value = await perform(() => api('GET', `/site-admin/agency/resources/${item.id}`)); if (value) { selectedResource = value; resourceForm = { displayName: value.displayName, canonicalType: value.canonicalType, isOperational: value.operationalStatus === 'operational', tailscaleNodeId: value.tailscaleNodeId || '', attributes: JSON.stringify(value.attributes ?? {}, null, 2) } } }
  function parseAttributes() { try { return JSON.parse(resourceForm.attributes) } catch (_) { error = 'Attributes must be valid JSON.'; return undefined } }
  async function saveResource() { const attributes = parseAttributes(); if (attributes === undefined) return; if (!selectedResource) { const value = await perform(() => api('POST', '/site-admin/agency/resources', {}, { ...resourceForm, tailscaleNodeId: nullable(resourceForm.tailscaleNodeId), attributes }), 'Resource created.'); if (value) { await loadAdminResources(); await pickResource(value) }; return } const body = {}; if (resourceForm.tailscaleNodeId !== (selectedResource.tailscaleNodeId || '')) body.tailscaleNodeId = nullable(resourceForm.tailscaleNodeId); if (resourceForm.displayName !== selectedResource.displayName) body.displayName = nullable(resourceForm.displayName); if (resourceForm.canonicalType !== selectedResource.canonicalType) body.canonicalType = nullable(resourceForm.canonicalType); if (JSON.stringify(attributes) !== JSON.stringify(selectedResource.attributes ?? {})) body.attributes = attributes; if (resourceForm.isOperational !== (selectedResource.operationalStatus === 'operational')) body.isOperational = resourceForm.isOperational; const value = await perform(() => api('PATCH', `/site-admin/agency/resources/${selectedResource.id}`, {}, body), 'Resource updated.'); if (value) { await loadAdminResources(); await pickResource(value) } }
  async function resourceAction(action) { if (!selectedResource) return; const body = action === 'operational-status' ? { isOperational: resourceForm.isOperational } : undefined; const value = await perform(() => api('POST', `/site-admin/agency/resources/${selectedResource.id}/${action}`, {}, body), 'Resource updated.'); if (value) { await loadAdminResources(); await pickResource(value) } }
  function newResource() { selectedResource = null; resourceForm = { displayName: '', canonicalType: '', isOperational: true, tailscaleNodeId: '', attributes: '{}' } }
  async function loadAdminOperators() { const result = await perform(() => api('GET', '/site-admin/agency/operators', { includeArchived: includeArchivedOperators })); if (result) adminOperators = result.operators }
  async function pickOperator(item) { const value = await perform(() => api('GET', `/site-admin/agency/operators/${item.id}`)); if (value) { selectedOperator = value; operatorForm = { username: '', pin: '', name: value.name, role: value.role } } }
  async function saveOperator() { if (!selectedOperator) { const value = await perform(() => api('POST', '/site-admin/agency/operators', {}, operatorForm), 'Operator created.'); if (value) { await loadAdminOperators(); await pickOperator(value) }; return } const value = await perform(() => api('PATCH', `/site-admin/agency/operators/${selectedOperator.id}`, {}, { name: nullable(operatorForm.name) }), 'Operator updated.'); if (value) { await loadAdminOperators(); await pickOperator(value) } }
  async function operatorAction(action) { if (!selectedOperator) return; const value = await perform(() => api('POST', `/site-admin/agency/operators/${selectedOperator.id}/${action}`), 'Operator updated.'); if (value) { await loadAdminOperators(); await pickOperator(value) } }
  function newOperator() { selectedOperator = null; operatorForm = { username: '', pin: '', name: '', role: 'responder' } }
  function fmt(value) { return value ? new Date(value).toLocaleString() : '—' }
  function normalizeRole(role) { return ({ call_taker: 'call-taker', site_administrator: 'site-admin' })[role] || role }
  function title(role) { return role?.replace(/[_-]/g, ' ') }
  function fieldLabel(key) { return ({ id: 'Incident ID', ownerUserId: 'Owner', ownerAgencyId: 'Owner agency', createdAtUtc: 'Created', updatedAtUtc: 'Updated', resolvedAtUtc: 'Resolved', cancelledAtUtc: 'Cancelled', closedAtUtc: 'Closed', locationDescription: 'Location description', latitude: 'Latitude', longitude: 'Longitude' })[key] || key.replace(/([A-Z])/g, ' $1').replace(/^./, x => x.toUpperCase()) }
  function fieldValue(key, value) { if (value == null) return '—'; if (key.endsWith('AtUtc')) return fmt(value); if (key === 'ownerUserId') return value === profile?.userID ? `${profile.userName} (you)` : operatorNames[value] || 'Dispatcher name unavailable'; if (key === 'ownerAgencyId') return value === profile?.agencyID ? profile.agencyName : agencyNames[value] || 'Assigned agency'; return value }
  $: ownsSelected = selected && profile && selected.ownerUserId === profile.userID
  $: currentTerminal = terminalResources.find(resource => resource.mannedByUserId === profile?.userID)
  onMount(() => {
    const unsubscribe = EventsOn('incident-stream', handleIncidentStream)
    start().finally(() => { ready = true })
    const timer = setInterval(() => { if (profile && !locked) perform(() => api('GET', '/me')) }, 60000)
    window.addEventListener('pointerdown', activity)
    window.addEventListener('keydown', activity)
    return () => { unsubscribe(); clearTimeout(streamRefreshTimer); bridge()?.StopIncidentStream?.(); clearInterval(timer); window.removeEventListener('pointerdown', activity); window.removeEventListener('keydown', activity) }
  })
</script>

{#if !ready}<main class="signin"><h1>Emergency Coordination</h1><p>Opening secure desktop workspace…</p></main>
{:else if locked}<main class="signin"><h1>Session locked</h1><p>Sign in again to unlock your workspace.</p><button on:click={unlock} disabled={busy}>Unlock</button><button on:click={logout} disabled={busy}>Sign out</button>{#if error}<p class="alert error">{error}</p>{/if}</main>
{:else if !profile}<main class="signin"><p class="eyebrow">COORDINATION SYSTEM</p><h1>Emergency Coordination</h1><p>Sign in to open your assigned operational workspace.</p><button on:click={login} disabled={busy}>{busy ? 'Connecting…' : 'Sign in securely'}</button>{#if error}<p class="alert error">{error}</p>{/if}</main>
{:else}<header><div><p class="eyebrow">EMERGENCY COORDINATION</p><strong>{profile.userName}</strong><span>{title(profile.role)} · {profile.agencyName}</span></div><button class="quiet" on:click={logout}>Sign out</button></header>
  <nav>{#if profile.role !== 'site-admin'}{#if profile.role==='call-taker'}<button on:click={async()=>{view=view==='create'?'operations':'create'; if(view==='create' && !dispatchers.length) await loadDispatchers()}}>{view==='create' ? 'Incident list' : 'Create incident'}</button>{/if}{#if profile.role==='responder'}<button class:active={view==='terminal'} on:click={()=>view=view==='terminal'?'operations':'terminal'}>{view==='terminal' ? 'Incident list' : 'Resource terminal'}</button>{/if}{:else}<button class:active={adminTab==='agency'} on:click={()=>adminTab='agency'}>Agency</button><button class:active={adminTab==='resources'} on:click={()=>adminTab='resources'}>Resources</button><button class:active={adminTab==='operators'} on:click={()=>adminTab='operators'}>Operators</button>{/if}</nav>
  {#if error}<p class="alert error">{error}</p>{/if}{#if notice}<p class="alert notice">{notice}</p>{/if}
  {#if profile.role === 'site-admin'}
    <main class="admin">{#if adminTab==='agency'}<section class="card form"><h2>Agency profile</h2><label>Name<input bind:value={agencyForm.name}/></label><label>Description<textarea bind:value={agencyForm.description}></textarea></label><label>Agency type<input bind:value={agencyForm.agencyType}/></label><button on:click={saveAgency}>Save agency</button></section>
    {:else if adminTab==='resources'}<section class="list card"><div class="bar"><h2>Resources</h2><label class="toggle"><input type="checkbox" bind:checked={includeArchivedResources} on:change={()=>loadAdminResources()}/> Include archived</label><button on:click={newResource}>New resource</button></div>{#each adminResources as item}<button class:selected={selectedResource?.id===item.id} class="row" on:click={()=>pickResource(item)}><b>{item.displayName}</b><span>{item.canonicalType} · {item.availability} · {item.operationalStatus}</span></button>{/each}</section><section class="card form"><h2>{selectedResource ? 'Edit resource' : 'Create resource'}</h2><label>Display name<input bind:value={resourceForm.displayName}/></label><label>Canonical type<input bind:value={resourceForm.canonicalType}/></label><label class="toggle"><input type="checkbox" bind:checked={resourceForm.isOperational}/> Operational</label><label>Terminal stable node ID (optional)<input bind:value={resourceForm.tailscaleNodeId}/></label><p>Changing this association ends existing vehicle manning.</p><label>Attributes (JSON)<textarea bind:value={resourceForm.attributes}></textarea></label><button on:click={saveResource}>{selectedResource ? 'Save changes' : 'Create resource'}</button>{#if selectedResource}<div class="actions"><button on:click={()=>resourceAction('operational-status')}>Set operational status</button><button class="danger" on:click={()=>resourceAction('archive')}>Archive</button><button on:click={()=>resourceAction('restore')}>Restore</button></div>{/if}</section>
    {:else}<section class="list card"><div class="bar"><h2>Operators</h2><label class="toggle"><input type="checkbox" bind:checked={includeArchivedOperators} on:change={()=>loadAdminOperators()}/> Include archived</label><button on:click={newOperator}>New operator</button></div>{#each adminOperators as item}<button class:selected={selectedOperator?.id===item.id} class="row" on:click={()=>pickOperator(item)}><b>{item.name}</b><span>{item.role} · {item.availability} · {item.agencyId}</span></button>{/each}</section><section class="card form"><h2>{selectedOperator ? 'Edit operator' : 'Create operator'}</h2>{#if !selectedOperator}<label>Username<input bind:value={operatorForm.username}/></label><label>PIN<input type="password" bind:value={operatorForm.pin}/></label><label>Role<select bind:value={operatorForm.role}><option>call-taker</option><option>dispatcher</option><option>responder</option><option>site-admin</option></select></label>{/if}<label>Name<input bind:value={operatorForm.name}/></label><button on:click={saveOperator}>{selectedOperator ? 'Save name' : 'Create operator'}</button>{#if selectedOperator}<div class="actions"><button class="danger" on:click={()=>operatorAction('archive')}>Archive</button><button on:click={()=>operatorAction('restore')}>Restore</button></div>{/if}</section>{/if}</main>
  {:else if view==='create'}<main class="create"><section class="card form"><h2>New incident</h2><label>Dispatcher owner<select bind:value={create.ownerUserId}><option value="">Select dispatcher</option>{#each dispatchers as operator}<option value={operator.id}>{operator.name} · {operator.agencyId} · {operator.availability}</option>{/each}</select></label><label>Type<select bind:value={create.type}><option value="">Select type</option>{#each options.types as type}<option>{type}</option>{/each}</select></label><label>Priority<select bind:value={create.priority}><option value="">Select priority</option>{#each options.priorities as priority}<option>{priority}</option>{/each}</select></label><label>Description<textarea bind:value={create.description}></textarea></label><label>Address<input bind:value={create.address}/></label><label>Location description<input bind:value={create.locationDescription}/></label><div class="two"><label>Latitude<input type="number" min="-90" max="90" bind:value={create.latitude}/></label><label>Longitude<input type="number" min="-180" max="180" bind:value={create.longitude}/></label></div><button on:click={createIncident}>Create incident</button></section><section class="card map"><h2>Location picker</h2><button class="mapcanvas" on:click={mapPoint}><span>Click to set coordinates</span>{#if create.latitude && create.longitude}<b style={`left:${(Number(create.longitude)+180)/3.6}%;top:${(90-Number(create.latitude))/1.8}%`}>●</b>{/if}</button><p>{create.latitude && create.longitude ? `${create.latitude}, ${create.longitude}` : 'No location selected'}</p></section></main>
  {:else if view==='terminal'}<main class="terminal"><section class="card"><h2>Resource terminal</h2><button on:click={loadTerminals}>Refresh terminal</button><p>{currentTerminal ? `You are manning ${currentTerminal.displayName}.` : 'Only the vehicle associated with this verified Tailscale terminal is available.'}</p>{#each terminalResources as resource}<div class="item"><span><b>{resource.displayName}</b><small>{resource.canonicalType} · {resource.availability} · {resource.mannedByUserId ? 'manned' : 'unmanned'}</small></span>{#if resource.mannedByUserId === profile.userID}<button class="danger" on:click={()=>man(resource,false)}>End session</button>{:else}<button disabled={!!currentTerminal || !!resource.mannedByUserId} on:click={()=>man(resource,true)}>Man terminal</button>{/if}</div>{/each}</section></main>
  {:else}<div class="wide-filters"><strong>Filter incidents</strong><div class="filter-control"><button class="quiet" on:click={()=>filterMenu=filterMenu==='status'?null:'status'}>Status {incidentFilters.status.length ? `(${incidentFilters.status.length})` : ''}</button>{#if filterMenu==='status'}<div class="filter-menu">{#each ['open','in_progress','resolved','cancelled','closed'] as status}<label><input type="checkbox" value={status} bind:group={incidentFilters.status} on:change={()=>loadIncidents()}/>{status}</label>{/each}</div>{/if}</div><div class="filter-control"><button class="quiet" on:click={()=>filterMenu=filterMenu==='priority'?null:'priority'}>Priority {incidentFilters.priority.length ? `(${incidentFilters.priority.length})` : ''}</button>{#if filterMenu==='priority'}<div class="filter-menu">{#each options.priorities as priority}<label><input type="checkbox" value={priority} bind:group={incidentFilters.priority} on:change={()=>loadIncidents()}/>{priority}</label>{/each}</div>{/if}</div><div class="filter-control"><button class="quiet" on:click={()=>filterMenu=filterMenu==='type'?null:'type'}>Type {incidentFilters.type.length ? `(${incidentFilters.type.length})` : ''}</button>{#if filterMenu==='type'}<div class="filter-menu">{#each options.types as type}<label><input type="checkbox" value={type} bind:group={incidentFilters.type} on:change={()=>loadIncidents()}/>{type}</label>{/each}</div>{/if}</div><div class="filter-control"><button class="quiet" on:click={()=>filterMenu=filterMenu==='agency'?null:'agency'}>{incidentFilters.agencyId ? agencyNames[incidentFilters.agencyId] : 'Agency'}</button>{#if filterMenu==='agency'}<div class="filter-menu"><button class="menu-option" on:click={()=>{incidentFilters.agencyId='';filterMenu=null;loadIncidents()}}>All agencies</button>{#each visibleAgencies as agency}<button class="menu-option" on:click={()=>{incidentFilters.agencyId=agency.id;filterMenu=null;loadIncidents()}}>{agency.name}</button>{/each}</div>{/if}</div><button on:click={()=>loadIncidents()}>Refresh</button></div><main class="workspace"><aside><div class="bar"><h2>Incidents</h2></div>{#each incidents as incident}<button class:selected={selected?.id===incident.id} class:owned={incident.ownerUserId===profile.userID} class="incident" on:click={()=>selectIncident(incident)}><b>{incident.type} · {incident.priority}</b><span>{incident.status}{incident.ownerUserId===profile.userID ? ' · Your incident' : ''}</span><small>{incident.location?.address || incident.location?.locationDescription || 'No location'} · {fmt(incident.updatedAtUtc)}</small></button>{/each}</aside><section class="detail">{#if selected}<div class="bar"><h1>{selected.type} <em>{selected.priority}</em></h1><span class="badge">{selected.status}</span></div><div class="facts">{#each Object.entries(selected) as [key,value]}{#if key !== 'location' && key !== 'createdByUserId'}<div class:wide={key==='description'}><b>{fieldLabel(key)}</b><span>{typeof value === 'object' ? JSON.stringify(value) : fieldValue(key, value)}</span></div>{/if}{/each}{#each Object.entries(selected.location || {}) as [key,value]}<div class:wide={key==='locationDescription'}><b>{fieldLabel(key)}</b><span>{fieldValue(key,value)}</span></div>{/each}</div>{#if selected.location?.latitude != null && selected.location?.longitude != null}<section class="location-map"><h3>Incident location</h3><iframe title="Incident location" src={`https://www.openstreetmap.org/export/embed.html?bbox=${Number(selected.location.longitude)-.02}%2C${Number(selected.location.latitude)-.02}%2C${Number(selected.location.longitude)+.02}%2C${Number(selected.location.latitude)+.02}&layer=mapnik&marker=${selected.location.latitude}%2C${selected.location.longitude}`}></iframe></section>{/if}{#if ownsSelected && selected.status !== 'closed'}<div class="actions"><button class="quiet" on:click={()=>editingIncident=!editingIncident}>{editingIncident ? 'Discard edits' : 'Edit incident'}</button>{#if profile.role==='dispatcher'}{#if selected.status==='open'}<button class="danger" on:click={()=>incidentAction('cancel')}>Cancel incident</button>{:else if selected.status==='in_progress'}<button on:click={()=>incidentAction('resolve')}>Resolve incident</button><button class="danger" on:click={()=>incidentAction('cancel')}>Cancel incident</button>{:else if ['resolved','cancelled'].includes(selected.status)}<button on:click={()=>incidentAction('close')}>Close incident</button>{/if}{/if}</div>{#if editingIncident}<section class="subform edit-incident"><h3>Edit incident</h3><div class="two"><label>Type<select bind:value={incidentEdit.type}>{#each options.types as type}<option>{type}</option>{/each}</select></label><label>Priority<select bind:value={incidentEdit.priority}>{#each options.priorities as priority}<option>{priority}</option>{/each}</select></label></div><label>Description<textarea bind:value={incidentEdit.description}></textarea></label><label>Address<input bind:value={incidentEdit.address}/></label><label>Location description<input bind:value={incidentEdit.locationDescription}/></label><div class="two"><label>Latitude<input type="number" min="-90" max="90" bind:value={incidentEdit.latitude}/></label><label>Longitude<input type="number" min="-180" max="180" bind:value={incidentEdit.longitude}/></label></div><button class="mapcanvas edit-map" on:click={editMapPoint}><span>Click map to set coordinates</span>{#if incidentEdit.latitude && incidentEdit.longitude}<b style={`left:${(Number(incidentEdit.longitude)+180)/3.6}%;top:${(90-Number(incidentEdit.latitude))/1.8}%`}>●</b>{/if}</button><button on:click={saveIncident}>Save incident</button></section>{/if}{/if}{#if profile.role==='dispatcher' && ownsSelected && ['open','in_progress'].includes(selected.status)}<section class="subform"><h3>Request resource</h3><div class="two"><label>Agency<select bind:value={requestForm.agencyId} on:change={()=>loadResources()}><option value="">All visible agencies</option>{#each visibleAgencies as agency}<option value={agency.id}>{agency.name}</option>{/each}</select></label><label>Resource type<select value={requestForm.types[0] || ''} on:change={(event)=>{requestForm.types=event.currentTarget.value?[event.currentTarget.value]:[];loadResources()}}><option value="">All resource types</option>{#each [...new Set(resources.map(resource=>resource.canonicalType))] as type}<option value={type}>{type}</option>{/each}</select></label></div><select bind:value={requestForm.resourceId}>{#each resources as resource}<option value={resource.id}>{resource.displayName} · {resource.canonicalType} · {resource.agencyName} · {resource.operationalStatus} · {resource.isManned ? 'manned' : 'unmanned'}</option>{/each}</select><label>Request note<input bind:value={requestForm.note}/></label><button on:click={requestResource}>Request selected resource</button></section>{/if}<section><div class="bar"><h3>Active assignments</h3></div>{#each assignments as assignment}<article class="assignment"><b>{assignment.status} · {assignment.resourceId}</b><span>Agency {assignment.resourceAgencyId} · requested {fmt(assignment.requestedAtUtc)}</span><small>{assignment.requestNote || 'No request note'}</small>{#if profile.role==='dispatcher' && ownsSelected && ['requested','accepted'].includes(assignment.status)}<button class="danger" on:click={()=>assignmentAction(assignment,'cancel')}>Cancel {assignment.status==='requested' ? 'request' : 'assignment'}</button>{/if}{#if profile.role==='responder'}{#if assignment.status==='requested'}<button on:click={()=>assignmentAction(assignment,'accept')}>Accept</button><button class="danger" on:click={()=>assignmentAction(assignment,'reject')}>Reject</button>{:else if assignment.status==='accepted'}<button on:click={()=>assignmentAction(assignment,'complete')}>Complete</button><button class="danger" on:click={()=>assignmentAction(assignment,'cancel')}>Cancel</button>{/if}{/if}</article>{/each}</section><section><h3>Assignment history</h3>{#if !history.length}<button on:click={loadAssignmentHistory}>Load assignment history</button>{/if}{#each history as assignment}<article class="assignment"><b>{assignment.status} · {assignment.resourceId}</b><span>{fmt(assignment.requestedAtUtc)}</span></article>{/each}</section>{:else}<div class="empty">Select an incident to inspect its full details and assignments.</div>{/if}</section>{#if profile.role==='responder'}<aside class="queue"><div class="bar"><h2>Assignment queue</h2><button on:click={()=>loadQueue()}>Refresh</button></div><label>Incident<input bind:value={queueFilters.incidentId} on:change={()=>loadQueue()}/></label><label>Resource<input bind:value={queueFilters.resourceId} on:change={()=>loadQueue()}/></label><label>Agency<input bind:value={queueFilters.agencyId} on:change={()=>loadQueue()}/></label><h3>Requested</h3>{#each queue.filter(x=>x.status==='requested') as item}
    <div class="incident"><b>{item.resourceId}</b><small>{item.incidentId}</small>
      <button disabled={busy} on:click={()=>assignmentAction(item,'accept')}>Accept</button>
      <button class="danger" disabled={busy} on:click={()=>{selected=null; assignmentAction(item,'reject')}}>Reject</button>
    </div>
  {/each}<h3>Accepted</h3>{#each queue.filter(x=>x.status==='accepted') as item}<button class="incident" on:click={()=>selectIncident({id:item.incidentId})}><b>{item.resourceId}</b><small>{item.incidentId}</small></button>{/each}
    <h3>Completed assignment history</h3>
    {#each queue.filter(item=>item.status==='completed' && item.acceptedByUserId===profile.userID) as assignment}
      <article class="assignment"><b>{assignment.status} · {assignment.resourceId}</b><small>Incident {assignment.incidentId}</small><span>Requested {fmt(assignment.requestedAtUtc)}</span><span>Completed {fmt(assignment.completedAtUtc)}</span><small>{assignment.requestNote || 'No request note'}</small></article>
    {/each}
  </aside>{/if}</main>{/if}
{/if}
