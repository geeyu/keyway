package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

// GetOwner returns the singleton owner record, or (nil, nil) if not yet initialized.
func (s *Store) GetOwner() (*domain.Owner, error) {
	var (
		o       domain.Owner
		created string
		updated string
	)
	err := s.readDB.QueryRow(`
		SELECT username, password_hash, totp_secret, session_version, created_at, updated_at
		FROM owner WHERE id = 1`,
	).Scan(&o.Username, &o.PasswordHash, &o.TOTPSecret, &o.SessionVersion, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get owner: %w", err)
	}
	o.CreatedAt = parseTime(created)
	o.UpdatedAt = parseTime(updated)
	return &o, nil
}

// InitOwner creates the singleton owner account. Fails with domain.ErrAlreadySetup
// if an owner already exists.
func (s *Store) InitOwner(username, passwordHash, totpSecret string) (*domain.Owner, error) {
	if !domain.IsValidUsername(username) {
		return nil, fmt.Errorf("%w: invalid username %q", domain.ErrInvalidInput, username)
	}
	if passwordHash == "" {
		return nil, fmt.Errorf("%w: password hash required", domain.ErrInvalidInput)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339)

	res, err := s.db.Exec(`
		INSERT OR IGNORE INTO owner (id, username, password_hash, totp_secret, session_version, created_at, updated_at)
		VALUES (1, ?, ?, ?, 1, ?, ?)`,
		username, passwordHash, totpSecret, nowStr, nowStr,
	)
	if err != nil {
		return nil, fmt.Errorf("init owner: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, domain.ErrAlreadySetup
	}
	return &domain.Owner{
		Username:       username,
		PasswordHash:   passwordHash,
		TOTPSecret:     totpSecret,
		SessionVersion: 1,
		CreatedAt:      now,
		UpdatedAt:      now,
	}, nil
}

// UpdateOwnerPassword updates the password hash and atomically increments
// session_version so all previously issued sessions are immediately revoked.
// Returns the new session_version.
func (s *Store) UpdateOwnerPassword(passwordHash string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := tx.Exec(`
		UPDATE owner SET password_hash = ?, session_version = session_version + 1, updated_at = ?
		WHERE id = 1`,
		passwordHash, now,
	)
	if err != nil {
		return 0, fmt.Errorf("update owner password: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, domain.ErrNotFound
	}
	if _, err := tx.Exec(`UPDATE sessions SET revoked_at = ? WHERE revoked_at = ''`, now); err != nil {
		return 0, fmt.Errorf("revoke sessions on password update: %w", err)
	}
	var ver int64
	if err := tx.QueryRow(`SELECT session_version FROM owner WHERE id = 1`).Scan(&ver); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return ver, nil
}

// UpdateOwnerTOTP updates the TOTP secret. When bumpSession is true (e.g. CLI
// reset or rotation), session_version is incremented and all tracked sessions are
// atomically revoked inside the same transaction.
func (s *Store) UpdateOwnerTOTP(totpSecret string, bumpSession bool) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339)
	query := `UPDATE owner SET totp_secret = ?, updated_at = ? WHERE id = 1`
	if bumpSession {
		query = `UPDATE owner SET totp_secret = ?, session_version = session_version + 1, updated_at = ? WHERE id = 1`
	}
	res, err := tx.Exec(query, totpSecret, now)
	if err != nil {
		return 0, fmt.Errorf("update owner totp: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, domain.ErrNotFound
	}
	if bumpSession {
		if _, err := tx.Exec(`UPDATE sessions SET revoked_at = ? WHERE revoked_at = ''`, now); err != nil {
			return 0, fmt.Errorf("revoke sessions on totp update: %w", err)
		}
	}
	var ver int64
	if err := tx.QueryRow(`SELECT session_version FROM owner WHERE id = 1`).Scan(&ver); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return ver, nil
}

// RevokeAllSessions atomically increments session_version and revokes all tracked
// device sessions so every active browser session and pending 2FA cookie is invalidated.
func (s *Store) RevokeAllSessions() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := tx.Exec(`UPDATE owner SET session_version = session_version + 1, updated_at = ? WHERE id = 1`, now)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, domain.ErrNotFound
	}
	if _, err := tx.Exec(`UPDATE sessions SET revoked_at = ? WHERE revoked_at = ''`, now); err != nil {
		return 0, fmt.Errorf("revoke tracked sessions: %w", err)
	}
	var ver int64
	if err := tx.QueryRow(`SELECT session_version FROM owner WHERE id = 1`).Scan(&ver); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return ver, nil
}
