package application

import (
	"log/slog"

	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"go.opentelemetry.io/otel/trace"
)

type SystemService struct {
	systemRepository *postgres.SystemRepository
	logger           *slog.Logger
	tracer           trace.Tracer
}

func NewSystemService(
	systemRepository *postgres.SystemRepository,
	logger *slog.Logger,
	tracer trace.Tracer,
) *SystemService {
	return &SystemService{
		systemRepository: systemRepository,
		logger:           logger.With("layer", "application"),
		tracer:           tracer,
	}
}
