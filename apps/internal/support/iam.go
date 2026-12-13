package support

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/oauth2"
)

var ErrUnauthorized = errors.New("unauthorized")

var ErrDeviceUnavailable = errors.New("terminal verification unavailable")
var ErrConsoleConflict = errors.New("vehicle console unavailable")

// DeviceEvidence is populated only after cookie authentication and trusted ingress
// validation. No request header or body can supply a node ID or session hash.
type DeviceEvidence struct {
	NodeID      string
	SessionHash []byte
}
type deviceEvidenceKey struct{}

func WithDeviceEvidence(ctx context.Context, evidence DeviceEvidence) context.Context {
	return context.WithValue(ctx, deviceEvidenceKey{}, evidence)
}
func DeviceEvidenceFromContext(ctx context.Context) DeviceEvidence {
	evidence, _ := ctx.Value(deviceEvidenceKey{}).(DeviceEvidence)
	return evidence
}

// ConsoleOperation describes the existing business mutation's lock scope.
type ConsoleOperation struct {
	Identity                                         Identity
	ResourceID, AssignmentID, IncidentID, CrewUserID uuid.UUID
	Mode                                             string // claim, release, mutate, or dispatch
}
type consoleOperationKey struct{}

func WithConsoleOperation(ctx context.Context, operation ConsoleOperation) context.Context {
	return context.WithValue(ctx, consoleOperationKey{}, operation)
}
func ConsoleOperationFromContext(ctx context.Context) (ConsoleOperation, bool) {
	operation, ok := ctx.Value(consoleOperationKey{}).(ConsoleOperation)
	return operation, ok
}

// TerminalResolver uses the independent daemon's Unix LocalAPI. Its unprivileged
// socket permissions, not a read-only mount, restrict daemon management access.
type TerminalResolver struct{ client *http.Client }

func NewTerminalResolver(socket string) *TerminalResolver {
	return &TerminalResolver{client: &http.Client{Timeout: 3 * time.Second,
		Transport: TraceHTTP(&http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		}}, "tailscale"), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (r *TerminalResolver) Resolve(ctx context.Context, peer string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://local-tailscaled.sock/localapi/v0/whois?addr="+url.QueryEscape(peer), nil)
	if err != nil {
		return "", ErrDeviceUnavailable
	}
	response, err := r.client.Do(req)
	if err != nil {
		return "", ErrDeviceUnavailable
	}
	defer response.Body.Close()
	var who struct{ Node struct{ StableID string } }
	if response.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&who) != nil || strings.TrimSpace(who.Node.StableID) == "" {
		return "", ErrDeviceUnavailable
	}
	return who.Node.StableID, nil
}

type Role string

const (
	RoleDispatcher        Role = "dispatcher"
	RoleResponder         Role = "responder"
	RoleCallTaker         Role = "call_taker"
	RoleSiteAdministrator Role = "site_administrator"
)

type Identity struct {
	SubjectID uuid.UUID
	Role      Role
	AgencyID  uuid.UUID
	Browser   bool `gorm:"-"` // Set only by verified server-side browser-session authentication.
}

type Action string

const (
	ActionCreateIncident          Action = "create_incident"
	ActionEditIncident            Action = "edit_incident"
	ActionEditIncidentDescription Action = "edit_incident_description"
	ActionResolveIncident         Action = "resolve_incident"
	ActionCancelIncident          Action = "cancel_incident"
	ActionCloseIncident           Action = "close_incident"
	ActionRequestAssignment       Action = "request_assignment"
	ActionRespondToAssignment     Action = "respond_to_assignment"
	ActionCancelAssignment        Action = "cancel_assignment"
	ActionCompleteAssignment      Action = "complete_assignment"
	ActionReadIncidents           Action = "read_incidents"
	ActionReadAssignments         Action = "read_assignments"
	ActionReadResources           Action = "read_resources"
	ActionReadAgencies            Action = "read_agencies"
	ActionReadOperators           Action = "read_operators"
	ActionManageAssignmentCrew    Action = "manage_assignment_crew"
	ActionManResource             Action = "man_resource"
)

func Authorize(identity Identity, action Action) error {
	role := identity.Role
	// Vehicle authority is checked against locked PostgreSQL state in the same
	// transaction as the mutation, in addition to this functional-role check.
	switch action {
	case ActionCreateIncident:
		if role == RoleCallTaker {
			return nil
		}
	case ActionEditIncident, ActionEditIncidentDescription, ActionResolveIncident, ActionCancelIncident, ActionCloseIncident, ActionRequestAssignment:
		if role == RoleDispatcher {
			return nil
		}
	case ActionRespondToAssignment, ActionCompleteAssignment:
		if role == RoleResponder {
			return nil
		}
	case ActionCancelAssignment:
		if role == RoleDispatcher || role == RoleResponder {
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
	case ActionReadResources:
		if role == RoleDispatcher {
			return nil
		}
	case ActionReadAgencies:
		if role == RoleDispatcher || role == RoleCallTaker {
			return nil
		}
	case ActionReadOperators:
		if role == RoleDispatcher || role == RoleCallTaker {
			return nil
		}
	case ActionManageAssignmentCrew:
		if role == RoleResponder {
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
	ClientID  string
}

type OperatorAccount struct {
	Username  string
	PIN       string
	Name      string
	Email     string
	FirstName string
	LastName  string
}

// OperatorProvisioner creates and removes Keycloak accounts on behalf of the controlled
// site-administrator onboarding workflow.
type OperatorProvisioner interface {
	ProvisionOperator(context.Context, OperatorAccount) (uuid.UUID, error)
	DeleteOperator(context.Context, uuid.UUID) error
	EmployeeCredentials(context.Context, uuid.UUID) (EmployeeCredentials, error)
	ManageCredentials(context.Context, uuid.UUID, string, string) error
}

type Passkey struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	CreatedAt int64  `json:"createdAt"`
}
type EmployeeCredentials struct {
	Passkeys            []Passkey `json:"passkeys"`
	RegistrationPending bool      `json:"registrationPending"`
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
	issuer, issuerErr := browserHTTPSURL(config.IssuerURL)
	base, baseErr := browserHTTPSURL(config.BaseURL)
	if issuerErr != nil || baseErr != nil || issuer.Host != base.Host {
		return nil, errors.New("invalid HTTPS administrative origin")
	}
	client := &http.Client{Timeout: 10 * time.Second, Transport: TraceHTTP(nil, "keycloak"), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &keycloakOperatorProvisioner{issuerURL: strings.TrimRight(config.IssuerURL, "/"), baseURL: strings.TrimRight(config.BaseURL, "/"), clientID: config.ClientID, clientSecret: config.ClientSecret, httpClient: client}, nil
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
		Username        string   `json:"username"`
		Enabled         bool     `json:"enabled"`
		FirstName       string   `json:"firstName"`
		LastName        string   `json:"lastName"`
		Email           string   `json:"email"`
		RequiredActions []string `json:"requiredActions"`
		Credentials     []struct {
			Type      string `json:"type"`
			Value     string `json:"value"`
			Temporary bool   `json:"temporary"`
		} `json:"credentials"`
	}{Username: account.Username, Enabled: true, FirstName: account.FirstName, LastName: account.LastName, Email: account.Email}
	payload.RequiredActions = []string{"webauthn-register-passwordless"}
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

// Admin responses are decoded only into metadata; credential secret/public-key
// representations never enter application responses or logs.
func (p *keycloakOperatorProvisioner) userRequest(ctx context.Context, id uuid.UUID, method, path string, body any, result any) error {
	token, err := p.accessToken(ctx)
	if err != nil {
		return ErrOIDCUnavailable
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return ErrOIDCUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, method, p.adminUsersURL()+"/"+id.String()+path, strings.NewReader(string(encoded)))
	if err != nil {
		return ErrOIDCUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	response, err := p.httpClient.Do(req)
	if err != nil {
		return ErrOIDCUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusNoContent {
		return ErrOIDCUnavailable
	}
	if result != nil && json.NewDecoder(response.Body).Decode(result) != nil {
		return ErrOIDCUnavailable
	}
	return nil
}
func (p *keycloakOperatorProvisioner) EmployeeCredentials(ctx context.Context, id uuid.UUID) (EmployeeCredentials, error) {
	var rows []struct {
		ID, Type, UserLabel string
		CreatedDate         int64
	}
	result := EmployeeCredentials{Passkeys: []Passkey{}}
	if err := p.userRequest(ctx, id, "GET", "/credentials", nil, &rows); err != nil {
		return result, err
	}
	for _, row := range rows {
		if row.Type == "webauthn-passwordless" {
			result.Passkeys = append(result.Passkeys, Passkey{row.ID, row.UserLabel, row.CreatedDate})
		}
	}
	var user struct{ RequiredActions []string }
	if err := p.userRequest(ctx, id, "GET", "", nil, &user); err != nil {
		return result, err
	}
	result.RegistrationPending = slices.Contains(user.RequiredActions, "webauthn-register-passwordless")
	return result, nil
}
func (p *keycloakOperatorProvisioner) ManageCredentials(ctx context.Context, id uuid.UUID, action, value string) error {
	if action == "authorize" || action == "cancel" || action == "recover" {
		var user struct{ RequiredActions []string }
		if err := p.userRequest(ctx, id, "GET", "", nil, &user); err != nil {
			return err
		}
		user.RequiredActions = slices.DeleteFunc(user.RequiredActions, func(a string) bool { return a == "webauthn-register-passwordless" })
		if action != "cancel" {
			user.RequiredActions = append(user.RequiredActions, "webauthn-register-passwordless")
		}
		if err := p.userRequest(ctx, id, "PUT", "", map[string]any{"requiredActions": user.RequiredActions}, nil); err != nil {
			return err
		}
	}
	if action == "recover" || action == "revoke" {
		credentials, err := p.EmployeeCredentials(ctx, id)
		if err != nil {
			return err
		}
		for _, key := range credentials.Passkeys {
			if action == "recover" || key.ID == value {
				if err = p.userRequest(ctx, id, "DELETE", "/credentials/"+url.PathEscape(key.ID), nil, nil); err != nil {
					return err
				}
			}
		}
	}
	if action == "reset" {
		if err := p.userRequest(ctx, id, "PUT", "/reset-password", map[string]any{"type": "password", "value": value, "temporary": false}, nil); err != nil {
			return err
		}
	}
	if action == "archive" || action == "restore" {
		if err := p.userRequest(ctx, id, "PUT", "", map[string]bool{"enabled": action == "restore"}, nil); err != nil {
			return err
		}
	}
	if action != "authorize" {
		return p.userRequest(ctx, id, "POST", "/logout", nil, nil)
	}
	return nil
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

type KeycloakAuthenticator struct {
	issuer   string
	audience string
	clientID string
	keys     keyfunc.Keyfunc
	jwksURL  string
}

type keycloakClaims struct {
	jwt.RegisteredClaims
	Type            string `json:"typ"`
	AuthorizedParty string `json:"azp"`
}

func NewKeycloakAuthenticator(ctx context.Context, config KeycloakConfig) (*KeycloakAuthenticator, error) {
	if config.IssuerURL == "" || config.JWKSURL == "" || config.Audience == "" || config.ClientID == "" {
		return nil, errors.New("keycloak issuer URL, JWKS URL, audience, and client ID are required")
	}
	keys, err := keyfunc.NewDefaultCtx(ctx, []string{config.JWKSURL})
	if err != nil {
		return nil, fmt.Errorf("initialize Keycloak JWKS: %w", err)
	}
	return &KeycloakAuthenticator{issuer: config.IssuerURL, audience: config.Audience, clientID: config.ClientID, keys: keys, jwksURL: config.JWKSURL}, nil
}

func (a *KeycloakAuthenticator) Authenticate(ctx context.Context, authorization string) (Identity, error) {
	const bearerPrefix = "Bearer "
	if !strings.HasPrefix(authorization, bearerPrefix) {
		return Identity{}, ErrUnauthorized
	}
	claims := &keycloakClaims{}
	if a.verify(ctx, strings.TrimPrefix(authorization, bearerPrefix), a.audience,
		[]string{jwt.SigningMethodRS256.Alg(), jwt.SigningMethodRS384.Alg(), jwt.SigningMethodRS512.Alg()}, claims) != nil {
		return Identity{}, ErrUnauthorized
	}
	// Keycloak's signed payload typ distinguishes access tokens from ID tokens;
	// the JWT header typ describes the serialization and is not sufficient.
	if claims.Type != "Bearer" || claims.AuthorizedParty != a.clientID {
		return Identity{}, ErrUnauthorized
	}
	subjectID, err := uuid.Parse(claims.Subject)
	if err != nil || subjectID == uuid.Nil {
		return Identity{}, ErrUnauthorized
	}
	return Identity{SubjectID: subjectID}, nil
}

type identityContextKey struct{}

func WithIdentity(ctx context.Context, identity Identity) context.Context {
	return context.WithValue(ctx, identityContextKey{}, identity)
}

func IdentityFromContext(ctx context.Context) (Identity, bool) {
	identity, ok := ctx.Value(identityContextKey{}).(Identity)
	return identity, ok
}

// verify is shared by the bearer and code-flow profiles; each supplies its own
// audience and algorithm allowlist, with the same issuer-bound JWKS cache.
func (a *KeycloakAuthenticator) verify(ctx context.Context, raw, audience string, algorithms []string, claims jwt.Claims) error {
	parser := jwt.NewParser(jwt.WithAudience(audience), jwt.WithIssuer(a.issuer),
		jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithValidMethods(algorithms))
	_, err := parser.ParseWithClaims(raw, claims, a.keys.KeyfuncCtx(ctx))
	return err
}

var ErrOIDCUnavailable = errors.New("identity provider unavailable")

type BrowserOIDCConfig struct {
	ClientID, ClientSecret, RedirectURL string
	HTTPClient                          *http.Client // Optional standard client, principally for trusted-CA tests.
}

type BrowserOIDC struct {
	authenticator *KeycloakAuthenticator
	oauth         oauth2.Config
	client        *http.Client
	logoutURL     string
	parURL        string
}

func NewBrowserOIDC(ctx context.Context, authenticator *KeycloakAuthenticator, config BrowserOIDCConfig) (*BrowserOIDC, error) {
	if authenticator == nil || config.ClientID == "" || config.ClientID == authenticator.clientID || config.ClientSecret == "" {
		return nil, errors.New("invalid browser OIDC configuration")
	}
	issuer, err := browserHTTPSURL(authenticator.issuer)
	if err != nil {
		return nil, err
	}
	jwks, err := browserHTTPSURL(authenticator.jwksURL)
	if err != nil || jwks.Host != issuer.Host {
		return nil, errors.New("invalid browser signing-key origin")
	}
	callback, err := browserHTTPSURL(config.RedirectURL)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 10 * time.Second}
	if config.HTTPClient != nil {
		copy := *config.HTTPClient
		client = &copy
		client.Timeout = 10 * time.Second
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	client.Transport = TraceHTTP(client.Transport, "keycloak")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, authenticator.issuer+"/.well-known/openid-configuration", nil)
	if err != nil {
		return nil, errors.New("invalid discovery URL")
	}
	response, err := client.Do(req)
	if err != nil {
		return nil, ErrOIDCUnavailable
	}
	defer response.Body.Close()
	var metadata struct {
		Issuer        string `json:"issuer"`
		JWKS          string `json:"jwks_uri"`
		Authorization string `json:"authorization_endpoint"`
		Token         string `json:"token_endpoint"`
		EndSession    string `json:"end_session_endpoint"`
		PAR           string `json:"pushed_authorization_request_endpoint"`
	}
	if response.StatusCode != http.StatusOK || json.NewDecoder(response.Body).Decode(&metadata) != nil || metadata.Issuer != authenticator.issuer || metadata.JWKS != authenticator.jwksURL {
		return nil, errors.New("invalid OIDC discovery metadata")
	}
	for _, raw := range []string{metadata.Authorization, metadata.Token, metadata.EndSession, metadata.PAR} {
		endpoint, err := browserHTTPSURL(raw)
		if err != nil || endpoint.Host != issuer.Host {
			return nil, errors.New("invalid OIDC endpoint origin")
		}
	}
	// The application-root return URI is fixed by configuration and registered in
	// Keycloak. No ID-token hint or caller-supplied redirect enters browser URLs.
	logout := metadata.EndSession + "?" + url.Values{
		"client_id":                {config.ClientID},
		"post_logout_redirect_uri": {callback.Scheme + "://" + callback.Host + "/"},
	}.Encode()
	return &BrowserOIDC{authenticator: authenticator, client: client, logoutURL: logout, parURL: metadata.PAR, oauth: oauth2.Config{ClientID: config.ClientID, ClientSecret: config.ClientSecret,
		RedirectURL: config.RedirectURL, Scopes: []string{"openid"}, Endpoint: oauth2.Endpoint{AuthURL: metadata.Authorization, TokenURL: metadata.Token, AuthStyle: oauth2.AuthStyleInHeader}}}, nil
}

func browserHTTPSURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return nil, errors.New("invalid HTTPS authentication URL")
	}
	return u, nil
}

func (b *BrowserOIDC) AuthorizationURL(ctx context.Context, state, nonce, verifier string) (string, error) {
	location, _ := url.Parse(b.oauth.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier), oauth2.SetAuthURLParam("nonce", nonce), oauth2.SetAuthURLParam("prompt", "login"), oauth2.SetAuthURLParam("response_mode", "query")))
	params := location.Query()
	params.Set("kc_action", "") // Omission permits browser-added AIA in Keycloak26.3.3.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.parURL, strings.NewReader(params.Encode()))
	if err != nil {
		return "", ErrOIDCUnavailable
	}
	req.SetBasicAuth(b.oauth.ClientID, b.oauth.ClientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := b.client.Do(req)
	if err != nil {
		return "", ErrOIDCUnavailable
	}
	defer response.Body.Close()
	var pushed struct {
		URI       string `json:"request_uri"`
		ExpiresIn int    `json:"expires_in"`
	}
	if response.StatusCode != http.StatusCreated || json.NewDecoder(response.Body).Decode(&pushed) != nil || !strings.HasPrefix(pushed.URI, "urn:ietf:params:oauth:request_uri:") || pushed.ExpiresIn <= 0 {
		return "", ErrOIDCUnavailable
	}
	return b.oauth.Endpoint.AuthURL + "?" + url.Values{"client_id": {b.oauth.ClientID}, "request_uri": {pushed.URI}}.Encode(), nil
}

func (b *BrowserOIDC) LogoutURL() string { return b.logoutURL }

// BrowserCredentials contains only recoverable refresh material and original
// validation metadata. The application encrypts it before persistence.
type BrowserCredentials struct {
	RefreshToken    string           `json:"refreshToken"`
	NonceHash       []byte           `json:"nonceHash"`
	Audience        []string         `json:"audience"`
	AuthorizedParty string           `json:"authorizedParty"`
	AuthTime        *jwt.NumericDate `json:"authTime,omitempty"`
}

type BrowserTokens struct {
	Identity    Identity
	ExpiresAt   time.Time
	Credentials BrowserCredentials
}

func (b *BrowserOIDC) Exchange(ctx context.Context, code, verifier string, nonce []byte) (BrowserTokens, error) {
	tokens, err := b.oauth.Exchange(context.WithValue(ctx, oauth2.HTTPClient, b.client), code, oauth2.VerifierOption(verifier))
	if err != nil {
		return BrowserTokens{}, browserExchangeError(err)
	}
	id, _ := tokens.Extra("id_token").(string)
	if id == "" || tokens.RefreshToken == "" || !strings.EqualFold(tokens.TokenType, "Bearer") {
		return BrowserTokens{}, ErrUnauthorized
	}
	result, err := b.validateTokens(ctx, id, tokens.AccessToken, BrowserCredentials{NonceHash: nonce}, uuid.Nil)
	if err != nil {
		return BrowserTokens{}, err
	}
	result.Credentials.RefreshToken = tokens.RefreshToken
	return result, nil
}

func (b *BrowserOIDC) Refresh(ctx context.Context, credentials BrowserCredentials, subject uuid.UUID) (BrowserTokens, error) {
	if credentials.RefreshToken == "" || subject == uuid.Nil {
		return BrowserTokens{}, ErrUnauthorized
	}
	// This TokenSource performs one explicit exchange. PostgreSQL, not its local
	// mutex, synchronizes calls across API instances. Do not retain it in memory.
	tokens, err := b.oauth.TokenSource(context.WithValue(ctx, oauth2.HTTPClient, b.client), &oauth2.Token{RefreshToken: credentials.RefreshToken}).Token()
	if err != nil {
		return BrowserTokens{}, browserExchangeError(err)
	}
	if !strings.EqualFold(tokens.TokenType, "Bearer") {
		return BrowserTokens{}, ErrUnauthorized
	}
	id, _ := tokens.Extra("id_token").(string)
	result, err := b.validateTokens(ctx, id, tokens.AccessToken, credentials, subject)
	if err != nil {
		return BrowserTokens{}, err
	}
	result.Credentials.RefreshToken = tokens.RefreshToken
	return result, nil
}

func browserExchangeError(err error) error {
	var response *oauth2.RetrieveError
	if errors.As(err, &response) && response.Response != nil && response.Response.StatusCode == http.StatusBadRequest && response.ErrorCode == "invalid_grant" {
		return ErrUnauthorized
	}
	// invalid_client/configuration and transport/server failures are not evidence
	// that this user's refresh credential was revoked. Never expose response bodies.
	return ErrOIDCUnavailable
}

type browserClaims struct {
	keycloakClaims
	Nonce           string           `json:"nonce"`
	AccessTokenHash string           `json:"at_hash"`
	AuthTime        *jwt.NumericDate `json:"auth_time"`
}

// ValidateTokens preserves the initial code-flow profile for focused callers/tests.
func (b *BrowserOIDC) ValidateTokens(ctx context.Context, rawID, rawAccess string, nonce []byte) (Identity, time.Time, error) {
	result, err := b.validateTokens(ctx, rawID, rawAccess, BrowserCredentials{NonceHash: nonce}, uuid.Nil)
	return result.Identity, result.ExpiresAt, err
}

func (b *BrowserOIDC) validateTokens(ctx context.Context, rawID, rawAccess string, credentials BrowserCredentials, expectedSubject uuid.UUID) (BrowserTokens, error) {
	if len(credentials.NonceHash) != sha256.Size {
		return BrowserTokens{}, ErrUnauthorized
	}
	refresh := expectedSubject != uuid.Nil
	access := &browserClaims{}
	if b.authenticator.verify(ctx, rawAccess, b.authenticator.audience, []string{"RS256"}, access) != nil || access.Type != "Bearer" || access.AuthorizedParty != b.oauth.ClientID {
		return BrowserTokens{}, ErrUnauthorized
	}
	subject, err := uuid.Parse(access.Subject)
	if err != nil || subject == uuid.Nil || refresh && subject != expectedSubject {
		return BrowserTokens{}, ErrUnauthorized
	}
	expiry := access.ExpiresAt.Time
	claims := []*browserClaims{access}
	if rawID != "" {
		id := &browserClaims{}
		if b.authenticator.verify(ctx, rawID, b.oauth.ClientID, []string{"RS256"}, id) != nil || id.Type != "ID" || id.Subject != access.Subject ||
			id.AuthorizedParty != "" && id.AuthorizedParty != b.oauth.ClientID || len(id.Audience) > 1 && id.AuthorizedParty != b.oauth.ClientID {
			return BrowserTokens{}, ErrUnauthorized
		}
		claims = append(claims, id)
		if !refresh && id.Nonce == "" {
			return BrowserTokens{}, ErrUnauthorized
		}
		if id.Nonce != "" {
			actual := sha256.Sum256([]byte(id.Nonce))
			if subtle.ConstantTimeCompare(actual[:], credentials.NonceHash) != 1 {
				return BrowserTokens{}, ErrUnauthorized
			}
		}
		slices.Sort(id.Audience)
		if refresh {
			if !slices.Equal([]string(id.Audience), credentials.Audience) || id.AuthorizedParty != credentials.AuthorizedParty ||
				id.AuthTime != nil && credentials.AuthTime != nil && !id.AuthTime.Equal(credentials.AuthTime.Time) {
				return BrowserTokens{}, ErrUnauthorized
			}
		} else {
			credentials.Audience = append([]string(nil), id.Audience...)
			credentials.AuthorizedParty = id.AuthorizedParty
			credentials.AuthTime = id.AuthTime
		}
		if id.AuthTime != nil && (id.IssuedAt == nil || id.AuthTime.After(id.IssuedAt.Time)) {
			return BrowserTokens{}, ErrUnauthorized
		}
		if id.AccessTokenHash != "" {
			digest := sha256.Sum256([]byte(rawAccess))
			expected := base64.RawURLEncoding.EncodeToString(digest[:len(digest)/2])
			if subtle.ConstantTimeCompare([]byte(id.AccessTokenHash), []byte(expected)) != 1 {
				return BrowserTokens{}, ErrUnauthorized
			}
		}
		if id.ExpiresAt.Before(expiry) {
			expiry = id.ExpiresAt.Time
		}
	} else if !refresh {
		return BrowserTokens{}, ErrUnauthorized
	}
	for _, c := range claims {
		if c.IssuedAt == nil || c.ExpiresAt == nil || c.IssuedAt.After(c.ExpiresAt.Time) || c.NotBefore != nil && c.NotBefore.After(c.ExpiresAt.Time) {
			return BrowserTokens{}, ErrUnauthorized
		}
	}
	return BrowserTokens{Identity: Identity{SubjectID: subject}, ExpiresAt: expiry, Credentials: credentials}, nil
}
