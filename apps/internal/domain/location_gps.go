package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// GPSLocation is the latest known position of an authenticated user.
type GPSLocation struct {
	UserID       uuid.UUID
	Latitude     float64
	Longitude    float64
	UpdatedAtUTC time.Time
}

func CreateGPSLocation(userID uuid.UUID, latitude, longitude float64, updatedAtUTC time.Time) (*GPSLocation, error) {
	if userID == uuid.Nil {
		return nil, errors.Join(ErrInvalidEntry, errors.New("user id is required"))
	}
	if latitude < -90 || latitude > 90 {
		return nil, errors.Join(ErrInvalidEntry, errors.New("latitude must be between -90 and 90"))
	}
	if longitude < -180 || longitude > 180 {
		return nil, errors.Join(ErrInvalidEntry, errors.New("longitude must be between -180 and 180"))
	}
	if updatedAtUTC.IsZero() {
		updatedAtUTC = time.Now().UTC()
	}
	return &GPSLocation{
		UserID:       userID,
		Latitude:     latitude,
		Longitude:    longitude,
		UpdatedAtUTC: updatedAtUTC.UTC(),
	}, nil
}
