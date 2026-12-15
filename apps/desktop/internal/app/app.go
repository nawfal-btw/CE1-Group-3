// Package app exposes authenticated API operations to the Wails frontend.
package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"sync"
	"time"

	"github.com/nawfal-btw/CE1-Group-3/apps/desktop/internal/api"
	"github.com/nawfal-btw/CE1-Group-3/apps/desktop/internal/auth"
	"github.com/nawfal-btw/CE1-Group-3/apps/desktop/internal/config"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	cfg       config.Config
	auth      *auth.Manager
	mu        sync.RWMutex
	client    *api.Client
	unlockSID string
	ctx       context.Context
	stream    context.CancelFunc
}

func New(cfg config.Config, manager *auth.Manager) *App { return &App{cfg: cfg, auth: manager} }
func (a *App) Startup(ctx context.Context) {
	a.ctx = ctx
	if token, err := a.auth.StoredToken(context.Background()); err == nil && token != nil {
		a.client = api.New(a.cfg.APIURL, a.auth.AccessToken)
	}
}
func (a *App) Login() error {
	if a.auth.SessionID() != "" {
		if err := a.auth.EndSession(context.Background()); err != nil {
			return err
		}
	}
	return a.login("")
}
func (a *App) Unlock() error {
	a.StopIncidentStream()
	a.mu.Lock()
	if a.unlockSID == "" {
		a.unlockSID = a.auth.SessionID()
	}
	previous := a.unlockSID
	a.mu.Unlock()
	if previous == "" {
		return authRequired{}
	}
	if err := a.auth.EndSession(context.Background()); err != nil {
		return err
	}
	return a.login(previous)
}
func (a *App) login(previous string) error {
	if _, err := a.auth.Login(context.Background(), auth.OpenBrowser); err != nil {
		return err
	}
	client := api.New(a.cfg.APIURL, a.auth.AccessToken)
	path := "/auth/session"
	var body json.RawMessage
	if previous != "" {
		path = "/auth/unlock"
		body, _ = json.Marshal(map[string]string{"previousSid": previous})
	}
	if _, err := client.Request(context.Background(), "POST", path, nil, body); err != nil {
		return err
	}
	a.mu.Lock()
	a.client = client
	a.unlockSID = ""
	a.mu.Unlock()
	return nil
}
func (a *App) Logout() error {
	a.StopIncidentStream()
	if _, err := a.Request("POST", "/auth/logout", nil, nil); err != nil {
		return err
	}
	if err := a.auth.EndSession(context.Background()); err != nil {
		return err
	}
	a.mu.Lock()
	a.client = nil
	a.mu.Unlock()
	return a.auth.Clear()
}
func (a *App) Profile() (json.RawMessage, error) { return a.Request("GET", "/me", nil, nil) }
func (a *App) TerminalResourceID() string        { return a.cfg.TerminalResourceID }

func (a *App) StartIncidentStream(incidentID string) error {
	a.mu.Lock()
	if a.client == nil {
		a.mu.Unlock()
		return authRequired{}
	}
	if a.stream != nil {
		a.stream()
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.stream = cancel
	client := a.client
	a.mu.Unlock()

	go func() {
		for ctx.Err() == nil {
			_ = client.StreamIncidents(ctx, incidentID, func(event api.IncidentEvent) {
				if event.Type == "session-locked" || event.Type == "session-ended" {
					cancel()
				}
				runtime.EventsEmit(a.ctx, "incident-stream", event)
			})
			if ctx.Err() != nil {
				return
			}
			runtime.EventsEmit(a.ctx, "incident-stream", api.IncidentEvent{Type: "disconnected"})
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}()
	return nil
}

func (a *App) StopIncidentStream() {
	a.mu.Lock()
	if a.stream != nil {
		a.stream()
		a.stream = nil
	}
	a.mu.Unlock()
}

// Request mirrors api-contract.md and keeps bearer tokens out of JavaScript.
func (a *App) Request(method, path string, query map[string][]string, body json.RawMessage) (json.RawMessage, error) {
	a.mu.RLock()
	client := a.client
	a.mu.RUnlock()
	if client == nil {
		return nil, authRequired{}
	}
	// JavaScript uses null for a bodyless request. Keep it bodyless rather than
	// forwarding JSON `null` to endpoints whose contract explicitly has no body.
	if bytes.Equal(bytes.TrimSpace(body), []byte("null")) {
		body = nil
	}
	// Wails serialises a JavaScript string argument as a JSON string. The
	// frontend supplies JSON text for the generic bridge, so unwrap that text
	// before forwarding it as an HTTP JSON object.
	if len(body) > 0 && bytes.TrimSpace(body)[0] == '"' {
		var payload string
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, err
		}
		body = json.RawMessage(payload)
	}
	return client.Request(context.Background(), method, path, url.Values(query), body)
}

type authRequired struct{}

func (authRequired) Error() string { return "not signed in" }
