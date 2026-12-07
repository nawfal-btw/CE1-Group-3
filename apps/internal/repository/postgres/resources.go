// This file implements resource persistence with PostgreSQL and sqlc. It owns query execution
// and mapping, while resource availability rules remain in the domain and application layers.
package postgres

import (
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

type ResourceRepository struct {
	orm    *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

// resourceRow is the repository-owned representation of resources. It maps
// PostgreSQL names and enum strings without leaking GORM into the domain.
type resourceRow struct {
	ID                uuid.UUID       `gorm:"column:id;type:uuid;primaryKey"`
	AgencyID          uuid.UUID       `gorm:"column:agency_id;type:uuid"`
	DisplayName       string          `gorm:"column:display_name"`
	CanonicalType     string          `gorm:"column:canonical_type"`
	Availability      string          `gorm:"column:availability"`
	OperationalStatus string          `gorm:"column:operational_status"`
	Attributes        json.RawMessage `gorm:"column:attributes"`
	ArchivedAt        *time.Time      `gorm:"column:archived_at_utc"`
	CreatedAt         time.Time       `gorm:"column:created_at_utc"`
	UpdatedAt         time.Time       `gorm:"column:updated_at_utc"`
}

type resourceLocationRow struct {
	ResourceID uuid.UUID `gorm:"column:resource_id;type:uuid;primaryKey"`
	Latitude   float64   `gorm:"column:latitude"`
	Longitude  float64   `gorm:"column:longitude"`
	RecordedAt time.Time `gorm:"column:recorded_at_utc"`
}

func (resourceLocationRow) TableName() string {
	return "resource_locations"
}

func (resourceRow) TableName() string {
	return "resources"
}

func resourceToRow(resource *domain.Resource) resourceRow {
	return resourceRow{
		ID:                uuid.UUID(resource.ID),
		AgencyID:          resource.AgencyID,
		DisplayName:       resource.DisplayName,
		CanonicalType:     resource.CanonicalType,
		Availability:      string(resource.Availability),
		OperationalStatus: string(resource.OperationalStatus),
		Attributes:        resource.Attributes,
		ArchivedAt:        resource.ArchivedAt,
		CreatedAt:         resource.CreatedAt,
		UpdatedAt:         resource.UpdatedAt,
	}
}

func rowToResource(row resourceRow) *domain.Resource {
	return &domain.Resource{
		ID:                domain.ResourceID(row.ID),
		AgencyID:          row.AgencyID,
		DisplayName:       row.DisplayName,
		CanonicalType:     row.CanonicalType,
		Availability:      domain.ResourceAvailability(row.Availability),
		OperationalStatus: domain.ResourceOperationalStatus(row.OperationalStatus),
		Attributes:        row.Attributes,
		ArchivedAt:        utcOrNil(row.ArchivedAt),
		CreatedAt:         row.CreatedAt.UTC(),
		UpdatedAt:         row.UpdatedAt.UTC(),
	}
}

func rowToResourceLocation(row resourceLocationRow) *domain.ResourceLocation {
	return &domain.ResourceLocation{
		ResourceID: domain.ResourceID(row.ResourceID),
		Latitude:   row.Latitude,
		Longitude:  row.Longitude,
		RecordedAt: row.RecordedAt.UTC(),
	}
}

func NewResourceRepository(orm *gorm.DB, logger *slog.Logger, tracer trace.Tracer) *ResourceRepository {
	return &ResourceRepository{
		orm:    orm,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}
}
