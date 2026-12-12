package application

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"golang.org/x/oauth2"
)

var (
	ErrUnauthenticated = errors.New("unauthenticated")
	ErrAuthUnavailable = errors.New("authentication unavailable")
	ErrInvalidLogin    = errors.New("invalid login")
	ErrSessionLocked   = errors.New("session_locked")
	ErrAuthBusy        = errors.New("employee security operation in progress")
)

const (
	LoginLifetime      = 5 * time.Minute
	InactivityLimit    = 30 * time.Minute
	MaxSessionLifetime = 12 * time.Hour
)

type LoginTransaction struct {
	StateHash, BrowserHash, NonceHash []byte
	PKCEVerifier                      string
	UnlockSessionHash                 []byte
	CreatedAt, ExpiresAt              time.Time
}

type BrowserSession struct {
	TokenHash                            []byte
	RefreshCredentials                   []byte
	UserID                               uuid.UUID
	CreatedAt, ExpiresAt, TokenExpiresAt time.Time
	LastActivityAt                       time.Time
	LoginStartedAt                       time.Time // Database timestamp of the consumed login transaction; not stored in the session.
}

func (s BrowserSession) Locked() bool {
	return !s.LastActivityAt.Add(InactivityLimit).After(time.Now())
}

type AuthRepository interface {
	CreateLoginTransaction(context.Context, LoginTransaction) error
	ConsumeLoginTransaction(context.Context, []byte, []byte) (LoginTransaction, error)
	ReplaceSession(context.Context, BrowserSession, []byte) error
	UnlockSession(context.Context, BrowserSession, []byte) error
	TouchSession(context.Context, []byte) error
	GetSession(context.Context, []byte) (BrowserSession, error)
	DeleteSession(context.Context, []byte) error
	RenewSession(context.Context, []byte, func(*BrowserSession) (bool, error)) (BrowserSession, error)
}

// BrowserOIDC is the existing IAM adapter's code-flow capability, not a second validator.
type BrowserOIDC interface {
	AuthorizationURL(context.Context, string, string, string) (string, error)
	LogoutURL() string
	Exchange(context.Context, string, string, []byte) (support.BrowserTokens, error)
	Refresh(context.Context, support.BrowserCredentials, uuid.UUID) (support.BrowserTokens, error)
}

type AuthService struct {
	enrollment        BrowserOIDC
	repository        AuthRepository
	users             *UserService
	oidc              BrowserOIDC
	cipher            cipher.AEAD
	credentialContext string
}

func NewAuthService(repository AuthRepository, users *UserService, oidc, enrollment BrowserOIDC, encryptionKey, credentialContext string) (*AuthService, error) {
	key, err := base64.StdEncoding.Strict().DecodeString(encryptionKey)
	if err != nil || len(key) != 32 || credentialContext == "" {
		return nil, errors.New("invalid browser token encryption configuration")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errors.New("invalid browser token encryption configuration")
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &AuthService{repository: repository, users: users, oidc: oidc, enrollment: enrollment, cipher: aead, credentialContext: credentialContext}, nil
}

func (s AuthService) BeginEnrollment(ctx context.Context) (string, error) {
	if s.enrollment == nil {
		return "", ErrAuthUnavailable
	}
	// This flow never exchanges a code or establishes an operational session.
	return s.enrollment.AuthorizationURL(ctx, oauth2.GenerateVerifier(), oauth2.GenerateVerifier(), oauth2.GenerateVerifier())
}

func (s AuthService) credentialAAD(session BrowserSession) []byte {
	return []byte("ce1-browser-v1\n" + s.credentialContext + "\n" + hex.EncodeToString(session.TokenHash) + "\n" + session.UserID.String())
}

func (s AuthService) encryptCredentials(session BrowserSession, credentials support.BrowserCredentials) ([]byte, error) {
	raw, err := json.Marshal(credentials)
	if err != nil {
		return nil, ErrAuthUnavailable
	}
	return s.cipher.Seal([]byte{1}, nil, raw, s.credentialAAD(session)), nil
}

func (s AuthService) decryptCredentials(session BrowserSession) (support.BrowserCredentials, error) {
	var credentials support.BrowserCredentials
	raw := session.RefreshCredentials
	if len(raw) == 0 || raw[0] != 1 {
		return credentials, ErrUnauthenticated
	}
	plain, err := s.cipher.Open(nil, nil, raw[1:], s.credentialAAD(session))
	if err != nil || json.Unmarshal(plain, &credentials) != nil || credentials.RefreshToken == "" || len(credentials.NonceHash) != 32 || len(credentials.Audience) == 0 {
		return support.BrowserCredentials{}, ErrUnauthenticated
	}
	return credentials, nil
}

func secretHash(value string) []byte {
	hash := sha256.Sum256([]byte(value))
	return hash[:]
}

func (s AuthService) BeginLogin(ctx context.Context) (string, string, error) {
	return s.beginLogin(ctx, nil)
}

func (s AuthService) beginLogin(ctx context.Context, unlock []byte) (string, string, error) {
	state, nonce := oauth2.GenerateVerifier(), oauth2.GenerateVerifier()
	binding, verifier := oauth2.GenerateVerifier(), oauth2.GenerateVerifier()
	now := time.Now().UTC()
	transaction := LoginTransaction{StateHash: secretHash(state), BrowserHash: secretHash(binding),
		NonceHash: secretHash(nonce), UnlockSessionHash: unlock, PKCEVerifier: verifier, CreatedAt: now, ExpiresAt: now.Add(LoginLifetime)}
	if s.repository.CreateLoginTransaction(ctx, transaction) != nil {
		return "", "", ErrAuthUnavailable
	}
	location, err := s.oidc.AuthorizationURL(ctx, state, nonce, verifier)
	if err != nil {
		return "", "", ErrAuthUnavailable
	}
	return location, binding, nil
}

func (s AuthService) eligibleIdentity(ctx context.Context, identity support.Identity) (support.Identity, error) {
	identity, err := s.users.ResolveIdentity(ctx, identity)
	if err != nil {
		if errors.Is(err, support.ErrUnauthorized) {
			return support.Identity{}, ErrUnauthenticated
		}
		return support.Identity{}, ErrAuthUnavailable
	}
	if identity.AgencyID == uuid.Nil || domain.ValidateOperatorRole(string(identity.Role)) != nil {
		return support.Identity{}, ErrUnauthenticated
	}
	return identity, nil
}

func (s AuthService) BeginUnlock(ctx context.Context, identifier string) (string, string, error) {
	if identifier == "" {
		return "", "", ErrUnauthenticated
	}
	session, err := s.repository.GetSession(ctx, secretHash(identifier))
	if err != nil {
		if errors.Is(err, ErrUnauthenticated) {
			return "", "", ErrUnauthenticated
		}
		return "", "", ErrAuthUnavailable
	}
	if !session.ExpiresAt.After(time.Now()) || len(session.RefreshCredentials) == 0 {
		return "", "", ErrUnauthenticated
	}
	if !session.Locked() {
		return "", "", ErrInvalidLogin
	}
	if _, err = s.eligibleIdentity(ctx, support.Identity{SubjectID: session.UserID}); err != nil {
		return "", "", err
	}
	return s.beginLogin(ctx, session.TokenHash)
}

func (s AuthService) Activity(ctx context.Context, identifier string) error {
	identity, err := s.Session(ctx, identifier)
	if err != nil {
		return err
	}
	if _, err = s.eligibleIdentity(ctx, identity); err != nil {
		return err
	}
	err = s.repository.TouchSession(ctx, secretHash(identifier))
	if err == nil || errors.Is(err, ErrSessionLocked) || errors.Is(err, ErrUnauthenticated) {
		return err
	}
	return ErrAuthUnavailable
}

func (s AuthService) CompleteLogin(ctx context.Context, state, binding, code string, failed bool, previous string) (string, time.Time, error) {
	transaction, err := s.repository.ConsumeLoginTransaction(ctx, secretHash(state), secretHash(binding))
	if err != nil {
		if errors.Is(err, ErrInvalidLogin) {
			return "", time.Time{}, ErrInvalidLogin
		}
		return "", time.Time{}, ErrAuthUnavailable
	}
	if failed {
		return "", time.Time{}, ErrInvalidLogin
	}
	var target *BrowserSession
	if len(transaction.UnlockSessionHash) != 0 {
		if previous == "" || subtle.ConstantTimeCompare(secretHash(previous), transaction.UnlockSessionHash) != 1 {
			return "", time.Time{}, ErrInvalidLogin
		}
		old, err := s.repository.GetSession(ctx, transaction.UnlockSessionHash)
		if err != nil {
			if errors.Is(err, ErrUnauthenticated) {
				return "", time.Time{}, ErrUnauthenticated
			}
			return "", time.Time{}, ErrAuthUnavailable
		}
		if !old.ExpiresAt.After(time.Now()) {
			return "", time.Time{}, ErrUnauthenticated
		}
		if !old.Locked() {
			return "", time.Time{}, ErrInvalidLogin
		}
		target = &old
	}
	tokens, err := s.oidc.Exchange(ctx, code, transaction.PKCEVerifier, transaction.NonceHash)
	if err != nil {
		if errors.Is(err, support.ErrUnauthorized) {
			return "", time.Time{}, ErrUnauthenticated
		}
		return "", time.Time{}, ErrAuthUnavailable
	}
	if target != nil && tokens.Identity.SubjectID != target.UserID {
		return "", time.Time{}, ErrUnauthenticated
	}
	identity, err := s.eligibleIdentity(ctx, tokens.Identity)
	if err != nil {
		return "", time.Time{}, err
	}
	now := time.Now().UTC()
	createdAt := now
	absoluteExpiry := now.Add(MaxSessionLifetime)
	if target != nil {
		createdAt = target.CreatedAt
		absoluteExpiry = target.ExpiresAt
	}
	if !absoluteExpiry.After(now) {
		return "", time.Time{}, ErrUnauthenticated
	}
	tokenExpiry := tokens.ExpiresAt
	if absoluteExpiry.Before(tokenExpiry) {
		tokenExpiry = absoluteExpiry
	}
	if !tokenExpiry.After(now) {
		return "", time.Time{}, ErrUnauthenticated
	}
	identifier := oauth2.GenerateVerifier()
	session := BrowserSession{TokenHash: secretHash(identifier), UserID: identity.SubjectID,
		CreatedAt: createdAt, ExpiresAt: absoluteExpiry, TokenExpiresAt: tokenExpiry, LastActivityAt: now, LoginStartedAt: transaction.CreatedAt}
	session.RefreshCredentials, err = s.encryptCredentials(session, tokens.Credentials)
	if err != nil {
		return "", time.Time{}, ErrAuthUnavailable
	}
	var previousHash []byte
	if previous != "" {
		previousHash = secretHash(previous)
	}
	// An uncertain COMMIT is a failure to acknowledge, never a reason to retry.
	if target != nil {
		err = s.repository.UnlockSession(ctx, session, previousHash)
	} else {
		err = s.repository.ReplaceSession(ctx, session, previousHash)
	}
	if err != nil {
		if errors.Is(err, ErrUnauthenticated) || errors.Is(err, ErrInvalidLogin) {
			return "", time.Time{}, err
		}
		return "", time.Time{}, ErrAuthUnavailable
	}
	// The cookie survives short-lived access proofs; PostgreSQL keeps the fixed deadline.
	return identifier, absoluteExpiry, nil
}

func (s AuthService) Session(ctx context.Context, identifier string) (support.Identity, error) {
	session, err := s.repository.GetSession(ctx, secretHash(identifier))
	if err != nil {
		if errors.Is(err, ErrUnauthenticated) {
			return support.Identity{}, ErrUnauthenticated
		}
		return support.Identity{}, ErrAuthUnavailable
	}
	if session.UserID == uuid.Nil || !session.ExpiresAt.After(time.Now()) || len(session.RefreshCredentials) == 0 {
		return support.Identity{}, ErrUnauthenticated
	}
	if session.Locked() {
		return support.Identity{}, ErrSessionLocked
	}
	_, decryptErr := s.decryptCredentials(session)
	if decryptErr != nil || !session.TokenExpiresAt.After(time.Now().Add(30*time.Second)) {
		renewalCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		session, err = s.repository.RenewSession(renewalCtx, secretHash(identifier), func(current *BrowserSession) (bool, error) {
			if !current.ExpiresAt.After(time.Now()) {
				return false, ErrUnauthenticated
			}
			if current.Locked() {
				return false, ErrSessionLocked
			}
			credentials, err := s.decryptCredentials(*current)
			if err != nil {
				return false, ErrUnauthenticated
			}
			if current.TokenExpiresAt.After(time.Now().Add(30 * time.Second)) {
				return false, nil
			}
			tokens, err := s.oidc.Refresh(renewalCtx, credentials, current.UserID)
			if err != nil {
				if errors.Is(err, support.ErrUnauthorized) {
					return false, ErrUnauthenticated
				}
				// During transient early-renewal failure an existing proof is usable ONLY
				// until its signed expiry. Never grant a grace period after expiration.
				if current.TokenExpiresAt.After(time.Now()) {
					return false, nil
				}
				return false, ErrAuthUnavailable
			}
			if current.Locked() {
				return false, ErrSessionLocked
			}
			if tokens.Identity.SubjectID != current.UserID || !tokens.ExpiresAt.After(time.Now()) {
				return false, ErrUnauthenticated
			}
			current.TokenExpiresAt = tokens.ExpiresAt
			if current.ExpiresAt.Before(current.TokenExpiresAt) {
				current.TokenExpiresAt = current.ExpiresAt
			}
			current.RefreshCredentials, err = s.encryptCredentials(*current, tokens.Credentials)
			return true, err
		})
		if err != nil {
			if errors.Is(err, ErrSessionLocked) || errors.Is(err, ErrUnauthenticated) {
				return support.Identity{}, err
			}
			return support.Identity{}, ErrAuthUnavailable
		}
	}
	if session.Locked() {
		return support.Identity{}, ErrSessionLocked
	}
	if !session.ExpiresAt.After(time.Now()) || !session.TokenExpiresAt.After(time.Now()) {
		return support.Identity{}, ErrUnauthenticated
	}
	// Role, agency and eligibility are resolved by the existing request middleware.
	return support.Identity{SubjectID: session.UserID, Browser: true}, nil
}

func (s AuthService) Logout(ctx context.Context, identifier string) (string, error) {
	if identifier != "" && s.repository.DeleteSession(ctx, secretHash(identifier)) != nil {
		return "", ErrAuthUnavailable
	}
	// This URL is cached from validated discovery; local revocation never waits
	// for Keycloak. SSO termination still requires browser navigation/confirmation.
	return s.oidc.LogoutURL(), nil
}
