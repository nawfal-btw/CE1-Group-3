package support

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var ErrUnauthorized = errors.New("unauthorized")

type Role string

const (
	RoleDispatcher        Role = "dispatcher"
	RoleResponder         Role = "responder"
	RoleCallTaker         Role = "call_taker"
	RoleSiteAdministrator Role = "site_administrator"
)

type Identity struct {
	SubjectID uuid.UUID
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

func Authorize(role Role, action Action) error {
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

type keycloakClaims struct{ jwt.RegisteredClaims }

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
