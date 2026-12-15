package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"gorm.io/gorm"
)

type nativeSession struct {
	SID                                           string `gorm:"column:sid"`
	UserID                                        uuid.UUID
	CreatedAtUTC, ExpiresAtUTC, LastActivityAtUTC time.Time
	RevokedAtUTC                                  *time.Time
}

// Session serializes lifecycle changes only; business transactions retain their
// existing authorization and locks. Revoked rows remain as admission tombstones.
func (s *Repo) Session(ctx context.Context, identity support.Identity, action, previous string) error {
	return s.orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var eligible int
		if err := tx.Raw("SELECT count(*) FROM users WHERE id=? AND archived_at_utc IS NULL", identity.SubjectID).Scan(&eligible).Error; err != nil {
			return err
		}
		if eligible != 1 {
			return support.ErrUnauthorized
		}
		sid := identity.SessionID
		if action == "unlock" {
			sid = previous
		}
		if sid == "" {
			return support.ErrUnauthorized
		}
		var row nativeSession
		err := tx.Raw("SELECT * FROM application_sessions WHERE sid=? FOR UPDATE", sid).Scan(&row).Error
		if err != nil {
			return err
		}
		var now time.Time
		if err := tx.Raw("SELECT clock_timestamp()").Scan(&now).Error; err != nil {
			return err
		}
		fresh := time.Unix(identity.AuthenticatedAt, 0)
		if row.SID == "" {
			if action != "session" || fresh.Before(now.Add(-5*time.Minute)) || fresh.After(now.Add(30*time.Second)) {
				return support.ErrUnauthorized
			}
			// ON CONFLICT cannot overwrite a concurrent admission or tombstone.
			result := tx.Exec(`INSERT INTO application_sessions
			(sid,user_id,created_at_utc,expires_at_utc,last_activity_at_utc)
			VALUES (?,?,?,? ,?) ON CONFLICT DO NOTHING`, sid, identity.SubjectID, now, now.Add(12*time.Hour), now)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return support.ErrUnauthorized
			}
			return nil
		}
		if row.UserID != identity.SubjectID {
			return support.ErrUnauthorized
		}
		if action == "logout" {
			return tx.Exec("UPDATE application_sessions SET revoked_at_utc=COALESCE(revoked_at_utc,?) WHERE sid=?", now, sid).Error
		}
		if row.RevokedAtUTC != nil || !now.Before(row.ExpiresAtUTC) {
			return support.ErrUnauthorized
		}
		locked := !now.Before(row.LastActivityAtUTC.Add(30 * time.Minute))
		if action == "unlock" {
			if !locked || identity.SessionID == sid || !fresh.After(row.LastActivityAtUTC.Add(30*time.Minute)) || fresh.Before(now.Add(-5*time.Minute)) || fresh.After(now.Add(30*time.Second)) {
				return support.ErrUnauthorized
			}
			result := tx.Exec(`INSERT INTO application_sessions
			(sid,user_id,created_at_utc,expires_at_utc,last_activity_at_utc)
			VALUES (?,?,?,?,?) ON CONFLICT DO NOTHING`, identity.SessionID, row.UserID, row.CreatedAtUTC, row.ExpiresAtUTC, now)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return support.ErrUnauthorized
			}
			return tx.Exec("UPDATE application_sessions SET revoked_at_utc=? WHERE sid=?", now, sid).Error
		}
		if locked {
			return support.ErrSessionLocked
		}
		if action == "activity" && now.Sub(row.LastActivityAtUTC) >= time.Minute {
			return tx.Exec("UPDATE application_sessions SET last_activity_at_utc=? WHERE sid=?", now, sid).Error
		}
		return nil
	})
}
