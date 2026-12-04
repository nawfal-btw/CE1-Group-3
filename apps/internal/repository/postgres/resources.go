// This file implements responder/vehicle persistence with PostgreSQL.
package postgres

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/observability"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

type ResourceRepository struct {
	db     *sql.DB
	logger *slog.Logger
	tracer trace.Tracer
}

type responderRow struct {
	ID                uuid.UUID
	AgencyID          uuid.UUID
	Name              string
	Age               sql.NullInt16
	Rank              sql.NullString
	Available         bool
	OnIncident        bool
	CurrentIncidentID uuid.NullUUID
	Latitude          sql.NullFloat64
	Longitude         sql.NullFloat64
	Archived          bool
}

type vehicleRow struct {
	ID                uuid.UUID
	AgencyID          uuid.UUID
	Name              string
	Brand             sql.NullString
	Age               sql.NullInt16
	Available         bool
	OnIncident        bool
	CurrentIncidentID uuid.NullUUID
	Latitude          sql.NullFloat64
	Longitude         sql.NullFloat64
	Archived          bool
}

type crewRow struct {
	VehicleID   uuid.UUID
	ResponderID uuid.UUID
	IsCurrent   bool
}

func NewResourceRepository(
	orm *gorm.DB,
	logger *slog.Logger,
	tracer trace.Tracer,
) *ResourceRepository {
	sqlDB, err := orm.DB()
	if err != nil {
		panic(err)
	}
	return &ResourceRepository{
		db:     sqlDB,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}
}

func (r *ResourceRepository) ListVisibleByAgency(
	ctx context.Context,
	agencyID domain.AgencyID,
) (result domain.ListVisibleResourcesResult, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.ListVisibleByAgency")
	defer func() { endSpan(span, err) }()
	logger := observability.AddPersistentAttributes(ctx, r.logger, "repository")

	respondersByID, responderOrder, err := r.loadResponders(ctx, agencyID)
	if err != nil {
		logger.ErrorContext(ctx, "responders list failed", "agency_id", agencyID, "error", err)
		return domain.ListVisibleResourcesResult{}, err
	}

	vehiclesByID, vehicleOrder, err := r.loadVehicles(ctx, agencyID)
	if err != nil {
		logger.ErrorContext(ctx, "vehicles list failed", "agency_id", agencyID, "error", err)
		return domain.ListVisibleResourcesResult{}, err
	}

	crew, err := r.loadCrew(ctx, agencyID)
	if err != nil {
		logger.ErrorContext(ctx, "vehicle crew load failed", "agency_id", agencyID, "error", err)
		return domain.ListVisibleResourcesResult{}, err
	}

	for _, link := range crew {
		vehicle, vehicleOK := vehiclesByID[link.VehicleID]
		responder, responderOK := respondersByID[link.ResponderID]
		if !vehicleOK || !responderOK {
			continue
		}

		ref := domain.ResponderRef{
			ID:   responder.ID,
			Name: responder.Name,
			Rank: responder.Rank,
		}

		vehicle.HandlersAssigned = append(vehicle.HandlersAssigned, ref)
		responder.AssignedVehicles = append(responder.AssignedVehicles, domain.VehicleRef{
			ID:   vehicle.ID,
			Name: vehicle.Name,
		})

		if link.IsCurrent {
			vehicle.HandlersNow = append(vehicle.HandlersNow, ref)
			responder.CurrentVehicles = append(responder.CurrentVehicles, domain.VehicleRef{
				ID:   vehicle.ID,
				Name: vehicle.Name,
			})
		}
		vehiclesByID[link.VehicleID] = vehicle
		respondersByID[link.ResponderID] = responder
	}

	vehicles := make([]domain.Vehicle, 0, len(vehicleOrder))
	for _, id := range vehicleOrder {
		v := vehiclesByID[id]
		if v.HandlersAssigned == nil {
			v.HandlersAssigned = []domain.ResponderRef{}
		}
		if v.HandlersNow == nil {
			v.HandlersNow = []domain.ResponderRef{}
		}
		vehicles = append(vehicles, v)
	}

	responders := make([]domain.Responder, 0, len(responderOrder))
	for _, id := range responderOrder {
		p := respondersByID[id]
		if p.AssignedVehicles == nil {
			p.AssignedVehicles = []domain.VehicleRef{}
		}
		if p.CurrentVehicles == nil {
			p.CurrentVehicles = []domain.VehicleRef{}
		}
		responders = append(responders, p)
	}

	return domain.ListVisibleResourcesResult{
		Vehicles:   vehicles,
		Responders: responders,
	}, nil
}

func (r *ResourceRepository) loadResponders(
	ctx context.Context,
	agencyID domain.AgencyID,
) (map[uuid.UUID]domain.Responder, []uuid.UUID, error) {
	const query = `
		SELECT id, agency_id, name, age, rank, available, on_incident, current_incident_id,
		       latitude, longitude, archived
		FROM responders
		WHERE agency_id = $1
		ORDER BY name`

	rows, err := r.db.QueryContext(ctx, query, uuid.UUID(agencyID))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	byID := make(map[uuid.UUID]domain.Responder)
	var order []uuid.UUID
	for rows.Next() {
		var row responderRow
		if err = rows.Scan(
			&row.ID, &row.AgencyID, &row.Name, &row.Age, &row.Rank,
			&row.Available, &row.OnIncident, &row.CurrentIncidentID,
			&row.Latitude, &row.Longitude, &row.Archived,
		); err != nil {
			return nil, nil, err
		}
		responder := mapResponder(row)
		byID[row.ID] = responder
		order = append(order, row.ID)
	}
	return byID, order, rows.Err()
}

func (r *ResourceRepository) loadVehicles(
	ctx context.Context,
	agencyID domain.AgencyID,
) (map[uuid.UUID]domain.Vehicle, []uuid.UUID, error) {
	const query = `
		SELECT id, agency_id, name, brand, age, available, on_incident, current_incident_id,
		       latitude, longitude, archived
		FROM vehicles
		WHERE agency_id = $1
		ORDER BY name`

	rows, err := r.db.QueryContext(ctx, query, uuid.UUID(agencyID))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	byID := make(map[uuid.UUID]domain.Vehicle)
	var order []uuid.UUID
	for rows.Next() {
		var row vehicleRow
		if err = rows.Scan(
			&row.ID, &row.AgencyID, &row.Name, &row.Brand, &row.Age,
			&row.Available, &row.OnIncident, &row.CurrentIncidentID,
			&row.Latitude, &row.Longitude, &row.Archived,
		); err != nil {
			return nil, nil, err
		}
		vehicle := mapVehicle(row)
		byID[row.ID] = vehicle
		order = append(order, row.ID)
	}
	return byID, order, rows.Err()
}

func (r *ResourceRepository) loadCrew(ctx context.Context, agencyID domain.AgencyID) ([]crewRow, error) {
	const query = `
		SELECT vc.vehicle_id, vc.responder_id, vc.is_current
		FROM vehicle_crew vc
		INNER JOIN vehicles v ON v.id = vc.vehicle_id
		INNER JOIN responders p ON p.id = vc.responder_id
		WHERE v.agency_id = $1 AND p.agency_id = $1`

	rows, err := r.db.QueryContext(ctx, query, uuid.UUID(agencyID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var crew []crewRow
	for rows.Next() {
		var row crewRow
		if err = rows.Scan(&row.VehicleID, &row.ResponderID, &row.IsCurrent); err != nil {
			return nil, err
		}
		crew = append(crew, row)
	}
	return crew, rows.Err()
}

func mapResponder(row responderRow) domain.Responder {
	return domain.Responder{
		ResourceCore: domain.ResourceCore{
			ID:         domain.ResourceID(row.ID),
			AgencyID:   domain.AgencyID(row.AgencyID),
			Name:       row.Name,
			Available:  row.Available,
			OnIncident: row.OnIncident,
			CurrentIncidentID: nullUUIDOption(row.CurrentIncidentID, func(id uuid.UUID) domain.IncidentID {
				return domain.IncidentID(id)
			}),
			Latitude:  nullFloatOption(row.Latitude),
			Longitude: nullFloatOption(row.Longitude),
			Archived:  row.Archived,
			Age:       nullInt16Option(row.Age),
		},
		Rank:             nullStringOption(row.Rank),
		AssignedVehicles: []domain.VehicleRef{},
		CurrentVehicles:  []domain.VehicleRef{},
	}
}

func mapVehicle(row vehicleRow) domain.Vehicle {
	return domain.Vehicle{
		ResourceCore: domain.ResourceCore{
			ID:         domain.ResourceID(row.ID),
			AgencyID:   domain.AgencyID(row.AgencyID),
			Name:       row.Name,
			Available:  row.Available,
			OnIncident: row.OnIncident,
			CurrentIncidentID: nullUUIDOption(row.CurrentIncidentID, func(id uuid.UUID) domain.IncidentID {
				return domain.IncidentID(id)
			}),
			Latitude:  nullFloatOption(row.Latitude),
			Longitude: nullFloatOption(row.Longitude),
			Archived:  row.Archived,
			Age:       nullInt16Option(row.Age),
		},
		Brand:            nullStringOption(row.Brand),
		HandlersAssigned: []domain.ResponderRef{},
		HandlersNow:      []domain.ResponderRef{},
	}
}

func nullUUIDOption[T any](value uuid.NullUUID, convert func(uuid.UUID) T) domain.Option[T] {
	if !value.Valid {
		return domain.Option[T]{}
	}
	converted := convert(value.UUID)
	return domain.Option[T]{Value: &converted, Set: true}
}

func nullStringOption(value sql.NullString) domain.Option[string] {
	return columnValueToDomainOption(nullStringPtr(value), func(v string) string { return v })
}

func nullFloatOption(value sql.NullFloat64) domain.Option[float64] {
	return columnValueToDomainOption(nullFloat64Ptr(value), func(v float64) float64 { return v })
}

func nullInt16Option(value sql.NullInt16) domain.Option[int16] {
	return columnValueToDomainOption(nullInt16Ptr(value), func(v int16) int16 { return v })
}

func nullStringPtr(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	v := value.String
	return &v
}

func nullFloat64Ptr(value sql.NullFloat64) *float64 {
	if !value.Valid {
		return nil
	}
	v := value.Float64
	return &v
}

func nullInt16Ptr(value sql.NullInt16) *int16 {
	if !value.Valid {
		return nil
	}
	v := value.Int16
	return &v
}
