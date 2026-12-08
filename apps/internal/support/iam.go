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
