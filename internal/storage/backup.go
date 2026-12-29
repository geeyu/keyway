package storage

import (
	"fmt"
	"os"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

// DBStats reports current SQLite file footprint (including WAL) and active row counts.
func (s *Store) DBStats(sessionVersion int64) (domain.DBStats, error) {
	var st domain.DBStats
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if fi, err := os.Stat(s.path + suffix); err == nil {
			st.FileBytes += fi.Size()
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)

	_ = s.readDB.QueryRow(`SELECT COUNT(*) FROM services`).Scan(&st.Services)
	_ = s.readDB.QueryRow(`SELECT COUNT(*) FROM audit_events`).Scan(&st.AuditEvents)
	_ = s.readDB.QueryRow(`SELECT COUNT(*) FROM sessions WHERE session_version = ? AND revoked_at = '' AND expires_at > ?`, sessionVersion, now).Scan(&st.ActiveSessions)
	_ = s.readDB.QueryRow(`SELECT COUNT(*) FROM passkeys`).Scan(&st.Passkeys)
	_ = s.readDB.QueryRow(`SELECT COUNT(*) FROM access_tokens WHERE expires_at = '' OR expires_at > ?`, now).Scan(&st.ActiveTokens)
	_ = s.readDB.QueryRow(`SELECT COUNT(*) FROM share_links WHERE (expires_at = '' OR expires_at > ?) AND (max_uses = 0 OR used_count < max_uses)`, now).Scan(&st.ActiveShares)
	_ = s.readDB.QueryRow(`SELECT COUNT(*) FROM push_subscriptions`).Scan(&st.PushSubscriptions)
	return st, nil
}

// ExportSQLiteSnapshot writes a transactionally consistent, compacted SQLite backup
// to destPath using parameterized VACUUM INTO (safe while serving live WAL traffic).
// Callers should pass a path inside a 0700 private directory so the file is never
// world-readable during creation.
func (s *Store) ExportSQLiteSnapshot(destPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if destPath == "" {
		return fmt.Errorf("empty backup path")
	}
	_ = os.Remove(destPath)
	if _, err := s.db.Exec(`VACUUM INTO ?`, destPath); err != nil {
		return fmt.Errorf("vacuum into snapshot: %w", err)
	}
	_ = os.Chmod(destPath, 0600)
	return nil
}
