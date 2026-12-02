// This file implements persistence for site-administration operations. It owns database access
// and mapping while site-administration policies remain in the application and domain layers.
package postgres

import (
	"database/sql"
	"log/slog"

	"go.opentelemetry.io/otel/trace"
)

type SiteRepository struct {
	db     *sql.DB
	logger *slog.Logger
	tracer trace.Tracer
}

func NewSiteRepository(
	db *sql.DB,
	logger *slog.Logger,
	tracer trace.Tracer,
) *SiteRepository {
	return &SiteRepository{
		db:     db,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}
}
