package application

import (
	"log/slog"

	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"go.opentelemetry.io/otel/trace"
)

type OperatorService struct {
	operatorRepository *postgres.OperatorRepository
	logger             *slog.Logger
	tracer             trace.Tracer
}

func NewOperatorService(
	operatorRepository *postgres.OperatorRepository,
	logger *slog.Logger,
	tracer trace.Tracer,
) *OperatorService {
	return &OperatorService{
		operatorRepository: operatorRepository,
		logger:             logger.With("layer", "application"),
		tracer:             tracer,
	}
}
