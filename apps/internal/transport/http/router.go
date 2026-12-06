// This file registers versioned HTTP routes and connects them to handlers. It defines the API
// surface, but delegates request behavior to handlers and application services.
package http

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	application "github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/observability"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type Handler struct {
	agencyHandler     *AgencyHandler
	assignmentHandler *AssignmentHandler
	incidentHandler   *IncidentHandler
	operatorHandler   *OperatorHandler
	resourceHandler   *ResourceHandler
	siteAdminHandler  *SiteAdminHandler
	sysAdminHandler   *SysAdminHandler
	userService       *application.UserService
	logger            *slog.Logger
	tracer            trace.Tracer
	traceContext      propagation.TextMapPropagator
}

func NewHandler(
	agencyHandler *AgencyHandler,
	assignmentHandler *AssignmentHandler,
	incidentHandler *IncidentHandler,
	operatorHandler *OperatorHandler,
	resourceHandler *ResourceHandler,
	siteAdminHandler *SiteAdminHandler,
	sysAdminHandler *SysAdminHandler,
	userService *application.UserService,
	logger *slog.Logger,
	tracer trace.Tracer,
	traceContext propagation.TextMapPropagator) *Handler {
	return &Handler{
		agencyHandler:     agencyHandler,
		assignmentHandler: assignmentHandler,
		incidentHandler:   incidentHandler,
		operatorHandler:   operatorHandler,
		resourceHandler:   resourceHandler,
		siteAdminHandler:  siteAdminHandler,
		sysAdminHandler:   sysAdminHandler,
		userService:       userService,
		logger:            logger,
		tracer:            tracer,
		traceContext:      traceContext}
}

func (h Handler) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/v1/me", h.getCurrentUser)
	mux.HandleFunc("GET /api/v1/health", h.checkHealth)
	operationRoutes(mux, h)
	siteAdminRoutes(mux, h)
	sysAdminRoutes(mux, h)

	return h.middleware(mux)
}

func operationRoutes(mux *http.ServeMux, h Handler) {
	// Incidents
	// The literal path "options" wins over the {incidentID} wildcard, so it is never parsed as an ID.
	mux.HandleFunc("GET /api/v1/ops/incidents/options", h.incidentHandler.getIncidentOptions)
	mux.HandleFunc("GET /api/v1/ops/incidents", h.incidentHandler.listIncidents)
	mux.HandleFunc("POST /api/v1/ops/incidents", h.incidentHandler.createIncident)

	mux.HandleFunc("GET /api/v1/ops/incidents/{incidentID}", h.incidentHandler.getIncident)
	mux.HandleFunc("PATCH /api/v1/ops/incidents/{incidentID}", h.incidentHandler.patchIncident)

	mux.HandleFunc("POST /api/v1/ops/incidents/{incidentID}/resolve", h.incidentHandler.resolveIncident)
	mux.HandleFunc("POST /api/v1/ops/incidents/{incidentID}/cancel", h.incidentHandler.cancelIncident)
	mux.HandleFunc("POST /api/v1/ops/incidents/{incidentID}/close", h.incidentHandler.closeIncident)

	mux.HandleFunc("GET /api/v1/ops/incidents/{incidentID}/assignments", h.assignmentHandler.listIncidentAssignments)
	mux.HandleFunc("POST /api/v1/ops/incidents/{incidentID}/assignments", h.assignmentHandler.requestAssignment)

	// Assignments
	mux.HandleFunc("GET /api/v1/ops/assignments", h.assignmentHandler.listAssignments)
	mux.HandleFunc("GET /api/v1/ops/assignments/{assignmentId}", h.assignmentHandler.getAssignment)

	mux.HandleFunc("POST /api/v1/ops/assignments/{assignmentId}/accept", h.assignmentHandler.acceptAssignment)
	mux.HandleFunc("POST /api/v1/ops/assignments/{assignmentId}/reject", h.assignmentHandler.rejectAssignment)
	mux.HandleFunc("POST /api/v1/ops/assignments/{assignmentId}/cancel", h.assignmentHandler.cancelAssignment)
	mux.HandleFunc("POST /api/v1/ops/assignments/{assignmentId}/complete", h.assignmentHandler.completeAssignment)

	// Operational agency views
	mux.HandleFunc("GET /api/v1/ops/agencies", h.agencyHandler.listVisibleAgencies)
	mux.HandleFunc("GET /api/v1/ops/agencies/{agencyId}", h.agencyHandler.getOperationalAgency)

	mux.HandleFunc("GET /api/v1/ops/agencies/{agencyId}/resources", h.resourceHandler.listAgencyResources)
	mux.HandleFunc("GET /api/v1/ops/agencies/{agencyId}/operators", h.operatorHandler.listAgencyOperators)

	// Operational resource views
	mux.HandleFunc("GET /api/v1/ops/resources", h.resourceHandler.listVisibleResources)
	mux.HandleFunc("GET /api/v1/ops/resources/{resourceId}", h.resourceHandler.getOperationalResource)
	mux.HandleFunc("GET /api/v1/ops/resources/{resourceId}/assignments", h.assignmentHandler.listResourceAssignments)

	// Operational operator views
	mux.HandleFunc("GET /api/v1/ops/operators", h.operatorHandler.listVisibleOperators)
	mux.HandleFunc("GET /api/v1/ops/operators/{operatorId}", h.operatorHandler.getOperationalOperator)
	mux.HandleFunc("GET /api/v1/ops/operators/{operatorId}/assignments", h.assignmentHandler.listOperatorAssignments)
}

func siteAdminRoutes(mux *http.ServeMux, h Handler) {
	// The singular /agency represents the site administrator's own agency.
	mux.HandleFunc("GET /api/v1/site-admin/agency", h.siteAdminHandler.getAgencyProfile)
	mux.HandleFunc("PATCH /api/v1/site-admin/agency", h.siteAdminHandler.patchAgencyProfile)

	// Agency resources
	mux.HandleFunc("GET /api/v1/site-admin/agency/resources", h.siteAdminHandler.listResources)
	mux.HandleFunc("POST /api/v1/site-admin/agency/resources", h.siteAdminHandler.createResource)

	mux.HandleFunc("GET /api/v1/site-admin/agency/resources/{resourceId}", h.siteAdminHandler.getResource)
	mux.HandleFunc("PATCH /api/v1/site-admin/agency/resources/{resourceId}", h.siteAdminHandler.patchResource)
	mux.HandleFunc("POST /api/v1/site-admin/agency/resources/{resourceId}/availability", h.siteAdminHandler.setResourceAvailability)
	mux.HandleFunc("POST /api/v1/site-admin/agency/resources/{resourceId}/archive", h.siteAdminHandler.archiveResource)
	mux.HandleFunc("POST /api/v1/site-admin/agency/resources/{resourceId}/restore", h.siteAdminHandler.restoreResource)

	// Agency operators
	mux.HandleFunc("GET /api/v1/site-admin/agency/operators", h.siteAdminHandler.listOperators)
	mux.HandleFunc("POST /api/v1/site-admin/agency/operators", h.siteAdminHandler.createOperator)

	mux.HandleFunc("GET /api/v1/site-admin/agency/operators/{operatorId}", h.siteAdminHandler.getOperator)
	mux.HandleFunc("PATCH /api/v1/site-admin/agency/operators/{operatorId}", h.siteAdminHandler.patchOperator)
	mux.HandleFunc("POST /api/v1/site-admin/agency/operators/{operatorId}/availability", h.siteAdminHandler.setOperatorAvailability)
	mux.HandleFunc("POST /api/v1/site-admin/agency/operators/{operatorId}/archive", h.siteAdminHandler.archiveOperator)
	mux.HandleFunc("POST /api/v1/site-admin/agency/operators/{operatorId}/restore", h.siteAdminHandler.restoreOperator)
}

func sysAdminRoutes(mux *http.ServeMux, h Handler) {
	mux.HandleFunc("GET /api/v1/sys-admin", h.sysAdminHandler.getOverview)
}

// meResponse is GET /api/v1/me: who is logged in, their agency and their roles.
// The web app uses it to decide which buttons to show.
type meResponse struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	AgencyID   uuid.UUID `json:"agencyId"`
	AgencyName string    `json:"agencyName"`
	Roles      []string  `json:"roles"`
}

func (h Handler) getCurrentUser(w http.ResponseWriter, r *http.Request) {
	identity, ok := identityFromContext(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	user, err := h.userService.GetUser(r.Context(), identity.SubjectID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": http.StatusText(http.StatusInternalServerError)})
		return
	}
	writeJSON(w, http.StatusOK, meResponse{ID: user.ID, Name: user.Name, AgencyID: user.AgencyID, AgencyName: user.AgencyName, Roles: identity.Roles})
}

func (h Handler) checkHealth(w http.ResponseWriter, r *http.Request) {
}

func (h SysAdminHandler) getOverview(w http.ResponseWriter, r *http.Request) {
}

func (h Handler) middleware(next http.Handler) http.Handler {
	return h.tracingMiddleware(h.authMiddleware(next))
}

// authMiddleware answers "who is making this request?" and rejects the request (401) if nobody is.
//  1. Authenticate: get the person's ID and roles.
//  2. Add their agency from the users table (the identity provider does not know it).
//  3. Store the identity in the request context, where handlers read it with identityFromContext.
//
// It does NOT decide what the person may do: that is authorization, done by the application services.
func (h Handler) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, err := devAuthenticate(r) // TODO(auth team): replace with the Keycloak session authenticator.
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			return
		}
		user, err := h.userService.GetUser(r.Context(), identity.SubjectID)
		if errors.Is(err, application.ErrUserNotFound) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unknown user"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": http.StatusText(http.StatusInternalServerError)})
			return
		}
		identity.AgencyID = user.AgencyID

		r = WithIdentity(r, identity)
		ctx := observability.WithUserID(r.Context(), identity.SubjectID.String())
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Adds request headers to context - specifically tracing?
func (h Handler) tracingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := h.traceContext.Extract(r.Context(), propagation.HeaderCarrier(r.Header))
		requestID := r.Header.Get("X-Request-ID")
		if requestID == "" {
			requestID = uuid.NewString()
		}
		ctx = observability.AddMetadataToContext(ctx, observability.RequestMetadata{
			RequestID: requestID,
			Method:    r.Method,
		})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
