// The api command is the application's composition root. It will load configuration,
// construct adapters and services, and start the HTTP server without owning business rules.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"

	application "github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	repository "github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	transport "github.com/nawfal-btw/CE1-Group-3/apps/internal/transport/http"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type config struct {
	port int
	env  string
	db   struct {
		dsn string
	}
	keycloak struct {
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
	flag.IntVar(&config.port, "port", 4000, "API server port")
	flag.StringVar(&config.env, "environment", "development", "Environment[dev, staging, prod]")
	// Both flags fill the same field: -db-dsn for local use, -pgsock because the Kubernetes
	// deployment (k8s/api-deployment.yaml) passes it. Without flags, the environment is used.
	flag.StringVar(&config.db.dsn, "db-dsn", defaultDSN(), "PostgreSQL DSN")
	flag.StringVar(&config.db.dsn, "pgsock", defaultDSN(), "PostgreSQL DSN (same as -db-dsn)")
	flag.StringVar(&config.keycloak.issuerURL, "keycloak-issuer-url", os.Getenv("KEYCLOAK_ISSUER_URL"), "Keycloak issuer URL")
	flag.StringVar(&config.keycloak.jwksURL, "keycloak-jwks-url", os.Getenv("KEYCLOAK_JWKS_URL"), "Keycloak JWKS URL")
	flag.StringVar(&config.keycloak.audience, "keycloak-audience", os.Getenv("KEYCLOAK_AUDIENCE"), "Keycloak API audience")
	flag.StringVar(&config.keycloak.adminURL, "keycloak-admin-url", os.Getenv("KEYCLOAK_ADMIN_URL"), "Keycloak base URL used by the admin client")
	flag.StringVar(&config.keycloak.adminClientID, "keycloak-admin-client-id", os.Getenv("KEYCLOAK_ADMIN_CLIENT_ID"), "Keycloak admin client ID")
	flag.StringVar(&config.keycloak.adminClientSecret, "keycloak-admin-client-secret", os.Getenv("KEYCLOAK_ADMIN_CLIENT_SECRET"), "Keycloak admin client secret")
	flag.Parse()

	// should use real attributes not `nil`
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	tracer := otel.Tracer("incident-api")
	// Concrete persistence and authorization adapters are composed here once
	// their infrastructure configuration is available.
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

	// The global provider can be replaced with any SDK/exporter during deployment;
	// handlers and services depend only on the OpenTelemetry API.
	otel.SetMeterProvider(noop.NewMeterProvider())
	handler, err := setupHandler(db, logger, tracer, config)
	if err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}

	app := &app{
		handler: handler,
		config:  config,
	}
	server := &http.Server{
		Addr:         fmt.Sprintf(":%d", config.port),
		Handler:      app.handler.Routes(),
		IdleTimeout:  time.Minute,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		ErrorLog:     slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
	logger.Info("server starting...", "addr", server.Addr, "env", config.env)
	err = server.ListenAndServe()
	logger.Error("server stopped", "error", err)
	os.Exit(1)

}

func setupHandler(db *gorm.DB, logger *slog.Logger, tracer trace.Tracer, config config) (*transport.Handler, error) {
	httpMetrics, err := support.NewHTTPMetrics(otel.Meter("incident-api/http"))
	if err != nil {
		return nil, fmt.Errorf("initialize HTTP metrics: %w", err)
	}
	authenticator, err := support.NewKeycloakAuthenticator(context.Background(), support.KeycloakConfig{
		IssuerURL: config.keycloak.issuerURL,
		JWKSURL:   config.keycloak.jwksURL,
		Audience:  config.keycloak.audience,
	})
	if err != nil {
		return nil, err
	}
	store := repository.NewStore(db, logger, tracer)
	incidentService := application.NewIncidentService(store, logger, tracer)
	incidentHandler := transport.NewIncidentHandler(incidentService)
	assignmentService := application.NewAssignmentService(store, logger, tracer)
	assignmentHandler := transport.NewAssignmentHandler(assignmentService)

	operatorService := application.NewOperatorService(store, logger, tracer)
	operatorHandler := transport.NewOperatorHandler(operatorService)

	resourceService := application.NewResourceService(store, logger, tracer)
	resourceHandler := transport.NewResourceHandler(resourceService)

	userService := application.NewUserService(store, logger, tracer)

	operatorProvisioner, err := support.NewKeycloakOperatorProvisioner(support.KeycloakAdminConfig{IssuerURL: config.keycloak.issuerURL, BaseURL: config.keycloak.adminURL, ClientID: config.keycloak.adminClientID, ClientSecret: config.keycloak.adminClientSecret})
	if err != nil {
		return nil, err
	}
	siteService := application.NewSiteService(store, operatorProvisioner, logger, tracer)
	siteAdminHandler := transport.NewSiteAdminHandler(siteService)

	handler := transport.NewHandler(
		assignmentHandler,
		incidentHandler,
		operatorHandler,
		resourceHandler,
		siteAdminHandler,
		userService,
		authenticator,
		logger,
		tracer,
		otel.GetTextMapPropagator(),
		httpMetrics,
	)

	return handler, nil
}

// defaultDSN reads the database address from the environment.
// DEATHSTAR_DB_DSN wins; DATABASE_URL is what compose.yaml sets.
func defaultDSN() string {
	if dsn := os.Getenv("DEATHSTAR_DB_DSN"); dsn != "" {
		return dsn
	}
	return os.Getenv("DATABASE_URL")
}

// setupDB opens the ONE database connection of the application. Every repository receives this
// same *gorm.DB (see setupHandler), so they all share one connection pool and one configuration.
func setupDB(cfg config) (*gorm.DB, error) {
	if cfg.db.dsn == "" {
		return nil, fmt.Errorf("no database address: set DEATHSTAR_DB_DSN or DATABASE_URL, or pass -db-dsn")
	}
	db, err := gorm.Open(gormpostgres.Open(cfg.db.dsn), &gorm.Config{})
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
