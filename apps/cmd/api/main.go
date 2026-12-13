// The api command is the application's composition root. It will load configuration,
// construct adapters and services, and start the HTTP server without owning business rules.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"

	application "github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	repository "github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	transport "github.com/nawfal-btw/CE1-Group-3/apps/internal/transport/http"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

type config struct {
	port int
	host string
	env  string
	db   struct {
		dsn string
	}
	browser        struct{ origin, clientID, secret, trustedProxies, encryptionKey string }
	localAPISocket string
	enrollment     struct{ clientID, secret string }
	keycloak       struct {
		issuerURL         string
		jwksURL           string
		audience          string
		clientID          string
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
	flag.StringVar(&config.localAPISocket, "tailscale-socket", os.Getenv("TAILSCALE_LOCALAPI_SOCKET"), "Independent lookup daemon Unix socket")
	flag.IntVar(&config.port, "port", 4000, "API server port")
	flag.StringVar(&config.host, "host", os.Getenv("HTTP_BIND_HOST"), "API bind host (empty listens on all interfaces)")
	flag.StringVar(&config.env, "environment", "development", "Environment[dev, staging, prod]")
	// Both flags fill the same field: -db-dsn for local use, -pgsock because the Kubernetes
	// deployment (k8s/api-deployment.yaml) passes it. Without flags, the environment is used.
	flag.StringVar(&config.db.dsn, "db-dsn", "", "PostgreSQL DSN (defaults to environment)")
	flag.StringVar(&config.db.dsn, "pgsock", "", "PostgreSQL DSN (same as -db-dsn)")
	flag.StringVar(&config.keycloak.issuerURL, "keycloak-issuer-url", os.Getenv("KEYCLOAK_ISSUER_URL"), "Keycloak issuer URL")
	flag.StringVar(&config.keycloak.jwksURL, "keycloak-jwks-url", os.Getenv("KEYCLOAK_JWKS_URL"), "Keycloak JWKS URL")
	flag.StringVar(&config.keycloak.audience, "keycloak-audience", os.Getenv("KEYCLOAK_AUDIENCE"), "Keycloak API audience")
	flag.StringVar(&config.keycloak.clientID, "keycloak-client-id", os.Getenv("KEYCLOAK_CLIENT_ID"), "Keycloak authorized access-token client ID")
	flag.StringVar(&config.keycloak.adminURL, "keycloak-admin-url", os.Getenv("KEYCLOAK_ADMIN_URL"), "Keycloak base URL used by the admin client")
	flag.StringVar(&config.keycloak.adminClientID, "keycloak-admin-client-id", os.Getenv("KEYCLOAK_ADMIN_CLIENT_ID"), "Keycloak admin client ID")
	flag.StringVar(&config.keycloak.adminClientSecret, "keycloak-admin-client-secret", "", "Keycloak admin client secret (defaults to environment)")
	flag.Parse()
	if config.db.dsn == "" {
		config.db.dsn = defaultDSN()
	}
	if config.keycloak.adminClientSecret == "" {
		config.keycloak.adminClientSecret = os.Getenv("KEYCLOAK_ADMIN_CLIENT_SECRET")
	}

	config.browser.origin = os.Getenv("APP_PUBLIC_ORIGIN")
	config.browser.clientID = os.Getenv("KEYCLOAK_BROWSER_CLIENT_ID")
	config.browser.secret = os.Getenv("KEYCLOAK_BROWSER_CLIENT_SECRET")
	config.browser.trustedProxies = os.Getenv("BROWSER_TRUSTED_PROXIES")
	config.browser.encryptionKey = os.Getenv("BROWSER_TOKEN_ENCRYPTION_KEY")
	config.enrollment.clientID = os.Getenv("KEYCLOAK_ENROLLMENT_CLIENT_ID")
	config.enrollment.secret = os.Getenv("KEYCLOAK_ENROLLMENT_CLIENT_SECRET")

	// should use real attributes not `nil`
	logger := support.NewLogger()
	slog.SetDefault(logger)
	tracer := otel.Tracer("incident-api")
	// Concrete persistence and authorization adapters are composed here once
	// their infrastructure configuration is available.
	db, err := setupDB(config)
	if err != nil {
		logger.Error("database startup failed", "error", err)
		os.Exit(1)
	}
	sqlDB, err := db.DB()
	if err != nil {
		logger.Error("database pool unavailable", "error", err)
		os.Exit(1)
	}
	defer sqlDB.Close()
	telemetry, telemetryErr := support.InitObservability(context.Background(), sqlDB, logger)
	if telemetryErr != nil {
		logger.Warn("observability initialization failed", "error", telemetryErr)
	}
	handler, err := setupHandler(db, logger, tracer, config)
	if err != nil {
		logger.Error("application startup failed", "error", err)
		os.Exit(1)
	}

	app := &app{
		handler: handler,
		config:  config,
	}
	handler.SetTelemetry(telemetry)
	server := &http.Server{
		Addr:         net.JoinHostPort(config.host, fmt.Sprint(config.port)),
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
	authenticator, err := support.NewKeycloakAuthenticator(context.Background(), support.KeycloakConfig{
		IssuerURL: config.keycloak.issuerURL,
		JWKSURL:   config.keycloak.jwksURL,
		Audience:  config.keycloak.audience,
		ClientID:  config.keycloak.clientID,
	})
	if err != nil {
		return nil, err
	}
	incidentRepository := repository.NewIncidentRepository(db, logger, tracer)
	userRepository := repository.NewUserRepository(db, logger, tracer)
	incidentService := application.NewIncidentService(incidentRepository, userRepository, logger, tracer)
	incidentHandler := transport.NewIncidentHandler(incidentService, logger, tracer)
	transactionManager := repository.NewTransactionManager(db)

	assignmentRepository := repository.NewAssignmentRepository(db, logger, tracer)
	assignmentService := application.NewAssignmentService(assignmentRepository, incidentRepository, userRepository, transactionManager, logger, tracer)
	assignmentHandler := transport.NewAssignmentHandler(assignmentService, logger, tracer)

	operatorRepository := repository.NewOperatorRepository(db, logger, tracer)
	operatorService := application.NewOperatorService(operatorRepository, logger, tracer)
	operatorHandler := transport.NewOperatorHandler(operatorService, logger, tracer)

	resourceRepository := repository.NewResourceRepository(db, logger, tracer)
	resourceService := application.NewResourceService(resourceRepository, logger, tracer, transactionManager)
	resourceHandler := transport.NewResourceHandler(resourceService, logger, tracer)

	agencyRepository := repository.NewAgencyRepository(db, logger, tracer)
	agencyService := application.NewAgencyService(agencyRepository, resourceRepository, operatorRepository, logger, tracer)
	agencyHandler := transport.NewAgencyHandler(agencyService, logger, tracer)
	userService := application.NewUserService(userRepository, logger, tracer)

	siteRepository := repository.NewSiteRepository(db, logger, tracer)
	authRepository, err := repository.NewAuthRepository(db)
	if err != nil {
		return nil, err
	}
	operatorProvisioner, err := support.NewKeycloakOperatorProvisioner(support.KeycloakAdminConfig{IssuerURL: config.keycloak.issuerURL, BaseURL: config.keycloak.adminURL, ClientID: config.keycloak.adminClientID, ClientSecret: config.keycloak.adminClientSecret})
	if err != nil {
		return nil, err
	}
	siteService := application.NewSiteService(siteRepository, operatorProvisioner, authRepository, logger, tracer)
	siteAdminHandler := transport.NewSiteAdminHandler(siteService, logger, tracer)

	browserOIDC, err := support.NewBrowserOIDC(context.Background(), authenticator, support.BrowserOIDCConfig{
		ClientID: config.browser.clientID, ClientSecret: config.browser.secret, RedirectURL: config.browser.origin + "/auth/callback"})
	if err != nil {
		return nil, err
	}
	enrollmentOIDC, err := support.NewBrowserOIDC(context.Background(), authenticator, support.BrowserOIDCConfig{ClientID: config.enrollment.clientID, ClientSecret: config.enrollment.secret, RedirectURL: config.browser.origin + "/auth/enrollment-return"})
	if err != nil {
		return nil, err
	}
	if config.enrollment.clientID == config.browser.clientID {
		return nil, fmt.Errorf("enrollment and browser clients must differ")
	}
	authService, err := application.NewAuthService(authRepository, userService, browserOIDC, enrollmentOIDC, config.browser.encryptionKey, config.keycloak.issuerURL+"\n"+config.browser.clientID)
	if err != nil {
		return nil, err
	}
	authHandler, err := transport.NewAuthHandler(authService, config.browser.origin, config.keycloak.issuerURL, config.browser.trustedProxies)
	if err != nil {
		return nil, err
	}
	if config.localAPISocket != "" {
		authHandler.SetTerminalResolver(support.NewTerminalResolver(config.localAPISocket))
	}

	handler := transport.NewHandler(
		agencyHandler,
		assignmentHandler,
		incidentHandler,
		operatorHandler,
		resourceHandler,
		siteAdminHandler,
		userService,
		authHandler,
		logger,
		tracer,
		otel.GetTextMapPropagator(),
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
	connection, err := pgx.ParseConfig(cfg.db.dsn)
	if err != nil {
		return nil, fmt.Errorf("invalid database configuration")
	}
	connection.Tracer = support.QueryTracer{}
	pool := stdlib.OpenDB(*connection)
	db, err := gorm.Open(gormpostgres.New(gormpostgres.Config{Conn: pool}), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		pool.Close()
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
