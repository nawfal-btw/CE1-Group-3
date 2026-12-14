package http

import (
	"encoding/json"
	"errors"
	"fmt"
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

func (h LocationGPSHandler) getLocations(w http.ResponseWriter, r *http.Request) {
	ctx, span := support.AddMetadataToReq(r, h.tracer, "transport.GetLocations")
	var err error
	defer func() { support.EndSpan(span, err) }()
	r = r.WithContext(ctx)

	identity, ok := support.IdentityFromContext(r.Context())
	if !ok {
		err = errors.New("authenticated identity missing from request context")
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	results, err := h.locationGPSService.GetGPSLocations(ctx, identity)
	if err != nil {
		writeError(w, err)
		return
	}

	items := make([]map[string]any, 0, len(results))
	for _, result := range results {
		items = append(items, map[string]any{
			"userId":       result.UserID,
			"latitude":     result.Latitude,
			"longitude":    result.Longitude,
			"updatedAtUtc": result.UpdatedAtUTC,
		})
	}
	writeJSON(w, http.StatusOK, items)
}

func (h LocationGPSHandler) streamLocations(w http.ResponseWriter, r *http.Request) {
	ctx, span := support.AddMetadataToReq(r, h.tracer, "transport.StreamLocations")
	var err error
	defer func() { support.EndSpan(span, err) }()
	r = r.WithContext(ctx)

	if _, ok := support.IdentityFromContext(r.Context()); !ok {
		err = errors.New("authenticated identity missing from request context")
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming unsupported"})
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ch, unsubscribe := h.locationGPSService.Subscribe()
	defer unsubscribe()

	for {
		select {
		case <-r.Context().Done():
			return
		case loc, ok := <-ch:
			if !ok {
				return
			}
			payload, marshalErr := json.Marshal(map[string]any{
				"userId":       loc.UserID,
				"latitude":     loc.Latitude,
				"longitude":    loc.Longitude,
				"updatedAtUtc": loc.UpdatedAtUTC,
			})
			if marshalErr != nil {
				err = marshalErr
				return
			}
			_, err = fmt.Fprintf(w, "data: %s\n\n", payload)
			if err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
