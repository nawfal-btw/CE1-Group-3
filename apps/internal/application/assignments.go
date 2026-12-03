// This file implements assignment management use cases. It coordinates assignment domain rules
// and persistence while keeping transport and repository concerns outside the application layer.
package application

import (
	"log/slog"

	repository "github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"go.opentelemetry.io/otel/trace"
)

type AssignmentService struct {
	assignmentRepository *repository.AssignmentRepository
	logger               *slog.Logger
	tracer               trace.Tracer
}

func (s AssignmentService) authsdfas() {

}
func NewAssignmentService(
	assignmentRepository *repository.AssignmentRepository,
	logger *slog.Logger,
	tracer trace.Tracer,
) *AssignmentService {
	return &AssignmentService{
		assignmentRepository: assignmentRepository,
		logger:               logger.With("layer", "application"),
		tracer:               tracer,
	}
}
