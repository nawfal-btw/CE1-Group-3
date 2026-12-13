// This file registers versioned HTTP routes and connects them to handlers. It defines the API
// surface, but delegates request behavior to handlers and application services.
package http

import (
	"crypto/sha256"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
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
	userService       *application.UserService
	authHandler       *AuthHandler
	logger            *slog.Logger
	tracer            trace.Tracer
	traceContext      propagation.TextMapPropagator
	telemetry         *support.Telemetry
}

func NewHandler(
	agencyHandler *AgencyHandler,
	assignmentHandler *AssignmentHandler,
	incidentHandler *IncidentHandler,
	operatorHandler *OperatorHandler,
	resourceHandler *ResourceHandler,
	siteAdminHandler *SiteAdminHandler,
	userService *application.UserService,
	authHandler *AuthHandler,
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
		userService:       userService,
		authHandler:       authHandler,
		logger:            logger,
		tracer:            tracer,
		traceContext:      traceContext}
}

func (h Handler) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/v1/me", h.getUserProfile)
	optionRoutes(mux, h)
	operationRoutes(mux, h)
	siteAdminRoutes(mux, h)

	root := http.NewServeMux()
	root.Handle("/", h.middleware(mux))
	root.HandleFunc("GET /{$}", h.frontend)
	root.HandleFunc("GET /assets/{asset}", h.frontend)
	if h.authHandler != nil {
		authRoutes := h.authHandler.Routes()
		root.Handle("/auth", authRoutes)
		root.Handle("/auth/", authRoutes)
	}
	return h.tracingMiddleware(root, func(r *http.Request) string {
		_, pattern := root.Handler(r)
		if pattern == "/" {
			_, pattern = mux.Handler(r)
		}
		if (pattern == "/auth" || pattern == "/auth/") && h.authHandler != nil {
			_, pattern = h.authHandler.mux.Handler(r)
		}
		if pattern == "" {
			return "unmatched"
		}
		if _, path, ok := strings.Cut(pattern, " "); ok {
			return path
		}
		return pattern
	})
}

func (h *Handler) SetTelemetry(t *support.Telemetry) { h.telemetry = t }

// Only the landing page and built assets are public; API/auth paths never fall back to HTML.
func (h Handler) frontend(w http.ResponseWriter, r *http.Request) {
	if h.authHandler == nil || !h.authHandler.secureRequest(r) {
		authError(w, http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	file := "frontend/index.html"
	if asset := r.PathValue("asset"); asset != "" {
		if filepath.Base(asset) != asset || strings.ContainsAny(asset, "/\\") || asset == "." || asset == ".." {
			http.NotFound(w, r)
			return
		}
		file = filepath.Join("frontend", "assets", asset)
	}
	http.ServeFile(w, r, file)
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
	mux.HandleFunc("GET /api/v1/ops/resources/terminal", h.resourceHandler.terminalResource)
	mux.HandleFunc("GET /api/v1/ops/resources/{resourceId}", h.resourceHandler.getOperationalResource)
	mux.HandleFunc("PUT /api/v1/ops/resources/{resourceId}/manning", h.resourceHandler.manResource)
	mux.HandleFunc("DELETE /api/v1/ops/resources/{resourceId}/manning", h.resourceHandler.unmanResource)
	mux.HandleFunc("GET /api/v1/ops/resources/{resourceId}/assignments", h.assignmentHandler.listResourceAssignments)

	// Operational operator views
	mux.HandleFunc("GET /api/v1/ops/operators", h.operatorHandler.listVisibleOperators)
	mux.HandleFunc("GET /api/v1/ops/operators/{operatorId}", h.operatorHandler.getOperationalOperator)
	mux.HandleFunc("GET /api/v1/ops/operators/{operatorId}/activeAssignment", h.operatorHandler.getActiveAssignment)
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
	mux.HandleFunc("GET /api/v1/site-admin/agency/operators/{operatorId}/passkeys", h.siteAdminHandler.passkeys)
	mux.HandleFunc("POST /api/v1/site-admin/agency/operators/{operatorId}/passkeys/registration", h.siteAdminHandler.passkeyOperation("authorize"))
	mux.HandleFunc("DELETE /api/v1/site-admin/agency/operators/{operatorId}/passkeys/registration", h.siteAdminHandler.passkeyOperation("cancel"))
	mux.HandleFunc("POST /api/v1/site-admin/agency/operators/{operatorId}/passkeys/recovery", h.siteAdminHandler.passkeyOperation("recover"))
	mux.HandleFunc("DELETE /api/v1/site-admin/agency/operators/{operatorId}/passkeys/{credentialId}", h.siteAdminHandler.passkeyOperation("revoke"))
	mux.HandleFunc("POST /api/v1/site-admin/agency/operators/{operatorId}/password", h.siteAdminHandler.passkeyOperation("reset"))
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
	return h.authMiddleware(next)
}

// authMiddleware validates the browser session and resolves current operational callers from PostgreSQL.
// Authorization remains in application services.
func (h Handler) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/me" {
			w.Header().Set("Cache-Control", "no-store")
		}
		identifier, cookieErr := secretCookie(r, sessionCookie)
		authorizations := r.Header.Values("Authorization")
		if cookieErr != nil || len(authorizations) > 1 || identifier != "" && len(authorizations) != 0 {
			authError(w, http.StatusUnauthorized)
			return
		}
		var identity support.Identity
		var err error
		if identifier != "" {
			w.Header().Set("Cache-Control", "no-store")
			if h.authHandler == nil || !h.authHandler.secureRequest(r) {
				authError(w, http.StatusForbidden)
				return
			}
			if r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS" && !h.authHandler.sameOrigin(r) {
				authError(w, http.StatusForbidden)
				return
			}
			identity, err = h.authHandler.service.Session(r.Context(), identifier)
		} else {
			// Native/JWKS foundations remain available in source, but the browser MVP
			// never selects operational bearer authentication.
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			return
		}
		if err != nil {
			if errors.Is(err, application.ErrSessionLocked) {
				authFailure(w, err)
			} else if errors.Is(err, application.ErrAuthUnavailable) {
				authError(w, http.StatusServiceUnavailable)
			} else {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			}
			return
		}
		if identity.Browser || r.URL.Path == "/api/v1/me" || strings.HasPrefix(r.URL.Path, "/api/v1/ops/") || strings.HasPrefix(r.URL.Path, "/api/v1/site-admin/") {
			identity, err = h.userService.ResolveIdentity(r.Context(), identity)
			if err != nil {
				if identifier != "" && !errors.Is(err, support.ErrUnauthorized) {
					authError(w, http.StatusServiceUnavailable)
				} else {
					writeError(w, err)
				}
				return
			}
		}

		hash := sha256.Sum256([]byte(identifier))
		evidence := support.DeviceEvidence{SessionHash: hash[:]}
		if requiresTerminal(r, identity.Role) {
			evidence.NodeID, err = h.authHandler.terminalNode(r)
			if err != nil {
				writeError(w, err)
				return
			}
		}
		r = r.WithContext(support.WithDeviceEvidence(r.Context(), evidence))
		r = r.WithContext(support.WithIdentity(r.Context(), identity))
		ctx := support.WithUserID(r.Context(), identity.SubjectID.String())
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func requiresTerminal(r *http.Request, role support.Role) bool {
	if role != support.RoleResponder {
		return false
	}
	if r.Method == "GET" {
		return r.URL.Path == "/api/v1/ops/resources/terminal"
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 6 || parts[0] != "api" || parts[1] != "v1" || parts[2] != "ops" {
		return false
	}
	if parts[3] == "resources" {
		return len(parts) == 6 && parts[5] == "manning" && (r.Method == "PUT" || r.Method == "DELETE")
	}
	if parts[3] != "assignments" {
		return false
	}
	if r.Method == "DELETE" {
		return len(parts) == 7 && parts[5] == "crew"
	}
	return r.Method == "POST" && len(parts) == 6 && (parts[5] == "accept" || parts[5] == "reject" || parts[5] == "cancel" || parts[5] == "complete" || parts[5] == "crew")
}

type responseStatus struct {
	http.ResponseWriter
	status int
}

func (w *responseStatus) WriteHeader(status int) {
	if w.status == 0 {
		w.ResponseWriter.WriteHeader(status)
		if status >= 200 || status == http.StatusSwitchingProtocols {
			w.status = status
		}
	}
}
func (w *responseStatus) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}
func (w *responseStatus) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Every route, including authentication failures and mux404/405 responses, is observed
// once. Route labels come only from registered patterns, never URLs or query strings.
func (h Handler) tracingMiddleware(next http.Handler, route func(*http.Request) string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := r.Method
		switch method {
		case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "CONNECT", "TRACE":
		default:
			method = "OTHER"
		}
		pattern := route(r)
		ctx := h.traceContext.Extract(r.Context(), propagation.HeaderCarrier(r.Header))
		ctx, span := otel.Tracer("ce1.http").Start(ctx, method+" "+pattern, trace.WithSpanKind(trace.SpanKindServer), trace.WithAttributes(attribute.String("http.route", pattern), attribute.String("http.request.method", method)))
		traceID := ""
		if span.SpanContext().IsValid() {
			traceID = span.SpanContext().TraceID().String()
			w.Header().Set("X-Trace-ID", traceID)
		}
		ctx = support.AddMetadataToContext(ctx, support.RequestMetadata{
			RequestID: uuid.NewString(), TraceID: traceID, Endpoint: pattern,
			Method: method,
		})
		wrapped := &responseStatus{ResponseWriter: w}
		start, completed := time.Now(), false
		if h.telemetry != nil {
			h.telemetry.Active.Inc()
		}
		defer func() {
			status := wrapped.status
			if !completed {
				status = 500
			} else if status == 0 {
				status = 200
			}
			elapsed := time.Since(start).Seconds()
			span.SetAttributes(attribute.Int("http.response.status_code", status))
			if status >= 500 {
				span.SetStatus(codes.Error, "request failed")
			}
			if h.telemetry != nil {
				h.telemetry.Active.Dec()
				h.telemetry.Requests.WithLabelValues(method, pattern, strconv.Itoa(status)).Inc()
				h.telemetry.Duration.WithLabelValues(method, pattern).Observe(elapsed)
			}
			logger := h.logger
			if logger == nil {
				logger = slog.Default()
			}
			level := slog.LevelInfo
			if status >= 500 {
				level = slog.LevelError
			} else if status >= 400 {
				level = slog.LevelWarn
			}
			support.AddPersistentAttributes(ctx, logger, "transport").Log(ctx, level, "http request completed", "http_route", pattern, "http_status", status, "duration_seconds", elapsed)
			span.End()
		}()
		next.ServeHTTP(wrapped, r.WithContext(ctx))
		completed = true
	})
}
