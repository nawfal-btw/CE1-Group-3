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

type ListOperatorsCommand struct {
	AgencyID     *uuid.UUID
	Roles        []string
	Availability *string
}

type ListOperatorsResult struct {
	Operators []*domain.Operator
}

type OperatorRepository interface {
	GetOperator(context.Context, uuid.UUID, domain.OperatorVisibilityScope) (*domain.Operator, error)
	ListOperators(context.Context, domain.ListOperatorsDom) ([]*domain.Operator, error)
	GetActiveAssignment(context.Context, uuid.UUID) (*domain.Assignment, error)
}

type OperatorService struct {
	operatorRepository OperatorRepository
	userRepository     UserRepository
	logger             *slog.Logger
	tracer             trace.Tracer
}

func NewOperatorService(operatorRepository OperatorRepository, userRepository UserRepository, logger *slog.Logger, tracer trace.Tracer) *OperatorService {
	return &OperatorService{operatorRepository: operatorRepository, userRepository: userRepository, logger: logger.With("layer", "application"), tracer: tracer}
}

func (s OperatorService) ListOperators(ctx context.Context, identity support.Identity, command ListOperatorsCommand) (_ *ListOperatorsResult, err error) {
	user, err := s.readingUser(ctx, identity)
	if err != nil {
		return nil, err
	}
	filter, err := listOperatorsFilter(user, command)
	if err != nil {
		return nil, err
	}
	operators, err := s.operatorRepository.ListOperators(ctx, filter)
	if err != nil {
		return nil, err
	}
	return &ListOperatorsResult{Operators: operators}, nil
}

func (s OperatorService) GetOperator(ctx context.Context, identity support.Identity, id uuid.UUID) (_ *domain.Operator, err error) {
	user, err := s.readingUser(ctx, identity)
	if err != nil {
		return nil, err
	}
	operator, err := s.operatorRepository.GetOperator(ctx, id, operatorVisibilityScope(user))
	if err != nil {
		return nil, err
	}
	return operator, nil
}

func (s OperatorService) GetActiveAssignment(ctx context.Context, identity support.Identity, operatorID uuid.UUID) (_ *domain.Assignment, err error) {
	user, err := s.readingUser(ctx, identity)
	if err != nil {
		return nil, err
	}
	if _, err = s.operatorRepository.GetOperator(ctx, operatorID, operatorVisibilityScope(user)); err != nil {
		return nil, err
	}
	assignment, err := s.operatorRepository.GetActiveAssignment(ctx, operatorID)
	if err != nil {
		return nil, err
	}
	return assignment, nil
}

func (s OperatorService) readingUser(ctx context.Context, identity support.Identity) (*domain.User, error) {
	user, err := loadUser(ctx, s.userRepository, identity)
	if err != nil {
		return nil, err
	}
	if err := support.Authorize(support.Role(user.Role), support.ActionReadOperators); err != nil {
		return nil, err
	}
	return user, nil
}

func operatorVisibilityScope(user *domain.User) domain.OperatorVisibilityScope {
	return domain.OperatorVisibilityScope{AgencyID: user.AgencyID, IncludeCoalitions: true}
}

func listOperatorsFilter(user *domain.User, command ListOperatorsCommand) (domain.ListOperatorsDom, error) {
	filter := domain.ListOperatorsDom{Scope: operatorVisibilityScope(user), AgencyID: command.AgencyID}
	for _, role := range command.Roles {
		if err := domain.ValidateOperatorRole(role); err != nil {
			return domain.ListOperatorsDom{}, err
		}
		filter.Roles = append(filter.Roles, role)
	}
	if command.Availability != nil {
		switch *command.Availability {
		case "available":
			available := true
			filter.Available = &available
		case "unavailable":
			available := false
			filter.Available = &available
		default:
			return domain.ListOperatorsDom{}, fmt.Errorf("%w: invalid availability %q", ErrInvalidEntry, *command.Availability)
		}
	}
	return filter, nil
}
