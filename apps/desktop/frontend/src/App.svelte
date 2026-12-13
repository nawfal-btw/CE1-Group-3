<script>
  import { onMount } from 'svelte'

  const activeStatuses = ['open', 'in_progress', 'cancelled']
  let profile = null, options = { types: [], priorities: [] }, ready = false, busy = false, error = '', notice = '', locked = false, unavailable = false
  let sessionPending = false, ending = false, sessionEpoch = 0
  let requests = new AbortController(), activityInFlight = false, checkInFlight = false, lastActivitySignal = -Infinity
  let operatorNames = {}, agencyNames = {}
  let visibleAgencies = [], agencyCursor = null, filterMenu = null
  let terminal = null
  let incidents = [], incidentCursor = null, selected = null, assignments = [], assignmentCursor = null, history = [], historyCursor = null
  let incidentFilters = { status: [...activeStatuses], priority: [], type: [], agencyId: '' }
  let queue = [], queueCursor = null, queueFilters = { incidentId: '', resourceId: '', agencyId: '' }
  let dispatchers = [], dispatcherCursor = null, resources = [], resourceCursor = null, terminalResources = [], terminalCursor = null
  let crew = [], crewCursor = null, crewAssignment = null, crewOperators = [], crewOperatorCursor = null
  let view = 'operations', adminTab = 'agency', agency = null, adminResources = [], adminResourceCursor = null, adminOperators = [], adminOperatorCursor = null
  let includeArchivedResources = false, includeArchivedOperators = false, selectedResource = null, selectedOperator = null
  let create = { ownerUserId: '', type: '', priority: '', description: '', address: '', locationDescription: '', latitude: '', longitude: '' }
  let editingIncident = false, incidentEdit = { type: '', priority: '', description: '', address: '', locationDescription: '', latitude: '', longitude: '' }
  let requestForm = { agencyId: '', types: [], resourceId: '', note: '' }, eta = '', crewUserId = ''
  let resourceForm = { displayName: '', canonicalType: '', isOperational: true, tailscaleNodeId: '', attributes: '{}' }
  let operatorForm = emptyEmployeeForm(), agencyForm = { name: '', description: '', agencyType: '' }
  let credentials = null, disclosure = null, employeeBusy = false, employeeWarning = '', employeeView = 0

  function emptyEmployeeForm() { return { username: '', email: '', firstName: '', lastName: '', name: '', role: 'responder' } }
  $: if (adminTab !== 'operators' || !profile || locked || sessionPending || ending) disclosure = null

  function query(values) {
    const out = {}
    for (const [key, value] of Object.entries(values)) {
      const valuesArray = Array.isArray(value) ? value : [value]
      const kept = valuesArray.filter(v => v !== '' && v != null)
      if (kept.length) out[key] = kept.map(String)
    }
    return out
  }
  async function api(method, path, params = {}, body) {
    if (ending || (locked || sessionPending) && path !== '/me') throw new DOMException('Session unavailable', 'AbortError')
    const epoch = sessionEpoch
    const url = new URL(path === '/auth/activity' ? path : '/api/v1' + path, location.origin)
    for (const [key, values] of Object.entries(query(params))) for (const value of values) url.searchParams.append(key, value)
    let response, result
    try {
      response = await fetch(url, {
      method, credentials: 'same-origin', cache: 'no-store', redirect: 'error',
      signal: requests.signal,
      headers: body === undefined ? { Accept: 'application/json' } : { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body)
      })
      result = response.status === 204 ? null : await response.json()
    } catch (e) {
      if (epoch === sessionEpoch && e.name !== 'AbortError') unavailable = true
      throw e
    }
    if (epoch !== sessionEpoch || ending) throw new DOMException('Session changed', 'AbortError')
    if (!response.ok) {
      if (terminal && method !== 'GET' && path.startsWith('/ops/') && [403,404,409,503].includes(response.status)) terminal = null
      if (response.status === 401) {
        clearSession(result?.error === 'session_locked')
      }
      unavailable = response.status === 503 && result?.error !== 'terminal verification unavailable'
      const failure = new Error(locked ? 'Session locked after inactivity.' : response.status === 403 ? 'You do not have permission for this action.' : response.status === 503 ? (result?.error === 'terminal verification unavailable' ? 'Terminal verification is unavailable; ordinary workspace access remains available.' : 'Service temporarily unavailable. Retry without signing out.') : response.status === 401 ? 'Please sign in with your passkey.' : result?.error || 'Request failed.')
      failure.status = response.status
      throw failure
    }
    unavailable = false
    return result
  }
  function invalidateRequests() {
    if (employeeBusy) employeeWarning = 'A management request was interrupted. Its outcome is not confirmed; refresh the records before deciding whether to retry.'
    disclosure = null; employeeBusy = false
    sessionEpoch++; requests.abort(); requests = new AbortController()
    activityInFlight = false; checkInFlight = false
  }
  function clearSession(isLocked) {
    invalidateRequests(); locked = isLocked; sessionPending = false; profile = null
    selected = null; crewAssignment = null; agency = null; selectedResource = null; selectedOperator = null
    incidents = []; assignments = []; history = []; queue = []; resources = []; terminalResources = []
    crew = []; crewOperators = []; dispatchers = []; visibleAgencies = []; adminResources = []; adminOperators = []
    operatorNames = {}; agencyNames = {}; options = { types: [], priorities: [] }
    incidentCursor = assignmentCursor = historyCursor = queueCursor = resourceCursor = terminalCursor = null
    crewCursor = crewOperatorCursor = dispatcherCursor = agencyCursor = adminResourceCursor = adminOperatorCursor = null
    create = { ownerUserId: '', type: '', priority: '', description: '', address: '', locationDescription: '', latitude: '', longitude: '' }
    incidentEdit = { ...create }; requestForm = { agencyId: '', types: [], resourceId: '', note: '' }
    resourceForm = { displayName: '', canonicalType: '', isOperational: true, tailscaleNodeId: '', attributes: '{}' }
    operatorForm = emptyEmployeeForm(); agencyForm = { name: '', description: '', agencyType: '' }
    credentials = null; disclosure = null; employeeWarning = ''; employeeView++
    eta = ''; crewUserId = ''; error = ''; notice = ''; editingIncident = false
    incidentFilters = { status: [...activeStatuses], priority: [], type: [], agencyId: '' }
    queueFilters = { incidentId: '', resourceId: '', agencyId: '' }; filterMenu = null; terminal = null
  }
  async function perform(work, success = '') {
    const epoch = sessionEpoch
    busy = true; error = ''; notice = ''
    try { const value = await work(); if (epoch !== sessionEpoch || ending) return null; if (success) notice = success; return value }
    catch (e) {
      if (epoch !== sessionEpoch || e.name === 'AbortError') return null
      error = unavailable ? 'Service temporarily unavailable. Retry without signing out.' : String(e?.message || e).replace(/^Error:\s*/, '')
      return null
    } finally { busy = false }
  }
  function nullable(value) { return String(value ?? '').trim() || null }
  function updateIncident(local) { if (!local) return; selected = local; incidents = incidents.map(x => x.id === local.id ? local : x) }

  async function start() {
    const epoch = sessionEpoch
    unavailable = false
    const me = await perform(() => api('GET', '/me'))
    if (!me || epoch !== sessionEpoch || ending || locked) return
    sessionPending = false
    profile = { ...me, role: normalizeRole(me.role) }
    if (profile.role === 'site-admin') await loadAdmin()
    else {
      const opt = await perform(() => api('GET', '/opt/incident'))
      if (opt) options = opt
      if (epoch !== sessionEpoch || !profile || ending) return
      await Promise.all([loadIncidents(), profile.role === 'responder' ? loadQueue() : loadAgencies()])
    }
  }
  function authForm(path) {
    disclosure = null
    const form = document.createElement('form')
    form.method = 'POST'; form.action = path
    document.body.appendChild(form); form.submit()
  }
  function login() { if (ending) return; ending = true; invalidateRequests(); authForm('/auth/login') }
  function enroll() { if (ending) return; ending = true; invalidateRequests(); authForm('/auth/enroll') }
  function logout() { ending = true; clearSession(false); authForm('/auth/logout') }
  async function unlock() {
    await checkSession()
    if (!locked || ending || unavailable || checkInFlight) return
    ending = true; invalidateRequests(); authForm('/auth/unlock')
  }

  async function checkSession() {
    if ((!profile && !locked) || ending || checkInFlight || document.hidden) return
    const epoch = sessionEpoch
    checkInFlight = true
    try {
      const me = await perform(() => api('GET', '/me'))
      if (me && epoch === sessionEpoch && !ending && !locked) { profile = { ...me, role: normalizeRole(me.role) }; sessionPending = false }
      else if (epoch === sessionEpoch && profile && unavailable) sessionPending = true
    } finally { if (epoch === sessionEpoch) checkInFlight = false }
  }
  async function activity(event) {
    if (!event.isTrusted || document.hidden || !profile || locked || ending || sessionPending || activityInFlight || performance.now() - lastActivitySignal < 60000) return
    const epoch = sessionEpoch
    lastActivitySignal = performance.now(); activityInFlight = true
    try { await perform(() => api('POST', '/auth/activity')) }
    finally { if (epoch === sessionEpoch) activityInFlight = false }
  }

  async function loadIncidents(cursor = null) {
    const page = await perform(() => api('GET', '/ops/incidents', { ...incidentFilters, limit: 50, cursor }))
    if (!page) return
    incidents = cursor ? [...incidents, ...page.incidents] : page.incidents
    incidentCursor = page.nextCursor
  }
  async function selectIncident(item) {
    if (!profile || locked || ending || sessionPending) return
    selected = item
    assignments = []; assignmentCursor = null; history = []; historyCursor = null
    await perform(async () => {
      const detail = await api('GET', `/ops/incidents/${item.id}`)
      updateIncident(detail); editingIncident = false
      incidentEdit = { type: detail.type, priority: detail.priority, description: detail.description || '', address: detail.location?.address || '', locationDescription: detail.location?.locationDescription || '', latitude: detail.location?.latitude ?? '', longitude: detail.location?.longitude ?? '' }
      if (['dispatcher', 'responder'].includes(profile.role)) {
        const active = await api('GET', `/ops/incidents/${item.id}/assignments`, { status: ['requested', 'accepted'], limit: 50 })
        assignments = active.assignments; assignmentCursor = active.nextCursor
      }
      if (profile.role !== 'responder') await resolveOwnerName(detail.ownerUserId)
      if (profile.role === 'dispatcher' && detail.ownerUserId === profile.userID && ['open', 'in_progress'].includes(detail.status)) await loadResources()
    })
  }
  async function resolveIncidentNames(incident) {
    const operatorIDs = [...new Set([incident.ownerUserId, incident.createdByUserId].filter(Boolean))]
    await Promise.all([
      ...operatorIDs.filter(id => !operatorNames[id]).map(async id => {
        try { const operator = await api('GET', `/ops/operators/${id}`); operatorNames = { ...operatorNames, [id]: operator.name } } catch (_) { /* inaccessible names stay unavailable */ }
      }),
      !agencyNames[incident.ownerAgencyId] && incident.ownerAgencyId ? (async () => {
        try { const agency = await api('GET', `/ops/agencies/${incident.ownerAgencyId}`); agencyNames = { ...agencyNames, [incident.ownerAgencyId]: agency.name } } catch (_) { /* inaccessible name stays unavailable */ }
      })() : Promise.resolve()
    ])
  }
  async function resolveOwnerName(ownerID) {
    if (!ownerID || ownerID === profile?.userID || operatorNames[ownerID]) return
    try {
      const owner = await api('GET', `/ops/operators/${ownerID}`)
      operatorNames = { ...operatorNames, [ownerID]: owner.name }
    } catch (_) {
      // The API only exposes visible operators. A name cannot be invented when
      // an owner is deliberately outside the caller's visibility scope.
    }
  }
  async function loadAgencies(cursor = null) {
    const page = await perform(() => api('GET', '/ops/agencies', { limit: 50, cursor }))
    if (!page) return
    visibleAgencies = cursor ? [...visibleAgencies, ...page.agencies] : page.agencies
    agencyCursor = page.nextCursor
    agencyNames = Object.fromEntries(visibleAgencies.map(agency => [agency.id, agency.name]))
  }
  async function loadMoreAssignments(kind) {
    if (!selected || !['dispatcher', 'responder'].includes(profile?.role)) return
    const cursor = kind === 'active' ? assignmentCursor : historyCursor
    const statuses = kind === 'active' ? ['requested', 'accepted'] : ['rejected', 'cancelled', 'completed', 'freed']
    const page = await perform(() => api('GET', `/ops/incidents/${selected.id}/assignments`, { status: statuses, limit: 50, cursor }))
    if (!page) return
    if (kind === 'active') { assignments = cursor ? [...assignments, ...page.assignments] : page.assignments; assignmentCursor = page.nextCursor }
    else { history = cursor ? [...history, ...page.assignments] : page.assignments; historyCursor = page.nextCursor }
  }
  async function incidentAction(action) {
    if (!selected) return
    const result = await perform(() => api('POST', `/ops/incidents/${selected.id}/${action}`), `Incident ${action}d.`)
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
  async function loadDispatchers(cursor = null) {
    const page = await perform(() => api('GET', '/ops/operators', { role: 'dispatcher', limit: 50, cursor }))
    if (page) { dispatchers = cursor ? [...dispatchers, ...page.operators] : page.operators; dispatcherCursor = page.nextCursor }
  }
  function mapPoint(event) { const box = event.currentTarget.getBoundingClientRect(); create.longitude = ((event.clientX - box.left) / box.width * 360 - 180).toFixed(5); create.latitude = (90 - (event.clientY - box.top) / box.height * 180).toFixed(5) }
  function editMapPoint(event) { const box = event.currentTarget.getBoundingClientRect(); incidentEdit.longitude = ((event.clientX - box.left) / box.width * 360 - 180).toFixed(5); incidentEdit.latitude = (90 - (event.clientY - box.top) / box.height * 180).toFixed(5) }

  async function loadResources(cursor = null) {
    const page = await perform(() => api('GET', '/ops/resources', { availability: 'available', agencyId: requestForm.agencyId, type: requestForm.types, limit: 50, cursor }))
    if (page) { resources = cursor ? [...resources, ...page.resources] : page.resources; resourceCursor = page.nextCursor }
  }
  async function requestResource() {
    if (!selected || !requestForm.resourceId) { error = 'Choose an available resource.'; return }
    const result = await perform(() => api('POST', `/ops/incidents/${selected.id}/assignments`, {}, { resourceId: requestForm.resourceId, requestNote: nullable(requestForm.note) }), 'Resource requested.')
    if (result) { requestForm.resourceId = ''; requestForm.note = ''; await selectIncident(selected) }
  }
  async function assignmentAction(assignment, action) {
    const body = action === 'accept' ? { eta: eta ? new Date(eta).toISOString() : null } : undefined
    const result = await perform(() => api('POST', `/ops/assignments/${assignment.id}/${action}`, {}, body), `Assignment ${action}ed.`)
    if (result) { eta = ''; await refreshAfterAssignment() }
  }
  async function refreshAfterAssignment() { if (profile.role === 'responder') await loadQueue(); if (selected) await selectIncident(selected) }

  async function loadQueue(cursor = null) {
    const page = await perform(() => api('GET', '/ops/assignments', { ...queueFilters, status: ['requested', 'accepted'], limit: 50, cursor }))
    if (page) { queue = cursor ? [...queue, ...page.assignments] : page.assignments; queueCursor = page.nextCursor }
  }
  async function loadTerminals() {
    terminal = null
    const result = await perform(() => api('GET', '/ops/resources/terminal'))
    if (result) terminal = result
  }
  async function claimConfiguredTerminal() {
    if (!terminal) return
    const result = await perform(() => api('PUT', `/ops/resources/${terminal.resource.id}/manning`), 'Console claimed.')
    if (result) { await loadTerminals(); await loadQueue() }
  }
  async function man(resource, on) {
    const result = await perform(() => api(on ? 'PUT' : 'DELETE', `/ops/resources/${resource.id}/manning`), on ? 'Console claimed.' : 'Console released.')
    if (result) await loadTerminals()
  }
  function controls(assignment) {
    return terminal?.claimed && terminal.resource.id === assignment.resourceId &&
      (assignment.status !== 'accepted' || assignment.acceptedByUserId === profile?.userID)
  }
  async function openCrew(assignment) { crewAssignment = assignment; crewUserId = ''; await loadCrew() }
  async function loadCrew(cursor = null) { if (!crewAssignment) return; const page = await perform(() => api('GET', `/ops/assignments/${crewAssignment.id}/crew`, { limit: 50, cursor })); if (page) { crew = cursor ? [...crew, ...page.crew] : page.crew; crewCursor = page.nextCursor } }
  async function loadCrewOperators(cursor = null) { if (!crewAssignment) return; const page = await perform(() => api('GET', '/ops/operators', { role: 'responder', agencyId: crewAssignment.resourceAgencyId, limit: 50, cursor })); if (page) { crewOperators = cursor ? [...crewOperators, ...page.operators] : page.operators; crewOperatorCursor = page.nextCursor } }
  async function addCrew() { if (!crewUserId) return; const item = await perform(() => api('POST', `/ops/assignments/${crewAssignment.id}/crew`, {}, { userId: crewUserId }), 'Crew member added.'); if (item) { crewUserId = ''; await loadCrew() } }
  async function removeCrew(member) { const item = await perform(() => api('DELETE', `/ops/assignments/${crewAssignment.id}/crew/${member.userId}`), 'Crew member removed.'); if (item) await loadCrew() }

  async function loadAdmin() { await Promise.all([loadAgency(), loadAdminResources()]) }
  async function loadAgency() { const value = await perform(() => api('GET', '/site-admin/agency')); if (value) { agency = value; agencyForm = { name: value.name, description: value.description || '', agencyType: value.agencyType } } }
  async function saveAgency() { const body = {}; if (agencyForm.name !== agency.name) body.name = nullable(agencyForm.name); if (agencyForm.description !== (agency.description || '')) body.description = nullable(agencyForm.description); if (agencyForm.agencyType !== agency.agencyType) body.agencyType = nullable(agencyForm.agencyType); if (!Object.keys(body).length) return; const value = await perform(() => api('PATCH', '/site-admin/agency', {}, body), 'Agency updated.'); if (value) { agency = value; agencyForm = { name: value.name, description: value.description || '', agencyType: value.agencyType } } }
  async function loadAdminResources(cursor = null) { const page = await perform(() => api('GET', '/site-admin/agency/resources', { includeArchived: includeArchivedResources, limit: 50, cursor })); if (page) { adminResources = cursor ? [...adminResources, ...page.resources] : page.resources; adminResourceCursor = page.nextCursor } }
  async function pickResource(item) { const value = await perform(() => api('GET', `/site-admin/agency/resources/${item.id}`)); if (value) { selectedResource = value; resourceForm = { displayName: value.displayName, canonicalType: value.canonicalType, isOperational: value.operationalStatus === 'operational', tailscaleNodeId: value.tailscaleNodeId || '', attributes: JSON.stringify(value.attributes ?? {}, null, 2) } } }
  function parseAttributes() { try { return JSON.parse(resourceForm.attributes) } catch (_) { error = 'Attributes must be valid JSON.'; return undefined } }
  async function saveResource() { const attributes = parseAttributes(); if (attributes === undefined) return; if (!selectedResource) { const value = await perform(() => api('POST', '/site-admin/agency/resources', {}, { ...resourceForm, tailscaleNodeId: nullable(resourceForm.tailscaleNodeId), attributes }), 'Resource created.'); if (value) { await loadAdminResources(); await pickResource(value) }; return } const body = {}; if (resourceForm.tailscaleNodeId !== (selectedResource.tailscaleNodeId || '')) body.tailscaleNodeId = nullable(resourceForm.tailscaleNodeId); if (resourceForm.displayName !== selectedResource.displayName) body.displayName = nullable(resourceForm.displayName); if (resourceForm.canonicalType !== selectedResource.canonicalType) body.canonicalType = nullable(resourceForm.canonicalType); if (JSON.stringify(attributes) !== JSON.stringify(selectedResource.attributes ?? {})) body.attributes = attributes; if (resourceForm.isOperational !== (selectedResource.operationalStatus === 'operational')) body.isOperational = resourceForm.isOperational; const value = await perform(() => api('PATCH', `/site-admin/agency/resources/${selectedResource.id}`, {}, body), 'Resource updated.'); if (value) { await loadAdminResources(); await pickResource(value) } }
  async function resourceAction(action) { if (!selectedResource) return; const body = action === 'operational-status' ? { isOperational: resourceForm.isOperational } : undefined; const value = await perform(() => api('POST', `/site-admin/agency/resources/${selectedResource.id}/${action}`, {}, body), 'Resource updated.'); if (value) { await loadAdminResources(); await pickResource(value) } }
  function newResource() { selectedResource = null; resourceForm = { displayName: '', canonicalType: '', isOperational: true, tailscaleNodeId: '', attributes: '{}' } }
  async function loadAdminOperators(cursor = null) { const page = await perform(() => api('GET', '/site-admin/agency/operators', { includeArchived: includeArchivedOperators, limit: 50, cursor })); if (page) { adminOperators = cursor ? [...adminOperators, ...page.operators] : page.operators; adminOperatorCursor = page.nextCursor } }
  function changeAdminTab(tab) {
    disclosure = null; employeeView++; adminTab = tab
    if (tab === 'operators') void loadAdminOperators()
  }
  async function refreshEmployee(id) {
    const epoch = sessionEpoch, view = employeeView
    const value = await perform(() => Promise.all([
      api('GET', `/site-admin/agency/operators/${id}`), api('GET', `/site-admin/agency/operators/${id}/passkeys`)
    ]))
    if (!value || epoch !== sessionEpoch || view !== employeeView || selectedOperator?.id !== id) return
    selectedOperator = value[0]; operatorForm.name = value[0].name; credentials = value[1]
  }
  async function pickOperator(item) {
    disclosure = null; employeeView++; credentials = null; selectedOperator = item
    operatorForm = { ...emptyEmployeeForm(), name: item.name, role: item.role }
    await refreshEmployee(item.id)
  }
  function newOperator() {
    disclosure = null; employeeView++; selectedOperator = null; credentials = null; operatorForm = emptyEmployeeForm()
  }
  // Mutation outcomes are never retried automatically, including interrupted requests.
  async function employeeMutation(method, path, body) {
    if (employeeBusy || !profile || profile.role !== 'site-admin' || locked || ending || sessionPending) return null
    const epoch = sessionEpoch, view = employeeView
    employeeBusy = true; disclosure = null; employeeWarning = ''; error = ''; notice = ''
    try {
      const data = await api(method, path, {}, body)
      if (epoch !== sessionEpoch || view !== employeeView || ending || locked || sessionPending) return null
      return { data }
    } catch (e) {
      if (epoch !== sessionEpoch || view !== employeeView || e.name === 'AbortError') return null
      error = unavailable ? 'Service temporarily unavailable.' : e.message
      if (!e.status || e.status >= 500) employeeWarning = 'The outcome could not be confirmed. Refresh the employee list/details before retrying. Failed recovery can leave browser admission blocked; only an authorized retry can complete it.'
      return null
    } finally { if (epoch === sessionEpoch) employeeBusy = false }
  }
  async function saveOperator() {
    const epoch = sessionEpoch, view = employeeView, id = selectedOperator?.id
    const body = id ? { name: nullable(operatorForm.name) } : {
      username: operatorForm.username.trim(), email: operatorForm.email.trim(), firstName: operatorForm.firstName.trim(), lastName: operatorForm.lastName.trim(), role: operatorForm.role
    }
    const result = await employeeMutation(id ? 'PATCH' : 'POST', '/site-admin/agency/operators' + (id ? `/${id}` : ''), body)
    if (!result || epoch !== sessionEpoch || view !== employeeView) return
    const { initialPassword, username, enrollmentPath, ...employee } = result.data
    selectedOperator = employee; operatorForm = { ...emptyEmployeeForm(), name: employee.name, role: employee.role }
    if (!id && initialPassword) disclosure = { employee: employee.name, username, password: initialPassword }
    delete result.data.initialPassword
    notice = id ? 'Employee updated.' : 'Employee created. Verify their identity before sharing enrollment credentials.'
    await Promise.all([loadAdminOperators(), refreshEmployee(employee.id)])
  }
  async function operatorAction(action, key) {
    if (!selectedOperator || employeeBusy) return
    const operations = {
      authorize: ['POST', '/passkeys/registration', 'Authorize another passkey only after verifying this employee\u2019s identity?'],
      cancel: ['DELETE', '/passkeys/registration', 'Cancel pending enrollment and end browser sessions? Existing passkeys and the retained password remain.'],
      revoke: ['DELETE', `/passkeys/${encodeURIComponent(key?.id || '')}`, 'Revoke only this passkey and end browser sessions? Other passkeys and the retained password remain.'],
      recover: ['POST', '/passkeys/recovery', 'Remove ALL employee passkeys, end browser sessions and authorize replacement enrollment? The retained password is NOT reset.'],
      reset: ['POST', '/password', 'Replace the retained enrollment password and end browser sessions? Existing passkeys remain. Communicate the new password securely.'],
      archive: ['POST', '/archive', 'Archive this employee, disable their account and end browser sessions? History is retained.'],
      restore: ['POST', '/restore', 'Restore this employee account? This does NOT restore revoked credentials or previous sessions.']
    }
    const operation = operations[action]
    const target = action === 'revoke' && key ? ` Passkey: ${key.label || 'Unlabelled'} (${fmt(key.createdAt)}).` : ''
    if (!operation || action === 'revoke' && !key?.id || !window.confirm(`${selectedOperator.name}: ${operation[2]}${target}`)) return
    const epoch = sessionEpoch, view = employeeView, employee = selectedOperator
    const result = await employeeMutation(operation[0], `/site-admin/agency/operators/${employee.id}${operation[1]}`)
    if (!result || epoch !== sessionEpoch || view !== employeeView) return
    if (action === 'reset' && result.data?.initialPassword) {
      disclosure = { employee: employee.name, username: null, password: result.data.initialPassword }
      delete result.data.initialPassword
    }
    notice = 'Management operation completed.'
    await Promise.all([loadAdminOperators(), refreshEmployee(employee.id)])
  }
  function fmt(value) { return value ? new Date(value).toLocaleString() : '—' }
  function normalizeRole(role) { return ({ call_taker: 'call-taker', site_administrator: 'site-admin' })[role] || role }
  function title(role) { return role?.replace(/-/g, ' ') }
  function fieldLabel(key) { return ({ id: 'Incident ID', ownerUserId: 'Owner', ownerAgencyId: 'Owner agency', createdAtUtc: 'Created', updatedAtUtc: 'Updated', resolvedAtUtc: 'Resolved', cancelledAtUtc: 'Cancelled', closedAtUtc: 'Closed', locationDescription: 'Location description', latitude: 'Latitude', longitude: 'Longitude' })[key] || key.replace(/([A-Z])/g, ' $1').replace(/^./, x => x.toUpperCase()) }
  function fieldValue(key, value) { if (value == null) return '—'; if (key.endsWith('AtUtc')) return fmt(value); if (key === 'ownerUserId') return value === profile?.userID ? `${profile.userName} (you)` : operatorNames[value] || 'Dispatcher name unavailable'; if (key === 'ownerAgencyId') return value === profile?.agencyID ? profile.agencyName : agencyNames[value] || 'Assigned agency'; return value }
  $: ownsSelected = selected && profile && selected.ownerUserId === profile.userID
  $: currentTerminal = terminalResources.find(resource => resource.mannedByUserId === profile?.userID)
  onMount(() => {
    const events = ['pointerdown', 'keydown', 'touchstart']
    const visibility = () => {
      if ((!profile && !locked) || ending) return
      sessionPending = !!profile; invalidateRequests()
      if (!document.hidden) void checkSession()
    }
    for (const event of events) document.addEventListener(event, activity, { passive: true })
    document.addEventListener('visibilitychange', visibility)
    const timer = setInterval(checkSession, 60000) // Read-only: never signals human activity.
    void start().finally(() => { ready = true })
    return () => {
      clearInterval(timer); invalidateRequests()
      for (const event of events) document.removeEventListener(event, activity)
      document.removeEventListener('visibilitychange', visibility)
    }
  })
</script>

{#if !ready || sessionPending || ending}<main class="signin"><h1>Emergency Coordination</h1><p>{ending ? 'Continuing securely?' : unavailable ? 'Service temporarily unavailable. Your session has not been cleared.' : 'Checking your session?'}</p>{#if unavailable && !ending}<button on:click={checkSession}>Retry</button><button class="quiet" on:click={logout}>Sign out</button>{/if}</main>
{:else if locked || !profile}<main class="signin"><p class="eyebrow">COORDINATION SYSTEM</p><h1>Emergency Coordination</h1>
  {#if locked}<h2>Session locked</h2><p>Authenticate with your passkey to continue.</p><button on:click={unlock}>Unlock with passkey</button><button class="quiet" on:click={logout}>Sign out</button>
  {:else if unavailable}<p>Service temporarily unavailable. Your session has not been cleared.</p><button on:click={start} disabled={busy}>Retry</button>
  {:else}<p>Sign in with your passkey to open your assigned operational workspace.</p><button on:click={login} disabled={busy}>Sign in with passkey</button><button class="quiet" on:click={enroll} disabled={busy}>Set up your passkey</button>{/if}
  {#if error}<p class="alert error">{error}</p>{/if}</main>
{:else}<header><div><p class="eyebrow">EMERGENCY COORDINATION</p><strong>{profile.userName}</strong><span>{title(profile.role)} · {profile.agencyName}</span></div><button class="quiet" on:click={logout}>Sign out</button></header>
  <nav>{#if profile.role !== 'site-admin'}{#if profile.role==='call-taker'}<button on:click={async()=>{view=view==='create'?'operations':'create'; if(view==='create' && !dispatchers.length) await loadDispatchers()}}>{view==='create' ? 'Incident list' : 'Create incident'}</button>{/if}{#if profile.role==='responder'}<button class:active={view==='terminal'} on:click={async()=>{view=view==='terminal'?'operations':'terminal';if(view==='terminal')await loadTerminals()}}>{view==='terminal' ? 'Incident list' : 'Resource terminal'}</button>{/if}{:else}<button class:active={adminTab==='agency'} on:click={()=>changeAdminTab('agency')}>Agency</button><button class:active={adminTab==='resources'} on:click={()=>changeAdminTab('resources')}>Resources</button><button class:active={adminTab==='operators'} on:click={()=>changeAdminTab('operators')}>Employees</button>{/if}</nav>
  {#if error}<p class="alert error">{error}</p>{/if}{#if notice}<p class="alert notice">{notice}</p>{/if}
  {#if profile.role === 'site-admin'}
    <main class="admin">{#if adminTab==='agency'}<section class="card form"><h2>Agency profile</h2><label>Name<input bind:value={agencyForm.name}/></label><label>Description<textarea bind:value={agencyForm.description}></textarea></label><label>Agency type<input bind:value={agencyForm.agencyType}/></label><p>Coalitions: {agency?.coalitions?.map(x=>x.name).join(', ') || 'None'}</p><button on:click={saveAgency}>Save agency</button></section>
    {:else if adminTab==='resources'}<section class="list card"><div class="bar"><h2>Resources</h2><label class="toggle"><input type="checkbox" bind:checked={includeArchivedResources} on:change={()=>loadAdminResources()}/> Include archived</label><button on:click={newResource}>New resource</button></div>{#each adminResources as item}<button class:selected={selectedResource?.id===item.id} class="row" on:click={()=>pickResource(item)}><b>{item.displayName}</b><span>{item.canonicalType} · {item.availability} · {item.operationalStatus}</span></button>{/each}{#if adminResourceCursor}<button on:click={()=>loadAdminResources(adminResourceCursor)}>Load more</button>{/if}</section><section class="card form"><h2>{selectedResource ? 'Edit resource' : 'Create resource'}</h2><label>Display name<input bind:value={resourceForm.displayName}/></label><label>Canonical type<input bind:value={resourceForm.canonicalType}/></label><label class="toggle"><input type="checkbox" bind:checked={resourceForm.isOperational}/> Operational</label><label>Terminal stable node ID (optional)<input bind:value={resourceForm.tailscaleNodeId}/></label><p>Changing or clearing the association revokes console claims.</p><label>Attributes (JSON)<textarea bind:value={resourceForm.attributes}></textarea></label><button on:click={saveResource}>{selectedResource ? 'Save changes' : 'Create resource'}</button>{#if selectedResource}<div class="actions"><button on:click={()=>resourceAction('operational-status')}>Set operational status</button><button class="danger" on:click={()=>resourceAction('archive')}>Archive</button><button on:click={()=>resourceAction('restore')}>Restore</button></div>{/if}</section>
    {:else}<section class="list card"><div class="bar"><h2>Employees</h2><label class="toggle"><input type="checkbox" bind:checked={includeArchivedOperators} on:change={()=>loadAdminOperators()}/> Include archived</label><button on:click={newOperator} disabled={employeeBusy}>New employee</button><button class="quiet" on:click={()=>loadAdminOperators()}>Refresh list</button></div>
      <p>Dispatchers and responders in your agency. Availability is operational, not account status.</p>
      {#each adminOperators.filter(item=>['dispatcher','responder'].includes(item.role)) as item}<button class:selected={selectedOperator?.id===item.id} class="row" on:click={()=>pickOperator(item)}><b>{item.name}</b><span>{item.role} ? {item.availability}</span></button>{/each}
      {#if adminOperatorCursor}<button on:click={()=>loadAdminOperators(adminOperatorCursor)}>Load more</button>{/if}</section>
    <section class="card form"><h2>{selectedOperator ? 'Manage employee' : 'Create employee'}</h2><p>Agency: {profile.agencyName}. The server determines the agency and permitted roles.</p>
      {#if employeeWarning}<p class="alert error">{employeeWarning}</p><button class="quiet" on:click={()=>employeeWarning=''}>Dismiss notice</button>{/if}
      <form autocomplete="off" on:submit|preventDefault={saveOperator}>
        {#if !selectedOperator}
          <label>First name<input bind:value={operatorForm.firstName} required disabled={employeeBusy}/></label>
          <label>Last name<input bind:value={operatorForm.lastName} required disabled={employeeBusy}/></label>
          <label>Username<input bind:value={operatorForm.username} required disabled={employeeBusy}/></label>
          <label>Email<input type="email" bind:value={operatorForm.email} required disabled={employeeBusy}/></label>
          <label>Role<select bind:value={operatorForm.role} disabled={employeeBusy}><option value="dispatcher">Dispatcher</option><option value="responder">Responder</option></select></label>
          <p>Verify the employee's identity before sharing enrollment credentials. A strong password is generated by the backend.</p>
        {:else}<p>Role: {selectedOperator.role}</p><label>Operational display name<input bind:value={operatorForm.name} required disabled={employeeBusy}/></label>{/if}
        <button type="submit" disabled={employeeBusy}>{employeeBusy ? 'Processing?' : selectedOperator ? 'Save name' : 'Create employee'}</button>
      </form>
      {#if selectedOperator}
        <div class="actions"><button class="quiet" on:click={()=>refreshEmployee(selectedOperator.id)} disabled={employeeBusy}>Refresh details</button><button class="danger" on:click={()=>operatorAction('archive')} disabled={employeeBusy}>Archive employee</button><button on:click={()=>operatorAction('restore')} disabled={employeeBusy}>Restore employee</button></div>
        <p>Restore does not restore revoked passkeys or previous sessions. Account state is enforced by the backend.</p>
        <h3>Passkeys</h3>
        {#if credentials}<p>Enrollment authorization: <strong>{credentials.registrationPending ? 'Pending registration' : 'Not pending'}</strong></p>
          {#each credentials.passkeys as key}<div class="item"><span><b>{key.label || 'Unlabelled passkey'}</b><small>Registered {fmt(key.createdAt)}</small></span><button class="danger" on:click={()=>operatorAction('revoke',key)} disabled={employeeBusy}>Revoke this passkey</button></div>{/each}
          {#if !credentials.passkeys.length}<p>No registered passwordless passkeys.</p>{/if}
          <div class="actions"><button on:click={()=>operatorAction('authorize')} disabled={employeeBusy || credentials.registrationPending}>Authorize additional passkey</button><button class="quiet" on:click={()=>operatorAction('cancel')} disabled={employeeBusy || !credentials.registrationPending}>Cancel pending enrollment</button></div>
          <div class="actions"><button class="danger" on:click={()=>operatorAction('recover')} disabled={employeeBusy}>Recover account</button><button class="danger" on:click={()=>operatorAction('reset')} disabled={employeeBusy}>Reset enrollment password</button></div>
          <p>Recovery removes all passkeys and authorizes replacement; it retains the password. Password reset is a separate action. These operations revoke browser sessions.</p>
        {:else}<p>Credential information is unavailable until a successful refresh. No registration outcome is assumed.</p>{/if}
        <p>Employees enroll at the common EMS sign-in page using <strong>Set up your passkey</strong>, then sign in normally with their passkey. Enrollment alone does not sign them in.</p>
      {/if}
    </section>{/if}</main>
  {:else if view==='create'}<main class="create"><section class="card form"><h2>New incident</h2><label>Dispatcher owner<select bind:value={create.ownerUserId}><option value="">Select dispatcher</option>{#each dispatchers as operator}<option value={operator.id}>{operator.name} · {operator.agencyId} · {operator.availability}</option>{/each}</select></label>{#if dispatcherCursor}<button on:click={()=>loadDispatchers(dispatcherCursor)}>Load more dispatchers</button>{/if}<label>Type<select bind:value={create.type}><option value="">Select type</option>{#each options.types as type}<option>{type}</option>{/each}</select></label><label>Priority<select bind:value={create.priority}><option value="">Select priority</option>{#each options.priorities as priority}<option>{priority}</option>{/each}</select></label><label>Description<textarea bind:value={create.description}></textarea></label><label>Address<input bind:value={create.address}/></label><label>Location description<input bind:value={create.locationDescription}/></label><div class="two"><label>Latitude<input type="number" min="-90" max="90" bind:value={create.latitude}/></label><label>Longitude<input type="number" min="-180" max="180" bind:value={create.longitude}/></label></div><button on:click={createIncident}>Create incident</button></section><section class="card map"><h2>Location picker</h2><button class="mapcanvas" on:click={mapPoint}><span>Click to set coordinates</span>{#if create.latitude && create.longitude}<b style={`left:${(Number(create.longitude)+180)/3.6}%;top:${(90-Number(create.latitude))/1.8}%`}>●</b>{/if}</button><p>{create.latitude && create.longitude ? `${create.latitude}, ${create.longitude}` : 'No location selected'}</p></section></main>
  {:else if view==='terminal'}<main class="terminal"><section class="card"><h2>Resource terminal</h2><button on:click={loadTerminals}>Check this terminal</button><p>Only a registered terminal in your agency can control a vehicle. Unlocking requires an explicit new claim.</p>
    {#if terminal}<h3>{terminal.resource.displayName}</h3><p>{terminal.claimed ? 'This session controls the console.' : 'This session has no console claim.'}</p><p>{terminal.resource.availability} / {terminal.resource.operationalStatus}</p>
      {#if terminal.claimed}<button on:click={()=>man(terminal.resource,false)}>Release console</button>{:else}<button on:click={claimConfiguredTerminal}>Claim console</button>{/if}
    {:else}<p>No verified console is loaded. Refresh to check registration or return to incident reads.</p>{/if}
  </section></main>
  {:else}<div class="wide-filters"><strong>Filter incidents</strong><div class="filter-control"><button class="quiet" on:click={()=>filterMenu=filterMenu==='status'?null:'status'}>Status {incidentFilters.status.length ? `(${incidentFilters.status.length})` : ''}</button>{#if filterMenu==='status'}<div class="filter-menu">{#each ['open','in_progress','resolved','cancelled','closed'] as status}<label><input type="checkbox" value={status} bind:group={incidentFilters.status} on:change={()=>loadIncidents()}/>{status}</label>{/each}</div>{/if}</div><div class="filter-control"><button class="quiet" on:click={()=>filterMenu=filterMenu==='priority'?null:'priority'}>Priority {incidentFilters.priority.length ? `(${incidentFilters.priority.length})` : ''}</button>{#if filterMenu==='priority'}<div class="filter-menu">{#each options.priorities as priority}<label><input type="checkbox" value={priority} bind:group={incidentFilters.priority} on:change={()=>loadIncidents()}/>{priority}</label>{/each}</div>{/if}</div><div class="filter-control"><button class="quiet" on:click={()=>filterMenu=filterMenu==='type'?null:'type'}>Type {incidentFilters.type.length ? `(${incidentFilters.type.length})` : ''}</button>{#if filterMenu==='type'}<div class="filter-menu">{#each options.types as type}<label><input type="checkbox" value={type} bind:group={incidentFilters.type} on:change={()=>loadIncidents()}/>{type}</label>{/each}</div>{/if}</div><div class="filter-control"><button class="quiet" on:click={()=>filterMenu=filterMenu==='agency'?null:'agency'}>{incidentFilters.agencyId ? agencyNames[incidentFilters.agencyId] : 'Agency'}</button>{#if filterMenu==='agency'}<div class="filter-menu"><button class="menu-option" on:click={()=>{incidentFilters.agencyId='';filterMenu=null;loadIncidents()}}>All agencies</button>{#each visibleAgencies as agency}<button class="menu-option" on:click={()=>{incidentFilters.agencyId=agency.id;filterMenu=null;loadIncidents()}}>{agency.name}</button>{/each}{#if agencyCursor}<button class="menu-option" on:click={()=>loadAgencies(agencyCursor)}>Load more agencies</button>{/if}</div>{/if}</div><button on:click={()=>loadIncidents()}>Refresh</button></div><main class="workspace"><aside><div class="bar"><h2>Incidents</h2></div>{#each incidents as incident}<button class:selected={selected?.id===incident.id} class:owned={incident.ownerUserId===profile.userID} class="incident" on:click={()=>selectIncident(incident)}><b>{incident.type} · {incident.priority}</b><span>{incident.status}{incident.ownerUserId===profile.userID ? ' · Your incident' : ''}</span><small>{incident.location?.address || incident.location?.locationDescription || 'No location'} · {fmt(incident.updatedAtUtc)}</small></button>{/each}{#if incidentCursor}<button on:click={()=>loadIncidents(incidentCursor)}>Load more incidents</button>{/if}</aside><section class="detail">{#if selected}<div class="bar"><h1>{selected.type} <em>{selected.priority}</em></h1><span class="badge">{selected.status}</span></div><div class="facts">{#each Object.entries(selected) as [key,value]}{#if key !== 'location' && key !== 'createdByUserId'}<div class:wide={key==='description'}><b>{fieldLabel(key)}</b><span>{typeof value === 'object' ? JSON.stringify(value) : fieldValue(key, value)}</span></div>{/if}{/each}{#each Object.entries(selected.location || {}) as [key,value]}<div class:wide={key==='locationDescription'}><b>{fieldLabel(key)}</b><span>{fieldValue(key,value)}</span></div>{/each}</div>{#if selected.location?.latitude != null && selected.location?.longitude != null}<section class="location-map"><h3>Incident location</h3><iframe title="Incident location" src={`https://www.openstreetmap.org/export/embed.html?bbox=${Number(selected.location.longitude)-.02}%2C${Number(selected.location.latitude)-.02}%2C${Number(selected.location.longitude)+.02}%2C${Number(selected.location.latitude)+.02}&layer=mapnik&marker=${selected.location.latitude}%2C${selected.location.longitude}`}></iframe></section>{/if}{#if ownsSelected && selected.status !== 'closed'}<div class="actions"><button class="quiet" on:click={()=>editingIncident=!editingIncident}>{editingIncident ? 'Discard edits' : 'Edit incident'}</button>{#if profile.role==='dispatcher'}{#if selected.status==='open'}<button class="danger" on:click={()=>incidentAction('cancel')}>Cancel incident</button>{:else if selected.status==='in_progress'}<button on:click={()=>incidentAction('resolve')}>Resolve incident</button><button class="danger" on:click={()=>incidentAction('cancel')}>Cancel incident</button>{:else if ['resolved','cancelled'].includes(selected.status)}<button on:click={()=>incidentAction('close')}>Close incident</button>{/if}{/if}</div>{#if editingIncident}<section class="subform edit-incident"><h3>Edit incident</h3><div class="two"><label>Type<select bind:value={incidentEdit.type}>{#each options.types as type}<option>{type}</option>{/each}</select></label><label>Priority<select bind:value={incidentEdit.priority}>{#each options.priorities as priority}<option>{priority}</option>{/each}</select></label></div><label>Description<textarea bind:value={incidentEdit.description}></textarea></label><label>Address<input bind:value={incidentEdit.address}/></label><label>Location description<input bind:value={incidentEdit.locationDescription}/></label><div class="two"><label>Latitude<input type="number" min="-90" max="90" bind:value={incidentEdit.latitude}/></label><label>Longitude<input type="number" min="-180" max="180" bind:value={incidentEdit.longitude}/></label></div><button class="mapcanvas edit-map" on:click={editMapPoint}><span>Click map to set coordinates</span>{#if incidentEdit.latitude && incidentEdit.longitude}<b style={`left:${(Number(incidentEdit.longitude)+180)/3.6}%;top:${(90-Number(incidentEdit.latitude))/1.8}%`}>●</b>{/if}</button><button on:click={saveIncident}>Save incident</button></section>{/if}{/if}{#if profile.role==='dispatcher' && ownsSelected && ['open','in_progress'].includes(selected.status)}<section class="subform"><h3>Request resource</h3><div class="two"><label>Agency<select bind:value={requestForm.agencyId} on:change={()=>loadResources()}><option value="">All visible agencies</option>{#each visibleAgencies as agency}<option value={agency.id}>{agency.name}</option>{/each}</select></label><label>Resource type<select value={requestForm.types[0] || ''} on:change={(event)=>{requestForm.types=event.currentTarget.value?[event.currentTarget.value]:[];loadResources()}}><option value="">All resource types</option>{#each [...new Set(resources.map(resource=>resource.canonicalType))] as type}<option value={type}>{type}</option>{/each}</select></label></div><select bind:value={requestForm.resourceId}>{#each resources as resource}<option value={resource.id}>{resource.displayName} · {resource.canonicalType} · {resource.agencyId} · {resource.operationalStatus} · {resource.mannedByUserId || 'unmanned'}</option>{/each}</select>{#if resourceCursor}<button on:click={()=>loadResources(resourceCursor)}>Load more resources</button>{/if}<label>Request note<input bind:value={requestForm.note}/></label><button on:click={requestResource}>Request selected resource</button></section>{/if}{#if ['dispatcher', 'responder'].includes(profile.role)}<section><div class="bar"><h3>Active assignments</h3></div>{#each assignments as assignment}<article class="assignment"><b>{assignment.status} · {assignment.resourceId}</b><span>Agency {assignment.resourceAgencyId} · requested {fmt(assignment.requestedAtUtc)}</span><small>{assignment.requestNote || 'No request note'} · ETA {fmt(assignment.etaUtc)}</small>{#if profile.role==='dispatcher' && ownsSelected && ['requested','accepted'].includes(assignment.status)}<button class="danger" on:click={()=>assignmentAction(assignment,'cancel')}>Cancel {assignment.status==='requested' ? 'request' : 'assignment'}</button>{/if}{#if profile.role==='responder'}{#if controls(assignment)}{#if assignment.status==='requested'}<label>ETA (optional)<input type="datetime-local" bind:value={eta}/></label><button on:click={()=>assignmentAction(assignment,'accept')}>Accept</button><button on:click={()=>assignmentAction(assignment,'reject')}>Reject</button>{:else if assignment.status==='accepted'}<button on:click={()=>assignmentAction(assignment,'complete')}>Complete</button><button class="danger" on:click={()=>assignmentAction(assignment,'cancel')}>Cancel assignment</button>{/if}{:else}<p>Claim the authorized resource terminal to perform vehicle actions.</p>{/if}<button class="quiet" on:click={()=>openCrew(assignment)}>Crew</button>{/if}</article>{/each}{#if assignmentCursor}<button on:click={()=>loadMoreAssignments('active')}>Load more active assignments</button>{/if}</section><section><h3>Assignment history</h3>{#if !history.length && !historyCursor}<button on:click={()=>loadMoreAssignments('history')}>Load assignment history</button>{/if}{#each history as assignment}<article class="assignment"><b>{assignment.status} · {assignment.resourceId}</b><span>{fmt(assignment.requestedAtUtc)}</span></article>{/each}{#if historyCursor}<button on:click={()=>loadMoreAssignments('history')}>Load more history</button>{/if}</section>{/if}{:else}<div class="empty">Select an incident to inspect its full details and assignments.</div>{/if}</section>{#if profile.role==='responder'}<aside class="queue"><div class="bar"><h2>Assignment queue</h2><button on:click={()=>loadQueue()}>Refresh</button></div><label>Incident<input bind:value={queueFilters.incidentId} on:change={()=>loadQueue()}/></label><label>Resource<input bind:value={queueFilters.resourceId} on:change={()=>loadQueue()}/></label><label>Agency<input bind:value={queueFilters.agencyId} on:change={()=>loadQueue()}/></label><h3>Requested</h3>{#each queue.filter(x=>x.status==='requested') as item}<button class="incident" on:click={()=>selectIncident({id:item.incidentId})}><b>{item.resourceId}</b><small>{item.incidentId}</small></button>{/each}<h3>Accepted</h3>{#each queue.filter(x=>x.status==='accepted') as item}<button class="incident" on:click={()=>selectIncident({id:item.incidentId})}><b>{item.resourceId}</b><small>{item.incidentId}</small></button>{/each}{#if queueCursor}<button on:click={()=>loadQueue(queueCursor)}>Load more</button>{/if}</aside>{/if}</main>{/if}
  {#if crewAssignment}<div class="modal"><section class="card"><div class="bar"><h2>Assignment crew</h2><button class="quiet" on:click={()=>crewAssignment=null}>Close</button></div><p>Assignment {crewAssignment.id}</p>{#each crew as member}<div class="item"><span>{member.userId}<small>Added by {member.addedByUserId} · joined {fmt(member.joinedAtUtc)} · left {fmt(member.leftAtUtc)}</small></span>{#if controls(crewAssignment) && crewAssignment.status==='accepted' && !member.leftAtUtc}<button on:click={()=>removeCrew(member)}>Remove</button>{/if}</div>{/each}{#if crewCursor}<button on:click={()=>loadCrew(crewCursor)}>Load more crew</button>{/if}{#if controls(crewAssignment) && crewAssignment.status==='accepted'}<label>Responder user ID<input bind:value={crewUserId}/></label><button on:click={addCrew}>Add crew member</button><p>Only active responders in the vehicle agency are eligible.</p>{:else}<p>Crew editing requires the accepting responder's claimed terminal session.</p>{/if}</section></div>{/if}
  {#if disclosure}<div class="modal"><div class="card" role="dialog" aria-modal="true" aria-labelledby="enrollment-credentials" tabindex="-1"><div class="bar"><h2 id="enrollment-credentials">Enrollment credentials</h2><button class="quiet" on:click={()=>disclosure=null}>Dismiss and clear</button></div>
    <p>Employee: {disclosure.employee}</p>{#if disclosure.username}<p>Username: <strong>{disclosure.username}</strong></p>{:else}<p>Use this employee's existing username; a password reset does not change it.</p>{/if}
    <p>Enrollment password:</p><code class="credential-secret">{disclosure.password}</code>
    <p>Verify the employee's identity and communicate these credentials securely. This password remains in Keycloak for authorized enrollment/recovery; normal login and unlock use passkeys only.</p>
    <p>Common enrollment entry: <code>{location.origin}/</code>, then <strong>Set up your passkey</strong>. The employee should use their own browser profile, not your signed-in administrator session.</p>
    <p>This disclosure is temporary. Dismissing, navigating away, hiding the page, locking or signing out clears it. Ordinary employee reads cannot reveal the password again.</p>
  </div></div>{/if}
{/if}
