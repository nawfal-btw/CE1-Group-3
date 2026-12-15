package application

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"go.opentelemetry.io/otel"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
)

type IncidentService struct {
	repo          *postgres.Repo
	subscriptions *incidentSubscriptions
}

type IncidentNotification struct {
	IncidentID uuid.UUID
	Revoked    bool
}

type incidentSubscriber struct {
	ch         chan IncidentNotification
	userID     uuid.UUID
	agencyID   uuid.UUID
	role       support.Role
	incidentID uuid.UUID
}

type incidentSubscriptions struct {
	mu          sync.RWMutex
	subscribers map[chan IncidentNotification]*incidentSubscriber
}

const (
	incidentStatusOpen       = "open"
	incidentStatusInProgress = "in_progress"
	incidentStatusResolved   = "resolved"
	incidentStatusCancelled  = "cancelled"
	incidentStatusClosed     = "closed"

	incidentActionResolve = "resolve"
	incidentActionCancel  = "cancel"
	incidentActionClose   = "close"
	incidentActionStart   = "start"
)

func NewIncidentService(repo *postgres.Repo) *IncidentService {
	return &IncidentService{repo: repo, subscriptions: &incidentSubscriptions{subscribers: make(map[chan IncidentNotification]*incidentSubscriber)}}
}
func (service IncidentService) GetIncidentOptions(ctx context.Context, identity support.Identity) (postgres.IncidentOptions, error) {
	if identity.SubjectID == uuid.Nil {
		return postgres.IncidentOptions{}, support.ErrUnauthorized
	}
	return service.repo.GetIncidentOptions(ctx)
}
func (service IncidentService) CreateIncident(ctx context.Context, identity support.Identity, createIncident postgres.CreateIncident) (*postgres.Incident, error) {
	user, err := loadUser(ctx, service.repo, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionCreateIncident); err != nil {
		return nil, err
	}
	owner, err := service.repo.GetDispatcherDirectoryEntry(ctx, createIncident.OwnerUserID)
	if err != nil {
		return nil, err
	}
	createIncident.CreatedByUserID, createIncident.OwnerAgencyID = identity.SubjectID, owner.AgencyID
	options, err := service.repo.GetIncidentOptions(ctx)
	if err != nil {
		return nil, err
	}
	if !contains(options.Types, createIncident.Type) || !contains(options.Priorities, createIncident.Priority) || (createIncident.Location.Latitude == nil) != (createIncident.Location.Longitude == nil) {
		return nil, ErrInvalidEntry
	}
	storedIncident, err := service.repo.CreateIncident(ctx, &createIncident, options)
	if err == nil {
		service.NotifyIncident(ctx, storedIncident.ID)
	}
	return storedIncident, err
}
func (service IncidentService) PatchIncident(ctx context.Context, identity support.Identity, patch postgres.PatchIncident) (*postgres.Incident, error) {
	user, err := loadUser(ctx, service.repo, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionEditIncident); err != nil {
		return nil, err
	}
	incident, err := service.repo.GetIncident(ctx, patch.ID, incidentVisibilityScope(user))
	if err != nil {
		return nil, err
	}
	if incident.OwnerUserID != user.ID {
		return nil, support.ErrUnauthorized
	}
	if incident.Status == incidentStatusClosed {
		return nil, fmt.Errorf("%w: cannot patch a closed incident", ErrInvalidEntry)
	}
	options, err := service.repo.GetIncidentOptions(ctx)
	if err != nil {
		return nil, err
	}
	if (patch.Type.Set && (patch.Type.Value == nil || !contains(options.Types, *patch.Type.Value))) || (patch.Priority.Set && (patch.Priority.Value == nil || !contains(options.Priorities, *patch.Priority.Value))) {
		return nil, ErrInvalidEntry
	}
	latitude, longitude := incident.Location.Latitude, incident.Location.Longitude
	if patch.Location.Latitude.Set {
		latitude = patch.Location.Latitude.Value
	}
	if patch.Location.Longitude.Set {
		longitude = patch.Location.Longitude.Value
	}
	if (latitude == nil) != (longitude == nil) {
		return nil, ErrInvalidEntry
	}
	storedIncident, err := service.repo.PatchIncident(ctx, &patch, options)
	if err == nil {
		service.NotifyIncident(ctx, storedIncident.ID)
	}
	return storedIncident, err
}
func (service IncidentService) GetIncident(ctx context.Context, identity support.Identity, incidentID uuid.UUID) (*postgres.Incident, error) {
	user, err := loadUser(ctx, service.repo, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionReadIncidents); err != nil {
		return nil, err
	}
	storedIncident, err := service.repo.GetIncident(ctx, incidentID, incidentVisibilityScope(user))
	return storedIncident, err
}
func (service IncidentService) TransitionIncident(ctx context.Context, identity support.Identity, incidentID uuid.UUID, action string) (*postgres.Incident, error) {
	if action == incidentActionStart {
		return nil, fmt.Errorf("%w: incident action %q is internal", ErrInvalidEntry, action)
	}
	user, err := loadUser(ctx, service.repo, identity)
	if err != nil {
		return nil, err
	}
	if support.Role(user.Role) != support.RoleDispatcher || (action != incidentActionResolve && action != incidentActionCancel && action != incidentActionClose) {
		return nil, support.ErrUnauthorized
	}
	visibleIncident, err := service.repo.GetIncident(ctx, incidentID, incidentVisibilityScope(user))
	if err != nil {
		return nil, err
	}
	if visibleIncident.OwnerUserID != user.ID {
		return nil, support.ErrUnauthorized
	}
	releaseAssignments := action == incidentActionResolve || action == incidentActionCancel
	var result *postgres.Incident
	err = service.repo.WithinTransaction(ctx, func(transactionContext context.Context) error {
		incident, err := service.repo.LockIncident(transactionContext, incidentID)
		if err != nil {
			return err
		}
		if err := applyIncidentTransition(incident, action); err != nil {
			return err
		}
		if err := service.repo.SaveIncidentTransition(transactionContext, incident, user.ID, releaseAssignments); err != nil {
			return err
		}
		result = incident
		return nil
	})
	if err == nil {
		service.NotifyIncident(ctx, incidentID)
	}
	return result, err
}
func (service IncidentService) ListIncidents(ctx context.Context, identity support.Identity, statuses []string, ownerAgencyID *uuid.UUID, priorities, incidentTypes []string) ([]*postgres.Incident, error) {
	ctx, span := otel.Tracer("incident-api").Start(ctx, "application.list_incidents")
	defer span.End()
	user, err := loadUser(ctx, service.repo, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionReadIncidents); err != nil {
		return nil, err
	}
	for _, status := range statuses {
		if !incidentStatus(status) {
			return nil, fmt.Errorf("%w: invalid incident status %q", ErrInvalidEntry, status)
		}
	}
	storedIncidents, err := service.repo.ListIncidents(ctx, postgres.ListIncidentsFilter{Scope: incidentVisibilityScope(user), Statuses: statuses, OwnerAgencyID: ownerAgencyID, Priorities: priorities, Types: incidentTypes})
	if err != nil {
		return nil, err
	}
	return storedIncidents, nil
}
func incidentStatus(status string) bool {
	switch status {
	case incidentStatusOpen, incidentStatusInProgress, incidentStatusResolved, incidentStatusCancelled, incidentStatusClosed:
		return true
	}
	return false
}

func nextIncidentStatus(current, action string) (string, error) {
	switch action {
	case incidentActionStart:
		if current == incidentStatusOpen {
			return incidentStatusInProgress, nil
		}
	case incidentActionResolve:
		if current == incidentStatusInProgress {
			return incidentStatusResolved, nil
		}
	case incidentActionCancel:
		if current == incidentStatusOpen || current == incidentStatusInProgress {
			return incidentStatusCancelled, nil
		}
	case incidentActionClose:
		if current == incidentStatusResolved || current == incidentStatusCancelled {
			return incidentStatusClosed, nil
		}
	default:
		return "", fmt.Errorf("%w: unknown incident action %q", ErrInvalidEntry, action)
	}
	return "", fmt.Errorf("%w: cannot %s an incident in %s", ErrInvalidTransition, action, current)
}

func applyIncidentTransition(incident *postgres.Incident, action string) error {
	nextStatus, err := nextIncidentStatus(incident.Status, action)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	incident.Status, incident.UpdatedAtUTC, incident.Version = nextStatus, now, incident.Version+1
	switch action {
	case incidentActionResolve:
		incident.ResolvedAtUTC = &now
	case incidentActionCancel:
		incident.CancelledAtUTC = &now
	case incidentActionClose:
		incident.ClosedAtUTC = &now
	}
	return nil
}
func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}
func incidentVisibilityScope(user *postgres.User) postgres.IncidentVisibilityScope {
	switch support.Role(user.Role) {
	case support.RoleDispatcher, support.RoleCallTaker:
		return postgres.IncidentVisibilityScope{AgencyID: user.AgencyID}
	case support.RoleResponder:
		return postgres.IncidentVisibilityScope{UserID: user.ID, IncludeInvolvement: true}
	}
	return postgres.IncidentVisibilityScope{}
}

// SubscribeIncidents creates either the dispatcher's owned-incident stream or a
// responder's stream for one currently assigned incident.
func (service IncidentService) SubscribeIncidents(ctx context.Context, identity support.Identity, incidentID uuid.UUID) (<-chan IncidentNotification, func(), error) {
	user, err := loadUser(ctx, service.repo, identity)
	if err != nil {
		return nil, nil, err
	}
	role := support.Role(user.Role)
	if role == support.RoleResponder {
		if incidentID == uuid.Nil {
			return nil, nil, support.ErrUnauthorized
		}
		if _, err := service.repo.GetIncident(ctx, incidentID, incidentVisibilityScope(user)); err != nil {
			return nil, nil, err
		}
	} else if role != support.RoleDispatcher || incidentID != uuid.Nil {
		return nil, nil, support.ErrUnauthorized
	}

	ch := make(chan IncidentNotification, 16)
	sub := &incidentSubscriber{ch: ch, userID: user.ID, agencyID: user.AgencyID, role: role, incidentID: incidentID}
	service.subscriptions.mu.Lock()
	service.subscriptions.subscribers[ch] = sub
	service.subscriptions.mu.Unlock()

	unsubscribe := func() {
		service.subscriptions.mu.Lock()
		delete(service.subscriptions.subscribers, ch)
		service.subscriptions.mu.Unlock()
	}
	return ch, unsubscribe, nil
}

// NotifyIncident invalidates subscribed clients after an incident or one of
// its assignments changes. It is intentionally process-local for the PoC.
func (service IncidentService) NotifyIncident(ctx context.Context, incidentID uuid.UUID) {
	service.subscriptions.mu.RLock()
	subscribers := make([]*incidentSubscriber, 0, len(service.subscriptions.subscribers))
	for _, subscriber := range service.subscriptions.subscribers {
		subscribers = append(subscribers, subscriber)
	}
	service.subscriptions.mu.RUnlock()

	for _, subscriber := range subscribers {
		notification := IncidentNotification{IncidentID: incidentID}
		switch subscriber.role {
		case support.RoleDispatcher:
			incident, err := service.repo.GetIncident(ctx, incidentID, postgres.IncidentVisibilityScope{AgencyID: subscriber.agencyID})
			if err != nil || incident.OwnerUserID != subscriber.userID {
				continue
			}
		case support.RoleResponder:
			if subscriber.incidentID != incidentID {
				continue
			}
			_, err := service.repo.GetIncident(ctx, incidentID, postgres.IncidentVisibilityScope{UserID: subscriber.userID, IncludeInvolvement: true})
			if errors.Is(err, postgres.ErrNotFound) {
				notification.Revoked = true
			} else if err != nil {
				continue
			}
		default:
			continue
		}
		select {
		case subscriber.ch <- notification:
		default:
		}
	}
}
