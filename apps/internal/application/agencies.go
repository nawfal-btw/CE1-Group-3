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

type AgencyResult struct {
	ID          uuid.UUID
	Name        string
	Description *string
	AgencyType  string
	Coalitions  []CoalitionResult
}

type ListAgenciesCommand struct {
	CoalitionID *uuid.UUID
	AgencyType  *string
	Limit       int
	Cursor      *string
}

type ListAgenciesResult struct {
	Agencies   []AgencyResult
	NextCursor *string
}

type AgencyRepository interface {
	GetAgency(context.Context, uuid.UUID, domain.AgencyVisibilityScope) (*domain.Agency, error)
	ListAgencies(context.Context, domain.ListAgenciesDom) ([]*domain.Agency, *domain.AgencyCursor, error)
}

type AgencyOperatorRepository interface {
	ListOperators(context.Context, domain.ListOperatorsDom) ([]*domain.Operator, *domain.OperatorCursor, error)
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
	agencies, next, err := s.agencyRepository.ListAgencies(ctx, filter)
	if err != nil {
		return nil, err
	}
	result := &ListAgenciesResult{Agencies: make([]AgencyResult, len(agencies))}
	for i, agency := range agencies {
		result.Agencies[i] = fromDomainAgency(agency)
	}
	if next != nil {
		cursor, err := encodeAgencyCursor(*next)
		if err != nil {
			return nil, err
		}
		result.NextCursor = &cursor
	}
	return result, nil
}

func (s AgencyService) GetAgency(ctx context.Context, identity support.Identity, id uuid.UUID) (_ *AgencyResult, err error) {
	user, err := s.readingUser(ctx, identity)
	if err != nil {
		return nil, err
	}
	agency, err := s.agencyRepository.GetAgency(ctx, id, agencyVisibilityScope(user))
	if err != nil {
		return nil, err
	}
	result := fromDomainAgency(agency)
	return &result, nil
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
	resources, next, err := s.resourceRepository.ListResources(ctx, filter)
	if err != nil {
		return nil, err
	}
	result := &ListResourcesResult{Resources: make([]ResourceResult, len(resources))}
	for i, resource := range resources {
		result.Resources[i] = *fromDomainResource(resource)
	}
	if next != nil {
		cursor, err := encodeResourceCursor(*next)
		if err != nil {
			return nil, err
		}
		result.NextCursor = &cursor
	}
	return result, nil
}

func (s AgencyService) ListAgencyOperators(ctx context.Context, identity support.Identity, agencyID uuid.UUID, limit int, cursor *string) (_ *ListOperatorsResult, err error) {
	user, err := s.readingUser(ctx, identity)
	if err != nil {
		return nil, err
	}
	if _, err = s.agencyRepository.GetAgency(ctx, agencyID, agencyVisibilityScope(user)); err != nil {
		return nil, err
	}
	if limit < 1 || limit > 100 {
		return nil, fmt.Errorf("%w: limit must be between 1 and 100", ErrInvalidEntry)
	}
	filter := domain.ListOperatorsDom{Scope: operatorVisibilityScope(user), AgencyID: &agencyID, Limit: limit}
	if cursor != nil {
		parsed, err := decodeOperatorCursor(*cursor)
		if err != nil {
			return nil, err
		}
		filter.Cursor = &parsed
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
		encoded, err := encodeOperatorCursor(*next)
		if err != nil {
			return nil, err
		}
		result.NextCursor = &encoded
	}
	return result, nil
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
	if command.Limit < 1 || command.Limit > 100 {
		return domain.ListAgenciesDom{}, fmt.Errorf("%w: limit must be between 1 and 100", ErrInvalidEntry)
	}
	if command.AgencyType != nil && *command.AgencyType == "" {
		return domain.ListAgenciesDom{}, fmt.Errorf("%w: agency_type must not be empty", ErrInvalidEntry)
	}
	filter := domain.ListAgenciesDom{Scope: agencyVisibilityScope(user), CoalitionID: command.CoalitionID, AgencyType: command.AgencyType, Limit: command.Limit}
	if command.Cursor != nil {
		cursor, err := decodeAgencyCursor(*command.Cursor)
		if err != nil {
			return domain.ListAgenciesDom{}, err
		}
		filter.Cursor = &cursor
	}
	return filter, nil
}

func fromDomainAgency(agency *domain.Agency) AgencyResult {
	result := AgencyResult{ID: agency.ID, Name: agency.Name, Description: agency.Description, AgencyType: agency.AgencyType, Coalitions: make([]CoalitionResult, len(agency.Coalitions))}
	for i, coalition := range agency.Coalitions {
		result.Coalitions[i] = CoalitionResult{CoalitionID: coalition.ID, CoalitionName: coalition.Name}
	}
	return result
}

type agencyCursorPayload struct {
	CreatedAtUTC time.Time `json:"createdAtUtc"`
	ID           uuid.UUID `json:"id"`
}

func encodeAgencyCursor(cursor domain.AgencyCursor) (string, error) {
	encoded, err := json.Marshal(agencyCursorPayload{CreatedAtUTC: cursor.CreatedAtUTC, ID: cursor.ID})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(encoded), nil
}

func decodeAgencyCursor(value string) (domain.AgencyCursor, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return domain.AgencyCursor{}, fmt.Errorf("%w: invalid cursor", ErrInvalidEntry)
	}
	var payload agencyCursorPayload
	if err = json.Unmarshal(decoded, &payload); err != nil || payload.ID == uuid.Nil || payload.CreatedAtUTC.IsZero() {
		return domain.AgencyCursor{}, fmt.Errorf("%w: invalid cursor", ErrInvalidEntry)
	}
	return domain.AgencyCursor{CreatedAtUTC: payload.CreatedAtUTC, ID: payload.ID}, nil
}
