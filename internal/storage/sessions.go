package storage

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

// CreateSession persists a new device session row in SQLite and returns it.
func (s *Store) CreateSession(sessionVersion int64, ip, userAgent, deviceLabel string, ttlSeconds int) (domain.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if ttlSeconds <= 0 {
		ttlSeconds = domain.DefaultSessionTTL
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return domain.Session{}, fmt.Errorf("generate session id: %w", err)
	}
	now := time.Now().UTC()
	exp := now.Add(time.Duration(ttlSeconds) * time.Second)
	sess := domain.Session{
		ID:             hex.EncodeToString(raw),
		SessionVersion: sessionVersion,
		IP:             ip,
		UserAgent:      truncateStr(userAgent, 300),
		DeviceLabel:    truncateStr(deviceLabel, 120),
		CreatedAt:      now,
		LastSeenAt:     now,
		ExpiresAt:      exp,
	}

	_, err := s.db.Exec(`
		INSERT INTO sessions (id, session_version, ip, user_agent, device_label, created_at, last_seen_at, expires_at, revoked_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, '')`,
		sess.ID, sess.SessionVersion, sess.IP, sess.UserAgent, sess.DeviceLabel,
		now.Format(time.RFC3339), now.Format(time.RFC3339), exp.Format(time.RFC3339),
	)
	if err != nil {
		return domain.Session{}, fmt.Errorf("insert session: %w", err)
	}
	// Best-effort cleanup of stale expired/revoked sessions (>30 days old).
	cutoff := now.Add(-30 * 24 * time.Hour).Format(time.RFC3339)
	_, _ = s.db.Exec(`DELETE FROM sessions WHERE expires_at < ? OR (revoked_at != '' AND revoked_at < ?)`, cutoff, cutoff)
	return sess, nil
}

// IsSessionActive reports whether a tracked session ID exists, matches version,
// has not been revoked, and has not expired.
func (s *Store) IsSessionActive(id string, sessionVersion int64) (bool, error) {
	if id == "" {
		return false, nil
	}
	var (
		ver       int64
		expiresAt string
		revokedAt string
	)
	err := s.readDB.QueryRow(
		`SELECT session_version, expires_at, revoked_at FROM sessions WHERE id = ?`,
		id,
	).Scan(&ver, &expiresAt, &revokedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check session %s: %w", id, err)
	}
	if revokedAt != "" || ver != sessionVersion {
		return false, nil
	}
	exp := parseTime(expiresAt)
	return !exp.IsZero() && time.Now().UTC().Before(exp), nil
}

// TouchSession updates last_seen_at (and extends expires_at when newExpiry is non-zero).
func (s *Store) TouchSession(id, ip string, newExpiry time.Time) error {
	if id == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC().Format(time.RFC3339)
	if !newExpiry.IsZero() {
		_, err := s.db.Exec(
			`UPDATE sessions SET last_seen_at = ?, ip = CASE WHEN ? != '' THEN ? ELSE ip END, expires_at = ? WHERE id = ? AND revoked_at = ''`,
			now, ip, ip, newExpiry.UTC().Format(time.RFC3339), id,
		)
		return err
	}
	_, err := s.db.Exec(
		`UPDATE sessions SET last_seen_at = ?, ip = CASE WHEN ? != '' THEN ? ELSE ip END WHERE id = ? AND revoked_at = ''`,
		now, ip, ip, id,
	)
	return err
}

// ListActiveSessions returns all non-revoked, non-expired sessions for the current version.
func (s *Store) ListActiveSessions(sessionVersion int64) ([]domain.Session, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	rows, err := s.readDB.Query(`
		SELECT id, session_version, ip, user_agent, device_label, created_at, last_seen_at, expires_at
		FROM sessions
		WHERE session_version = ? AND revoked_at = '' AND expires_at > ?
		ORDER BY last_seen_at DESC, created_at DESC`,
		sessionVersion, now,
	)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Session, 0)
	for rows.Next() {
		var (
			sess    domain.Session
			created string
			seen    string
			expires string
		)
		if err := rows.Scan(
			&sess.ID, &sess.SessionVersion, &sess.IP, &sess.UserAgent, &sess.DeviceLabel,
			&created, &seen, &expires,
		); err != nil {
			return nil, err
		}
		sess.CreatedAt = parseTime(created)
		sess.LastSeenAt = parseTime(seen)
		sess.ExpiresAt = parseTime(expires)
		out = append(out, sess)
	}
	return out, rows.Err()
}

// RevokeSession marks a single device session revoked.
func (s *Store) RevokeSession(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(`UPDATE sessions SET revoked_at = ? WHERE id = ? AND revoked_at = ''`, now, id)
	if err != nil {
		return fmt.Errorf("revoke session %s: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: session %s", domain.ErrNotFound, id)
	}
	return nil
}

// ClearTrackedSessions marks all currently open sessions revoked (used on global revoke/password change).
func (s *Store) ClearTrackedSessions() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.Exec(`UPDATE sessions SET revoked_at = ? WHERE revoked_at = ''`, now)
	return err
}

func truncateStr(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}
