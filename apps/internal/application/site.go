package application

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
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
	DisplayName   domain.Patch[string]
	CanonicalType domain.Patch[string]
	IsOperational domain.Patch[bool]
	Attributes    domain.Patch[json.RawMessage]
}
type SetResourceOperationalStatusCommand struct {
	ID            uuid.UUID
	IsOperational bool
}
type ListSiteResourcesCommand struct {
	IncludeArchived bool
}

type CreateOperatorCommand struct{ Username, PIN, Name, Role string }
type PatchOperatorCommand struct {
	ID   uuid.UUID
	Name domain.Patch[string]
}
type ListSiteOperatorsCommand struct {
	IncludeArchived bool
}

type ListSiteOperatorsResult struct {
	Operators []*domain.Operator
}

type ListSiteResourcesResult struct {
	Resources []*domain.Resource
}
type PatchAgencyCommand struct {
	Name        domain.Patch[string]
	Description domain.Patch[string]
	AgencyType  domain.Patch[string]
}

type SiteService struct {
	store       *postgres.Store
	provisioner support.OperatorProvisioner
	logger      *slog.Logger
	tracer      trace.Tracer
}

func NewSiteService(store *postgres.Store, provisioner support.OperatorProvisioner, logger *slog.Logger, tracer trace.Tracer) *SiteService {
	return &SiteService{store: store, provisioner: provisioner, logger: logger.With("layer", "application", "component", "application"), tracer: tracer}
}

func (s SiteService) GetAgencyProfile(ctx context.Context, identity support.Identity) (*domain.Agency, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	agency, err := s.store.GetSiteAgency(ctx, user.AgencyID)
	if err != nil {
		return nil, err
	}
	return agency, nil
}

func (s SiteService) PatchAgencyProfile(ctx context.Context, identity support.Identity, command PatchAgencyCommand) (*domain.Agency, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	agency, err := s.store.GetSiteAgency(ctx, user.AgencyID)
	if err != nil {
		return nil, err
	}
	patch := &domain.PatchAgencyDom{
		ID:          agency.ID,
		Name:        command.Name,
		Description: command.Description,
		AgencyType:  command.AgencyType,
	}
	updated, err := domain.PatchAgency(patch, agency)
	if err != nil {
		return nil, err
	}
	persistedPatch := &domain.PatchAgencyDom{
		ID:          updated.ID,
		Name:        domain.Patch[string]{Value: &updated.Name, Set: true},
		Description: domain.Patch[string]{Value: updated.Description, Set: true},
		AgencyType:  domain.Patch[string]{Value: &updated.AgencyType, Set: true},
	}
	agency, err = s.store.PatchSiteAgency(ctx, persistedPatch)
	if err != nil {
		return nil, err
	}
	return agency, nil
}

func (s SiteService) ListResources(ctx context.Context, identity support.Identity, command ListSiteResourcesCommand) (*ListSiteResourcesResult, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	filter := domain.SiteResourceFilter{
		AgencyID:        user.AgencyID,
		IncludeArchived: command.IncludeArchived,
	}
	resources, err := s.store.ListSiteResources(ctx, filter)
	if err != nil {
		return nil, err
	}
	return &ListSiteResourcesResult{Resources: resources}, nil
}

func (s SiteService) GetResource(ctx context.Context, identity support.Identity, id uuid.UUID) (*domain.Resource, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	resource, err := s.store.GetSiteResource(ctx, domain.ResourceID(id), user.AgencyID, true)
	if err != nil {
		return nil, err
	}
	return resource, nil
}
func (s SiteService) CreateResource(ctx context.Context, identity support.Identity, command CreateResourceCommand) (*domain.Resource, error) {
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
	resource, err := s.store.CreateSiteResource(ctx, input)
	if err != nil {
		return nil, err
	}
	return resource, nil
}
func (s SiteService) PatchResource(ctx context.Context, identity support.Identity, command PatchResourceCommand) (*domain.Resource, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	current, err := s.store.GetSiteResource(ctx, domain.ResourceID(command.ID), user.AgencyID, true)
	if err != nil {
		return nil, err
	}
	patch := &domain.PatchResourceDom{
		ID:            domain.ResourceID(command.ID),
		DisplayName:   command.DisplayName,
		CanonicalType: command.CanonicalType,
		IsOperational: command.IsOperational,
		Attributes:    command.Attributes,
	}
	if _, err = domain.PatchResource(patch, current); err != nil {
		return nil, err
	}
	resource, err := s.store.PatchSiteResource(ctx, patch)
	if err != nil {
		return nil, err
	}
	return resource, nil
}
func (s SiteService) SetResourceOperationalStatus(ctx context.Context, identity support.Identity, command SetResourceOperationalStatusCommand) (*domain.Resource, error) {
	patch := PatchResourceCommand{
		ID: command.ID,
		IsOperational: domain.Patch[bool]{
			Value: &command.IsOperational,
			Set:   true,
		},
	}
	return s.PatchResource(ctx, identity, patch)
}
func (s SiteService) ArchiveResource(ctx context.Context, identity support.Identity, id uuid.UUID) (*domain.Resource, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	resource, err := s.store.ArchiveSiteResource(ctx, domain.ResourceID(id), user.AgencyID)
	if err != nil {
		return nil, err
	}
	return resource, nil
}
func (s SiteService) RestoreResource(ctx context.Context, identity support.Identity, id uuid.UUID) (*domain.Resource, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	resource, err := s.store.RestoreSiteResource(ctx, domain.ResourceID(id), user.AgencyID)
	if err != nil {
		return nil, err
	}
	return resource, nil
}

func (s SiteService) ListOperators(ctx context.Context, identity support.Identity, command ListSiteOperatorsCommand) (*ListSiteOperatorsResult, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	filter := domain.SiteOperatorFilter{
		AgencyID:        user.AgencyID,
		IncludeArchived: command.IncludeArchived,
	}
	operators, err := s.store.ListSiteOperators(ctx, filter)
	if err != nil {
		return nil, err
	}
	return &ListSiteOperatorsResult{Operators: operators}, nil
}
func (s SiteService) GetOperator(ctx context.Context, identity support.Identity, id uuid.UUID) (*domain.Operator, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	operator, err := s.store.GetSiteOperator(ctx, id, user.AgencyID, true)
	if err != nil {
		return nil, err
	}
	return operator, nil
}
func (s SiteService) CreateOperator(ctx context.Context, identity support.Identity, command CreateOperatorCommand) (*domain.Operator, error) {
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
	operator, err := s.store.CreateSiteOperator(ctx, input)
	if err != nil {
		_ = s.provisioner.DeleteOperator(ctx, id)
		return nil, err
	}
	return operator, nil
}
func (s SiteService) PatchOperator(ctx context.Context, identity support.Identity, command PatchOperatorCommand) (*domain.Operator, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	current, err := s.store.GetSiteOperator(ctx, command.ID, user.AgencyID, true)
	if err != nil {
		return nil, err
	}
	patch := &domain.PatchOperatorDom{
		ID:   command.ID,
		Name: command.Name,
	}
	if _, err = domain.PatchOperator(patch, current); err != nil {
		return nil, err
	}
	operator, err := s.store.PatchSiteOperator(ctx, patch)
	if err != nil {
		return nil, err
	}
	return operator, nil
}
func (s SiteService) ArchiveOperator(ctx context.Context, identity support.Identity, id uuid.UUID) (*domain.Operator, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	operator, err := s.store.ArchiveSiteOperator(ctx, id, user.AgencyID)
	if err != nil {
		return nil, err
	}
	return operator, nil
}
func (s SiteService) RestoreOperator(ctx context.Context, identity support.Identity, id uuid.UUID) (*domain.Operator, error) {
	user, err := s.siteAdmin(ctx, identity)
	if err != nil {
		return nil, err
	}
	operator, err := s.store.RestoreSiteOperator(ctx, id, user.AgencyID)
	if err != nil {
		return nil, err
	}
	return operator, nil
}

func (s SiteService) siteAdmin(ctx context.Context, identity support.Identity) (*domain.User, error) {
	user, err := loadUser(ctx, s.store, identity)
	if err != nil {
		return nil, err
	}
	if support.Role(user.Role) != support.RoleSiteAdministrator {
		return nil, support.ErrUnauthorized
	}
	return user, nil
}
