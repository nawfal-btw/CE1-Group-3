// This file implements persistence for site-administration operations. It owns database access
// and mapping while site-administration policies remain in the application and domain layers.
package postgres

import (
	"log/slog"

	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

type SiteRepository struct {
	db     *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

func NewSiteRepository(
	db *gorm.DB,
	logger *slog.Logger,
	tracer trace.Tracer,
) *SiteRepository {
	return &SiteRepository{
		db:     db,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}
}
