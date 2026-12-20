package application

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
)

type IncidentService struct {
	repo          *repository.Repo
	subscriptions *incidentSubscriptions
}

// IncidentNotification tells subscribers that an incident changed, who changed
// it and how, so clients can skip their own changes and word a message.
type IncidentNotification struct {
	IncidentID  uuid.UUID
	ActorUserID uuid.UUID
	Change      string
}

type incidentSubscriber struct {
	ch         chan IncidentNotification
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

func NewIncidentService(repo *repository.Repo) *IncidentService {
	return &IncidentService{repo: repo, subscriptions: &incidentSubscriptions{subscribers: make(map[chan IncidentNotification]*incidentSubscriber)}}
}
func (service IncidentService) GetIncidentOptions(ctx context.Context, identity support.Identity) (repository.IncidentOptions, error) {
	if identity.SubjectID == uuid.Nil {
		return repository.IncidentOptions{}, support.ErrUnauthorized
	}
	return service.repo.GetIncidentOptions(ctx)
}
func (service IncidentService) CreateIncident(ctx context.Context, identity support.Identity, createIncident repository.CreateIncident) (*repository.Incident, error) {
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
	incidentType, ok := options.LeafType(createIncident.Type)
	if ok && createIncident.Priority == "" && incidentType.DefaultPriority != nil {
		createIncident.Priority = *incidentType.DefaultPriority // the call-taker may leave the suggested priority
	}
	if !ok || !contains(options.Priorities, createIncident.Priority) || (createIncident.Location.Latitude == nil) != (createIncident.Location.Longitude == nil) {
		return nil, ErrInvalidEntry
	}
	storedIncident, err := service.repo.CreateIncident(ctx, &createIncident, options)
	if err == nil {
		service.NotifyIncident(ctx, storedIncident.ID, user.ID, "created")
	}
	return storedIncident, err
}
func (service IncidentService) PatchIncident(ctx context.Context, identity support.Identity, patch repository.PatchIncident) (*repository.Incident, error) {
	user, err := loadUser(ctx, service.repo, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionEditIncident); err != nil {
		return nil, err
	}
	incident, err := service.repo.GetIncident(ctx, patch.ID)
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
	if (patch.Type.Set && (patch.Type.Value == nil || !isLeafType(options, *patch.Type.Value))) || (patch.Priority.Set && (patch.Priority.Value == nil || !contains(options.Priorities, *patch.Priority.Value))) {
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
		service.NotifyIncident(ctx, storedIncident.ID, user.ID, "updated")
	}
	return storedIncident, err
}
func (service IncidentService) TransitionIncident(ctx context.Context, identity support.Identity, incidentID uuid.UUID, action string) (*repository.Incident, error) {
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
	visibleIncident, err := service.repo.GetIncident(ctx, incidentID)
	if err != nil {
		return nil, err
	}
	if visibleIncident.OwnerUserID != user.ID {
		return nil, support.ErrUnauthorized
	}
	releaseAssignments := action == incidentActionResolve || action == incidentActionCancel
	var result *repository.Incident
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
		service.NotifyIncident(ctx, incidentID, user.ID, action)
	}
	return result, err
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

func applyIncidentTransition(incident *repository.Incident, action string) error {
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
func isLeafType(options repository.IncidentOptions, code string) bool {
	_, ok := options.LeafType(code)
	return ok
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

// SubscribeIncidents creates an all-incident stream or one for a specific incident.
func (service IncidentService) SubscribeIncidents(ctx context.Context, identity support.Identity, incidentID uuid.UUID) (<-chan IncidentNotification, func(), error) {
	if identity.SubjectID == uuid.Nil {
		return nil, nil, support.ErrUnauthorized
	}

	ch := make(chan IncidentNotification, 16)
	sub := &incidentSubscriber{ch: ch, incidentID: incidentID}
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
func (service IncidentService) NotifyIncident(ctx context.Context, incidentID, actorUserID uuid.UUID, change string) {
	service.subscriptions.mu.RLock()
	subscribers := make([]*incidentSubscriber, 0, len(service.subscriptions.subscribers))
	for _, subscriber := range service.subscriptions.subscribers {
		subscribers = append(subscribers, subscriber)
	}
	service.subscriptions.mu.RUnlock()

	for _, subscriber := range subscribers {
		if subscriber.incidentID != uuid.Nil && subscriber.incidentID != incidentID {
			continue
		}
		select {
		case subscriber.ch <- IncidentNotification{IncidentID: incidentID, ActorUserID: actorUserID, Change: change}:
		default:
		}
	}
}
