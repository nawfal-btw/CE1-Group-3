package postgres

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"gorm.io/gorm"
)

// Reuse GORM's pool. Secret-bearing statements use database/sql so ORM diagnostics
// cannot interpolate PKCE verifiers or session material into query logs.
type AuthRepository struct{ db *sql.DB }

func NewAuthRepository(orm *gorm.DB) (*AuthRepository, error) {
	db, err := orm.DB()
	if err != nil {
		return nil, err
	}
	return &AuthRepository{db: db}, nil
}

func (r AuthRepository) CreateLoginTransaction(ctx context.Context, t application.LoginTransaction) error {
	if len(t.StateHash) != 32 || len(t.BrowserHash) != 32 || len(t.NonceHash) != 32 || len(t.PKCEVerifier) < 43 || len(t.PKCEVerifier) > 128 {
		return application.ErrInvalidLogin
	}
	result, err := r.db.ExecContext(ctx, `INSERT INTO auth.login_transactions
  (state_hash,browser_hash,nonce_hash,pkce_verifier,created_at_utc,expires_at_utc,unlock_session_hash)
  SELECT $1,$2,$3,$4,statement_timestamp(),statement_timestamp()+interval '5 minutes',$5`, t.StateHash, t.BrowserHash, t.NonceHash, t.PKCEVerifier, t.UnlockSessionHash)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != 1 {
		return application.ErrInvalidLogin
	}
	return err
}

func (r AuthRepository) ConsumeLoginTransaction(ctx context.Context, state, browser []byte) (application.LoginTransaction, error) {
	if len(state) != 32 || len(browser) != 32 {
		return application.LoginTransaction{}, application.ErrInvalidLogin
	}
	var t application.LoginTransaction
	err := r.db.QueryRowContext(ctx, `DELETE FROM auth.login_transactions
  WHERE state_hash=$1 AND browser_hash=$2 AND expires_at_utc>CURRENT_TIMESTAMP
  RETURNING state_hash,browser_hash,nonce_hash,pkce_verifier,created_at_utc,expires_at_utc,unlock_session_hash`, state, browser).
		Scan(&t.StateHash, &t.BrowserHash, &t.NonceHash, &t.PKCEVerifier, &t.CreatedAt, &t.ExpiresAt, &t.UnlockSessionHash)
	if errors.Is(err, sql.ErrNoRows) {
		return t, application.ErrInvalidLogin
	}
	return t, err
}

func (r AuthRepository) ReplaceSession(ctx context.Context, s application.BrowserSession, previous []byte) error {
	return r.replaceSession(ctx, s, previous, false)
}
func (r AuthRepository) UnlockSession(ctx context.Context, s application.BrowserSession, previous []byte) error {
	return r.replaceSession(ctx, s, previous, true)
}

func (r AuthRepository) replaceSession(ctx context.Context, s application.BrowserSession, previous []byte, unlock bool) error {
	if len(s.TokenHash) != 32 || s.UserID == uuid.Nil || s.LoginStartedAt.IsZero() || len(previous) != 0 && (len(previous) != 32 || bytes.Equal(previous, s.TokenHash)) {
		return application.ErrInvalidLogin
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Always lock users before sessions. Check admission in a new statement AFTER
	// acquiring the lock, so a waiting callback sees committed recovery state.
	var id uuid.UUID
	if err = tx.QueryRowContext(ctx, `SELECT id FROM public.users WHERE id=$1 FOR SHARE`, s.UserID).Scan(&id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return application.ErrUnauthenticated
		}
		return err
	}
	var allowed bool
	if err = tx.QueryRowContext(ctx, `SELECT NOT browser_login_blocked AND archived_at_utc IS NULL AND $2>browser_login_not_before_utc FROM public.users WHERE id=$1`, s.UserID, s.LoginStartedAt).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return application.ErrUnauthenticated
	}
	if unlock {
		old, err := scanAuthSession(tx.QueryRowContext(ctx, `SELECT token_hash,user_id,created_at_utc,expires_at_utc,token_expires_at_utc,refresh_credentials,last_activity_at_utc
   FROM auth.sessions WHERE token_hash=$1 AND expires_at_utc>clock_timestamp() FOR UPDATE`, previous))
		if err != nil {
			return err
		}
		if old.UserID != s.UserID || !old.CreatedAt.Equal(s.CreatedAt) || !old.ExpiresAt.Equal(s.ExpiresAt) {
			return application.ErrInvalidLogin
		}
		if !old.Locked() {
			return application.ErrInvalidLogin
		}
		if !old.ExpiresAt.After(time.Now()) {
			return application.ErrUnauthenticated
		}
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO auth.sessions
  (token_hash,user_id,created_at_utc,expires_at_utc,token_expires_at_utc,refresh_credentials,last_activity_at_utc)
  SELECT $1,$2,$3,$4,$5,$6,$7 WHERE $4>clock_timestamp() AND $5>clock_timestamp()`, s.TokenHash, s.UserID, s.CreatedAt, s.ExpiresAt, s.TokenExpiresAt, s.RefreshCredentials, s.LastActivityAt)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return application.ErrUnauthenticated
	}
	if len(previous) != 0 {
		if _, err = tx.ExecContext(ctx, `DELETE FROM auth.sessions WHERE token_hash=$1`, previous); err != nil {
			return err
		}
	}
	// A lost COMMIT acknowledgement does not imply rollback. The caller must not retry.
	return tx.Commit()
}

// Serialize provider operations per employee across replicas without holding a SQL
// transaction over network calls. Busy operations fail rather than racing a retry.
func (r AuthRepository) WithUserSecurityLock(ctx context.Context, id uuid.UUID, operation func() error) error {
	conn, err := r.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var locked bool
	if err = conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(hashtextextended('ce1-browser-admin/'||$1,0))`, id.String()).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return application.ErrAuthBusy
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		var released bool
		if conn.QueryRowContext(cleanup, `SELECT pg_advisory_unlock(hashtextextended('ce1-browser-admin/'||$1,0))`, id.String()).Scan(&released) != nil || !released {
			// Never put a connection holding a session-level lock back in the pool.
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}()
	return operation()
}

func (r AuthRepository) BlockBrowserLogin(ctx context.Context, id, agency uuid.UUID, archive bool) (time.Time, error) {
	var cutoff time.Time
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return cutoff, err
	}
	defer tx.Rollback()
	var found uuid.UUID
	if err = tx.QueryRowContext(ctx, `SELECT id FROM public.users WHERE id=$1 AND agency_id=$2 FOR UPDATE`, id, agency).Scan(&found); err != nil {
		return cutoff, err
	}
	// The strictly increasing DB cutoff also fences a stale operation if its
	// session-level advisory-lock connection is lost during provider work.
	if err = tx.QueryRowContext(ctx, `UPDATE public.users
 SET browser_login_blocked=true,
     browser_login_not_before_utc=GREATEST(browser_login_not_before_utc+interval '1 microsecond',clock_timestamp()),
     archived_at_utc=CASE WHEN $2 THEN COALESCE(archived_at_utc,clock_timestamp()) ELSE archived_at_utc END
 WHERE id=$1 RETURNING browser_login_not_before_utc`, id, archive).Scan(&cutoff); err != nil {
		return cutoff, err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM auth.sessions WHERE user_id=$1`, id); err != nil {
		return cutoff, err
	}
	return cutoff, tx.Commit()
}

func (r AuthRepository) FinishBrowserRevocation(ctx context.Context, id, agency uuid.UUID, restore bool, cutoff time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var found uuid.UUID
	if err = tx.QueryRowContext(ctx, `SELECT id FROM public.users WHERE id=$1 AND agency_id=$2 FOR UPDATE`, id, agency).Scan(&found); err != nil {
		return err
	}
	// clock_timestamp(), not transaction-start now(), is evaluated after the lock.
	result, err := tx.ExecContext(ctx, `UPDATE public.users
 SET archived_at_utc=CASE WHEN $2 THEN NULL ELSE archived_at_utc END,
     browser_login_blocked=CASE WHEN $2 THEN false ELSE archived_at_utc IS NOT NULL END,
     browser_login_not_before_utc=GREATEST(browser_login_not_before_utc,clock_timestamp())
 WHERE id=$1 AND browser_login_blocked AND browser_login_not_before_utc=$3`, id, restore, cutoff)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return application.ErrAuthBusy
	}
	return tx.Commit()
}

func (r AuthRepository) GetSession(ctx context.Context, hash []byte) (application.BrowserSession, error) {
	if len(hash) != 32 {
		return application.BrowserSession{}, application.ErrUnauthenticated
	}
	return scanAuthSession(r.db.QueryRowContext(ctx, `SELECT token_hash,user_id,created_at_utc,expires_at_utc,token_expires_at_utc,refresh_credentials,last_activity_at_utc
 FROM auth.sessions WHERE token_hash=$1 AND expires_at_utc>CURRENT_TIMESTAMP`, hash))
}

func scanAuthSession(row *sql.Row) (application.BrowserSession, error) {
	var s application.BrowserSession
	err := row.Scan(&s.TokenHash, &s.UserID, &s.CreatedAt, &s.ExpiresAt, &s.TokenExpiresAt, &s.RefreshCredentials, &s.LastActivityAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = application.ErrUnauthenticated
	}
	return s, err
}

// Renewal locks only the existing session, never a user row, so it cannot invert
// admission/revocation's users-before-sessions order. Waiting replicas re-read state.
func (r AuthRepository) RenewSession(ctx context.Context, hash []byte, renew func(*application.BrowserSession) (bool, error)) (application.BrowserSession, error) {
	if len(hash) != 32 {
		return application.BrowserSession{}, application.ErrUnauthenticated
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return application.BrowserSession{}, err
	}
	defer tx.Rollback()
	session, err := scanAuthSession(tx.QueryRowContext(ctx, `SELECT token_hash,user_id,created_at_utc,expires_at_utc,token_expires_at_utc,refresh_credentials,last_activity_at_utc
 FROM auth.sessions WHERE token_hash=$1 AND expires_at_utc>clock_timestamp() FOR UPDATE`, hash))
	if err != nil {
		return application.BrowserSession{}, err
	}
	changed, renewErr := renew(&session)
	if errors.Is(renewErr, application.ErrUnauthenticated) {
		if _, err = tx.ExecContext(ctx, `DELETE FROM auth.sessions WHERE token_hash=$1`, hash); err != nil {
			return application.BrowserSession{}, err
		}
	} else if renewErr != nil {
		return application.BrowserSession{}, renewErr
	} else if changed {
		_, err = tx.ExecContext(ctx, `UPDATE auth.sessions SET refresh_credentials=$2,token_expires_at_utc=$3 WHERE token_hash=$1`, hash, session.RefreshCredentials, session.TokenExpiresAt)
		if err != nil {
			return application.BrowserSession{}, err
		}
	}
	// No retry on an uncertain COMMIT; UPDATE cannot resurrect a deleted row.
	if err = tx.Commit(); err != nil {
		return application.BrowserSession{}, err
	}
	if renewErr != nil {
		return application.BrowserSession{}, renewErr
	}
	return session, nil
}

func (r AuthRepository) DeleteSession(ctx context.Context, hash []byte) error {
	if len(hash) != 32 {
		return application.ErrUnauthenticated
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM auth.sessions WHERE token_hash=$1`, hash)
	return err
}

// A conditional update coalesces activity to one write per minute. Its predicate
// rechecks the lock boundary in PostgreSQL; late signals cannot move it forward.
func (r AuthRepository) TouchSession(ctx context.Context, hash []byte) error {
	if len(hash) != 32 {
		return application.ErrUnauthenticated
	}
	result, err := r.db.ExecContext(ctx, `UPDATE auth.sessions SET last_activity_at_utc=clock_timestamp()
 WHERE token_hash=$1 AND expires_at_utc>clock_timestamp()
 AND last_activity_at_utc>clock_timestamp()-interval '30 minutes'
 AND last_activity_at_utc<=clock_timestamp()-interval '1 minute'`, hash)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 1 {
		return nil
	}
	session, err := r.GetSession(ctx, hash)
	if err != nil {
		return err
	}
	if session.Locked() {
		return application.ErrSessionLocked
	}
	return nil
}
