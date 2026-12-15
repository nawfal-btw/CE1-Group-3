package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/nawfal-btw/CE1-Group-3/apps/desktop/internal/config"
	"golang.org/x/oauth2"
)

type Manager struct {
	config            oauth2.Config
	store             TokenStore
	mu                sync.Mutex
	token             *oauth2.Token
	providerLoggedOut bool
}

func NewManager(cfg config.Config) *Manager {
	return &Manager{store: TokenStore{}, config: oauth2.Config{
		ClientID: cfg.OIDCClientID,
		Endpoint: oauth2.Endpoint{
			AuthURL:  cfg.IssuerURL + "/protocol/openid-connect/auth",
			TokenURL: cfg.IssuerURL + "/protocol/openid-connect/token",
		},
		// Keycloak returns an ordinary refresh token for Authorization Code flow.
		// Do not request offline_access: it requires separate realm/client permissions.
		Scopes: []string{"openid", "profile"},
	}}
}

func (m *Manager) StoredToken(ctx context.Context) (*oauth2.Token, error) {
	token, err := m.store.Load()
	if err != nil || token == nil {
		return token, err
	}
	if token.Valid() {
		m.setToken(token)
		return token, nil
	}
	refreshed, err := m.config.TokenSource(ctx, token).Token()
	if err != nil {
		return nil, err
	}
	if err := m.store.Save(refreshed); err != nil {
		return nil, err
	}
	m.setToken(refreshed)
	return refreshed, nil
}

// AccessToken returns a usable token and refreshes it when its expiry approaches.
func (m *Manager) AccessToken(ctx context.Context) (string, error) {
	m.mu.Lock()
	token := m.token
	m.mu.Unlock()
	if token == nil {
		return "", fmt.Errorf("not signed in")
	}
	if token.Valid() {
		return token.AccessToken, nil
	}
	refreshed, err := m.config.TokenSource(ctx, token).Token()
	if err != nil {
		return "", fmt.Errorf("refresh access token: %w", err)
	}
	if err := m.store.Save(refreshed); err != nil {
		return "", err
	}
	m.setToken(refreshed)
	return refreshed.AccessToken, nil
}

func (m *Manager) Clear() error {
	m.mu.Lock()
	m.token = nil
	m.mu.Unlock()
	return m.store.Clear()
}

// Metadata only: the API independently verifies this token and both subjects.
func (m *Manager) SessionID() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.token == nil {
		return ""
	}
	parts := strings.Split(m.token.AccessToken, ".")
	if len(parts) != 3 {
		return ""
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		SID string `json:"sid"`
	}
	if json.Unmarshal(data, &claims) != nil {
		return ""
	}
	return claims.SID
}

func (m *Manager) setToken(token *oauth2.Token) {
	m.mu.Lock()
	m.token = token
	m.providerLoggedOut = false
	m.mu.Unlock()
}

// Keycloak's refresh-token logout ends this SSO session, not every user session.
func (m *Manager) EndSession(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.providerLoggedOut {
		return nil
	} // Retry after cancelled login.
	if m.token == nil || m.token.RefreshToken == "" {
		return fmt.Errorf("no refresh credential for provider logout")
	}
	form := url.Values{"client_id": {m.config.ClientID}, "refresh_token": {m.token.RefreshToken}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(m.config.Endpoint.TokenURL, "/token")+"/logout", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("provider logout unavailable: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		return fmt.Errorf("provider logout failed: HTTP %d", response.StatusCode)
	}
	m.providerLoggedOut = true
	return nil
}

// Login performs Authorization Code with PKCE through a loopback callback.
// Callers should invoke it on a background goroutine because it waits for the browser flow.
func (m *Manager) Login(ctx context.Context, openBrowser func(string) error) (*oauth2.Token, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("start login callback listener: %w", err)
	}
	defer listener.Close()

	callback := "http://" + listener.Addr().String() + "/callback"
	state, err := randomURLValue(32)
	if err != nil {
		return nil, err
	}
	verifier, err := randomURLValue(64)
	if err != nil {
		return nil, err
	}
	m.config.RedirectURL = callback

	type result struct {
		code string
		err  error
	}
	resultCh := make(chan result, 1)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/callback" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("state") != state {
			resultCh <- result{err: fmt.Errorf("login state did not match")}
			http.Error(w, "Invalid login response", http.StatusBadRequest)
			return
		}
		if providerError := r.URL.Query().Get("error"); providerError != "" {
			resultCh <- result{err: fmt.Errorf("identity provider: %s", providerError)}
			http.Error(w, "Login was not completed", http.StatusBadRequest)
			return
		}
		code := r.URL.Query().Get("code")
		if code == "" {
			resultCh <- result{err: fmt.Errorf("identity provider returned no authorization code")}
			http.Error(w, "Invalid login response", http.StatusBadRequest)
			return
		}
		resultCh <- result{code: code}
		_, _ = w.Write([]byte("Login complete. You may return to Emergency Coordination."))
	})}
	go server.Serve(listener)
	defer server.Shutdown(context.Background())

	challenge := sha256.Sum256([]byte(verifier))
	authURL := m.config.AuthCodeURL(state,
		// Vehicle terminals require an explicit responder sign-in rather than silently
		// reusing an earlier browser SSO session (which may carry stale requested scopes).
		oauth2.SetAuthURLParam("prompt", "login"),
		oauth2.SetAuthURLParam("code_challenge", base64.RawURLEncoding.EncodeToString(challenge[:])),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"))
	if err := openBrowser(authURL); err != nil {
		return nil, err
	}

	select {
	case response := <-resultCh:
		if response.err != nil {
			return nil, response.err
		}
		token, err := m.config.Exchange(ctx, response.code, oauth2.SetAuthURLParam("code_verifier", verifier))
		if err != nil {
			return nil, fmt.Errorf("exchange authorization code: %w", err)
		}
		if err := m.store.Save(token); err != nil {
			return nil, err
		}
		m.setToken(token)
		return token, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(5 * time.Minute):
		return nil, fmt.Errorf("login timed out")
	}
}

func randomURLValue(bytes int) (string, error) {
	value := make([]byte, bytes)
	if _, err := rand.Read(value); err != nil {
		return "", fmt.Errorf("create login nonce: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

func OpenBrowser(rawURL string) error {
	_, err := url.ParseRequestURI(rawURL)
	if err != nil {
		return err
	}
	return openURL(rawURL)
}
