package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	app "github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/auth"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	transport "github.com/nawfal-btw/CE1-Group-3/apps/internal/transport/http"
	"go.opentelemetry.io/otel"
	"golang.org/x/oauth2"
)

// These database/repository doubles never open a socket or write application fixtures.
type storedSession struct {
	id     uuid.UUID
	roles  []string
	expiry time.Time
}
type sessionDB struct {
	sessions      map[string]storedSession
	unavailable   bool
	reads, writes int
}

func (s *sessionDB) Connect(context.Context) (driver.Conn, error) { return &sessionConn{s}, nil }
func (s *sessionDB) Driver() driver.Driver                        { return unusedDriver{} }

type unusedDriver struct{}

func (unusedDriver) Open(string) (driver.Conn, error) { return nil, errors.New("unused") }

type sessionConn struct{ store *sessionDB }

func (*sessionConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (*sessionConn) Close() error              { return nil }
func (*sessionConn) Begin() (driver.Tx, error) { return nil, errors.New("unexpected transaction") }
func (c *sessionConn) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	c.store.writes++
	return nil, errors.New("unexpected authentication write")
}
func (c *sessionConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.store.reads++
	if c.store.unavailable {
		return nil, errors.New("sensitive database diagnostic")
	}
	if !strings.Contains(query, "FROM auth.sessions") || len(args) != 1 {
		return nil, errors.New("unexpected query")
	}
	hash, ok := args[0].Value.([]byte)
	if !ok {
		return nil, errors.New("expected hash")
	}
	session, found := c.store.sessions[string(hash)]
	if !found || !session.expiry.After(time.Now()) {
		return &sessionRows{}, nil
	}
	roles, _ := json.Marshal(session.roles)
	return &sessionRows{values: []driver.Value{hash, session.id.String(), roles, session.expiry}}, nil
}

type sessionRows struct{ values []driver.Value }

func (*sessionRows) Columns() []string {
	return []string{"token_hash", "identity_id", "roles", "expires_at"}
}
func (*sessionRows) Close() error { return nil }
func (r *sessionRows) Next(dest []driver.Value) error {
	if r.values == nil {
		return io.EOF
	}
	copy(dest, r.values)
	r.values = nil
	return nil
}

type memoryIncidents struct {
	rows                []*domain.Incident
	posts, lists, other int
}

func (m *memoryIncidents) PostIncident(_ context.Context, incident *domain.Incident) error {
	m.posts++
	m.rows = append(m.rows, incident)
	return nil
}
func (m *memoryIncidents) ListIncidents(context.Context) ([]*domain.Incident, error) {
	m.lists++
	return m.rows, nil
}
func (m *memoryIncidents) PatchIncident(context.Context, *domain.Incident) error {
	m.other++
	return nil
}
func (m *memoryIncidents) GetIncident(context.Context, domain.IncidentID) (*domain.Incident, error) {
	m.other++
	return nil, domain.ErrIncidentNotFound
}

type fixture struct {
	routes   http.Handler
	sessions *sessionDB
	repo     *memoryIncidents
	logs     bytes.Buffer
	assets   string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{sessions: &sessionDB{sessions: map[string]storedSession{}}, repo: &memoryIncidents{}, assets: t.TempDir()}
	if err := os.WriteFile(filepath.Join(f.assets, "index.html"), []byte("<!doctype html><title>test assets</title>"), 0600); err != nil {
		t.Fatal(err)
	}
	var issuer *httptest.Server
	issuer = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": issuer.URL, "authorization_endpoint": issuer.URL + "/authorize",
			"token_endpoint": issuer.URL + "/token", "jwks_uri": issuer.URL + "/keys",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	}))
	t.Cleanup(issuer.Close)
	roots := x509.NewCertPool()
	roots.AddCert(issuer.Certificate())
	validator, err := auth.NewOIDC(context.Background(), auth.OIDCConfig{
		IssuerURL: issuer.URL, ClientID: "test-client", APIAudience: "ce1-api",
		HumanRoles: []string{"dispatcher", "operator", "administrator"}, RootCAs: roots,
	})
	if err != nil {
		t.Fatal("test issuer initialization failed")
	}
	db := sql.OpenDB(f.sessions)
	t.Cleanup(func() { db.Close() })
	login, err := auth.NewLoginHandler(validator, postgres.NewAuthStore(db), auth.LoginConfig{PublicOrigin: prototypeOrigin, ClientSecret: "synthetic-test-secret"})
	if err != nil {
		t.Fatal("test login initialization failed")
	}
	logger := slog.New(slog.NewJSONHandler(&f.logs, nil))
	tracer := otel.Tracer("integration-test")
	service, err := app.NewIncidentService(f.repo, app.DispatcherAuthorizer{}, logger, tracer, otel.Meter("integration-test"))
	if err != nil {
		t.Fatal(err)
	}
	incident := transport.NewIncidentHandler(service, login, logger, tracer)
	router := transport.NewHandler(logger, tracer, otel.GetTextMapPropagator(), incident)
	f.routes = applicationRoutes(login, router.Routes(), f.assets)
	return f
}
func (f *fixture) cookie(roles []string, expiry time.Time) *http.Cookie {
	secret := oauth2.GenerateVerifier()
	hash := sha256.Sum256([]byte(secret))
	f.sessions.sessions[string(hash[:])] = storedSession{uuid.New(), roles, expiry}
	return &http.Cookie{Name: "__Host-ce1-session", Value: secret}
}
func request(method, path string, cookie *http.Cookie) *http.Request {
	r := httptest.NewRequest(method, prototypeOrigin+path, strings.NewReader(`{"type":1,"priority":2,"description":"test incident","location":{"address":"test address"}}`))
	r.Header.Set("Origin", prototypeOrigin)
	r.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		r.AddCookie(cookie)
	}
	return r
}
func (f *fixture) serve(r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	f.routes.ServeHTTP(w, r)
	return w
}
func TestDispatcherCreateAndCompleteList(t *testing.T) {
	f := newFixture(t)
	cookie := f.cookie([]string{"dispatcher"}, time.Now().Add(time.Minute))
	created := f.serve(request("POST", "/v1/incident", cookie))
	if created.Code != 201 || f.repo.posts != 1 {
		t.Fatal("dispatcher creation failed")
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(created.Body.Bytes(), &object) != nil {
		t.Fatal("invalid incident JSON")
	}
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if !reflect.DeepEqual(keys, []string{"description", "id", "location", "priority", "status", "type"}) || string(object["type"]) != "1" || string(object["priority"]) != "2" || string(object["status"]) != "null" {
		t.Fatal("existing incident response contract changed")
	}
	var location map[string]json.RawMessage
	if json.Unmarshal(object["location"], &location) != nil || len(location) != 4 || string(location["address"]) != `"test address"` {
		t.Fatal("location response changed")
	}
	var id string
	if json.Unmarshal(object["id"], &id) != nil {
		t.Fatal("incident ID missing")
	}
	parsed, err := uuid.Parse(id)
	if err != nil || parsed == uuid.Nil {
		t.Fatal("invalid incident UUID")
	}
	// All rows must be returned, including when a client supplies an irrelevant limit.
	for i := 0; i < 2; i++ {
		f.repo.rows = append(f.repo.rows, &domain.Incident{ID: domain.IncidentID(uuid.New())})
	}
	listed := f.serve(request("GET", "/v1/incident?limit=1", cookie))
	var all []map[string]json.RawMessage
	if listed.Code != 200 || json.Unmarshal(listed.Body.Bytes(), &all) != nil || len(all) != 3 || f.repo.lists != 1 {
		t.Fatal("complete listing failed")
	}
	if string(all[0]["id"]) != string(object["id"]) {
		t.Fatal("list changed incident representation")
	}
	if f.sessions.writes != 0 {
		t.Fatal("incident authentication wrote or renewed a session")
	}
}
func TestEmptyListIsArray(t *testing.T) {
	f := newFixture(t)
	cookie := f.cookie([]string{"dispatcher"}, time.Now().Add(time.Minute))
	w := f.serve(request("GET", "/v1/incident", cookie))
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatal("empty list is not []")
	}
}
func TestIncidentSessionAndPermissionFailures(t *testing.T) {
	for _, tc := range []struct {
		name                                   string
		roles                                  []string
		missing, expired, unknown, unavailable bool
		status                                 int
	}{
		{name: "missing", missing: true, status: 401},
		{name: "expired", expired: true, status: 401},
		{name: "unknown or revoked", unknown: true, status: 401},
		{name: "store unavailable", unavailable: true, status: 503},
		{name: "operator", roles: []string{"operator"}, status: 403},
		{name: "administrator", roles: []string{"administrator"}, status: 403},
		{name: "responder", roles: []string{"responder"}, status: 403},
		{name: "no roles", status: 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			expiry := time.Now().Add(time.Minute)
			if tc.expired {
				expiry = time.Now().Add(-time.Minute)
			}
			cookie := f.cookie(tc.roles, expiry)
			if tc.missing {
				cookie = nil
			}
			if tc.unknown {
				cookie = &http.Cookie{Name: "__Host-ce1-session", Value: oauth2.GenerateVerifier()}
			}
			f.sessions.unavailable = tc.unavailable
			for _, method := range []string{"POST", "GET"} {
				w := f.serve(request(method, "/v1/incident", cookie))
				if w.Code != tc.status || w.Body.String() != http.StatusText(tc.status)+"\n" {
					t.Fatal("incorrect sanitized rejection")
				}
				if len(w.Result().Cookies()) != 0 {
					t.Fatal("rejected API request changed cookies")
				}
			}
			if f.repo.posts != 0 || f.repo.lists != 0 || f.repo.other != 0 || f.sessions.writes != 0 {
				t.Fatal("denied request reached repository or modified session")
			}
			if strings.Contains(f.logs.String(), "sensitive database diagnostic") {
				t.Fatal("internal authentication error logged")
			}
		})
	}
}
func TestMutationOriginGuard(t *testing.T) {
	for _, tc := range []struct {
		name    string
		origins []string
	}{
		{"missing", nil}, {"null", []string{"null"}}, {"other", []string{"https://attacker.example.test"}},
		{"duplicate", []string{prototypeOrigin, prototypeOrigin}}, {"combined", []string{prototypeOrigin + ", " + prototypeOrigin}},
		{"http", []string{"http://127.0.0.1:8444"}}, {"wrong port", []string{"https://127.0.0.1:8445"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			cookie := f.cookie([]string{"dispatcher"}, time.Now().Add(time.Minute))
			for _, method := range []string{"POST", "PATCH", "PUT", "DELETE"} {
				r := request(method, "/v1/incident", cookie)
				r.Header.Del("Origin")
				for _, origin := range tc.origins {
					r.Header.Add("Origin", origin)
				}
				if f.serve(r).Code != 403 {
					t.Fatal("unsafe Origin accepted")
				}
			}
			if f.repo.posts != 0 || f.sessions.reads != 0 || f.sessions.writes != 0 {
				t.Fatal("guard delegated a rejected request")
			}
		})
	}
}
func TestRoutesTLSAndDefaultDenials(t *testing.T) {
	f := newFixture(t)
	cookie := f.cookie([]string{"dispatcher"}, time.Now().Add(time.Minute))
	for _, method := range []string{"GET", "PATCH"} {
		if f.serve(request(method, "/v1/incident/"+uuid.NewString(), cookie)).Code != 403 {
			t.Fatal("unapproved incident operation allowed")
		}
	}
	if f.repo.other != 0 {
		t.Fatal("unapproved operation reached repository")
	}
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/auth/me", 401}, {"GET", "/auth/login", 405}, {"GET", "/auth/callback", 400},
		{"GET", "/auth/unknown", 404}, {"DELETE", "/v1/incident", 405}, {"GET", "/v1/incident/options", 200},
	} {
		w := f.serve(request(tc.method, tc.path, nil))
		if w.Code != tc.status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("route prefix/status/privacy changed")
		}
		if strings.HasPrefix(tc.path, "/auth/") && w.Header().Get("Referrer-Policy") != "no-referrer" {
			t.Fatal("auth privacy header lost")
		}
	}
	root := f.serve(request("GET", "/", nil))
	if root.Code != 200 || root.Header().Get("Referrer-Policy") != "same-origin" {
		t.Fatal("frontend assets/form policy incorrect")
	}
	fMissing := applicationRoutesForMissingAssets(t, f)
	w := httptest.NewRecorder()
	fMissing.ServeHTTP(w, request("GET", "/", nil))
	if w.Code != 503 {
		t.Fatal("missing build requirement hidden")
	}
	for _, change := range []func(*http.Request){
		func(r *http.Request) { r.TLS = nil; r.Header.Set("X-Forwarded-Proto", "https") },
		func(r *http.Request) { r.Host = "localhost:8444"; r.Header.Set("X-Forwarded-Host", prototypeAddress) },
	} {
		r := request("GET", "/v1/incident", cookie)
		change(r)
		if f.serve(r).Code != 403 {
			t.Fatal("insecure transport/host accepted")
		}
	}
}
func applicationRoutesForMissingAssets(t *testing.T, f *fixture) http.Handler {
	t.Helper()
	// Preserve the fixture wiring while simulating an unavailable build directory.
	// The production route checks the file on each static request.
	path := filepath.Join(f.assets, "index.html")
	if err := os.Rename(path, filepath.Join(f.assets, "unused.html")); err != nil {
		t.Fatal(err)
	}
	return f.routes
}
func TestLocalTLSConfiguration(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	dir := t.TempDir()
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	keyDER, err := x509.MarshalPKCS8PrivateKey(server.TLS.Certificates[0].PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	certPath, keyPath := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	if os.WriteFile(certPath, cert, 0600) != nil || os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0600) != nil {
		t.Fatal("test certificate setup failed")
	}
	cfg := config{port: 8444, env: "development", caFile: certPath, certFile: certPath, keyFile: keyPath}
	tlsConfig, roots, err := localTLS(cfg)
	if err != nil || roots == nil || tlsConfig.MinVersion == 0 || len(tlsConfig.Certificates) != 1 {
		t.Fatal("valid TLS configuration rejected")
	}
	for _, change := range []func(*config){
		func(c *config) { c.port = 4000 }, func(c *config) { c.env = "production" },
		func(c *config) { c.caFile = "" }, func(c *config) { c.keyFile = "" },
	} {
		invalid := cfg
		change(&invalid)
		if _, _, err := localTLS(invalid); err == nil {
			t.Fatal("invalid TLS configuration accepted")
		}
	}
}
