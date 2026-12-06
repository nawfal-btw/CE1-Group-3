# Application Server

## API

An http request traverses from

```
http -> application -
  -> domain
  -> repository
```

It traverses backwards from repository -> domain -> application -> http. Note that this is linear whereas forward traversal is not

Implementation-wise it runs as:
Server -> Router/Mux -> Handler -> []Handler -> []Service -> []Repository
[]: denotes the specific types: incident, assignment, resource, etc.

### Router/Mux

upon receiving a request, the mux is wrapped in middleware pre-routing: observability and authentication, and then routes the request the the handler function associated with the endpoint.

### Request Propagation through Dependency Injection

Each layer is associated with a struct (Handler, Service, ...). These structs have a dependency injection chain: Handler -> Service -> Repository
Each method on these structs should be named in a similar manner h.xyz, s.xyz, r.xyz for corresponding structs associated with the different layers for an endpoint. Thus the dependency looks as below

Transport

- `Handler` represents all routes and holds all dependencies (transport)
  - `[]Handler` represents the handler for a group of endpoints (transport)
    Application - `[]Service` represents that groups related services (application) - `[]Repository` represents those services database interactions (repository/postgres)

Domain is invoked within Service, not as a struct method on a dependency, but as free functions. Hence Domain functions should be isolated from all other layers, invoking only the file that specifies eligible values and transitions.

Also, the Service -> Repository dependency is through a repo interface defined in application layer i.e. `struct []Repository interface` { func1(in) (out), func2(in) (out), ...}. It is only during composition in main.go we specify the Repository implementation from the repo layer

### Data Transfer Objects

Each layer has its own representation of the object in question (incident, assignment, etc.) for multiple reasons: some information is only available later, some is irrelevant to propagate downstream, so on so forth.

Conversion to downstream representation is generally the responsibility of the upstream caller:
Transport -> Application
Application -> Domain

Repository is the exception taking the canonical domain representation and doing the conversion to DB row itself. It is likewise responsible for returning domain objects for services that require fetching an object (GET, conditionally PATCH): domain in -> domain out is why making it an interface is convenient

Hence, transport should import application, application should import domain, and repository should import domain. Repository should be self-contained: taking domain DTO as input and returning domain DTO as output. Repository functions should then implement the application specified repo interface

Use naming convention:

- Transport -> {verb}{Object}Req : e.g. createIncidentReq
- Application -> {Verb}{Object}Cmd : e.g. CreateIncidentCmd
- Domain -> {Verb}{Object}Dom : e.g. CreateIncidentDom
  Note the casing: uppercase exports the struct/function, lowercase does not. For representations/functions that dont cross packages use lowercase.

Despite sounding like functions these are structs. Endpoints vary in the information they take from the client. A GET request could contain only an ID embedded in the URI, whereas a POST would likely contain the whole object in JSON representation. Unmarshalling into a Go object would therefore also require different DTOs

Only a single return struct should be defined at each layer. Regardless of _POST/PATCH/GET endpoint_, the DTOs during back-traversal should be identical. Variation would be in the amount/representation: hashmap (map{DTO}), array/slice ([]DTO), etc.

- Transport -> {Object}{Response}
- Application -> {Object}{Result}
- Application -> {Object}
- Repository -> domain.{Object}

When constructing helper functions, consider if the utility they provide is generic like unmarshalling, conversion, and the like. Check if they're already present in helpers.go or add them if not.

When an endpoint is dependent on the user in regards to IAM: carry the identity to the application layer. within the Service, ensure that the returned data is scoped according to the user, or denied flat out. This is most prominent during GET/PATCH, but POST request may require the identity nested within the object as well.

### API routes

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
