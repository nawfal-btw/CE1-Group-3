// The api command is the application's composition root. It will load configuration,
// construct adapters and services, and start the HTTP server without owning business rules.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"

	application "github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	repository "github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	transport "github.com/nawfal-btw/CE1-Group-3/apps/internal/transport/http"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type config struct {
	apiPort     string
	metricsPort string
	db          string
	keycloak    struct {
		issuerURL         string
		jwksURL           string
		audience          string
		adminURL          string
		adminClientID     string
		adminClientSecret string
	}
}

type app struct {
	handler *transport.Handler
	logger  *slog.Logger
	config  config
}

func main() {
	var config config

	config.apiPort = os.Getenv("API_PORT")
	if config.apiPort == "" {
		config.apiPort = "4000"
	}
	config.metricsPort = os.Getenv("METRICS_PORT")
	config.db = os.Getenv("DATABASE_URL")

	config.keycloak.issuerURL = os.Getenv("KEYCLOAK_ISSUER_URL")
	config.keycloak.jwksURL = os.Getenv("KEYCLOAK_JWKS_URL")
	config.keycloak.audience = os.Getenv("KEYCLOAK_AUDIENCE")
	config.keycloak.adminURL = os.Getenv("KEYCLOAK_ADMIN_URL")
	config.keycloak.adminClientID = os.Getenv("KEYCLOAK_ADMIN_CLIENT_ID")
	config.keycloak.adminClientSecret = os.Getenv("KEYCLOAK_ADMIN_CLIENT_SECRET")

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	db, err := setupDB(config)
	if err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}
	sqlDB, err := db.DB()
	if err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}
	defer sqlDB.Close()

	observability, err := support.InitObservability(context.Background(), logger, config.metricsPort)
	if err != nil {
		logger.Warn("observability initialization failed", "error", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := observability.Shutdown(ctx); err != nil {
			logger.Warn("observability shutdown failed", "error", err)
		}
	}()

	tracer := otel.Tracer("incident-api")
	handler, err := setupHandler(db, logger, tracer, observability.Metrics(), config)
	if err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}

	port := config.apiPort
	if port == "" {
		port = "4000"
	}
	server := &http.Server{
		Addr:         ":" + port,
		Handler:      handler.Routes(),
		IdleTimeout:  time.Minute,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		ErrorLog:     slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
	logger.Info("server starting...", "addr", server.Addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server stopped", "error", err)
	}

}

func setupHandler(db *gorm.DB, logger *slog.Logger, tracer trace.Tracer, metrics *support.HTTPMetrics, config config) (*transport.Handler, error) {
	authenticator, err := support.NewKeycloakAuthenticator(context.Background(), support.KeycloakConfig{
		IssuerURL: config.keycloak.issuerURL,
		JWKSURL:   config.keycloak.jwksURL,
		Audience:  config.keycloak.audience,
	})
	if err != nil {
		return nil, err
	}
	repository := repository.NewRepository(db, logger, tracer)
	incidentService := application.NewIncidentService(repository)
	incidentHandler := transport.NewIncidentHandler(incidentService, repository)
	assignmentService := application.NewAssignmentService(repository, incidentService)
	assignmentHandler := transport.NewAssignmentHandler(assignmentService, repository)

	operatorHandler := transport.NewOperatorHandler(repository)
	resourceHandler := transport.NewResourceHandler(repository)

	operatorProvisioner, err := support.NewKeycloakOperatorProvisioner(support.KeycloakAdminConfig{IssuerURL: config.keycloak.issuerURL, BaseURL: config.keycloak.adminURL, ClientID: config.keycloak.adminClientID, ClientSecret: config.keycloak.adminClientSecret})
	if err != nil {
		return nil, err
	}
	siteAdminHandler := transport.NewSiteAdminHandler(repository, operatorProvisioner)

	handler := transport.NewHandler(
		assignmentHandler,
		incidentHandler,
		operatorHandler,
		resourceHandler,
		siteAdminHandler,
		repository,
		authenticator,
		logger,
		tracer,
		otel.GetTextMapPropagator(),
		metrics,
	)

	return handler, nil
}

func setupDB(cfg config) (*gorm.DB, error) {
	if cfg.db == "" {
		return nil, fmt.Errorf("no database address")
	}
	db, err := gorm.Open(gormpostgres.Open(cfg.db), &gorm.Config{})
	if err != nil {
		return nil, err
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := sqlDB.PingContext(ctx); err != nil {
		sqlDB.Close()
		return nil, err
	}

	return db, nil
}
