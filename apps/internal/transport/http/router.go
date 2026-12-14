// This file registers versioned HTTP routes and connects them to handlers. It defines the API
// surface, but delegates request behavior to handlers and application services.
package http

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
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
	repo              *postgres.Repo
	authenticator     support.Authenticator
	logger            *slog.Logger
	tracer            trace.Tracer
	traceContext      propagation.TextMapPropagator
	metrics           *support.HTTPMetrics
	terminal          *support.TerminalVerifier
}

type responseRecorder struct {
	http.ResponseWriter
	status int
	route  string
}

func (w *responseRecorder) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseRecorder) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(data)
}

func (w *responseRecorder) finalStatus() int {
	if w.status == 0 {
		return http.StatusOK
	}
	return w.status
}

func NewHandler(
	assignmentHandler *AssignmentHandler,
	incidentHandler *IncidentHandler,
	operatorHandler *OperatorHandler,
	resourceHandler *ResourceHandler,
	siteAdminHandler *SiteAdminHandler,
	repo *postgres.Repo,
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
		repo:              repo,
		authenticator:     authenticator,
		logger:            logger,
		tracer:            tracer,
		traceContext:      traceContext,
		metrics:           metrics}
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

	mux.HandleFunc("GET /api/v1/ops/incidents/{incidentId}", h.incidentHandler.getIncident)
	mux.HandleFunc("PATCH /api/v1/ops/incidents/{incidentId}", h.incidentHandler.patchIncident)

	mux.HandleFunc("POST /api/v1/ops/incidents/{incidentId}/transition", h.incidentHandler.transitionIncident)
	mux.HandleFunc("GET /api/v1/ops/incidents/{incidentId}/assignments", h.assignmentHandler.listIncidentAssignments)
	mux.HandleFunc("POST /api/v1/ops/incidents/{incidentId}/assignments", h.assignmentHandler.requestAssignment)

	// Assignments
	mux.HandleFunc("GET /api/v1/ops/assignments", h.assignmentHandler.listAssignments)
	mux.HandleFunc("GET /api/v1/ops/assignments/{assignmentId}", h.assignmentHandler.getAssignment)

	mux.HandleFunc("POST /api/v1/ops/assignments/{assignmentId}/transition", h.vehicleRequest(h.assignmentHandler.transitionAssignment))

	// Dispatcher catalogue and responder manning are intentionally distinct.
	mux.HandleFunc("GET /api/v1/ops/resources", h.resourceHandler.listResourceCatalogue)
	mux.HandleFunc("GET /api/v1/ops/resources/{resourceId}", h.resourceHandler.getResourceCatalogue)
	mux.HandleFunc("GET /api/v1/ops/resources/terminal", h.vehicleRequest(h.resourceHandler.terminal))
	mux.HandleFunc("PUT /api/v1/ops/resources/{resourceId}/manning", h.vehicleRequest(h.resourceHandler.manResource))
	mux.HandleFunc("DELETE /api/v1/ops/resources/{resourceId}/manning", h.vehicleRequest(h.resourceHandler.unmanResource))

	// Call takers select an incident owner from this redacted global directory.
	mux.HandleFunc("GET /api/v1/ops/dispatchers", h.operatorHandler.listDispatcherDirectory)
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
	mux.HandleFunc("POST /api/v1/site-admin/agency/resources/{resourceId}/rerepo", h.siteAdminHandler.rerepoResource)

	// Agency operators
	mux.HandleFunc("GET /api/v1/site-admin/agency/operators", h.siteAdminHandler.listOperators)
	mux.HandleFunc("POST /api/v1/site-admin/agency/operators", h.siteAdminHandler.createOperator)

	mux.HandleFunc("GET /api/v1/site-admin/agency/operators/{operatorId}", h.siteAdminHandler.getOperator)
	mux.HandleFunc("PATCH /api/v1/site-admin/agency/operators/{operatorId}", h.siteAdminHandler.patchOperator)
	mux.HandleFunc("POST /api/v1/site-admin/agency/operators/{operatorId}/archive", h.siteAdminHandler.archiveOperator)
	mux.HandleFunc("POST /api/v1/site-admin/agency/operators/{operatorId}/rerepo", h.siteAdminHandler.rerepoOperator)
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
	identity := support.IdentityFromContext(r.Context())
	currentUser, err := h.repo.GetUser(r.Context(), identity.SubjectID)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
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
	return h.observabilityMiddleware(h.authMiddleware(next))
}

func (h *Handler) SetTerminalVerifier(verifier *support.TerminalVerifier) { h.terminal = verifier }

// Bearer authentication runs first. Dispatcher cancellation and ordinary reads
// never depend on the daemon. Current eligibility is rechecked in each mutation.
func (h Handler) vehicleRequest(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := h.repo.GetUser(r.Context(), support.IdentityFromContext(r.Context()).SubjectID)
		if err != nil {
			status, failure := mapError(err)
			writeError(w, status, failure)
			return
		}
		if user.Role == string(support.RoleResponder) {
			ctx, err := h.terminal.Verify(r)
			if err != nil {
				status, failure := mapError(err)
				writeError(w, status, failure)
				return
			}
			r = r.WithContext(ctx)
		}
		next(w, r)
	}
}

func (h Handler) observabilityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, span := h.tracer.Start(h.traceContext.Extract(r.Context(), propagation.HeaderCarrier(r.Header)), "http")
		recorder := &responseRecorder{ResponseWriter: w}
		start := time.Now()
		next.ServeHTTP(recorder, r.WithContext(ctx))
		route := recorder.route
		if route == "" {
			route = "unmatched"
		}
		status := recorder.finalStatus()
		duration := time.Since(start)
		span.End()
		h.metrics.Complete(ctx, route, status, duration)
		if status >= http.StatusBadRequest {
			h.logger.WarnContext(ctx, "HTTP request failed", "status", status, "duration_ms", duration.Milliseconds(), "route", route)
		}
	})
}

func (h Handler) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity, err := h.authenticator.Authenticate(r.Context(), r.Header.Get("Authorization"))
		if err != nil {
			if recorder, ok := w.(*responseRecorder); ok {
				recorder.route = "authentication"
			}
			writeError(w, http.StatusUnauthorized, errors.New("authentication required"))
			return
		}
		r = r.WithContext(support.WithIdentity(r.Context(), identity))
		next.ServeHTTP(w, r)
		if recorder, ok := w.(*responseRecorder); ok && r.Pattern != "" {
			recorder.route = r.Pattern
		}
	})
}
