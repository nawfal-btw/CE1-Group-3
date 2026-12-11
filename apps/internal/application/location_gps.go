package application

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type LocationGPSService struct {
	mu      sync.RWMutex
	current map[uuid.UUID]*domain.GPSLocation
	logger  *slog.Logger
	tracer  trace.Tracer
}

type GPSLocationResult struct {
	UserID       uuid.UUID
	Latitude     float64
	Longitude    float64
	UpdatedAtUTC time.Time
}

type CreateGPSLocationCommand struct {
	Latitude  float64
	Longitude float64
}

func NewLocationGPSService(logger *slog.Logger, tracer trace.Tracer) *LocationGPSService {
	return &LocationGPSService{
		current: make(map[uuid.UUID]*domain.GPSLocation),
		logger:  logger.With("layer", "application"),
		tracer:  tracer,
	}
}

func (s *LocationGPSService) UpsertGPSLocation(ctx context.Context, identity support.Identity, cmd CreateGPSLocationCommand) (*GPSLocationResult, error) {
	ctx, span := s.tracer.Start(ctx, "application.UpsertGPSLocation")
	var err error
	defer func() { support.EndSpan(span, err) }()

	if identity.SubjectID == uuid.Nil {
		err = ErrUnauthorized
		return nil, err
	}

	location, err := domain.CreateGPSLocation(identity.SubjectID, cmd.Latitude, cmd.Longitude, time.Now().UTC())
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	s.current[location.UserID] = location
	s.mu.Unlock()

	return &GPSLocationResult{
		UserID:       location.UserID,
		Latitude:     location.Latitude,
		Longitude:    location.Longitude,
		UpdatedAtUTC: location.UpdatedAtUTC,
	}, nil
}
