package application

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type ListAgenciesCommand struct {
	CoalitionID *uuid.UUID
	AgencyType  *string
}

type ListAgenciesResult struct {
	Agencies []*domain.Agency
}

type AgencyRepository interface {
	GetAgency(context.Context, uuid.UUID, domain.AgencyVisibilityScope) (*domain.Agency, error)
	ListAgencies(context.Context, domain.ListAgenciesDom) ([]*domain.Agency, error)
}

type AgencyOperatorRepository interface {
	ListOperators(context.Context, domain.ListOperatorsDom) ([]*domain.Operator, error)
}

type AgencyService struct {
	agencyRepository   AgencyRepository
	resourceRepository ResourceRepository
	operatorRepository AgencyOperatorRepository
	userRepository     UserRepository
	logger             *slog.Logger
	tracer             trace.Tracer
}

func NewAgencyService(agencyRepository AgencyRepository, resourceRepository ResourceRepository, operatorRepository AgencyOperatorRepository, userRepository UserRepository, logger *slog.Logger, tracer trace.Tracer) *AgencyService {
	return &AgencyService{
		agencyRepository: agencyRepository, resourceRepository: resourceRepository,
		operatorRepository: operatorRepository, userRepository: userRepository,
		logger: logger.With("layer", "application"), tracer: tracer,
	}
}

func (s AgencyService) ListAgencies(ctx context.Context, identity support.Identity, command ListAgenciesCommand) (_ *ListAgenciesResult, err error) {
	user, err := s.readingUser(ctx, identity)
	if err != nil {
		return nil, err
	}
	filter, err := listAgenciesFilter(user, command)
	if err != nil {
		return nil, err
	}
	agencies, err := s.agencyRepository.ListAgencies(ctx, filter)
	if err != nil {
		return nil, err
	}
	return &ListAgenciesResult{Agencies: agencies}, nil
}

func (s AgencyService) GetAgency(ctx context.Context, identity support.Identity, id uuid.UUID) (_ *domain.Agency, err error) {
	user, err := s.readingUser(ctx, identity)
	if err != nil {
		return nil, err
	}
	agency, err := s.agencyRepository.GetAgency(ctx, id, agencyVisibilityScope(user))
	if err != nil {
		return nil, err
	}
	return agency, nil
}

func (s AgencyService) ListAgencyResources(ctx context.Context, identity support.Identity, agencyID uuid.UUID, command ListResourcesCommand) (_ *ListResourcesResult, err error) {
	user, err := s.readingUser(ctx, identity)
	if err != nil {
		return nil, err
	}
	if _, err = s.agencyRepository.GetAgency(ctx, agencyID, agencyVisibilityScope(user)); err != nil {
		return nil, err
	}
	command.AgencyID = &agencyID
	filter, err := toListResourcesDom(user, command)
	if err != nil {
		return nil, err
	}
	resources, err := s.resourceRepository.ListResources(ctx, filter)
	if err != nil {
		return nil, err
	}
	return &ListResourcesResult{Resources: resources}, nil
}

func (s AgencyService) ListAgencyOperators(ctx context.Context, identity support.Identity, agencyID uuid.UUID) (_ *ListOperatorsResult, err error) {
	user, err := s.readingUser(ctx, identity)
	if err != nil {
		return nil, err
	}
	if _, err = s.agencyRepository.GetAgency(ctx, agencyID, agencyVisibilityScope(user)); err != nil {
		return nil, err
	}
	filter := domain.ListOperatorsDom{Scope: operatorVisibilityScope(user), AgencyID: &agencyID}
	operators, err := s.operatorRepository.ListOperators(ctx, filter)
	if err != nil {
		return nil, err
	}
	return &ListOperatorsResult{Operators: operators}, nil
}

func (s AgencyService) readingUser(ctx context.Context, identity support.Identity) (*domain.User, error) {
	user, err := loadUser(ctx, s.userRepository, identity)
	if err != nil {
		return nil, err
	}
	if err := support.Authorize(support.Role(user.Role), support.ActionReadAgencies); err != nil {
		return nil, err
	}
	return user, nil
}

func agencyVisibilityScope(user *domain.User) domain.AgencyVisibilityScope {
	return domain.AgencyVisibilityScope{AgencyID: user.AgencyID, IncludeCoalitions: true}
}

func listAgenciesFilter(user *domain.User, command ListAgenciesCommand) (domain.ListAgenciesDom, error) {
	if command.AgencyType != nil && *command.AgencyType == "" {
		return domain.ListAgenciesDom{}, fmt.Errorf("%w: agency_type must not be empty", ErrInvalidEntry)
	}
	filter := domain.ListAgenciesDom{Scope: agencyVisibilityScope(user), CoalitionID: command.CoalitionID, AgencyType: command.AgencyType}
	return filter, nil
}
