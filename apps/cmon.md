# Application Server

An http request traverses from http -> application -> domain -> repository

## http

all http request goes Router -> Handler

## Router

upon receiving request:

- Applies:
  - observability middleware
  - authentication middleware
- Routes to specified handler function through mux
- logs details: succ. authentication

### API routes

All routes are authenticated.

- `ops` routes support day-to-day emergency coordination.
- `site-admin` routes maintain the administrator's own agency profile.
- `sys-admin` routes manage system-wide configuration and governance.
- Operational visibility is scoped to the requester's dispatch centre, associated agencies, and interoperating agencies.
- Site-administration visibility is scoped to agencies the administrator is responsible for.

```text
/api/v1
  GET: Return authenticated user's profile and permissions.
    /me

  /ops
    /incidents
      GET: List visible incidents using operational filters.
      POST: Create a new incident.
      /{incidentId}
        GET: Retrieve operational incident details.
        PATCH: Update operational incident information.
        /resolve
          POST: Resolve incident and release active assignments.
        /cancel
          POST: Cancel incident and release active assignments.
        /close
          POST: Close a resolved incident.
        /assignments
          GET: List assignments associated with incident.
          POST: Request a resource assignment.
    /assignments
      GET: List visible assignments requiring operational attention.
      /{assignmentId}
        GET: Retrieve operational assignment details.
        /accept
          POST: Accept a requested resource assignment.
        /reject
          POST: Reject a requested resource assignment.
        /cancel
          POST: Cancel an active resource assignment.
        /complete
          POST: Complete assignment and release resource.

    /agencies
      GET: List associated and interoperating agencies.
      /{agencyId}
        GET: Retrieve operational agency details.
        /resources
          GET: List agency resources visible to requester.
        /operators
          GET: List agency operators visible to requester.

    /resources
      GET: List resources visible to requester.
      /{resourceId}
        GET: Retrieve operational resource details.
        /assignments
          GET: List resource assignment history.

    /operators
      GET: List operators visible to requester.
      /{operatorId}
        GET: Retrieve operational operator details.
        /assignments
          GET: List operator assignment history.

  /site-admin
    /agency
      GET: Retrieve the administrator's agency profile.
      PATCH: Update the administrator's agency profile.
      /resources
        GET: List the agency's resources.
        POST: Register a resource with the agency.
        /{resourceId}
          GET: Retrieve agency resource details.
          PATCH: Update resource administrative details.
          /availability
            POST: Update resource functional availability.
          /archive
            POST: Archive a resource from agency operations.
          /restore
            POST: Restore an archived resource.
      /operators
        GET: List the agency's operators.
        POST: Register an operator with the agency.
        /{operatorId}
          GET: Retrieve agency operator details.
          PATCH: Update operator administrative details.
          /availability
            POST: Update operator functional availability.
          /archive
            POST: Archive an operator from agency operations.
          /restore
            POST: Restore an archived operator.

  /sys-admin
    # Reserved for future system-wide administration endpoints.

  /events
    GET: Open authenticated real-time event stream.
```

### Lifecycle rules

Handler

### Dependendy Injection Structure

All objects have a dependency injection chain Handler -> Service -> Repository
Each method on these structs should be named the same h.xyz, s.xyz, r.xyz for respective endpoints

- IncidentHandler
  - IncidentService
    - IncidentRepository
- ResourceHandler
  - ResourceService
    - ResourceRepository
- AssignmentHandler
  - AssignmentService
    - AssignmentRepository
