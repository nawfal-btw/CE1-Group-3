package application

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type CreateResourceCommand struct {
	DisplayName, CanonicalType string
	IsOperational              bool
	Attributes                 json.RawMessage
}
type PatchResourceCommand struct {
	ID            uuid.UUID
	DisplayName   Option[string]
	CanonicalType Option[string]
	IsOperational Option[bool]
	Attributes    Option[json.RawMessage]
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

type CreateOperatorCommand struct{ Username, PIN, Name, Role string }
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
	userRepository UserRepository
	provisioner    support.OperatorProvisioner
	logger         *slog.Logger
	tracer         trace.Tracer
}

func NewSiteService(
	repository SiteRepository,
	users UserRepository,
	provisioner support.OperatorProvisioner,
	logger *slog.Logger,
	tracer trace.Tracer,
) *SiteService {
	return &SiteService{
		siteRepository: repository,
		userRepository: users,
		provisioner:    provisioner,
		logger:         logger.With("layer", "application"),
		tracer:         tracer,
	}
}

func (s SiteService) GetAgencyProfile(ctx context.Context, identity support.Identity) (*AgencyResult, error) {
	user, err := s.siteAdmin(ctx, identity)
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
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	agency, err := s.siteRepository.GetAgency(ctx, user.AgencyID)
	if err != nil {
		return nil, err
	}
	patch := &domain.PatchAgencyDom{
		ID:          agency.ID,
		Name:        domain.Option[string](command.Name),
		Description: domain.Option[string](command.Description),
		AgencyType:  domain.Option[string](command.AgencyType),
	}
	updated, err := domain.PatchAgency(patch, agency)
	if err != nil {
		return nil, err
	}
	persistedPatch := &domain.PatchAgencyDom{
		ID:          updated.ID,
		Name:        domain.Option[string]{Value: &updated.Name, Set: true},
		Description: domain.Option[string]{Value: updated.Description, Set: true},
		AgencyType:  domain.Option[string]{Value: &updated.AgencyType, Set: true},
	}
	agency, err = s.siteRepository.PatchAgency(ctx, persistedPatch)
	if err != nil {
		return nil, err
	}
	result := fromDomainAgency(agency)
	return &result, nil
}

func (s SiteService) ListResources(ctx context.Context, identity support.Identity, command ListSiteResourcesCommand) (*ListResourcesResult, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	if command.Limit < 1 || command.Limit > 100 {
		return nil, fmt.Errorf("%w: limit must be between 1 and 100", ErrInvalidEntry)
	}
	filter := domain.SiteResourceFilter{
		AgencyID:        user.AgencyID,
		IncludeArchived: command.IncludeArchived,
		Limit:           command.Limit,
	}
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
	user, err := s.siteAdmin(ctx, identity)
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
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	input := &domain.CreateResourceDom{
		ID:            domain.ResourceID(uuid.New()),
		AgencyID:      user.AgencyID,
		DisplayName:   command.DisplayName,
		CanonicalType: command.CanonicalType,
		IsOperational: command.IsOperational,
		Attributes:    command.Attributes,
	}
	resource, err := s.siteRepository.CreateResource(ctx, input)
	if err != nil {
		return nil, err
	}
	return fromDomainResource(resource), nil
}
func (s SiteService) PatchResource(ctx context.Context, identity support.Identity, command PatchResourceCommand) (*ResourceResult, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	current, err := s.siteRepository.GetResource(ctx, domain.ResourceID(command.ID), user.AgencyID, true)
	if err != nil {
		return nil, err
	}
	patch := &domain.PatchResourceDom{
		ID:            domain.ResourceID(command.ID),
		DisplayName:   domain.Option[string](command.DisplayName),
		CanonicalType: domain.Option[string](command.CanonicalType),
		IsOperational: domain.Option[bool](command.IsOperational),
		Attributes:    domain.Option[json.RawMessage](command.Attributes),
	}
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
	patch := PatchResourceCommand{
		ID: command.ID,
		IsOperational: Option[bool]{
			Value: &command.IsOperational,
			Set:   true,
		},
	}
	return s.PatchResource(ctx, identity, patch)
}
func (s SiteService) ArchiveResource(ctx context.Context, identity support.Identity, id uuid.UUID) (*ResourceResult, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	resource, err := s.siteRepository.ArchiveResource(ctx, domain.ResourceID(id), user.AgencyID)
	if err != nil {
		return nil, err
	}
	return fromDomainResource(resource), nil
}
func (s SiteService) RestoreResource(ctx context.Context, identity support.Identity, id uuid.UUID) (*ResourceResult, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	resource, err := s.siteRepository.RestoreResource(ctx, domain.ResourceID(id), user.AgencyID)
	if err != nil {
		return nil, err
	}
	return fromDomainResource(resource), nil
}

func (s SiteService) ListOperators(ctx context.Context, identity support.Identity, command ListSiteOperatorsCommand) (*ListOperatorsResult, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	if command.Limit < 1 || command.Limit > 100 {
		return nil, fmt.Errorf("%w: limit must be between 1 and 100", ErrInvalidEntry)
	}
	filter := domain.SiteOperatorFilter{
		AgencyID:        user.AgencyID,
		IncludeArchived: command.IncludeArchived,
		Limit:           command.Limit,
	}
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
	user, err := s.siteAdmin(ctx, identity)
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
func (s SiteService) CreateOperator(ctx context.Context, identity support.Identity, command CreateOperatorCommand) (*OperatorResult, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	if err = domain.ValidateOperatorRole(command.Role); err != nil {
		return nil, err
	}
	account := support.OperatorAccount{
		Username: command.Username,
		PIN:      command.PIN,
		Name:     command.Name,
	}
	id, err := s.provisioner.ProvisionOperator(ctx, account)
	if err != nil {
		return nil, err
	}
	input := &domain.CreateOperatorDom{
		ID:       id,
		AgencyID: user.AgencyID,
		Name:     command.Name,
		Role:     command.Role,
	}
	operator, err := s.siteRepository.CreateOperator(ctx, input)
	if err != nil {
		_ = s.provisioner.DeleteOperator(ctx, id)
		return nil, err
	}
	result := fromDomainOperator(operator)
	return &result, nil
}
func (s SiteService) PatchOperator(ctx context.Context, identity support.Identity, command PatchOperatorCommand) (*OperatorResult, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	current, err := s.siteRepository.GetOperator(ctx, command.ID, user.AgencyID, true)
	if err != nil {
		return nil, err
	}
	patch := &domain.PatchOperatorDom{
		ID:   command.ID,
		Name: domain.Option[string](command.Name),
	}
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
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	operator, err := s.siteRepository.ArchiveOperator(ctx, id, user.AgencyID)
	if err != nil {
		return nil, err
	}
	result := fromDomainOperator(operator)
	return &result, nil
}
func (s SiteService) RestoreOperator(ctx context.Context, identity support.Identity, id uuid.UUID) (*OperatorResult, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	operator, err := s.siteRepository.RestoreOperator(ctx, id, user.AgencyID)
	if err != nil {
		return nil, err
	}
	result := fromDomainOperator(operator)
	return &result, nil
}

func (s SiteService) siteAdmin(ctx context.Context, identity support.Identity) (*domain.User, error) {
	user, err := loadUser(ctx, s.userRepository, identity)
	if err != nil {
		return nil, err
	}
	if support.Role(user.Role) != support.RoleSiteAdministrator {
		return nil, support.ErrUnauthorized
	}
	return user, nil
}
