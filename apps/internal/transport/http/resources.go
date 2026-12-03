// This file translates resource HTTP requests and responses. Its scope is protocol handling;
// resource validation and persistence remain in the application and repository packages.
package http

import (
	"log/slog"
	"net/http"

	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"go.opentelemetry.io/otel/trace"
)

type ResourceHandler struct {
	resourceService *application.ResourceService
	logger          *slog.Logger
	tracer          trace.Tracer
}

func NewResourceHandler(resourceService *application.ResourceService, logger *slog.Logger, tracer trace.Tracer) *ResourceHandler {
	return &ResourceHandler{
		resourceService: resourceService,
		logger:          logger.With("layer", "transport"),
		tracer:          tracer,
	}
}

func (h ResourceHandler) listAgencyResources(w http.ResponseWriter, r *http.Request) {
}

func (h ResourceHandler) listVisibleResources(w http.ResponseWriter, r *http.Request) {
}

func (h ResourceHandler) getOperationalResource(w http.ResponseWriter, r *http.Request) {
}
