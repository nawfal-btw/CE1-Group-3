package support

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var ErrUnauthorized = errors.New("unauthorized")

var ErrDeviceUnavailable = errors.New("terminal verification unavailable")

type deviceKey struct{}

// DeviceNode is populated only after trusted ingress and LocalAPI verification.
func DeviceNode(ctx context.Context) string {
	node, _ := ctx.Value(deviceKey{}).(string)
	return node
}

type TerminalVerifier struct {
	client  *http.Client
	proxies []netip.Prefix
	host    string
}

// Empty configuration leaves ordinary native authentication available, while vehicle
// operations fail closed. CIDRs require an enforced private ingress boundary as well.
func NewTerminalVerifier(socket, proxies, host string) (*TerminalVerifier, error) {
	if socket == "" && proxies == "" && host == "" {
		return nil, nil
	}
	if socket == "" || host == "" || strings.ContainsAny(host, "/?#@") || proxies == "" {
		return nil, errors.New("incomplete terminal verification configuration")
	}
	v := &TerminalVerifier{host: host}
	for _, raw := range strings.Split(proxies, ",") {
		p, err := netip.ParsePrefix(strings.TrimSpace(raw))
		if err != nil {
			return nil, errors.New("invalid trusted terminal proxy CIDR")
		}
		v.proxies = append(v.proxies, p)
	}
	v.client = &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return v, nil
}

func (v *TerminalVerifier) Verify(r *http.Request) (context.Context, error) {
	if v == nil {
		return r.Context(), ErrDeviceUnavailable
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	addr, parseErr := netip.ParseAddr(host)
	if err != nil || parseErr != nil || r.Host != v.host {
		return r.Context(), ErrUnauthorized
	}
	trusted := false
	for _, p := range v.proxies {
		trusted = trusted || p.Contains(addr.Unmap())
	}
	proto, forwarded := r.Header.Values("X-Forwarded-Proto"), r.Header.Values("X-Forwarded-For")
	if !trusted || len(proto) != 1 || proto[0] != "https" || len(forwarded) != 1 {
		return r.Context(), ErrUnauthorized
	}
	peer, err := netip.ParseAddr(forwarded[0])
	if err != nil || peer.IsUnspecified() || peer.IsLoopback() {
		return r.Context(), ErrUnauthorized
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet,
		"http://local-tailscaled.sock/localapi/v0/whois?addr="+url.QueryEscape(peer.Unmap().String()), nil)
	if err != nil {
		return r.Context(), ErrDeviceUnavailable
	}
	response, err := v.client.Do(req)
	if err != nil {
		return r.Context(), ErrDeviceUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return r.Context(), ErrDeviceUnavailable
	}
	var result struct{ Node struct{ StableID string } }
	if json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result) != nil || strings.TrimSpace(result.Node.StableID) == "" {
		return r.Context(), ErrDeviceUnavailable
	}
	return context.WithValue(r.Context(), deviceKey{}, result.Node.StableID), nil
}

type Role string

const (
	RoleDispatcher        Role = "dispatcher"
	RoleResponder         Role = "responder"
	RoleCallTaker         Role = "call_taker"
	RoleSiteAdministrator Role = "site_administrator"
)

type Identity struct {
	SubjectID       uuid.UUID
	SessionID       string
	AuthenticatedAt int64
	TokenExpiresAt  time.Time
}

var ErrSessionLocked = errors.New("session_locked")

type Action string

const (
	ActionCreateIncident          Action = "create_incident"
	ActionEditIncident            Action = "edit_incident"
	ActionRequestAssignment       Action = "request_assignment"
	ActionReadIncidents           Action = "read_incidents"
	ActionReadAssignments         Action = "read_assignments"
	ActionReadResourceCatalogue   Action = "read_resource_catalogue"
	ActionReadDispatcherDirectory Action = "read_dispatcher_directory"
	ActionManResource             Action = "man_resource"
)

func Authorize(role Role, action Action) error {
	switch action {
	case ActionCreateIncident:
		if role == RoleCallTaker {
			return nil
		}
	case ActionEditIncident, ActionRequestAssignment:
		if role == RoleDispatcher {
			return nil
		}
	case ActionReadIncidents:
		if role == RoleDispatcher || role == RoleCallTaker || role == RoleResponder {
			return nil
		}
	case ActionReadAssignments:
		if role == RoleDispatcher || role == RoleResponder {
			return nil
		}
	case ActionReadResourceCatalogue:
		if role == RoleDispatcher {
			return nil
		}
	case ActionReadDispatcherDirectory:
		if role == RoleCallTaker {
			return nil
		}
	case ActionManResource:
		if role == RoleResponder {
			return nil
		}
	}
	return ErrUnauthorized
}

func RequireOwnAgency(callerAgencyID, agencyID uuid.UUID) error {
	if callerAgencyID != agencyID {
		return ErrUnauthorized
	}
	return nil
}

type KeycloakConfig struct {
	IssuerURL string
	JWKSURL   string
	Audience  string
}

type OperatorAccount struct {
	Username string
	PIN      string
	Name     string
}

// OperatorProvisioner creates and removes Keycloak accounts on behalf of the controlled
// site-administrator onboarding workflow.
type OperatorProvisioner interface {
	ProvisionOperator(context.Context, OperatorAccount) (uuid.UUID, error)
	DeleteOperator(context.Context, uuid.UUID) error
}

type KeycloakAdminConfig struct {
	IssuerURL    string
	BaseURL      string
	ClientID     string
	ClientSecret string
}

type keycloakOperatorProvisioner struct {
	issuerURL    string
	baseURL      string
	clientID     string
	clientSecret string
	httpClient   *http.Client
}

func NewKeycloakOperatorProvisioner(config KeycloakAdminConfig) (OperatorProvisioner, error) {
	if config.IssuerURL == "" || config.BaseURL == "" || config.ClientID == "" || config.ClientSecret == "" {
		return nil, errors.New("keycloak issuer URL, admin base URL, admin client ID, and admin client secret are required")
	}
	if _, err := realmFromIssuer(config.IssuerURL); err != nil {
		return nil, err
	}
	return &keycloakOperatorProvisioner{issuerURL: strings.TrimRight(config.IssuerURL, "/"), baseURL: strings.TrimRight(config.BaseURL, "/"), clientID: config.ClientID, clientSecret: config.ClientSecret, httpClient: http.DefaultClient}, nil
}

func (p *keycloakOperatorProvisioner) ProvisionOperator(ctx context.Context, account OperatorAccount) (uuid.UUID, error) {
	if account.Username == "" || account.PIN == "" || account.Name == "" {
		return uuid.Nil, errors.New("operator username, PIN, and name are required")
	}
	token, err := p.accessToken(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	payload := struct {
		Username    string `json:"username"`
		Enabled     bool   `json:"enabled"`
		FirstName   string `json:"firstName"`
		Credentials []struct {
			Type      string `json:"type"`
			Value     string `json:"value"`
			Temporary bool   `json:"temporary"`
		} `json:"credentials"`
	}{Username: account.Username, Enabled: true, FirstName: account.Name}
	payload.Credentials = append(payload.Credentials, struct {
		Type      string `json:"type"`
		Value     string `json:"value"`
		Temporary bool   `json:"temporary"`
	}{Type: "password", Value: account.PIN, Temporary: false})
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.adminUsersURL(), strings.NewReader(string(body)))
	if err != nil {
		return uuid.Nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	response, err := p.httpClient.Do(req)
	if err != nil {
		return uuid.Nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		return uuid.Nil, fmt.Errorf("create Keycloak operator: unexpected status %d", response.StatusCode)
	}
	location := response.Header.Get("Location")
	id, err := uuid.Parse(location[strings.LastIndex(location, "/")+1:])
	if err != nil {
		return uuid.Nil, fmt.Errorf("create Keycloak operator: invalid subject ID: %w", err)
	}
	return id, nil
}

func (p *keycloakOperatorProvisioner) DeleteOperator(ctx context.Context, id uuid.UUID) error {
	token, err := p.accessToken(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, p.adminUsersURL()+"/"+id.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	response, err := p.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		return fmt.Errorf("delete Keycloak operator: unexpected status %d", response.StatusCode)
	}
	return nil
}

func (p *keycloakOperatorProvisioner) accessToken(ctx context.Context) (string, error) {
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {p.clientID}, "client_secret": {p.clientSecret}}
	realm, _ := realmFromIssuer(p.issuerURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/realms/"+realm+"/protocol/openid-connect/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := p.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("get Keycloak admin token: unexpected status %d", response.StatusCode)
	}
	var token struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(response.Body).Decode(&token); err != nil || token.AccessToken == "" {
		return "", errors.New("decode Keycloak admin token")
	}
	return token.AccessToken, nil
}

func (p *keycloakOperatorProvisioner) adminUsersURL() string {
	realm, _ := realmFromIssuer(p.issuerURL)
	return p.baseURL + "/admin/realms/" + realm + "/users"
}

func realmFromIssuer(issuer string) (string, error) {
	marker := "/realms/"
	index := strings.LastIndex(strings.TrimRight(issuer, "/"), marker)
	if index == -1 || issuer[index+len(marker):] == "" || strings.Contains(issuer[index+len(marker):], "/") {
		return "", errors.New("keycloak issuer URL must end with /realms/{realm}")
	}
	return issuer[index+len(marker):], nil
}

type Authenticator interface {
	Authenticate(context.Context, string) (Identity, error)
}

type keycloakAuthenticator struct {
	issuer   string
	audience string
	keys     keyfunc.Keyfunc
}

type keycloakClaims struct {
	jwt.RegisteredClaims
	SessionID       string `json:"sid"`
	AuthenticatedAt int64  `json:"auth_time"`
}

func NewKeycloakAuthenticator(ctx context.Context, config KeycloakConfig) (Authenticator, error) {
	if config.IssuerURL == "" || config.JWKSURL == "" || config.Audience == "" {
		return nil, errors.New("keycloak issuer URL, JWKS URL, and audience are required")
	}
	keys, err := keyfunc.NewDefaultCtx(ctx, []string{config.JWKSURL})
	if err != nil {
		return nil, fmt.Errorf("initialize Keycloak JWKS: %w", err)
	}
	return &keycloakAuthenticator{issuer: config.IssuerURL, audience: config.Audience, keys: keys}, nil
}

func (a *keycloakAuthenticator) Authenticate(ctx context.Context, authorization string) (Identity, error) {
	const bearerPrefix = "Bearer "
	if !strings.HasPrefix(authorization, bearerPrefix) {
		return Identity{}, errors.New("missing bearer token")
	}
	claims := &keycloakClaims{}
	parser := jwt.NewParser(
		jwt.WithAudience(a.audience),
		jwt.WithIssuer(a.issuer),
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg(), jwt.SigningMethodRS384.Alg(), jwt.SigningMethodRS512.Alg()}),
	)
	if _, err := parser.ParseWithClaims(strings.TrimPrefix(authorization, bearerPrefix), claims, a.keys.KeyfuncCtx(ctx)); err != nil {
		return Identity{}, fmt.Errorf("validate access token: %w", err)
	}
	subjectID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return Identity{}, errors.New("invalid subject claim")
	}
	if claims.SessionID == "" || claims.AuthenticatedAt <= 0 || claims.ExpiresAt == nil {
		return Identity{}, errors.New("missing session claims")
	}
	return Identity{SubjectID: subjectID, SessionID: claims.SessionID, AuthenticatedAt: claims.AuthenticatedAt, TokenExpiresAt: claims.ExpiresAt.Time}, nil
}

type identityContextKey struct{}

func WithIdentity(ctx context.Context, identity Identity) context.Context {
	return context.WithValue(ctx, identityContextKey{}, identity)
}

func IdentityFromContext(ctx context.Context) Identity {
	identity, _ := ctx.Value(identityContextKey{}).(Identity)
	return identity
}
