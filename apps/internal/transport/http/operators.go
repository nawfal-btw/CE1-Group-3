package http

import (
	"log/slog"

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
