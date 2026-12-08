// This file registers versioned HTTP routes and connects them to handlers. It defines the API
// surface, but delegates request behavior to handlers and application services.
package http

import (
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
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
	authenticator     support.Authenticator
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
	authenticator support.Authenticator,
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
		authenticator:     authenticator,
		logger:            logger,
		tracer:            tracer,
		traceContext:      traceContext}
}

func (h Handler) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/v1/me", h.getCurrentUser)
	mux.HandleFunc("GET /api/v1/health", h.checkHealth)
	optionRoutes(mux, h)
	operationRoutes(mux, h)
	siteAdminRoutes(mux, h)
	sysAdminRoutes(mux, h)

	return h.middleware(mux)
}

func operationRoutes(mux *http.ServeMux, h Handler) {
	// Incidents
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

	mux.HandleFunc("GET /api/v1/ops/agencies/{agencyId}/resources", h.agencyHandler.listAgencyResources)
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

func optionRoutes(mux *http.ServeMux, h Handler) {
	mux.HandleFunc("GET /api/v1/opt/incident", h.incidentHandler.getIncidentOptions)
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

// meResponse is GET /api/v1/me: who is logged in, their agency and their roles.
// The web app uses it to decide which buttons to show.
type meResponse struct {
	ID       uuid.UUID `json:"id"`
	AgencyID uuid.UUID `json:"agencyId"`
	Role     string    `json:"role"`
}

func (h Handler) getCurrentUser(w http.ResponseWriter, r *http.Request) {
	identity, ok := support.IdentityFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	writeJSON(w, http.StatusOK, meResponse{ID: identity.SubjectID, AgencyID: identity.AgencyID, Role: string(identity.Role)})
}

func (h Handler) middleware(next http.Handler) http.Handler {
	return h.tracingMiddleware(h.authMiddleware(next))
}

// authMiddleware validates the Keycloak token and stores its claims-derived identity.
// Authorization remains in application services.
func (h Handler) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, err := h.authenticator.Authenticate(r.Context(), r.Header.Get("Authorization"))
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			return
		}

		r = r.WithContext(support.WithIdentity(r.Context(), identity))
		ctx := support.WithUserID(r.Context(), identity.SubjectID.String())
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
		ctx = support.AddMetadataToContext(ctx, support.RequestMetadata{
			RequestID: requestID,
			Method:    r.Method,
		})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
