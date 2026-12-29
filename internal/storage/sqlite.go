package storage

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	_ "modernc.org/sqlite"
)

const (
	// DBFileName is the SQLite file inside the data directory.
	DBFileName = "keyway.db"

	maxAuditRows    = 50000
	auditTimeLayout = "2006-01-02T15:04:05.000000000Z"
)

// Store is the single SQLite-backed persistence store for Keyway.
// Writes are serialized on db (MaxOpenConns=1) under mu, while concurrent reads
// use a separate read-only WAL connection pool (readDB) so traffic never blocks
// behind write transactions.
type Store struct {
	db     *sql.DB
	readDB *sql.DB
	path   string
	mu     sync.Mutex
	closed bool
	audits int64 // write counter for periodic retention pruning
}

// Open opens or creates <dataDir>/keyway.db with strict 0600 permissions,
// applies versioned migrations, and ensures a session secret exists.
func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	dbPath := filepath.Join(dataDir, DBFileName)
	// Pre-create with 0600 so secrets (password_hash, totp_secret, session_secret)
	// are never readable by other local users even briefly.
	if f, err := os.OpenFile(dbPath, os.O_CREATE|os.O_RDWR, 0600); err == nil {
		f.Close()
		_ = os.Chmod(dbPath, 0600)
	}

	writeDSN := dbPath + "?_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", writeDSN)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// Single writer connection serializes writes and avoids SQLITE_BUSY.
	db.SetMaxOpenConns(1)

	s := &Store{db: db, readDB: db, path: dbPath}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.ensureSessionSecret(); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.ensureVAPIDKeys(); err != nil {
		db.Close()
		return nil, err
	}

	// Open a dedicated read-only WAL connection pool after migrations so concurrent
	// lookups (proxy auth, share resolution, audit queries) never contend on the writer.
	readDSN := dbPath + "?_pragma=busy_timeout(5000)&_pragma=query_only(1)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)"
	rdb, err := sql.Open("sqlite", readDSN)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("open sqlite read pool: %w", err)
	}
	rdb.SetMaxOpenConns(4)
	rdb.SetMaxIdleConns(4)
	if err := rdb.Ping(); err != nil {
		rdb.Close()
		db.Close()
		return nil, fmt.Errorf("ping sqlite read pool: %w", err)
	}
	s.readDB = rdb
	return s, nil
}

// Path returns the filesystem path of the SQLite database file.
func (s *Store) Path() string { return s.path }

// Close checkpoints WAL cleanly and closes both reader and writer pools.
// Handles are left non-nil so any racing caller observes sql.ErrConnDone rather
// than a nil-pointer dereference.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	var rerr error
	if s.readDB != nil && s.readDB != s.db {
		rerr = s.readDB.Close()
	}
	_, _ = s.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	werr := s.db.Close()
	if werr != nil {
		return werr
	}
	return rerr
}

// RunMaintenance performs periodic low-priority cleanup of stale expired/revoked
// sessions, long-expired shares, and excess audit events, and updates SQLite query planner stats.
func (s *Store) RunMaintenance() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	now := time.Now().UTC()
	sessCutoff := now.Add(-30 * 24 * time.Hour).Format(time.RFC3339)
	_, _ = s.db.Exec(`DELETE FROM sessions WHERE expires_at < ? OR (revoked_at != '' AND revoked_at < ?)`, sessCutoff, sessCutoff)
	shareCutoff := now.Add(-7 * 24 * time.Hour).Format(time.RFC3339)
	_, _ = s.db.Exec(`DELETE FROM share_links WHERE expires_at != '' AND expires_at <= ?`, shareCutoff)
	_, _ = s.db.Exec(`
		DELETE FROM audit_events WHERE id < (
			SELECT id FROM audit_events ORDER BY id DESC LIMIT 1 OFFSET ?
		)`, maxAuditRows-1)
	_, _ = s.db.Exec(`PRAGMA optimize`)
}

// DataVersion returns SQLite's PRAGMA data_version, which increments whenever
// another process (such as a CLI command) commits a write to the database.
func (s *Store) DataVersion() (int64, error) {
	var v int64
	if err := s.db.QueryRow(`PRAGMA data_version`).Scan(&v); err != nil {
		return 0, err
	}
	return v, nil
}

func (s *Store) ensureSessionSecret() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var existing string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = 'session_secret'`).Scan(&existing)
	if err == nil && existing != "" {
		return nil
	}
	if err != nil && err != sql.ErrNoRows {
		return fmt.Errorf("check session_secret: %w", err)
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return fmt.Errorf("generate session_secret: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin session_secret persist: %w", err)
	}
	defer tx.Rollback()
	var current string
	if err := tx.QueryRow(`SELECT value FROM settings WHERE key = 'session_secret'`).Scan(&current); err == nil && current != "" {
		return nil
	}
	if _, err := tx.Exec(
		`INSERT OR IGNORE INTO settings (key, value, updated_at) VALUES ('session_secret', ?, ?)`,
		hex.EncodeToString(raw), now,
	); err != nil {
		return fmt.Errorf("persist session_secret: %w", err)
	}
	return tx.Commit()
}

func (s *Store) ensureVAPIDKeys() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var pub, priv string
	_ = s.db.QueryRow(`SELECT value FROM settings WHERE key = 'vapid_public_key'`).Scan(&pub)
	_ = s.db.QueryRow(`SELECT value FROM settings WHERE key = 'vapid_private_key'`).Scan(&priv)
	if pub != "" && priv != "" {
		return nil
	}

	privKey, pubKey, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		return fmt.Errorf("generate vapid keys: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin vapid persist: %w", err)
	}
	defer tx.Rollback()
	var curPub, curPriv string
	_ = tx.QueryRow(`SELECT value FROM settings WHERE key = 'vapid_public_key'`).Scan(&curPub)
	_ = tx.QueryRow(`SELECT value FROM settings WHERE key = 'vapid_private_key'`).Scan(&curPriv)
	if curPub != "" && curPriv != "" {
		return nil
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO settings (key, value, updated_at) VALUES ('vapid_public_key', ?, ?)`, pubKey, now); err != nil {
		return fmt.Errorf("persist vapid_public_key: %w", err)
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO settings (key, value, updated_at) VALUES ('vapid_private_key', ?, ?)`, privKey, now); err != nil {
		return fmt.Errorf("persist vapid_private_key: %w", err)
	}
	return tx.Commit()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t
	}
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

func parseOptTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	t := parseTime(s)
	if t.IsZero() {
		return nil
	}
	return &t
}
