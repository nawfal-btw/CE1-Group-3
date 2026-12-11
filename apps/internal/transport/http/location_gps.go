package http

import (
	"errors"
	"log/slog"
	"net/http"

	application "github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type LocationGPSHandler struct {
	locationGPSService *application.LocationGPSService
	logger             *slog.Logger
	tracer             trace.Tracer
}

func NewLocationGPSHandler(locationGPSService *application.LocationGPSService, logger *slog.Logger, tracer trace.Tracer) *LocationGPSHandler {
	return &LocationGPSHandler{
		locationGPSService: locationGPSService,
		logger:             logger.With("layer", "transport"),
		tracer:             tracer,
	}
}

type postLocationRequest struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

func (h LocationGPSHandler) postLocation(w http.ResponseWriter, r *http.Request) {
	ctx, span := support.AddMetadataToReq(r, h.tracer, "transport.PostLocation")
	var err error
	defer func() { support.EndSpan(span, err) }()
	r = r.WithContext(ctx)
	identity, ok := support.IdentityFromContext(r.Context())
	if !ok {
		err = errors.New("authenticated identity missing from request context")
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	req, err := decodeJSON[postLocationRequest](r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		h.logger.WarnContext(ctx, "location request body rejected")
		return
	}
	result, err := h.locationGPSService.UpsertGPSLocation(ctx, identity, application.CreateGPSLocationCommand{
		Latitude:  req.Latitude,
		Longitude: req.Longitude,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"userId":       result.UserID,
		"latitude":     result.Latitude,
		"longitude":    result.Longitude,
		"updatedAtUtc": result.UpdatedAtUTC,
	})
}
