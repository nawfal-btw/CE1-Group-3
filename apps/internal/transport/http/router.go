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
	agencyHandler      *AgencyHandler
	assignmentHandler  *AssignmentHandler
	incidentHandler    *IncidentHandler
	operatorHandler    *OperatorHandler
	resourceHandler    *ResourceHandler
	siteAdminHandler   *SiteAdminHandler
	locationGPSHandler *LocationGPSHandler
	userService        *application.UserService
	authenticator      support.Authenticator
	logger             *slog.Logger
	tracer             trace.Tracer
	traceContext       propagation.TextMapPropagator
}

func NewHandler(
	agencyHandler *AgencyHandler,
	assignmentHandler *AssignmentHandler,
	incidentHandler *IncidentHandler,
	operatorHandler *OperatorHandler,
	resourceHandler *ResourceHandler,
	siteAdminHandler *SiteAdminHandler,
	locationGPSHandler *LocationGPSHandler,
	userService *application.UserService,
	authenticator support.Authenticator,
	logger *slog.Logger,
	tracer trace.Tracer,
	traceContext propagation.TextMapPropagator) *Handler {
	return &Handler{
		agencyHandler:      agencyHandler,
		assignmentHandler:  assignmentHandler,
		incidentHandler:    incidentHandler,
		operatorHandler:    operatorHandler,
		resourceHandler:    resourceHandler,
		siteAdminHandler:   siteAdminHandler,
		locationGPSHandler: locationGPSHandler,
		userService:        userService,
		authenticator:      authenticator,
		logger:             logger,
		tracer:             tracer,
		traceContext:       traceContext}
}

func (h Handler) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/v1/me", h.getUserProfile)
	optionRoutes(mux, h)
	operationRoutes(mux, h)
	siteAdminRoutes(mux, h)

	return h.middleware(mux)
}

func operationRoutes(mux *http.ServeMux, h Handler) {
	// Incidents
	mux.HandleFunc("GET /api/v1/ops/incidents", h.incidentHandler.listIncidents)
	mux.HandleFunc("POST /api/v1/ops/incidents", h.incidentHandler.createIncident)

	// SSE before {incidentID} so "stream" is not parsed as an incident UUID.
	mux.HandleFunc("GET /api/v1/ops/incidents/stream", h.incidentHandler.streamIncidents)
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
	mux.HandleFunc("GET /api/v1/ops/assignments/{assignmentId}/crew", h.assignmentHandler.listAssignmentCrew)
	mux.HandleFunc("POST /api/v1/ops/assignments/{assignmentId}/crew", h.assignmentHandler.addAssignmentCrewMember)
	mux.HandleFunc("DELETE /api/v1/ops/assignments/{assignmentId}/crew/{userId}", h.assignmentHandler.removeAssignmentCrewMember)

	// Operational agency views
	mux.HandleFunc("GET /api/v1/ops/agencies", h.agencyHandler.listVisibleAgencies)
	mux.HandleFunc("GET /api/v1/ops/agencies/{agencyId}", h.agencyHandler.getOperationalAgency)

	mux.HandleFunc("GET /api/v1/ops/agencies/{agencyId}/resources", h.agencyHandler.listAgencyResources)
	mux.HandleFunc("GET /api/v1/ops/agencies/{agencyId}/operators", h.agencyHandler.listAgencyOperators)

	// Operational resource views
	mux.HandleFunc("GET /api/v1/ops/resources", h.resourceHandler.listVisibleResources)
	mux.HandleFunc("GET /api/v1/ops/resources/{resourceId}", h.resourceHandler.getOperationalResource)
	mux.HandleFunc("PUT /api/v1/ops/resources/{resourceId}/manning", h.resourceHandler.manResource)
	mux.HandleFunc("DELETE /api/v1/ops/resources/{resourceId}/manning", h.resourceHandler.unmanResource)
	mux.HandleFunc("GET /api/v1/ops/resources/{resourceId}/assignments", h.assignmentHandler.listResourceAssignments)

	// Operational operator views
	mux.HandleFunc("GET /api/v1/ops/operators", h.operatorHandler.listVisibleOperators)
	mux.HandleFunc("GET /api/v1/ops/operators/{operatorId}", h.operatorHandler.getOperationalOperator)
	mux.HandleFunc("GET /api/v1/ops/operators/{operatorId}/activeAssignment", h.operatorHandler.getActiveAssignment)

	//location_gps views
	mux.HandleFunc("POST /api/v1/ops/locations", h.locationGPSHandler.postLocation)
	mux.HandleFunc("GET /api/v1/ops/locations", h.locationGPSHandler.getLocations)
	mux.HandleFunc("GET /api/v1/ops/locations/stream", h.locationGPSHandler.streamLocations)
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
	mux.HandleFunc("POST /api/v1/site-admin/agency/resources/{resourceId}/operational-status", h.siteAdminHandler.setResourceOperationalStatus)
	mux.HandleFunc("POST /api/v1/site-admin/agency/resources/{resourceId}/archive", h.siteAdminHandler.archiveResource)
	mux.HandleFunc("POST /api/v1/site-admin/agency/resources/{resourceId}/restore", h.siteAdminHandler.restoreResource)

	// Agency operators
	mux.HandleFunc("GET /api/v1/site-admin/agency/operators", h.siteAdminHandler.listOperators)
	mux.HandleFunc("POST /api/v1/site-admin/agency/operators", h.siteAdminHandler.createOperator)

	mux.HandleFunc("GET /api/v1/site-admin/agency/operators/{operatorId}", h.siteAdminHandler.getOperator)
	mux.HandleFunc("PATCH /api/v1/site-admin/agency/operators/{operatorId}", h.siteAdminHandler.patchOperator)
	mux.HandleFunc("POST /api/v1/site-admin/agency/operators/{operatorId}/archive", h.siteAdminHandler.archiveOperator)
	mux.HandleFunc("POST /api/v1/site-admin/agency/operators/{operatorId}/restore", h.siteAdminHandler.restoreOperator)
}

// meResponse is GET /api/v1/me: identity claims plus the current user and agency profile.
type meResponse struct {
	UserName         string              `json:"userName"`
	UserID           uuid.UUID           `json:"userID"`
	Role             string              `json:"role"`
	AgencyName       string              `json:"agencyName"`
	AgencyID         uuid.UUID           `json:"agencyID"`
	AgencyCoalitions []coalitionResponse `json:"agencyCoalitions"`
}

type coalitionResponse struct {
	CoalitionName string    `json:"coalitionName"`
	CoalitionID   uuid.UUID `json:"coalitionID"`
}

func (h Handler) getUserProfile(w http.ResponseWriter, r *http.Request) {
	identity, ok := support.IdentityFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
		return
	}
	currentUser, err := h.userService.GetUser(r.Context(), identity)
	if err != nil {
		writeError(w, err)
		return
	}
	coalitions := make([]coalitionResponse, len(currentUser.AgencyCoalitions))
	for i, coalition := range currentUser.AgencyCoalitions {
		coalitions[i] = coalitionResponse{CoalitionID: coalition.CoalitionID, CoalitionName: coalition.CoalitionName}
	}
	writeJSON(w, http.StatusOK, meResponse{
		UserName:         currentUser.UserName,
		UserID:           currentUser.UserID,
		Role:             currentUser.Role,
		AgencyName:       currentUser.AgencyName,
		AgencyID:         currentUser.AgencyID,
		AgencyCoalitions: coalitions,
	})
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
