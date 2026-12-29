package storage

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	_ "modernc.org/sqlite"
)

const (
	// DBFileName is the SQLite file inside the data directory.
	DBFileName = "keyway.db"

	schemaVersion = 6
	maxAuditRows  = 50000
)

const schemaV4Tables = `
CREATE TABLE IF NOT EXISTS push_subscriptions (
	id           TEXT PRIMARY KEY,
	endpoint     TEXT NOT NULL UNIQUE,
	p256dh       TEXT NOT NULL,
	auth         TEXT NOT NULL,
	device_label TEXT NOT NULL DEFAULT '',
	user_agent   TEXT NOT NULL DEFAULT '',
	created_at   TEXT NOT NULL,
	last_used_at TEXT NOT NULL DEFAULT ''
);
`

const schemaV2Tables = `
CREATE TABLE IF NOT EXISTS sessions (
	id              TEXT PRIMARY KEY,
	session_version INTEGER NOT NULL,
	ip              TEXT NOT NULL DEFAULT '',
	user_agent      TEXT NOT NULL DEFAULT '',
	device_label    TEXT NOT NULL DEFAULT '',
	created_at      TEXT NOT NULL,
	last_seen_at    TEXT NOT NULL,
	expires_at      TEXT NOT NULL,
	revoked_at      TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_sessions_active ON sessions(revoked_at, expires_at);

CREATE TABLE IF NOT EXISTS passkeys (
	id              TEXT PRIMARY KEY,
	name            TEXT NOT NULL,
	credential_id   TEXT NOT NULL UNIQUE,
	credential_json TEXT NOT NULL,
	created_at      TEXT NOT NULL,
	last_used_at    TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS share_links (
	id          TEXT PRIMARY KEY,
	service_id  TEXT NOT NULL,
	name        TEXT NOT NULL DEFAULT '',
	target_path TEXT NOT NULL DEFAULT '',
	token_hash  TEXT NOT NULL UNIQUE,
	allow_ws    INTEGER NOT NULL DEFAULT 1,
	max_uses    INTEGER NOT NULL DEFAULT 0,
	used_count  INTEGER NOT NULL DEFAULT 0,
	expires_at  TEXT NOT NULL,
	created_at  TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_shares_service ON share_links(service_id);
CREATE INDEX IF NOT EXISTS idx_shares_expires ON share_links(expires_at);
`

const schemaV1 = `
CREATE TABLE IF NOT EXISTS owner (
	id              INTEGER PRIMARY KEY CHECK (id = 1),
	username        TEXT NOT NULL DEFAULT 'owner',
	password_hash   TEXT NOT NULL,
	totp_secret     TEXT NOT NULL DEFAULT '',
	session_version INTEGER NOT NULL DEFAULT 1,
	created_at      TEXT NOT NULL,
	updated_at      TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS settings (
	key        TEXT PRIMARY KEY,
	value      TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS services (
	id                   TEXT PRIMARY KEY,
	name                 TEXT NOT NULL,
	description          TEXT NOT NULL DEFAULT '',
	scheme               TEXT NOT NULL DEFAULT 'http',
	host                 TEXT NOT NULL DEFAULT '127.0.0.1',
	port                 INTEGER NOT NULL,
	path                 TEXT NOT NULL UNIQUE,
	backend_path         TEXT NOT NULL DEFAULT '',
	websocket            INTEGER NOT NULL DEFAULT 1,
	preserve_host        INTEGER NOT NULL DEFAULT 0,
	insecure_skip_verify INTEGER NOT NULL DEFAULT 0,
	no_auth              INTEGER NOT NULL DEFAULT 0,
	root_paths           TEXT NOT NULL DEFAULT '[]',
	bw_limit             INTEGER NOT NULL DEFAULT 0,
	category             TEXT NOT NULL DEFAULT '',
	sort_order           INTEGER NOT NULL DEFAULT 0,
	health_path          TEXT NOT NULL DEFAULT '',
	created_at           TEXT NOT NULL,
	updated_at           TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_services_order ON services(sort_order, id);

CREATE TABLE IF NOT EXISTS access_tokens (
	id           TEXT PRIMARY KEY,
	name         TEXT NOT NULL,
	token_hash   TEXT NOT NULL UNIQUE,
	service_id   TEXT NOT NULL DEFAULT '',
	allow_ws     INTEGER NOT NULL DEFAULT 1,
	expires_at   TEXT NOT NULL DEFAULT '',
	last_used_at TEXT NOT NULL DEFAULT '',
	created_at   TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_tokens_service ON access_tokens(service_id);

CREATE TABLE IF NOT EXISTS audit_events (
	id     INTEGER PRIMARY KEY AUTOINCREMENT,
	ts     TEXT NOT NULL,
	action TEXT NOT NULL,
	target TEXT NOT NULL DEFAULT '',
	result TEXT NOT NULL,
	ip     TEXT NOT NULL DEFAULT '',
	detail TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_audit_ts ON audit_events(ts DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_audit_action_ts ON audit_events(action, ts DESC);
`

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

	writeDSN := dbPath + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)"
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
// sessions and long-expired shares, and updates SQLite query planner statistics.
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

func (s *Store) migrate() error {
	var current int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&current); err != nil {
		return fmt.Errorf("read user_version: %w", err)
	}
	if current > schemaVersion {
		return fmt.Errorf("database schema version %d is newer than supported version %d", current, schemaVersion)
	}
	if current > 0 && current < schemaVersion {
		if err := s.backupBeforeMigration(schemaVersion); err != nil {
			return fmt.Errorf("pre-migration backup: %w", err)
		}
	}
	if current < 1 {
		tx, err := s.db.Begin()
		if err != nil {
			return fmt.Errorf("begin migration v1: %w", err)
		}
		if _, err := tx.Exec(schemaV1); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply schema v1: %w", err)
		}
		if _, err := tx.Exec(`PRAGMA user_version = 1`); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("set user_version: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration v1: %w", err)
		}
		current = 1
	}
	if current < 2 {
		hasIcon, err := s.hasColumn("services", "icon")
		if err != nil {
			return fmt.Errorf("check services.icon column: %w", err)
		}
		tx, err := s.db.Begin()
		if err != nil {
			return fmt.Errorf("begin migration v2: %w", err)
		}
		if !hasIcon {
			if _, err := tx.Exec(`ALTER TABLE services ADD COLUMN icon TEXT NOT NULL DEFAULT ''`); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("add services.icon: %w", err)
			}
		}
		if _, err := tx.Exec(schemaV2Tables); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply schema v2: %w", err)
		}
		if _, err := tx.Exec(`PRAGMA user_version = 2`); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("set user_version=2: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration v2: %w", err)
		}
		current = 2
	}
	if current < 3 {
		hasAccessMode, err := s.hasColumn("services", "access_mode")
		if err != nil {
			return fmt.Errorf("check services.access_mode column: %w", err)
		}
		tx, err := s.db.Begin()
		if err != nil {
			return fmt.Errorf("begin migration v3: %w", err)
		}
		if !hasAccessMode {
			if _, err := tx.Exec(`ALTER TABLE services ADD COLUMN access_mode TEXT NOT NULL DEFAULT ''`); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("add services.access_mode: %w", err)
			}
		}
		if _, err := tx.Exec(`UPDATE services SET access_mode = CASE WHEN no_auth != 0 THEN 'public' ELSE 'private' END WHERE access_mode = ''`); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("backfill services.access_mode: %w", err)
		}
		if _, err := tx.Exec(`PRAGMA user_version = 3`); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("set user_version=3: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration v3: %w", err)
		}
		current = 3
	}
	if current < 4 {
		tx, err := s.db.Begin()
		if err != nil {
			return fmt.Errorf("begin migration v4: %w", err)
		}
		if _, err := tx.Exec(schemaV4Tables); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply schema v4: %w", err)
		}
		if _, err := tx.Exec(`PRAGMA user_version = 4`); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("set user_version=4: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration v4: %w", err)
		}
		current = 4
	}
	if current < 5 {
		hasTargetPath, err := s.hasColumn("share_links", "target_path")
		if err != nil {
			return fmt.Errorf("check share_links.target_path column: %w", err)
		}
		tx, err := s.db.Begin()
		if err != nil {
			return fmt.Errorf("begin migration v5: %w", err)
		}
		if !hasTargetPath {
			if _, err := tx.Exec(`ALTER TABLE share_links ADD COLUMN target_path TEXT NOT NULL DEFAULT ''`); err != nil {
				_ = tx.Rollback()
				return fmt.Errorf("add share_links.target_path: %w", err)
			}
		}
		if _, err := tx.Exec(`PRAGMA user_version = 5`); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("set user_version=5: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration v5: %w", err)
		}
		current = 5
	}
	if current < 6 {
		tx, err := s.db.Begin()
		if err != nil {
			return fmt.Errorf("begin migration v6: %w", err)
		}
		if _, err := tx.Exec(`
CREATE TABLE share_links_v6 (
	id            TEXT PRIMARY KEY,
	name          TEXT NOT NULL DEFAULT '',
	slug          TEXT NOT NULL DEFAULT '',
	target_type   TEXT NOT NULL DEFAULT 'service',
	service_id    TEXT NOT NULL DEFAULT '',
	target_path   TEXT NOT NULL DEFAULT '',
	target_url    TEXT NOT NULL DEFAULT '',
	network       TEXT NOT NULL DEFAULT 'public',
	gate          TEXT NOT NULL DEFAULT 'secret',
	capability    TEXT NOT NULL DEFAULT 'readonly',
	token_hash    TEXT NOT NULL UNIQUE,
	passcode_hash TEXT NOT NULL DEFAULT '',
	max_uses      INTEGER NOT NULL DEFAULT 0,
	used_count    INTEGER NOT NULL DEFAULT 0,
	expires_at    TEXT NOT NULL DEFAULT '',
	created_at    TEXT NOT NULL
);

INSERT INTO share_links_v6 (
	id, name, slug, target_type, service_id, target_path, target_url,
	network, gate, capability, token_hash, passcode_hash, max_uses, used_count, expires_at, created_at
)
SELECT
	id, name, '', 'service', service_id, target_path, '',
	'public', 'secret',
	CASE WHEN allow_ws != 0 THEN 'realtime' ELSE 'readonly' END,
	token_hash, '', max_uses, used_count, expires_at, created_at
FROM share_links;

DROP TABLE share_links;
ALTER TABLE share_links_v6 RENAME TO share_links;

CREATE INDEX IF NOT EXISTS idx_shares_service ON share_links(service_id);
CREATE INDEX IF NOT EXISTS idx_shares_expires ON share_links(expires_at);
CREATE UNIQUE INDEX IF NOT EXISTS idx_shares_slug ON share_links(slug) WHERE slug != '';
`); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration v6: %w", err)
		}
		if _, err := tx.Exec(`PRAGMA user_version = 6`); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("set user_version=6: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration v6: %w", err)
		}
	}
	return nil
}

// backupBeforeMigration snapshots the live SQLite database into
// <dbPath>.pre-v<targetVersion>.bak (mode 0600) before applying schema upgrades.
// If the backup file already exists, it is left untouched.
func (s *Store) backupBeforeMigration(targetVersion int) error {
	if s.path == "" || s.path == ":memory:" {
		return nil
	}
	bakPath := fmt.Sprintf("%s.pre-v%d.bak", s.path, targetVersion)
	if _, err := os.Stat(bakPath); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}

	tmpPath := bakPath + ".tmp"
	_ = os.Remove(tmpPath)
	escaped := strings.ReplaceAll(tmpPath, "'", "''")
	if _, err := s.db.Exec(`VACUUM INTO '` + escaped + `'`); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("vacuum into %s: %w", bakPath, err)
	}
	if err := os.Chmod(tmpPath, 0600); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("chmod %s: %w", bakPath, err)
	}
	if err := os.Rename(tmpPath, bakPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename %s: %w", bakPath, err)
	}
	return nil
}

func (s *Store) hasColumn(table, column string) (bool, error) {
	rows, err := s.db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			cid     int
			name    string
			colType string
			notNull int
			dflt    sql.NullString
			pk      int
		)
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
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
	_, err = s.db.Exec(
		`INSERT OR REPLACE INTO settings (key, value, updated_at) VALUES ('session_secret', ?, ?)`,
		hex.EncodeToString(raw), now,
	)
	if err != nil {
		return fmt.Errorf("persist session_secret: %w", err)
	}
	return nil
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
	if _, err := tx.Exec(`INSERT OR REPLACE INTO settings (key, value, updated_at) VALUES ('vapid_public_key', ?, ?)`, pubKey, now); err != nil {
		return fmt.Errorf("persist vapid_public_key: %w", err)
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO settings (key, value, updated_at) VALUES ('vapid_private_key', ?, ?)`, privKey, now); err != nil {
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
