package support

import (
	"context"
	"errors"
	"fmt"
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
	Role      Role
	AgencyID  uuid.UUID
}

type Action string

const (
	ActionCreateIncident          Action = "create_incident"
	ActionEditIncident            Action = "edit_incident"
	ActionEditIncidentDescription Action = "edit_incident_description"
	ActionRequestAssignment       Action = "request_assignment"
	ActionRespondToAssignment     Action = "respond_to_assignment"
	ActionCancelAssignment        Action = "cancel_assignment"
	ActionCompleteAssignment      Action = "complete_assignment"
	ActionReadIncidents           Action = "read_incidents"
)

func Authorize(identity Identity, action Action) error {
	switch action {
	case ActionCreateIncident:
		if identity.Role == RoleCallTaker {
			return nil
		}
	case ActionEditIncident, ActionEditIncidentDescription, ActionRequestAssignment:
		if identity.Role == RoleDispatcher {
			return nil
		}
	case ActionRespondToAssignment, ActionCompleteAssignment:
		if identity.Role == RoleResponder {
			return nil
		}
	case ActionCancelAssignment:
		if identity.Role == RoleDispatcher || identity.Role == RoleResponder {
			return nil
		}
	case ActionReadIncidents:
		if identity.Role == RoleDispatcher || identity.Role == RoleCallTaker || identity.Role == RoleResponder {
			return nil
		}
	}
	return ErrUnauthorized
}

func RequireOwnAgency(identity Identity, agencyID uuid.UUID) error {
	if identity.AgencyID != agencyID {
		return ErrUnauthorized
	}
	return nil
}

type KeycloakConfig struct {
	IssuerURL string
	JWKSURL   string
	Audience  string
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
	RealmAccess struct {
		Roles []string `json:"roles"`
	} `json:"realm_access"`
	AgencyID string `json:"agency_id"`
	jwt.RegisteredClaims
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
	agencyID, err := uuid.Parse(claims.AgencyID)
	if err != nil {
		return Identity{}, errors.New("invalid agency_id claim")
	}
	role, err := recognisedRole(claims.RealmAccess.Roles)
	if err != nil {
		return Identity{}, err
	}
	return Identity{SubjectID: subjectID, Role: role, AgencyID: agencyID}, nil
}

func recognisedRole(roles []string) (Role, error) {
	var recognised []Role
	for _, role := range roles {
		switch Role(role) {
		case RoleDispatcher, RoleResponder, RoleCallTaker, RoleSiteAdministrator:
			recognised = append(recognised, Role(role))
		}
	}
	if len(recognised) != 1 {
		return "", errors.New("access token must contain exactly one recognized role")
	}
	return recognised[0], nil
}

type identityContextKey struct{}

func WithIdentity(ctx context.Context, identity Identity) context.Context {
	return context.WithValue(ctx, identityContextKey{}, identity)
}

func IdentityFromContext(ctx context.Context) (Identity, bool) {
	identity, ok := ctx.Value(identityContextKey{}).(Identity)
	return identity, ok
}
