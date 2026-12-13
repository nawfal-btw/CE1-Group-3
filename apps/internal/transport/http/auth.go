package http

import (
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
)

const sessionCookie = "__Host-ce1-session"
const loginCookie = "__Host-ce1-login"

type AuthHandler struct {
	service  *application.AuthService
	origin   *url.URL
	issuer   string
	proxies  []netip.Prefix
	terminal *support.TerminalResolver
	mux      *http.ServeMux
}

func NewAuthHandler(service *application.AuthService, publicOrigin, issuer, trustedProxies string) (*AuthHandler, error) {
	origin, err := url.Parse(publicOrigin)
	if err != nil || origin.Scheme != "https" || origin.Host == "" || origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" || service == nil {
		return nil, errors.New("invalid browser origin")
	}
	h := &AuthHandler{service: service, origin: origin, issuer: issuer}
	if trustedProxies != "" {
		for _, raw := range strings.Split(trustedProxies, ",") {
			prefix, err := netip.ParsePrefix(strings.TrimSpace(raw))
			if err != nil {
				return nil, errors.New("invalid trusted proxy CIDR")
			}
			h.proxies = append(h.proxies, prefix)
		}
	}
	return h, nil
}

// secureRequest trusts TLS directly, or exact configured proxy peers whose
// forwarding headers are overwritten by Serve. X-Forwarded-For is never a trust input.
func (h *AuthHandler) secureRequest(r *http.Request) bool {
	if r.Host != h.origin.Host {
		return false
	}
	if r.TLS != nil {
		return true
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	protocols := r.Header.Values("X-Forwarded-Proto")
	if len(protocols) != 1 || protocols[0] != "https" {
		return false
	}
	for _, prefix := range h.proxies {
		if prefix.Contains(addr.Unmap()) {
			return true
		}
	}
	return false
}

func (h *AuthHandler) sameOrigin(r *http.Request) bool {
	origins := r.Header.Values("Origin")
	return h.secureRequest(r) && len(origins) == 1 && origins[0] == h.origin.String()
}

// Device proof requires an explicitly trusted Serve proxy, even with direct TLS.
// Restrict backend access using NetworkPolicy or a private, loopback-only namespace.
func (h *AuthHandler) terminalNode(r *http.Request) (string, error) {
	if h.terminal == nil {
		return "", support.ErrDeviceUnavailable
	}
	if !h.secureRequest(r) {
		return "", support.ErrUnauthorized
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	addr, parseErr := netip.ParseAddr(host)
	if err != nil || parseErr != nil {
		return "", support.ErrUnauthorized
	}
	trusted := false
	for _, prefix := range h.proxies {
		trusted = trusted || prefix.Contains(addr.Unmap())
	}
	proto, forwarded := r.Header.Values("X-Forwarded-Proto"), r.Header.Values("X-Forwarded-For")
	if !trusted || len(proto) != 1 || proto[0] != "https" || len(forwarded) != 1 {
		return "", support.ErrUnauthorized
	}
	peer, err := netip.ParseAddr(forwarded[0])
	if err != nil || peer.IsUnspecified() || peer.IsLoopback() {
		return "", support.ErrUnauthorized
	}
	return h.terminal.Resolve(r.Context(), peer.Unmap().String())
}

func (h *AuthHandler) SetTerminalResolver(resolver *support.TerminalResolver) { h.terminal = resolver }

func (h *AuthHandler) Routes() http.Handler {
	mux := http.NewServeMux()
	h.mux = mux
	mux.HandleFunc("POST /auth/login", h.login)
	mux.HandleFunc("GET /auth/callback", h.callback)
	mux.HandleFunc("POST /auth/logout", h.logout)
	mux.HandleFunc("POST /auth/activity", h.activity)
	mux.HandleFunc("POST /auth/unlock", h.unlock)
	mux.HandleFunc("POST /auth/enroll", h.enroll)
	mux.HandleFunc("GET /auth/enrollment-return", h.enrollmentReturn)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		mux.ServeHTTP(w, r)
	})
}

func (h *AuthHandler) enroll(w http.ResponseWriter, r *http.Request) {
	if !h.sameOrigin(r) {
		authError(w, http.StatusForbidden)
		return
	}
	location, err := h.service.BeginEnrollment(r.Context())
	if err != nil {
		authError(w, http.StatusServiceUnavailable)
		return
	}
	http.Redirect(w, r, location, http.StatusSeeOther)
}
func (h *AuthHandler) enrollmentReturn(w http.ResponseWriter, r *http.Request) {
	if !h.secureRequest(r) {
		authError(w, http.StatusForbidden)
		return
	}
	// Intentionally discard the enrollment code. No session/cookie/state change or
	// success claim is made; normal login must independently authenticate a passkey.
	http.Redirect(w, r, h.origin.String()+"/", http.StatusSeeOther)
}

func (h *AuthHandler) login(w http.ResponseWriter, r *http.Request) {
	if !h.sameOrigin(r) {
		authError(w, http.StatusForbidden)
		return
	}
	location, binding, err := h.service.BeginLogin(r.Context())
	if err != nil {
		authError(w, http.StatusServiceUnavailable)
		return
	}
	setSecretCookie(w, loginCookie, binding, time.Now().Add(application.LoginLifetime))
	http.Redirect(w, r, location, http.StatusSeeOther)
}

// These endpoints accept only the existing browser cookie, never bearer fallback.
func (h *AuthHandler) browserSession(w http.ResponseWriter, r *http.Request) (string, bool) {
	if !h.sameOrigin(r) {
		authError(w, http.StatusForbidden)
		return "", false
	}
	if len(r.Header.Values("Authorization")) != 0 {
		authError(w, http.StatusUnauthorized)
		return "", false
	}
	identifier, err := secretCookie(r, sessionCookie)
	if err != nil {
		authError(w, http.StatusBadRequest)
		return "", false
	}
	if identifier == "" {
		authError(w, http.StatusUnauthorized)
		return "", false
	}
	return identifier, true
}

func (h *AuthHandler) activity(w http.ResponseWriter, r *http.Request) {
	identifier, ok := h.browserSession(w, r)
	if !ok {
		return
	}
	if err := h.service.Activity(r.Context(), identifier); err != nil {
		authFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) unlock(w http.ResponseWriter, r *http.Request) {
	identifier, ok := h.browserSession(w, r)
	if !ok {
		return
	}
	location, binding, err := h.service.BeginUnlock(r.Context(), identifier)
	if err != nil {
		authFailure(w, err)
		return
	}
	setSecretCookie(w, loginCookie, binding, time.Now().Add(application.LoginLifetime))
	http.Redirect(w, r, location, http.StatusSeeOther)
}

func authFailure(w http.ResponseWriter, err error) {
	if errors.Is(err, application.ErrSessionLocked) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "session_locked"})
		return
	}
	status := http.StatusServiceUnavailable
	if errors.Is(err, application.ErrInvalidLogin) {
		status = http.StatusBadRequest
	}
	if errors.Is(err, application.ErrUnauthenticated) {
		status = http.StatusUnauthorized
	}
	authError(w, status)
}

func (h *AuthHandler) callback(w http.ResponseWriter, r *http.Request) {
	if !h.secureRequest(r) {
		authError(w, http.StatusForbidden)
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || !validCallback(query, h.issuer) {
		authError(w, http.StatusBadRequest)
		return
	}
	binding, err := secretCookie(r, loginCookie)
	previous, previousErr := secretCookie(r, sessionCookie)
	if err != nil || previousErr != nil || binding == "" {
		authError(w, http.StatusBadRequest)
		return
	}
	identifier, expires, err := h.service.CompleteLogin(r.Context(), query.Get("state"), binding, query.Get("code"), query.Has("error"), previous)
	if err != nil {
		// Failed callbacks never erase another in-flight login's binding cookie.
		authFailure(w, err)
		return
	}
	setSecretCookie(w, loginCookie, "", time.Unix(1, 0))
	setSecretCookie(w, sessionCookie, identifier, expires)
	http.Redirect(w, r, h.origin.String()+"/", http.StatusSeeOther)
}

func (h *AuthHandler) logout(w http.ResponseWriter, r *http.Request) {
	if !h.sameOrigin(r) {
		authError(w, http.StatusForbidden)
		return
	}
	identifier, err := secretCookie(r, sessionCookie)
	if err != nil {
		authError(w, http.StatusBadRequest)
		return
	}
	// Revoke locally before any browser navigation to the identity provider.
	location, err := h.service.Logout(r.Context(), identifier)
	if err != nil {
		authError(w, http.StatusServiceUnavailable)
		return
	}
	if identifier != "" {
		setSecretCookie(w, sessionCookie, "", time.Unix(1, 0))
	}
	http.Redirect(w, r, location, http.StatusSeeOther)
}

func authError(w http.ResponseWriter, status int) {
	writeJSON(w, status, map[string]string{"error": http.StatusText(status)})
}

func validCallback(query url.Values, issuer string) bool {
	for key, values := range query {
		switch key {
		case "state", "code", "error", "error_description", "error_uri", "iss", "session_state", "kc_action", "kc_action_status":
		default:
			return false
		}
		if len(values) != 1 {
			return false
		}
	}
	// Keycloak reports AIA metadata even for our deliberately empty pushed action.
	// It is not authentication/enrollment evidence and never controls code exchange.
	if query.Has("kc_action") && !query.Has("kc_action_status") {
		return false
	}
	if query.Has("kc_action_status") {
		switch query.Get("kc_action_status") {
		case "success", "cancelled", "error":
		default:
			return false
		}
	}
	return validSecret(query.Get("state")) && query.Has("code") != query.Has("error") &&
		(!query.Has("code") || query.Get("code") != "") && (!query.Has("error") || query.Get("error") != "") &&
		(!query.Has("iss") || query.Get("iss") == issuer) &&
		(query.Has("error") || !query.Has("error_description") && !query.Has("error_uri"))
}

func validSecret(value string) bool {
	if len(value) != 43 {
		return false
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(value)
	return err == nil && len(decoded) == 32
}

func secretCookie(r *http.Request, name string) (string, error) {
	var value string
	for _, header := range r.Header.Values("Cookie") {
		for _, pair := range strings.Split(header, ";") {
			key, candidate, ok := strings.Cut(strings.TrimSpace(pair), "=")
			if strings.TrimSpace(key) == name {
				if !ok || key != name || value != "" || !validSecret(candidate) {
					return "", errors.New("invalid authentication cookie")
				}
				value = candidate
			}
		}
	}
	return value, nil
}

func setSecretCookie(w http.ResponseWriter, name, value string, expiry time.Time) {
	age := int(time.Until(expiry).Seconds())
	if value == "" {
		age = -1
	}
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, Expires: expiry.UTC(), MaxAge: age})
}
