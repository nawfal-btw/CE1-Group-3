package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/oauth2"
)

type CreateResourceCommand struct {
	TailscaleNodeID            *string
	DisplayName, CanonicalType string
	IsOperational              bool
	Attributes                 json.RawMessage
}
type PatchResourceCommand struct {
	TailscaleNodeID Option[string]
	ID              uuid.UUID
	DisplayName     Option[string]
	CanonicalType   Option[string]
	IsOperational   Option[bool]
	Attributes      Option[json.RawMessage]
}
type SetResourceOperationalStatusCommand struct {
	ID            uuid.UUID
	IsOperational bool
}
type ListSiteResourcesCommand struct {
	IncludeArchived bool
	Limit           int
	Cursor          *string
}

type CreateOperatorCommand struct{ Username, Role, Email, FirstName, LastName string }

// A lost PostgreSQL COMMIT acknowledgement must not trigger destructive identity compensation.
var ErrProvisioningUncertain = errors.New("employee provisioning outcome uncertain")

type ProvisionedOperator struct {
	OperatorResult
	Username, InitialPassword string
}

type BrowserSecurityRepository interface {
	WithUserSecurityLock(context.Context, uuid.UUID, func() error) error
	BlockBrowserLogin(context.Context, uuid.UUID, uuid.UUID, bool) (time.Time, error)
	FinishBrowserRevocation(context.Context, uuid.UUID, uuid.UUID, bool, time.Time) error
}
type PatchOperatorCommand struct {
	ID   uuid.UUID
	Name Option[string]
}
type ListSiteOperatorsCommand struct {
	IncludeArchived bool
	Limit           int
	Cursor          *string
}
type PatchAgencyCommand struct {
	Name        Option[string]
	Description Option[string]
	AgencyType  Option[string]
}

type SiteRepository interface {
	GetAgency(context.Context, uuid.UUID) (*domain.Agency, error)
	PatchAgency(context.Context, *domain.PatchAgencyDom) (*domain.Agency, error)
	ListResources(context.Context, domain.SiteResourceFilter) ([]*domain.Resource, *domain.ResourceCursor, error)
	GetResource(context.Context, domain.ResourceID, uuid.UUID, bool) (*domain.Resource, error)
	CreateResource(context.Context, *domain.CreateResourceDom) (*domain.Resource, error)
	PatchResource(context.Context, *domain.PatchResourceDom) (*domain.Resource, error)
	ArchiveResource(context.Context, domain.ResourceID, uuid.UUID) (*domain.Resource, error)
	RestoreResource(context.Context, domain.ResourceID, uuid.UUID) (*domain.Resource, error)
	ListOperators(context.Context, domain.SiteOperatorFilter) ([]*domain.Operator, *domain.OperatorCursor, error)
	GetOperator(context.Context, uuid.UUID, uuid.UUID, bool) (*domain.Operator, error)
	CreateOperator(context.Context, *domain.CreateOperatorDom) (*domain.Operator, error)
	PatchOperator(context.Context, *domain.PatchOperatorDom) (*domain.Operator, error)
	ArchiveOperator(context.Context, uuid.UUID, uuid.UUID) (*domain.Operator, error)
	RestoreOperator(context.Context, uuid.UUID, uuid.UUID) (*domain.Operator, error)
}

type SiteService struct {
	siteRepository SiteRepository
	provisioner    support.OperatorProvisioner
	security       BrowserSecurityRepository
	logger         *slog.Logger
	tracer         trace.Tracer
}

func NewSiteService(repository SiteRepository, provisioner support.OperatorProvisioner, security BrowserSecurityRepository, logger *slog.Logger, tracer trace.Tracer) *SiteService {
	return &SiteService{siteRepository: repository, provisioner: provisioner, security: security, logger: logger.With("layer", "application"), tracer: tracer}
}

func (s SiteService) GetAgencyProfile(ctx context.Context, identity support.Identity) (*AgencyResult, error) {
	user, err := s.siteAdmin(identity)
	if err != nil {
		return nil, err
	}
	agency, err := s.siteRepository.GetAgency(ctx, user.AgencyID)
	if err != nil {
		return nil, err
	}
	result := fromDomainAgency(agency)
	return &result, nil
}

func (s SiteService) PatchAgencyProfile(ctx context.Context, identity support.Identity, command PatchAgencyCommand) (*AgencyResult, error) {
	user, err := s.siteAdmin(identity)
	if err != nil {
		return nil, err
	}
	agency, err := s.siteRepository.GetAgency(ctx, user.AgencyID)
	if err != nil {
		return nil, err
	}
	updated, err := domain.PatchAgency(&domain.PatchAgencyDom{ID: agency.ID, Name: toDomainOption(command.Name, func(value string) string { return value }), Description: toDomainOption(command.Description, func(value string) string { return value }), AgencyType: toDomainOption(command.AgencyType, func(value string) string { return value })}, agency)
	if err != nil {
		return nil, err
	}
	agency, err = s.siteRepository.PatchAgency(ctx, &domain.PatchAgencyDom{ID: updated.ID, Name: domain.Option[string]{Value: &updated.Name, Set: true}, Description: domain.Option[string]{Value: updated.Description, Set: true}, AgencyType: domain.Option[string]{Value: &updated.AgencyType, Set: true}})
	if err != nil {
		return nil, err
	}
	result := fromDomainAgency(agency)
	return &result, nil
}

func (s SiteService) ListResources(ctx context.Context, identity support.Identity, command ListSiteResourcesCommand) (*ListResourcesResult, error) {
	user, err := s.siteAdmin(identity)
	if err != nil {
		return nil, err
	}
	if command.Limit < 1 || command.Limit > 100 {
		return nil, fmt.Errorf("%w: limit must be between 1 and 100", ErrInvalidEntry)
	}
	filter := domain.SiteResourceFilter{AgencyID: user.AgencyID, IncludeArchived: command.IncludeArchived, Limit: command.Limit}
	if command.Cursor != nil {
		cursor, err := decodeResourceCursor(*command.Cursor)
		if err != nil {
			return nil, err
		}
		filter.Cursor = &cursor
	}
	resources, next, err := s.siteRepository.ListResources(ctx, filter)
	if err != nil {
		return nil, err
	}
	result := &ListResourcesResult{Resources: make([]ResourceResult, len(resources))}
	for i, resource := range resources {
		result.Resources[i] = *fromDomainResource(resource)
	}
	if next != nil {
		value, err := encodeResourceCursor(*next)
		if err != nil {
			return nil, err
		}
		result.NextCursor = &value
	}
	return result, nil
}

func (s SiteService) GetResource(ctx context.Context, identity support.Identity, id uuid.UUID) (*ResourceResult, error) {
	user, err := s.siteAdmin(identity)
	if err != nil {
		return nil, err
	}
	resource, err := s.siteRepository.GetResource(ctx, domain.ResourceID(id), user.AgencyID, true)
	if err != nil {
		return nil, err
	}
	return fromDomainResource(resource), nil
}
func (s SiteService) CreateResource(ctx context.Context, identity support.Identity, command CreateResourceCommand) (*ResourceResult, error) {
	user, err := s.siteAdmin(identity)
	if err != nil {
		return nil, err
	}
	ctx = support.WithIdentity(ctx, user)
	resource, err := s.siteRepository.CreateResource(ctx, &domain.CreateResourceDom{ID: domain.ResourceID(uuid.New()), AgencyID: user.AgencyID, DisplayName: command.DisplayName, CanonicalType: command.CanonicalType, IsOperational: command.IsOperational, Attributes: command.Attributes, TailscaleNodeID: command.TailscaleNodeID})
	if err != nil {
		return nil, err
	}
	return fromDomainResource(resource), nil
}
func (s SiteService) PatchResource(ctx context.Context, identity support.Identity, command PatchResourceCommand) (*ResourceResult, error) {
	user, err := s.siteAdmin(identity)
	if err != nil {
		return nil, err
	}
	ctx = support.WithIdentity(ctx, user)
	current, err := s.siteRepository.GetResource(ctx, domain.ResourceID(command.ID), user.AgencyID, true)
	if err != nil {
		return nil, err
	}
	patch := &domain.PatchResourceDom{ID: domain.ResourceID(command.ID), DisplayName: toDomainOption(command.DisplayName, func(v string) string { return v }), CanonicalType: toDomainOption(command.CanonicalType, func(v string) string { return v }), IsOperational: toDomainOption(command.IsOperational, func(v bool) bool { return v }), Attributes: toDomainOption(command.Attributes, func(v json.RawMessage) json.RawMessage { return v }), TailscaleNodeID: toDomainOption(command.TailscaleNodeID, func(v string) string { return v })}
	if _, err = domain.PatchResource(patch, current); err != nil {
		return nil, err
	}
	resource, err := s.siteRepository.PatchResource(ctx, patch)
	if err != nil {
		return nil, err
	}
	return fromDomainResource(resource), nil
}
func (s SiteService) SetResourceOperationalStatus(ctx context.Context, identity support.Identity, command SetResourceOperationalStatusCommand) (*ResourceResult, error) {
	return s.PatchResource(ctx, identity, PatchResourceCommand{ID: command.ID, IsOperational: Option[bool]{Value: &command.IsOperational, Set: true}})
}
func (s SiteService) ArchiveResource(ctx context.Context, identity support.Identity, id uuid.UUID) (*ResourceResult, error) {
	user, err := s.siteAdmin(identity)
	if err != nil {
		return nil, err
	}
	resource, err := s.siteRepository.ArchiveResource(support.WithIdentity(ctx, user), domain.ResourceID(id), user.AgencyID)
	if err != nil {
		return nil, err
	}
	return fromDomainResource(resource), nil
}
func (s SiteService) RestoreResource(ctx context.Context, identity support.Identity, id uuid.UUID) (*ResourceResult, error) {
	user, err := s.siteAdmin(identity)
	if err != nil {
		return nil, err
	}
	resource, err := s.siteRepository.RestoreResource(support.WithIdentity(ctx, user), domain.ResourceID(id), user.AgencyID)
	if err != nil {
		return nil, err
	}
	return fromDomainResource(resource), nil
}

func (s SiteService) ListOperators(ctx context.Context, identity support.Identity, command ListSiteOperatorsCommand) (*ListOperatorsResult, error) {
	user, err := s.siteAdmin(identity)
	if err != nil {
		return nil, err
	}
	if command.Limit < 1 || command.Limit > 100 {
		return nil, fmt.Errorf("%w: limit must be between 1 and 100", ErrInvalidEntry)
	}
	filter := domain.SiteOperatorFilter{AgencyID: user.AgencyID, IncludeArchived: command.IncludeArchived, Limit: command.Limit}
	if command.Cursor != nil {
		cursor, err := decodeOperatorCursor(*command.Cursor)
		if err != nil {
			return nil, err
		}
		filter.Cursor = &cursor
	}
	operators, next, err := s.siteRepository.ListOperators(ctx, filter)
	if err != nil {
		return nil, err
	}
	result := &ListOperatorsResult{Operators: make([]OperatorResult, len(operators))}
	for i, operator := range operators {
		result.Operators[i] = fromDomainOperator(operator)
	}
	if next != nil {
		value, err := encodeOperatorCursor(*next)
		if err != nil {
			return nil, err
		}
		result.NextCursor = &value
	}
	return result, nil
}
func (s SiteService) GetOperator(ctx context.Context, identity support.Identity, id uuid.UUID) (*OperatorResult, error) {
	user, err := s.siteAdmin(identity)
	if err != nil {
		return nil, err
	}
	operator, err := s.siteRepository.GetOperator(ctx, id, user.AgencyID, true)
	if err != nil {
		return nil, err
	}
	result := fromDomainOperator(operator)
	return &result, nil
}
func (s SiteService) CreateOperator(ctx context.Context, identity support.Identity, command CreateOperatorCommand) (*ProvisionedOperator, error) {
	user, err := s.siteAdmin(identity)
	if err != nil {
		return nil, err
	}
	if command.Role != "dispatcher" && command.Role != "responder" {
		return nil, fmt.Errorf("%w: employee role must be dispatcher or responder", domain.ErrInvalidEntry)
	}
	address, err := mail.ParseAddress(command.Email)
	if err != nil || address.Address != command.Email || strings.TrimSpace(command.Username) == "" || strings.TrimSpace(command.FirstName) == "" || strings.TrimSpace(command.LastName) == "" {
		return nil, fmt.Errorf("%w: valid email, firstName and lastName are required", domain.ErrInvalidEntry)
	}
	name := strings.TrimSpace(command.FirstName) + " " + strings.TrimSpace(command.LastName)
	password := oauth2.GenerateVerifier()
	id, err := s.provisioner.ProvisionOperator(ctx, support.OperatorAccount{Username: command.Username, PIN: password, Name: name, Email: command.Email, FirstName: command.FirstName, LastName: command.LastName})
	if err != nil {
		return nil, ErrAuthUnavailable
	}
	operator, err := s.siteRepository.CreateOperator(ctx, &domain.CreateOperatorDom{ID: id, AgencyID: user.AgencyID, Name: name, Role: command.Role})
	if err != nil {
		// Report incomplete provisioning, including failed compensation, generically.
		if errors.Is(err, ErrProvisioningUncertain) {
			return nil, ErrAuthUnavailable
		}
		if cleanup := s.provisioner.DeleteOperator(ctx, id); cleanup != nil {
			s.logger.ErrorContext(ctx, "employee provisioning compensation incomplete")
		}
		return nil, ErrAuthUnavailable
	}
	result := fromDomainOperator(operator)
	return &ProvisionedOperator{OperatorResult: result, Username: command.Username, InitialPassword: password}, nil
}
func (s SiteService) PatchOperator(ctx context.Context, identity support.Identity, command PatchOperatorCommand) (*OperatorResult, error) {
	_, err := s.siteAdmin(identity)
	if err != nil {
		return nil, err
	}
	current, err := s.employee(ctx, identity, command.ID)
	if err != nil {
		return nil, err
	}
	patch := &domain.PatchOperatorDom{ID: command.ID, Name: toDomainOption(command.Name, func(v string) string { return v })}
	if _, err = domain.PatchOperator(patch, current); err != nil {
		return nil, err
	}
	operator, err := s.siteRepository.PatchOperator(ctx, patch)
	if err != nil {
		return nil, err
	}
	result := fromDomainOperator(operator)
	return &result, nil
}
func (s SiteService) ArchiveOperator(ctx context.Context, identity support.Identity, id uuid.UUID) (*OperatorResult, error) {
	if _, err := s.ManagePasskeys(ctx, identity, id, "archive", ""); err != nil {
		return nil, err
	}
	return s.GetOperator(ctx, identity, id)
}
func (s SiteService) RestoreOperator(ctx context.Context, identity support.Identity, id uuid.UUID) (*OperatorResult, error) {
	if _, err := s.ManagePasskeys(ctx, identity, id, "restore", ""); err != nil {
		return nil, err
	}
	return s.GetOperator(ctx, identity, id)
}

func (s SiteService) employee(ctx context.Context, identity support.Identity, id uuid.UUID) (*domain.Operator, error) {
	user, err := s.siteAdmin(identity)
	if err != nil {
		return nil, err
	}
	operator, err := s.siteRepository.GetOperator(ctx, id, user.AgencyID, true)
	if err != nil {
		return nil, err
	}
	if operator.Role != "dispatcher" && operator.Role != "responder" {
		return nil, support.ErrUnauthorized
	}
	return operator, nil
}
func (s SiteService) Passkeys(ctx context.Context, identity support.Identity, id uuid.UUID) (support.EmployeeCredentials, error) {
	if _, err := s.employee(ctx, identity, id); err != nil {
		return support.EmployeeCredentials{}, err
	}
	result, err := s.provisioner.EmployeeCredentials(ctx, id)
	if err != nil {
		return result, ErrAuthUnavailable
	}
	return result, nil
}

// Every mutation uses the same per-user guard. A retry cannot overlap an earlier
// provider operation and clear its admission block prematurely.
func (s SiteService) ManagePasskeys(ctx context.Context, identity support.Identity, id uuid.UUID, action, value string) (string, error) {
	switch action {
	case "authorize", "cancel", "recover", "revoke", "reset", "archive", "restore":
	default:
		return "", domain.ErrInvalidEntry
	}
	if _, err := s.employee(ctx, identity, id); err != nil {
		return "", err
	}
	password := ""
	if action == "reset" {
		password = oauth2.GenerateVerifier()
		value = password
	}
	err := s.security.WithUserSecurityLock(ctx, id, func() error {
		operator, err := s.employee(ctx, identity, id)
		if err != nil {
			return err
		}
		if operator.ArchivedAtUTC != nil && action != "archive" && action != "restore" {
			return support.ErrUnauthorized
		}
		var cutoff time.Time
		if action != "authorize" {
			if cutoff, err = s.security.BlockBrowserLogin(ctx, id, identity.AgencyID, action == "archive"); err != nil {
				return ErrAuthUnavailable
			}
		}
		if err = s.provisioner.ManageCredentials(ctx, id, action, value); err != nil {
			return ErrAuthUnavailable
		}
		if action != "authorize" {
			if err = s.security.FinishBrowserRevocation(ctx, id, identity.AgencyID, action == "restore", cutoff); err != nil {
				return ErrAuthUnavailable
			}
		}
		return nil
	})
	if err != nil && !errors.Is(err, ErrAuthBusy) && !errors.Is(err, support.ErrUnauthorized) && !errors.Is(err, domain.ErrNotFound) {
		return "", ErrAuthUnavailable
	}
	if err != nil {
		return "", err
	}
	return password, err
}

func (s SiteService) siteAdmin(identity support.Identity) (support.Identity, error) {
	user := identity
	if user.Role != support.RoleSiteAdministrator {
		return support.Identity{}, support.ErrUnauthorized
	}
	return user, nil
}
