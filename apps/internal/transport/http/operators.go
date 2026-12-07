package http

import (
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"go.opentelemetry.io/otel/trace"
)

type OperatorHandler struct {
	operatorService *application.OperatorService
	logger          *slog.Logger
	tracer          trace.Tracer
}

type listPersonnelRequest struct {
	paginationRequest
	AgencyID     *uuid.UUID `json:"agencyId"`
	Role         []string   `json:"role"`
	Availability []string   `json:"availability"`
}

type listAgencyPersonnelRequest struct {
	paginationRequest
}

// onboardPersonnelRequest links an existing identity-provider subject to the
// administrator's agency. Roles remain owned by Keycloak.
type onboardPersonnelRequest struct {
	UserID uuid.UUID `json:"userId"`
	Name   string    `json:"name"`
}

type patchPersonnelRequest struct {
	Name Option[string] `json:"name"`
}

type setPersonnelAvailabilityRequest struct {
	Availability string `json:"availability"`
}

func NewOperatorHandler(
	operatorService *application.OperatorService,
	logger *slog.Logger,
	tracer trace.Tracer,
) *OperatorHandler {
	return &OperatorHandler{
		operatorService: operatorService,
		logger:          logger.With("layer", "transport"),
		tracer:          tracer,
	}
}

func (h OperatorHandler) listAgencyOperators(w http.ResponseWriter, r *http.Request) {
}

func (h OperatorHandler) listVisibleOperators(w http.ResponseWriter, r *http.Request) {
}

func (h OperatorHandler) getOperationalOperator(w http.ResponseWriter, r *http.Request) {
}

func (h OperatorHandler) listOperatorAssignments(w http.ResponseWriter, r *http.Request) {
}
