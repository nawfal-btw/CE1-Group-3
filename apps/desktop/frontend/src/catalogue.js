// Helpers for the type catalogues from GET /opt/incident and GET /opt/resource.
// Both are 3-level trees ({ code, name, level, parentCode }); incidents and resources use level-3 codes.
import { words } from './format.js'

export const byCode = types => Object.fromEntries((types || []).map(type => [type.code, type]))

// Level-3 types grouped under their level-2 parent, for <optgroup label="Fire › Structure">.
export function groups(types) {
  const index = byCode(types)
  return (types || []).filter(type => type.level === 2).map(group => ({
    label: `${index[group.parentCode]?.name || group.parentCode} › ${group.name}`,
    options: types.filter(type => type.level === 3 && type.parentCode === group.code),
  }))
}

// Display name for a code; unknown codes fall back to readable words.
export const typeName = (index, code) => index[code]?.name || words(code)

// "Fire › Structure › Building fire"
export function typePath(index, code) {
  const names = []
  for (let type = index[code]; type; type = index[type.parentCode]) names.unshift(type.name)
  return names.length ? names.join(' › ') : words(code)
}
