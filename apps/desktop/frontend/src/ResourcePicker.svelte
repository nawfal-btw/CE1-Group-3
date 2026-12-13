<script>
  // Table of requestable resources for the dispatcher who owns an incident.
  // Shows every attribute as a column, colours operational / manned status, and sorts by distance to
  // the incident, owning agency, readiness, type or name. The dispatcher selects resources in the
  // table, writes a note for each one in the "Selected resources" list, and requests them together.
  export let resources = []          // from GET /ops/resources (each may have a `location`)
  export let incident = null         // the selected incident (its location is the reference point)
  export let agencyNames = {}        // agency id -> name, for the visible agencies
  export let ownAgencyId = ''        // the dispatcher's agency, marked "yours" in the table
  export let busy = false
  export let hasMore = false
  export let onLoadMore = () => {}
  // Receives [{ resource, note }] and returns the failures as [{ id, message }].
  export let onRequest = async (_items) => []

  // The resources selected for request: { resource, note, error }. Kept here (not derived from
  // `resources`), so a selection survives changing the filters or sort.
  let picked = []
  $: pickedIds = new Set(picked.map(item => item.resource.id))

  function toggle(resource) {
    picked = pickedIds.has(resource.id)
      ? picked.filter(item => item.resource.id !== resource.id)
      : [...picked, { resource, note: '', error: '' }]
  }
  function remove(id) { picked = picked.filter(item => item.resource.id !== id) }

  async function submit() {
    const failures = await onRequest(picked.map(({ resource, note }) => ({ resource, note })))
    const failed = new Map((failures || []).map(failure => [failure.id, failure.message]))
    // Requested resources leave the list; failed ones stay, with the reason.
    picked = picked.filter(item => failed.has(item.resource.id)).map(item => ({ ...item, error: failed.get(item.resource.id) }))
  }
  function summary(resource) {
    const km = formatDistance(distanceKm(origin, resource.location))
    return [words(resource.canonicalType), agencyNames[resource.agencyId], km].filter(Boolean).join(' · ')
  }

  const SORTS = [
    { key: 'distance', label: 'Nearest' },
    { key: 'readiness', label: 'Ready first' },
    { key: 'agency', label: 'Agency' },
    { key: 'type', label: 'Type' },
    { key: 'name', label: 'Name' },
  ]

  $: origin = incident?.location?.latitude != null && incident?.location?.longitude != null
    ? { lat: Number(incident.location.latitude), lng: Number(incident.location.longitude) }
    : null
  // Default: nearest first when the incident has coordinates, otherwise ready resources first.
  let sortKey = null
  $: activeSort = sortKey ?? (origin ? 'distance' : 'readiness')

  $: rows = resources.map(resource => ({
    resource,
    distance: distanceKm(origin, resource.location),
    agency: resource.agencyId === ownAgencyId ? `${agencyNames[resource.agencyId] || 'Your agency'} (yours)` : agencyNames[resource.agencyId] || 'Other agency',
    operational: resource.operationalStatus === 'operational',
    manned: !!resource.mannedByUserId,
    // The API only accepts requests for resources that are operational AND manned
    // (someone is staffing the vehicle terminal); others are shown but cannot be selected.
    blocked: resource.operationalStatus !== 'operational' ? 'Out of service: cannot be requested'
      : !resource.mannedByUserId ? 'Unmanned: nobody is staffing it, so it cannot be requested'
      : '',
    callsign: resource.attributes?.radioCallsign,
    details: Object.entries(resource.attributes || {}).filter(([key]) => key !== 'radioCallsign'),
  }))
  $: sorted = [...rows].sort(compare(activeSort))

  // Great-circle distance in km (haversine), or null when either position is unknown.
  function distanceKm(from, to) {
    if (!from || to?.latitude == null || to?.longitude == null) return null
    const rad = x => x * Math.PI / 180
    const dLat = rad(to.latitude - from.lat), dLng = rad(to.longitude - from.lng)
    const a = Math.sin(dLat / 2) ** 2 + Math.cos(rad(from.lat)) * Math.cos(rad(to.latitude)) * Math.sin(dLng / 2) ** 2
    return 6371 * 2 * Math.asin(Math.sqrt(a))
  }

  // Unknown distances always go last; every sort falls back to the name so the order is stable.
  function compare(key) {
    const byName = (a, b) => a.resource.displayName.localeCompare(b.resource.displayName)
    const byDistance = (a, b) => (a.distance ?? Infinity) - (b.distance ?? Infinity)
    const readiness = row => (row.operational ? 0 : 2) + (row.manned ? 0 : 1)
    return {
      distance: (a, b) => byDistance(a, b) || byName(a, b),
      readiness: (a, b) => readiness(a) - readiness(b) || byDistance(a, b) || byName(a, b),
      agency: (a, b) => a.agency.localeCompare(b.agency) || byDistance(a, b) || byName(a, b),
      type: (a, b) => a.resource.canonicalType.localeCompare(b.resource.canonicalType) || byDistance(a, b) || byName(a, b),
      name: byName,
    }[key]
  }

  function words(text) {
    const spaced = String(text).replace(/_/g, ' ').replace(/([a-z])([A-Z])/g, '$1 $2').toLowerCase()
    return spaced.charAt(0).toUpperCase() + spaced.slice(1)
  }
  function detailValue(value) {
    if (value === true) return 'yes'
    if (value === false) return 'no'
    return typeof value === 'object' ? JSON.stringify(value) : String(value)
  }
  function formatDistance(km) {
    if (km == null) return null
    return km < 1 ? `${Math.round(km * 1000)} m` : `${km.toFixed(km < 10 ? 1 : 0)} km`
  }
  function age(iso) {
    if (!iso) return ''
    const minutes = Math.round((Date.now() - new Date(iso).getTime()) / 60000)
    if (minutes < 60) return `${minutes} min ago`
    if (minutes < 48 * 60) return `${Math.round(minutes / 60)} h ago`
    return `${Math.round(minutes / 1440)} days ago`
  }
</script>

<div class="picker">
  <div class="controls">
    <div class="sort" role="group" aria-label="Sort resources">
      <span>Sort by</span>
      {#each SORTS as option}
        <button
          class:on={activeSort === option.key}
          disabled={option.key === 'distance' && !origin}
          title={option.key === 'distance' && !origin ? 'The incident has no coordinates' : ''}
          on:click={() => (sortKey = option.key)}>{option.label}</button>
      {/each}
    </div>
  </div>

  {#if !origin}<p class="hint">This incident has no coordinates, so distance cannot be calculated. Add them with "Edit incident".</p>{/if}

  {#if !sorted.length}
    <p class="empty-table">No available resources match these filters.</p>
  {:else}
    <div class="scroll">
      <table>
        <thead>
          <tr>
            <th>Resource</th><th>Type</th><th>Agency</th><th>Status</th><th>Crew</th><th>Distance</th><th>Details</th><th></th>
          </tr>
        </thead>
        <tbody>
          {#each sorted as row (row.resource.id)}
            <tr class:out={!!row.blocked} class:picked={pickedIds.has(row.resource.id)}>
              <td><b>{row.resource.displayName}</b>{#if row.callsign}<small>{row.callsign}</small>{/if}</td>
              <td>{words(row.resource.canonicalType)}</td>
              <td>{row.agency}</td>
              <td><span class="pill" class:good={row.operational} class:bad={!row.operational}>{row.operational ? 'Operational' : 'Out of service'}</span></td>
              <td><span class="pill" class:good={row.manned} class:warn={!row.manned}>{row.manned ? 'Manned' : 'Unmanned'}</span></td>
              <td class="distance">
                {#if row.distance != null}<b>{formatDistance(row.distance)}</b><small>position {age(row.resource.location.recordedAtUtc)}</small>
                {:else if !row.resource.location}<span class="muted">No position</span>
                {:else}<span class="muted">—</span>{/if}
              </td>
              <td class="details">
                {#each row.details as [key, value]}<span class="chip">{words(key)}: {detailValue(value)}</span>{:else}<span class="muted">—</span>{/each}
              </td>
              <td>
                <button
                  class="select"
                  class:on={pickedIds.has(row.resource.id)}
                  disabled={busy || !!row.blocked}
                  title={row.blocked || (pickedIds.has(row.resource.id) ? 'Click to remove from the selection' : `Add ${row.resource.displayName} to the selection`)}
                  on:click={() => toggle(row.resource)}>{pickedIds.has(row.resource.id) ? 'Selected ✓' : 'Select'}</button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
  {#if hasMore}<button class="more" on:click={onLoadMore}>Load more resources</button>{/if}

  <section class="selection">
    <h4>Selected resources {#if picked.length}<span class="count">{picked.length}</span>{/if}</h4>
    {#if !picked.length}
      <p class="muted">Select resources in the table to request them. You can add a note for each one.</p>
    {:else}
      {#each picked as item (item.resource.id)}
        <div class="chosen" class:failed={item.error}>
          <div class="who">
            <b>{item.resource.displayName}</b>
            <small>{summary(item.resource)}</small>
            {#if item.error}<small class="reason">Not requested: {item.error}</small>{/if}
          </div>
          <label>Request note<input bind:value={item.note} placeholder="Optional" /></label>
          <button class="quiet" title="Remove from the selection" on:click={() => remove(item.resource.id)}>Remove</button>
        </div>
      {/each}
      <div class="submit">
        <button disabled={busy} on:click={submit}>{busy ? 'Requesting…' : `Request ${picked.length} resource${picked.length === 1 ? '' : 's'}`}</button>
      </div>
    {/if}
  </section>
</div>

<style>
  .picker { margin-top: .75rem }
  .controls { display: flex; gap: 1rem; align-items: end; flex-wrap: wrap; margin-bottom: .6rem }
  .sort { display: flex; gap: .25rem; align-items: center; flex-wrap: wrap }
  .sort span { font-size: .78rem; color: #475569; margin-right: .25rem }
  .sort button { background: #e2e8f0; color: #334155; padding: .4rem .7rem; font-size: .85rem }
  .sort button.on { background: #075985; color: #fff }
  .hint { font-size: .8rem; color: #8a5a00; margin: .2rem 0 .6rem }
  .empty-table { color: #64748b; padding: .8rem 0 }
  .scroll { overflow-x: auto; background: #fff; border: 1px solid #dce6ea; border-radius: 8px }
  table { width: 100%; border-collapse: collapse; font-size: .86rem }
  th { text-align: left; font-size: .72rem; text-transform: uppercase; letter-spacing: .04em; color: #64748b; background: #f8fafc; padding: .55rem .65rem; border-bottom: 1px solid #dce6ea; white-space: nowrap }
  td { padding: .55rem .65rem; border-bottom: 1px solid #edf2f5; vertical-align: middle }
  tr:last-child td { border-bottom: 0 }
  tr.out td { background: #fbfbfc; color: #94a3b8 }
  td b { display: block }
  td small { display: block; color: #64748b; font-size: .74rem; margin-top: .1rem }
  .distance { white-space: nowrap }
  .pill { display: inline-block; padding: .2rem .55rem; border-radius: 999px; font-size: .74rem; font-weight: 600; white-space: nowrap }
  .good { background: #dcfae6; color: #146c3a }
  .warn { background: #fef0c7; color: #93370d }
  .bad { background: #fee4e2; color: #912018 }
  .details { min-width: 180px }
  .chip { display: inline-block; background: #eef4f7; color: #334155; border-radius: 4px; padding: .12rem .4rem; margin: .1rem .2rem .1rem 0; font-size: .74rem }
  .muted { color: #94a3b8 }
  td button { padding: .4rem .75rem; font-size: .85rem }
  .select { background: #e2e8f0; color: #075985; min-width: 6.5rem }
  .select.on { background: #075985; color: #fff }
  tr.picked td { background: #eaf4fb }
  .selection { margin-top: 1rem; padding: .9rem; background: #fff; border: 1px solid #dce6ea; border-radius: 8px }
  .selection h4 { margin: 0 0 .6rem; display: flex; align-items: center; gap: .45rem }
  .count { background: #075985; color: #fff; border-radius: 999px; font-size: .72rem; padding: .1rem .5rem }
  .chosen { display: grid; grid-template-columns: minmax(180px, 1fr) minmax(220px, 2fr) auto; gap: .75rem; align-items: end; padding: .6rem 0; border-top: 1px solid #edf2f5 }
  .chosen:first-of-type { border-top: 0 }
  .chosen label { font-size: .78rem }
  .chosen.failed .who b { color: #912018 }
  .who small { display: block; color: #64748b; font-size: .76rem; margin-top: .15rem }
  .reason { color: #912018 !important }
  .submit { display: flex; justify-content: flex-end; margin-top: .6rem }
  .more { margin-top: .6rem }
</style>
