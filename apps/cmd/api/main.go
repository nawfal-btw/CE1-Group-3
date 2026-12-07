// The api command wires the local HTTPS prototype; business rules stay in application.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	applayer "github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/auth"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	transport "github.com/nawfal-btw/CE1-Group-3/apps/internal/transport/http"
	"go.opentelemetry.io/otel"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const prototypeAddress = "127.0.0.1:8444"
const prototypeOrigin = "https://" + prototypeAddress

type config struct {
	port        int
	env         string
	databaseURL string
	issuer      string
	clientID    string
	audience    string
	caFile      string
	certFile    string
	keyFile     string
	webDir      string
}

func main() {
	if err := run(); err != nil {
		// run returns sanitized errors only, never database/OIDC response details.
		slog.Error("application stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	var cfg config
	flag.IntVar(&cfg.port, "port", 8444, "Local HTTPS prototype port (8444)")
	flag.StringVar(&cfg.env, "environment", "development", "Local prototype environment")
	flag.StringVar(&cfg.databaseURL, "pgsock", "", "Postgres connection string; prefer DATABASE_URL")
	flag.StringVar(&cfg.issuer, "issuer", "https://localhost:8443/realms/ce1-dev", "Exact HTTPS OIDC issuer")
	flag.StringVar(&cfg.clientID, "oidc-client", "ce1-bff-dev", "Confidential OIDC client ID")
	flag.StringVar(&cfg.audience, "api-audience", "ce1-api", "Required access-token audience")
	flag.StringVar(&cfg.webDir, "web-dir", "web/dist", "Built React assets directory")
	flag.Parse()
	// Read secret-bearing defaults after flag parsing so -h never prints them.
	if cfg.databaseURL == "" {
		cfg.databaseURL = os.Getenv("DATABASE_URL")
	}
	cfg.caFile = os.Getenv("AUTH_CA_FILE")
	cfg.certFile = os.Getenv("TLS_CERT_FILE")
	cfg.keyFile = os.Getenv("TLS_KEY_FILE")
	if os.Getenv("AUTH_BFF_CLIENT_SECRET") == "" {
		return errors.New("AUTH_BFF_CLIENT_SECRET is required")
	}
	tlsConfig, roots, err := localTLS(cfg)
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	tracer := otel.Tracer("incident-api")
	meter := otel.Meter("incident-api")

	db, err := openDB(cfg.databaseURL)
	if err != nil {
		return errors.New("application database connection failed")
	}
	pool, err := db.DB()
	if err != nil {
		return errors.New("application database pool unavailable")
	}
	defer pool.Close()

	validator, err := auth.NewOIDC(context.Background(), auth.OIDCConfig{
		IssuerURL: cfg.issuer, ClientID: cfg.clientID, APIAudience: cfg.audience,
		HumanRoles: []string{"administrator", "dispatcher", "operator"}, RootCAs: roots,
	})
	if err != nil {
		return errors.New("trusted HTTPS OIDC discovery failed")
	}
	login, err := auth.NewLoginHandler(validator, postgres.NewAuthStore(pool), auth.LoginConfig{
		PublicOrigin: prototypeOrigin, ClientSecret: os.Getenv("AUTH_BFF_CLIENT_SECRET"),
	})
	if err != nil {
		return errors.New("authentication configuration invalid")
	}

	incidentRepo := postgres.NewIncidentRepo(db, logger, tracer)
	incidentService, err := applayer.NewIncidentService(incidentRepo, applayer.DispatcherAuthorizer{}, logger, tracer, meter)
	if err != nil {
		return errors.New("incident service initialization failed")
	}
	incidentHandler := transport.NewIncidentHandler(incidentService, login, logger, tracer)
	handler := transport.NewHandler(logger, tracer, otel.GetTextMapPropagator(), incidentHandler)

	server := &http.Server{
		Addr:        prototypeAddress,
		Handler:     applicationRoutes(login, handler.Routes(), cfg.webDir),
		TLSConfig:   tlsConfig,
		IdleTimeout: time.Minute, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second,
		// No raw HTTP diagnostics or callback-query access logs.
		ErrorLog: slog.NewLogLogger(slog.NewTextHandler(io.Discard, nil), slog.LevelError),
	}
	logger.Info("local HTTPS application starting", "origin", prototypeOrigin)
	if err := server.ListenAndServeTLS("", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return errors.New("HTTPS application server stopped")
	}
	return nil
}

// localTLS intentionally supports only the approved development callback origin.
// There is no HTTP or forwarded-header fallback.
func localTLS(cfg config) (*tls.Config, *x509.CertPool, error) {
	if cfg.env != "development" || cfg.port != 8444 {
		return nil, nil, errors.New("this prototype requires development HTTPS on 127.0.0.1:8444")
	}
	certificate, err := tls.LoadX509KeyPair(cfg.certFile, cfg.keyFile)
	if err != nil {
		return nil, nil, errors.New("TLS certificate/key unavailable or invalid")
	}
	pem, err := os.ReadFile(cfg.caFile)
	if err != nil {
		return nil, nil, errors.New("development CA unavailable")
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, nil, errors.New("development CA invalid")
	}
	leaf, err := x509.ParseCertificate(certificate.Certificate[0])
	if err != nil {
		return nil, nil, errors.New("TLS certificate invalid")
	}
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: "127.0.0.1"}); err != nil {
		return nil, nil, errors.New("TLS certificate is not trusted or valid for 127.0.0.1")
	}
	return &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{certificate}}, roots, nil
}

func applicationRoutes(login *auth.LoginHandler, api http.Handler, webDir string) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/auth/", login.Routes())
	guarded := login.RequireSameOrigin(api)
	mux.Handle("/v1/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			api.ServeHTTP(w, r)
		default:
			guarded.ServeHTTP(w, r)
		}
	}))
	assets := http.FileServer(http.Dir(webDir))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		if _, err := os.Stat(filepath.Join(webDir, "index.html")); err != nil {
			http.Error(w, "Frontend assets unavailable; build apps/web before browser testing.", http.StatusServiceUnavailable)
			return
		}
		// Same-origin forms must retain Origin; auth routes override with no-referrer.
		w.Header().Set("Referrer-Policy", "same-origin")
		assets.ServeHTTP(w, r)
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.TLS == nil || r.Host != prototypeAddress {
			http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// openDB preserves Paula's GORM connection and startup ping. SQL diagnostics are
// suppressed here so an initialization failure cannot expose connection details.
func openDB(databaseURL string) (*gorm.DB, error) {
	if databaseURL == "" {
		return nil, fmt.Errorf("no database address: set DATABASE_URL or pass -pgsock")
	}
	db, err := gorm.Open(gormpostgres.Open(databaseURL), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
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
