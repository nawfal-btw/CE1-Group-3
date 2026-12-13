<script>
  // Assignments of one incident as a table: which resources were requested, which are accepted and
  // on their way (with ETA), and how far they are from the incident. The action buttons per row
  // depend on the user's role, as before: the owning dispatcher cancels; a responder accepts (with an
  // optional ETA), rejects, completes, cancels and manages the crew.
  import { clock, distanceKm, formatDistance, incidentOrigin, relative, words } from './format.js'

  export let assignments = []
  export let resourcesById = {}   // resource id -> resource (name, type, position) for this incident
  export let agencyNames = {}
  export let incident = null
  export let role = ''            // 'dispatcher' | 'responder' | ...
  export let canCancel = false    // the dispatcher owns this incident
  export let showActions = true   // false for the history table
  export let busy = false
  export let onAction = async (_assignment, _action, _eta) => {}
  export let onCrew = (_assignment) => {}

  let etas = {} // assignment id -> ETA typed by the responder before accepting

  $: origin = incidentOrigin(incident)
  // Waiting for an answer first, then the accepted ones by arrival time.
  $: rows = [...assignments].sort((a, b) =>
    order(a) - order(b) || (new Date(a.etaUtc || a.requestedAtUtc) - new Date(b.etaUtc || b.requestedAtUtc)))

  function order(assignment) {
    return { requested: 0, accepted: 1 }[assignment.status] ?? 2
  }

  // What is happening with the resource right now, in words the dispatcher can scan.
  function state(assignment) {
    const eta = assignment.etaUtc ? new Date(assignment.etaUtc) : null
    switch (assignment.status) {
      case 'requested': return { label: 'Requested', tone: 'wait', detail: `waiting for an answer · ${relative(assignment.requestedAtUtc)}` }
      case 'accepted':
        if (!eta) return { label: 'Accepted', tone: 'go', detail: `no ETA given · accepted ${relative(assignment.acceptedAtUtc)}` }
        return eta > new Date()
          ? { label: 'En route', tone: 'go', detail: `arrives ${relative(assignment.etaUtc)}` }
          : { label: 'ETA passed', tone: 'late', detail: `expected ${relative(assignment.etaUtc)}` }
      case 'completed': return { label: 'Completed', tone: 'done', detail: relative(assignment.completedAtUtc) }
      case 'rejected': return { label: 'Rejected', tone: 'bad', detail: relative(assignment.rejectedAtUtc) }
      case 'cancelled': return { label: 'Cancelled', tone: 'off', detail: relative(assignment.cancelledAtUtc) }
      case 'freed': return { label: 'Released', tone: 'off', detail: relative(assignment.freedAtUtc) }
      default: return { label: words(assignment.status), tone: 'off', detail: '' }
    }
  }

  function accept(assignment) {
    const typed = etas[assignment.id]
    return onAction(assignment, 'accept', typed ? new Date(typed).toISOString() : null)
  }
</script>

{#if !rows.length}
  <p class="muted none">No assignments.</p>
{:else}
  <div class="scroll">
    <table>
      <thead>
        <tr>
          <th>Resource</th><th>Type</th><th>Agency</th><th>Status</th><th>Requested</th><th>ETA</th><th>Position</th><th>Note</th>{#if showActions}<th></th>{/if}
        </tr>
      </thead>
      <tbody>
        {#each rows as assignment (assignment.id)}
          {@const resource = resourcesById[assignment.resourceId]}
          {@const now = state(assignment)}
          {@const km = distanceKm(origin, resource?.location)}
          <tr>
            <td>
              <b>{resource?.displayName || 'Resource'}</b>
              <small>{resource?.attributes?.radioCallsign || assignment.resourceId.slice(0, 8)}</small>
            </td>
            <td>{resource ? words(resource.canonicalType) : '—'}</td>
            <td>{agencyNames[assignment.resourceAgencyId] || 'Other agency'}</td>
            <td><span class="pill {now.tone}">{now.label}</span><small>{now.detail}</small></td>
            <td class="nowrap">{clock(assignment.requestedAtUtc)}</td>
            <td class="nowrap">{assignment.etaUtc ? clock(assignment.etaUtc) : '—'}</td>
            <td class="nowrap">
              {#if km != null}<b>{formatDistance(km)}</b><small>{relative(resource.location.recordedAtUtc)}</small>{:else}<span class="muted">—</span>{/if}
            </td>
            <td class="note">{assignment.requestNote || '—'}</td>
            {#if showActions}
              <td class="actions-cell">
                {#if role === 'dispatcher' && canCancel && ['requested', 'accepted'].includes(assignment.status)}
                  <button class="danger" disabled={busy} on:click={() => onAction(assignment, 'cancel')}>Cancel {assignment.status === 'requested' ? 'request' : 'assignment'}</button>
                {/if}
                {#if role === 'responder'}
                  {#if assignment.status === 'requested'}
                    <label class="eta">ETA <input type="datetime-local" bind:value={etas[assignment.id]} /></label>
                    <button disabled={busy} on:click={() => accept(assignment)}>Accept</button>
                    <button class="danger" disabled={busy} on:click={() => onAction(assignment, 'reject')}>Reject</button>
                  {:else if assignment.status === 'accepted'}
                    <button disabled={busy} on:click={() => onAction(assignment, 'complete')}>Complete</button>
                    <button class="danger" disabled={busy} on:click={() => onAction(assignment, 'cancel')}>Cancel</button>
                  {/if}
                  <button class="quiet" on:click={() => onCrew(assignment)}>Crew</button>
                {/if}
              </td>
            {/if}
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
{/if}

<style>
  .scroll { overflow-x: auto; background: #fff; border: 1px solid #dce6ea; border-radius: 8px; margin: .4rem 0 .6rem }
  table { width: 100%; border-collapse: collapse; font-size: .86rem }
  th { text-align: left; font-size: .72rem; text-transform: uppercase; letter-spacing: .04em; color: #64748b; background: #f8fafc; padding: .55rem .65rem; border-bottom: 1px solid #dce6ea; white-space: nowrap }
  td { padding: .55rem .65rem; border-bottom: 1px solid #edf2f5; vertical-align: middle }
  tr:last-child td { border-bottom: 0 }
  td b { display: block }
  td small { display: block; color: #64748b; font-size: .74rem; margin-top: .15rem }
  .nowrap { white-space: nowrap }
  .note { max-width: 220px; color: #334155 }
  .pill { display: inline-block; padding: .2rem .55rem; border-radius: 999px; font-size: .74rem; font-weight: 600; white-space: nowrap }
  .wait { background: #fef0c7; color: #93370d }   /* requested, waiting for an answer */
  .go { background: #dbeafe; color: #1e40af }     /* accepted / en route */
  .late { background: #fde2e7; color: #9f1239 }   /* ETA has passed */
  .done { background: #dcfae6; color: #146c3a }   /* completed */
  .bad { background: #fee4e2; color: #912018 }    /* rejected */
  .off { background: #eef2f6; color: #475569 }    /* cancelled / released */
  .actions-cell { white-space: nowrap }
  .actions-cell button { padding: .4rem .7rem; font-size: .82rem; margin: .15rem .2rem .15rem 0 }
  .eta { display: inline-block; font-size: .72rem; margin-right: .3rem; vertical-align: middle }
  .eta input { padding: .3rem; font-size: .8rem; margin-top: .1rem }
  .muted { color: #94a3b8 }
  .none { margin: .3rem 0 .8rem }
</style>
