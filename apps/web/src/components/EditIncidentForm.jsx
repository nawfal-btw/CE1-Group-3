import { useState } from 'react'

// Edits an incident with PATCH /api/v1/ops/incidents/{id}.
//
// `fields` says which inputs this user may change: a dispatcher gets every field, an operator only
// the description (the permissions table in internal/application/authorization.go). Only the
// fields that actually changed are sent, so an operator's request never contains a forbidden field.
// An emptied input is sent as null, which clears that value in the database.
export const ALL_INCIDENT_FIELDS = ['type', 'priority', 'description', 'address', 'locationDescription', 'latitude', 'longitude']

export default function EditIncidentForm({ incident, options, fields, onSave, onCancel }) {
  const [form, setForm] = useState(() => toForm(incident))
  const [saving, setSaving] = useState(false)
  const may = (field) => fields.includes(field)

  function handleChange(event) {
    const { name, value } = event.target
    setForm((current) => ({ ...current, [name]: value }))
  }

  async function handleSubmit(event) {
    event.preventDefault()
    const changes = toPatchBody(toForm(incident), form)
    if (Object.keys(changes).length === 0) {
      onCancel() // nothing changed: no request needed
      return
    }
    setSaving(true)
    try {
      await onSave(changes) // on error, the page shows the message and the form stays open
    } finally {
      setSaving(false)
    }
  }

  return (
    <form onSubmit={handleSubmit} className="form edit-form">
      {may('type') && (
        <label>
          Type
          <select name="type" value={form.type} onChange={handleChange}>
            <option value="">— none —</option>
            {options?.types.map((entry) => (
              <option key={entry.code} value={entry.code}>
                {entry.label}
              </option>
            ))}
          </select>
        </label>
      )}
      {may('priority') && (
        <label>
          Priority
          <select name="priority" value={form.priority} onChange={handleChange}>
            <option value="">— none —</option>
            {options?.priorities.map((entry) => (
              <option key={entry.code} value={entry.code}>
                {entry.label}
              </option>
            ))}
          </select>
        </label>
      )}
      {may('description') && (
        <label>
          Description
          <textarea name="description" value={form.description} onChange={handleChange} rows={3} autoFocus />
        </label>
      )}
      {may('address') && (
        <fieldset>
          <legend>Location</legend>
          <label>
            Address
            <input name="address" value={form.address} onChange={handleChange} />
          </label>
          <label>
            Location description
            <input name="locationDescription" value={form.locationDescription} onChange={handleChange} />
          </label>
          <div className="row">
            <label>
              Latitude
              <input name="latitude" type="number" step="any" value={form.latitude} onChange={handleChange} />
            </label>
            <label>
              Longitude
              <input name="longitude" type="number" step="any" value={form.longitude} onChange={handleChange} />
            </label>
          </div>
        </fieldset>
      )}
      <div className="actions">
        <button type="button" onClick={onCancel} disabled={saving}>
          Cancel
        </button>
        <button type="submit" className="primary" disabled={saving}>
          {saving ? 'Saving…' : 'Save'}
        </button>
      </div>
    </form>
  )
}

// The incident from the API as form values. Inputs hold text, so null becomes ''.
function toForm(incident) {
  const text = (value) => (value === null || value === undefined ? '' : String(value))
  return {
    type: text(incident.type),
    priority: text(incident.priority),
    description: text(incident.description),
    address: text(incident.location.address),
    locationDescription: text(incident.location.locationDescription),
    latitude: text(incident.location.latitude),
    longitude: text(incident.location.longitude),
  }
}

// Builds the PATCH body with only the changed fields, in the shape the API expects:
// { type, priority, description, location: { address, locationDescription, latitude, longitude } }
function toPatchBody(before, after) {
  const body = {}
  const location = {}
  const changed = (field) => before[field] !== after[field]
  const number = (value) => (value.trim() === '' ? null : Number(value))
  const string = (value) => (value.trim() === '' ? null : value.trim())

  if (changed('type')) body.type = number(after.type)
  if (changed('priority')) body.priority = number(after.priority)
  if (changed('description')) body.description = string(after.description)
  if (changed('address')) location.address = string(after.address)
  if (changed('locationDescription')) location.locationDescription = string(after.locationDescription)
  if (changed('latitude')) location.latitude = number(after.latitude)
  if (changed('longitude')) location.longitude = number(after.longitude)
  if (Object.keys(location).length > 0) body.location = location
  return body
}
