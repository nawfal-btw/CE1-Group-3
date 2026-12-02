package http

import (
	"log/slog"

	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"go.opentelemetry.io/otel/trace"
)

type SysAdminHandler struct {
	systemService *application.SystemService
	logger        *slog.Logger
	tracer        trace.Tracer
}

func NewSysAdminHandler(
	systemService *application.SystemService,
	logger *slog.Logger,
	tracer trace.Tracer,
) *SysAdminHandler {
	return &SysAdminHandler{
		systemService: systemService,
		logger:        logger.With("layer", "transport"),
		tracer:        tracer,
	}
}
