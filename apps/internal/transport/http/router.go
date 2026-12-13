// This file registers versioned HTTP routes and connects them to handlers. It defines the API
// surface, but delegates request behavior to handlers and application services.
package http

import (
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type Handler struct {
	assignmentHandler *AssignmentHandler
	incidentHandler   *IncidentHandler
	operatorHandler   *OperatorHandler
	resourceHandler   *ResourceHandler
	siteAdminHandler  *SiteAdminHandler
	userService       *application.UserService
	authenticator     support.Authenticator
	logger            *slog.Logger
	tracer            trace.Tracer
	traceContext      propagation.TextMapPropagator
	metrics           *support.HTTPMetrics
}

func NewHandler(
	assignmentHandler *AssignmentHandler,
	incidentHandler *IncidentHandler,
	operatorHandler *OperatorHandler,
	resourceHandler *ResourceHandler,
	siteAdminHandler *SiteAdminHandler,
	userService *application.UserService,
	authenticator support.Authenticator,
	logger *slog.Logger,
	tracer trace.Tracer,
	traceContext propagation.TextMapPropagator,
	metrics *support.HTTPMetrics) *Handler {
	return &Handler{
		assignmentHandler: assignmentHandler,
		incidentHandler:   incidentHandler,
		operatorHandler:   operatorHandler,
		resourceHandler:   resourceHandler,
		siteAdminHandler:  siteAdminHandler,
		userService:       userService,
		authenticator:     authenticator,
		logger:            logger,
		tracer:            tracer,
		traceContext:      traceContext,
		metrics:           metrics}
}

func (h Handler) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/v1/me", h.endpoint(h.getUserProfile))
	optionRoutes(mux, h)
	operationRoutes(mux, h)
	siteAdminRoutes(mux, h)

	return h.middleware(mux)
}

func operationRoutes(mux *http.ServeMux, h Handler) {
	// Incidents
	mux.HandleFunc("GET /api/v1/ops/incidents", h.endpoint(h.incidentHandler.listIncidents))
	mux.HandleFunc("POST /api/v1/ops/incidents", h.endpoint(h.incidentHandler.createIncident))

	mux.HandleFunc("GET /api/v1/ops/incidents/{incidentId}", h.endpoint(h.incidentHandler.getIncident))
	mux.HandleFunc("PATCH /api/v1/ops/incidents/{incidentId}", h.endpoint(h.incidentHandler.patchIncident))

	mux.HandleFunc("POST /api/v1/ops/incidents/{incidentId}/resolve", h.endpoint(h.incidentHandler.resolveIncident))
	mux.HandleFunc("POST /api/v1/ops/incidents/{incidentId}/cancel", h.endpoint(h.incidentHandler.cancelIncident))
	mux.HandleFunc("POST /api/v1/ops/incidents/{incidentId}/close", h.endpoint(h.incidentHandler.closeIncident))
	mux.HandleFunc("GET /api/v1/ops/incidents/{incidentId}/assignments", h.endpoint(h.assignmentHandler.listIncidentAssignments))
	mux.HandleFunc("POST /api/v1/ops/incidents/{incidentId}/assignments", h.endpoint(h.assignmentHandler.requestAssignment))

	// Assignments
	mux.HandleFunc("GET /api/v1/ops/assignments", h.endpoint(h.assignmentHandler.listAssignments))
	mux.HandleFunc("GET /api/v1/ops/assignments/{assignmentId}", h.endpoint(h.assignmentHandler.getAssignment))

	mux.HandleFunc("POST /api/v1/ops/assignments/{assignmentId}/accept", h.endpoint(h.assignmentHandler.acceptAssignment))
	mux.HandleFunc("POST /api/v1/ops/assignments/{assignmentId}/reject", h.endpoint(h.assignmentHandler.rejectAssignment))
	mux.HandleFunc("POST /api/v1/ops/assignments/{assignmentId}/cancel", h.endpoint(h.assignmentHandler.cancelAssignment))
	mux.HandleFunc("POST /api/v1/ops/assignments/{assignmentId}/complete", h.endpoint(h.assignmentHandler.completeAssignment))

	// Dispatcher catalogue and responder manning are intentionally distinct.
	mux.HandleFunc("GET /api/v1/ops/resources", h.endpoint(h.resourceHandler.listResourceCatalogue))
	mux.HandleFunc("GET /api/v1/ops/resources/{resourceId}", h.endpoint(h.resourceHandler.getResourceCatalogue))
	mux.HandleFunc("PUT /api/v1/ops/resources/{resourceId}/manning", h.endpoint(h.resourceHandler.manResource))
	mux.HandleFunc("DELETE /api/v1/ops/resources/{resourceId}/manning", h.endpoint(h.resourceHandler.unmanResource))

	// Call takers select an incident owner from this redacted global directory.
	mux.HandleFunc("GET /api/v1/ops/dispatchers", h.endpoint(h.operatorHandler.listDispatcherDirectory))
}

func optionRoutes(mux *http.ServeMux, h Handler) {
	mux.HandleFunc("GET /api/v1/opt/incident", h.endpoint(h.incidentHandler.getIncidentOptions))
}

func siteAdminRoutes(mux *http.ServeMux, h Handler) {
	// The singular /agency represents the site administrator's own agency.
	mux.HandleFunc("GET /api/v1/site-admin/agency", h.endpoint(h.siteAdminHandler.getAgencyProfile))
	mux.HandleFunc("PATCH /api/v1/site-admin/agency", h.endpoint(h.siteAdminHandler.patchAgencyProfile))

	// Agency resources
	mux.HandleFunc("GET /api/v1/site-admin/agency/resources", h.endpoint(h.siteAdminHandler.listResources))
	mux.HandleFunc("POST /api/v1/site-admin/agency/resources", h.endpoint(h.siteAdminHandler.createResource))

	mux.HandleFunc("GET /api/v1/site-admin/agency/resources/{resourceId}", h.endpoint(h.siteAdminHandler.getResource))
	mux.HandleFunc("PATCH /api/v1/site-admin/agency/resources/{resourceId}", h.endpoint(h.siteAdminHandler.patchResource))
	mux.HandleFunc("POST /api/v1/site-admin/agency/resources/{resourceId}/operational-status", h.endpoint(h.siteAdminHandler.setResourceOperationalStatus))
	mux.HandleFunc("POST /api/v1/site-admin/agency/resources/{resourceId}/archive", h.endpoint(h.siteAdminHandler.archiveResource))
	mux.HandleFunc("POST /api/v1/site-admin/agency/resources/{resourceId}/restore", h.endpoint(h.siteAdminHandler.restoreResource))

	// Agency operators
	mux.HandleFunc("GET /api/v1/site-admin/agency/operators", h.endpoint(h.siteAdminHandler.listOperators))
	mux.HandleFunc("POST /api/v1/site-admin/agency/operators", h.endpoint(h.siteAdminHandler.createOperator))

	mux.HandleFunc("GET /api/v1/site-admin/agency/operators/{operatorId}", h.endpoint(h.siteAdminHandler.getOperator))
	mux.HandleFunc("PATCH /api/v1/site-admin/agency/operators/{operatorId}", h.endpoint(h.siteAdminHandler.patchOperator))
	mux.HandleFunc("POST /api/v1/site-admin/agency/operators/{operatorId}/archive", h.endpoint(h.siteAdminHandler.archiveOperator))
	mux.HandleFunc("POST /api/v1/site-admin/agency/operators/{operatorId}/restore", h.endpoint(h.siteAdminHandler.restoreOperator))
}

// meResponse is GET /api/v1/me: identity claims plus the current user and agency profile.
type meResponse struct {
	UserName   string    `json:"userName"`
	UserID     uuid.UUID `json:"userID"`
	Role       string    `json:"role"`
	AgencyName string    `json:"agencyName"`
	AgencyID   uuid.UUID `json:"agencyID"`
}

func (h Handler) getUserProfile(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	currentUser, err := h.userService.GetUser(r.Context(), identity)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, meResponse{
		UserName:   currentUser.Name,
		UserID:     currentUser.ID,
		Role:       currentUser.Role,
		AgencyName: currentUser.AgencyName,
		AgencyID:   currentUser.AgencyID,
	})
}

func (h Handler) middleware(next http.Handler) http.Handler {
	return h.requestLifecycleMiddleware(h.authMiddleware(next))
}

// authMiddleware validates the Keycloak token and stores its claims-derived identity.
// Authorization remains in application services.
func (h Handler) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, err := h.authenticator.Authenticate(r.Context(), r.Header.Get("Authorization"))
		if err != nil {
			if recorder := recorderFromContext(r.Context()); recorder != nil {
				recorder.route = "authentication"
			}
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			return
		}

		r = r.WithContext(support.WithIdentity(r.Context(), identity))
		next.ServeHTTP(w, r)
	})
}
