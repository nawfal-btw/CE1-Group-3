package postgres

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/observability"
	"go.opentelemetry.io/otel/trace"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Names from db/migrations/000004_create_assignments.up.sql. Postgres reports them in errors,
// which is how we know which rule a failed insert broke.
const (
	activeAssignmentIndex = "assignments_one_active_per_resource"
	assignmentResourceFK  = "assignments_resource_id_fkey"
	assignmentIncidentFK  = "assignments_incident_id_fkey"
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
)

// AssignmentRepository persists and retrieves incident-resource assignments.
type AssignmentRepository struct {
	db     *sql.DB
	orm    *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

// NewAssignmentRepository constructs an assignment repository on top of the shared connection pool.
func NewAssignmentRepository(
	db *sql.DB,
	logger *slog.Logger,
	tracer trace.Tracer,
) (*AssignmentRepository, error) {
	orm, err := gorm.Open(gormpostgres.New(gormpostgres.Config{Conn: db}), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	return &AssignmentRepository{
		db:     db,
		orm:    orm,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}, nil
}

// RequestAssignment inserts a new assignment.
// It returns domain.ErrResourceBusy if the resource already has an active assignment, and
// domain.ErrResourceNotFound / domain.ErrIncidentNotFound if either does not exist.
func (r *AssignmentRepository) RequestAssignment(ctx context.Context, assignment *domain.Assignment) (err error) {
	ctx, span := r.tracer.Start(ctx, "repository.RequestAssignment")
	defer func() { endSpan(span, err) }()
	logger := observability.AddPersistentAttributes(ctx, r.logger, "repository")

	row := assignmentToRow(assignment)
	err = r.orm.WithContext(ctx).Create(&row).Error
	if err == nil {
		return nil
	}
	if translated := translateAssignmentError(err); translated != nil {
		logger.WarnContext(ctx, "assignment insert refused", "assignment_id", assignment.ID, "error", err)
		return translated
	}
	logger.ErrorContext(ctx, "assignment insert failed", "assignment_id", assignment.ID, "error", err)
	return err
}

// GetAssignment loads one assignment. found is false when no assignment has that ID.
func (r *AssignmentRepository) GetAssignment(ctx context.Context, id domain.AssignmentID) (assignment *domain.Assignment, found bool, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.GetAssignment")
	defer func() { endSpan(span, err) }()
	logger := observability.AddPersistentAttributes(ctx, r.logger, "repository")

	var row assignmentRow
	err = r.readQuery(ctx).Where("assignments.id = ?", uuid.UUID(id)).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		logger.ErrorContext(ctx, "assignment lookup failed", "assignment_id", id, "error", err)
		return nil, false, err
	}
	return rowToAssignment(row), true, nil
}

// SaveAssignmentStatus stores a status change made by the domain (accept, reject, cancel, complete).
//
// The UPDATE only matches if the row still has previousStatus. If someone else changed the
// assignment between our read and this write (e.g. one user accepts while another cancels),
// no row matches and saved is false, so the second change cannot silently overwrite the first.
func (r *AssignmentRepository) SaveAssignmentStatus(ctx context.Context, assignment *domain.Assignment, previousStatus domain.AssignmentStatus) (saved bool, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.SaveAssignmentStatus")
	defer func() { endSpan(span, err) }()
	logger := observability.AddPersistentAttributes(ctx, r.logger, "repository")

	row := assignmentToRow(assignment)
	result := r.orm.WithContext(ctx).
		Model(&assignmentRow{}).
		Where("id = ? AND status = ?", row.ID, string(previousStatus)).
		// Select lists the columns to write, including NULL ones; without it GORM skips nil fields.
		Select("status", "eta_utc", "responded_by", "responded_at_utc", "ended_at_utc").
		Updates(&row)
	if result.Error != nil {
		logger.ErrorContext(ctx, "assignment update failed", "assignment_id", assignment.ID, "error", result.Error)
		return false, result.Error
	}
	if result.RowsAffected == 0 {
		logger.WarnContext(ctx, "assignment changed by someone else before update", "assignment_id", assignment.ID, "expected_status", previousStatus)
		return false, nil
	}
	return true, nil
}

// ListIncidentAssignments returns every assignment of one incident, oldest first.
func (r *AssignmentRepository) ListIncidentAssignments(ctx context.Context, incidentID domain.IncidentID) ([]*domain.Assignment, error) {
	return r.list(ctx, "repository.ListIncidentAssignments", "assignments.incident_id = ?", uuid.UUID(incidentID))
}

// ListResourceAssignments returns the assignment history of one resource, oldest first.
func (r *AssignmentRepository) ListResourceAssignments(ctx context.Context, resourceID uuid.UUID) ([]*domain.Assignment, error) {
	return r.list(ctx, "repository.ListResourceAssignments", "assignments.resource_id = ?", resourceID)
}

// ListOperatorAssignments returns the assignment history of one operator, oldest first.
func (r *AssignmentRepository) ListOperatorAssignments(ctx context.Context, operatorID uuid.UUID) ([]*domain.Assignment, error) {
	return r.list(ctx, "repository.ListOperatorAssignments", "assignments.operator_id = ?", operatorID)
}

// ListActiveAssignments returns every assignment still waiting for a response or in progress.
func (r *AssignmentRepository) ListActiveAssignments(ctx context.Context) ([]*domain.Assignment, error) {
	return r.list(ctx, "repository.ListActiveAssignments", "assignments.status IN ?",
		[]string{string(domain.AssignmentRequested), string(domain.AssignmentAccepted)})
}

// list runs one SELECT with the given WHERE condition. All list methods share it.
func (r *AssignmentRepository) list(ctx context.Context, spanName string, condition string, args ...any) (assignments []*domain.Assignment, err error) {
	ctx, span := r.tracer.Start(ctx, spanName)
	defer func() { endSpan(span, err) }()
	logger := observability.AddPersistentAttributes(ctx, r.logger, "repository")

	var rows []assignmentRow
	if err = r.readQuery(ctx).Where(condition, args...).Order("assignments.requested_at_utc").Find(&rows).Error; err != nil {
		logger.ErrorContext(ctx, "assignment list failed", "query", spanName, "error", err)
		return nil, err
	}
	assignments = make([]*domain.Assignment, 0, len(rows))
	for _, row := range rows {
		assignments = append(assignments, rowToAssignment(row))
	}
	return assignments, nil
}

// readQuery is the SELECT shared by every read: all assignment columns plus the agency that owns
// the resource, taken from the resources table with a JOIN. Column names in WHERE clauses must be
// prefixed with "assignments." because resources has columns with the same names (id, status).
func (r *AssignmentRepository) readQuery(ctx context.Context) *gorm.DB {
	return r.orm.WithContext(ctx).
		Table("assignments").
		Select("assignments.*, resources.agency_id AS resource_agency_id").
		Joins("JOIN resources ON resources.id = assignments.resource_id")
}

// translateAssignmentError turns the Postgres errors we expect into domain errors.
// It returns nil for any other error, which the caller treats as a real failure.
func translateAssignmentError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return nil
	}
	switch {
	case pgErr.Code == pgUniqueViolation && pgErr.ConstraintName == activeAssignmentIndex:
		return domain.ErrResourceBusy
	case pgErr.Code == pgForeignKeyViolation && pgErr.ConstraintName == assignmentResourceFK:
		return domain.ErrResourceNotFound
	case pgErr.Code == pgForeignKeyViolation && pgErr.ConstraintName == assignmentIncidentFK:
		return domain.ErrIncidentNotFound
	}
	return nil
}

// assignmentRow mirrors the assignments table. Pointer fields are nullable columns.
type assignmentRow struct {
	ID         uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	IncidentID uuid.UUID `gorm:"column:incident_id;type:uuid"`
	ResourceID uuid.UUID `gorm:"column:resource_id;type:uuid"`
	// Read-only (the "->" tag): filled by readQuery's JOIN, never written to the assignments table.
	ResourceAgencyID uuid.UUID  `gorm:"column:resource_agency_id;->"`
	OperatorID       *uuid.UUID `gorm:"column:operator_id;type:uuid"`
	Status           string     `gorm:"column:status"`
	ETA              *time.Time `gorm:"column:eta_utc"`
	RequestedBy      uuid.UUID  `gorm:"column:requested_by;type:uuid"`
	RequestedAt      time.Time  `gorm:"column:requested_at_utc"`
	RespondedBy      *uuid.UUID `gorm:"column:responded_by;type:uuid"`
	RespondedAt      *time.Time `gorm:"column:responded_at_utc"`
	EndedAt          *time.Time `gorm:"column:ended_at_utc"`
}

func (assignmentRow) TableName() string {
	return "assignments"
}

func assignmentToRow(a *domain.Assignment) assignmentRow {
	return assignmentRow{
		ID:          uuid.UUID(a.ID),
		IncidentID:  uuid.UUID(a.IncidentID),
		ResourceID:  a.ResourceID,
		OperatorID:  a.OperatorID,
		Status:      string(a.Status),
		ETA:         a.ETA,
		RequestedBy: a.RequestedBy,
		RequestedAt: a.RequestedAt,
		RespondedBy: a.RespondedBy,
		RespondedAt: a.RespondedAt,
		EndedAt:     a.EndedAt,
	}
}

func rowToAssignment(row assignmentRow) *domain.Assignment {
	return &domain.Assignment{
		ID:               domain.AssignmentID(row.ID),
		IncidentID:       domain.IncidentID(row.IncidentID),
		ResourceID:       row.ResourceID,
		ResourceAgencyID: row.ResourceAgencyID,
		OperatorID:       row.OperatorID,
		Status:           domain.AssignmentStatus(row.Status),
		ETA:              utcOrNil(row.ETA),
		RequestedBy:      row.RequestedBy,
		RequestedAt:      row.RequestedAt.UTC(),
		RespondedBy:      row.RespondedBy,
		RespondedAt:      utcOrNil(row.RespondedAt),
		EndedAt:          utcOrNil(row.EndedAt),
	}
}

// utcOrNil converts a nullable timestamp to UTC. Postgres returns timestamptz values in the
// connection's time zone (e.g. +01:00 in Denmark); the application always works in UTC.
func utcOrNil(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	utc := t.UTC()
	return &utc
}
