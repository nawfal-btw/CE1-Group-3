// Which buttons to show to whom. It mirrors the permissions table in
// internal/application/authorization.go. Hiding a button is only a convenience:
// the API checks every action again and answers 403 if it is not allowed.

export function hasRole(user, role) {
  return user.roles.includes(role)
}

export const can = {
  createIncident: (user) => hasRole(user, 'dispatcher'),
  editIncidentDescription: (user) => hasRole(user, 'dispatcher') || hasRole(user, 'operator'),
  requestAssignment: (user) => hasRole(user, 'dispatcher'),
  cancelAssignment: (user) => hasRole(user, 'dispatcher'),
  // Accept, reject and complete: operators, and only for resources of their own agency.
  respondToAssignment: (user, assignment) => hasRole(user, 'operator') && assignment.resourceAgencyId === user.agencyId,
  completeAssignment: (user, assignment) => hasRole(user, 'operator') && assignment.resourceAgencyId === user.agencyId,
}
