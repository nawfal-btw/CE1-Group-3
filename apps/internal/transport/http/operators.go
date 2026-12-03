package http

import (
	"log/slog"
	"net/http"

	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"go.opentelemetry.io/otel/trace"
)

type OperatorHandler struct {
	operatorService *application.OperatorService
	logger          *slog.Logger
	tracer          trace.Tracer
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
