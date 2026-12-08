package application

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type ListOperatorsCommand struct {
	AgencyID     *uuid.UUID
	Roles        []string
	Availability *string
	Limit        int
	Cursor       *string
}

type OperatorResult struct {
	ID           uuid.UUID
	Name         string
	Role         string
	AgencyID     uuid.UUID
	Availability string
}

type ListOperatorsResult struct {
	Operators  []OperatorResult
	NextCursor *string
}

type OperatorRepository interface {
	GetOperator(context.Context, uuid.UUID, domain.OperatorVisibilityScope) (*domain.Operator, error)
	ListOperators(context.Context, domain.ListOperatorsDom) ([]*domain.Operator, *domain.OperatorCursor, error)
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
	operators, next, err := s.operatorRepository.ListOperators(ctx, filter)
	if err != nil {
		return nil, err
	}
	result := &ListOperatorsResult{Operators: make([]OperatorResult, len(operators))}
	for i, operator := range operators {
		result.Operators[i] = fromDomainOperator(operator)
	}
	if next != nil {
		cursor, err := encodeOperatorCursor(*next)
		if err != nil {
			return nil, err
		}
		result.NextCursor = &cursor
	}
	return result, nil
}

func (s OperatorService) GetOperator(ctx context.Context, identity support.Identity, id uuid.UUID) (_ *OperatorResult, err error) {
	user, err := s.readingUser(ctx, identity)
	if err != nil {
		return nil, err
	}
	operator, err := s.operatorRepository.GetOperator(ctx, id, operatorVisibilityScope(user))
	if err != nil {
		return nil, err
	}
	result := fromDomainOperator(operator)
	return &result, nil
}

func (s OperatorService) GetActiveAssignment(ctx context.Context, identity support.Identity, operatorID uuid.UUID) (_ *AssignmentResult, err error) {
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
	return fromDomainAssignment(assignment), nil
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
	if command.Limit < 1 || command.Limit > 100 {
		return domain.ListOperatorsDom{}, fmt.Errorf("%w: limit must be between 1 and 100", ErrInvalidEntry)
	}
	filter := domain.ListOperatorsDom{Scope: operatorVisibilityScope(user), AgencyID: command.AgencyID, Limit: command.Limit}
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
	if command.Cursor != nil {
		cursor, err := decodeOperatorCursor(*command.Cursor)
		if err != nil {
			return domain.ListOperatorsDom{}, err
		}
		filter.Cursor = &cursor
	}
	return filter, nil
}

func fromDomainOperator(operator *domain.Operator) OperatorResult {
	availability := "unavailable"
	if operator.IsAvailable {
		availability = "available"
	}
	return OperatorResult{ID: operator.ID, Name: operator.Name, Role: operator.Role, AgencyID: operator.AgencyID, Availability: availability}
}

type operatorCursorPayload struct {
	CreatedAtUTC time.Time `json:"createdAtUtc"`
	ID           uuid.UUID `json:"id"`
}

func encodeOperatorCursor(cursor domain.OperatorCursor) (string, error) {
	encoded, err := json.Marshal(operatorCursorPayload{CreatedAtUTC: cursor.CreatedAtUTC, ID: cursor.ID})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(encoded), nil
}

func decodeOperatorCursor(value string) (domain.OperatorCursor, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return domain.OperatorCursor{}, fmt.Errorf("%w: invalid cursor", ErrInvalidEntry)
	}
	var payload operatorCursorPayload
	if err = json.Unmarshal(decoded, &payload); err != nil || payload.ID == uuid.Nil || payload.CreatedAtUTC.IsZero() {
		return domain.OperatorCursor{}, fmt.Errorf("%w: invalid cursor", ErrInvalidEntry)
	}
	return domain.OperatorCursor{CreatedAtUTC: payload.CreatedAtUTC, ID: payload.ID}, nil
}
