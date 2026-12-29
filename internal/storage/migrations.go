package storage

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
)

// SchemaVersion is the latest SQLite PRAGMA user_version managed by Keyway.
const SchemaVersion = 7

const schemaVersion = SchemaVersion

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

	applyStep := func(target int, fn func(tx *sql.Tx) error) error {
		tx, err := s.db.Begin()
		if err != nil {
			return fmt.Errorf("begin migration v%d: %w", target, err)
		}
		defer tx.Rollback()

		var live int
		if err := tx.QueryRow(`PRAGMA user_version`).Scan(&live); err != nil {
			return fmt.Errorf("read user_version in v%d tx: %w", target, err)
		}
		if live >= target {
			current = live
			return nil
		}
		if err := fn(tx); err != nil {
			return err
		}
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, target)); err != nil {
			return fmt.Errorf("set user_version=%d: %w", target, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration v%d: %w", target, err)
		}
		current = target
		return nil
	}

	if current < 1 {
		if err := applyStep(1, func(tx *sql.Tx) error {
			if _, err := tx.Exec(schemaV1); err != nil {
				return fmt.Errorf("apply schema v1: %w", err)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	if current < 2 {
		if err := applyStep(2, func(tx *sql.Tx) error {
			hasIcon, err := hasColumnTx(tx, "services", "icon")
			if err != nil {
				return fmt.Errorf("check services.icon column: %w", err)
			}
			if !hasIcon {
				if _, err := tx.Exec(`ALTER TABLE services ADD COLUMN icon TEXT NOT NULL DEFAULT ''`); err != nil {
					return fmt.Errorf("add services.icon: %w", err)
				}
			}
			if _, err := tx.Exec(schemaV2Tables); err != nil {
				return fmt.Errorf("apply schema v2: %w", err)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	if current < 3 {
		if err := applyStep(3, func(tx *sql.Tx) error {
			hasAccessMode, err := hasColumnTx(tx, "services", "access_mode")
			if err != nil {
				return fmt.Errorf("check services.access_mode column: %w", err)
			}
			if !hasAccessMode {
				if _, err := tx.Exec(`ALTER TABLE services ADD COLUMN access_mode TEXT NOT NULL DEFAULT ''`); err != nil {
					return fmt.Errorf("add services.access_mode: %w", err)
				}
			}
			if _, err := tx.Exec(`UPDATE services SET access_mode = CASE WHEN no_auth != 0 THEN 'public' ELSE 'private' END WHERE access_mode = ''`); err != nil {
				return fmt.Errorf("backfill services.access_mode: %w", err)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	if current < 4 {
		if err := applyStep(4, func(tx *sql.Tx) error {
			if _, err := tx.Exec(schemaV4Tables); err != nil {
				return fmt.Errorf("apply schema v4: %w", err)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	if current < 5 {
		if err := applyStep(5, func(tx *sql.Tx) error {
			hasTargetPath, err := hasColumnTx(tx, "share_links", "target_path")
			if err != nil {
				return fmt.Errorf("check share_links.target_path column: %w", err)
			}
			if !hasTargetPath {
				if _, err := tx.Exec(`ALTER TABLE share_links ADD COLUMN target_path TEXT NOT NULL DEFAULT ''`); err != nil {
					return fmt.Errorf("add share_links.target_path: %w", err)
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	if current < 6 {
		if err := applyStep(6, func(tx *sql.Tx) error {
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
				return fmt.Errorf("apply migration v6: %w", err)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	if current < 7 {
		if err := applyStep(7, func(tx *sql.Tx) error {
			// Normalize pre-v7 variable-length RFC3339Nano audit timestamps into
			// fixed-width 9-digit nanosecond UTC strings so lexicographical ORDER BY ts DESC
			// and ts >= ? range queries are strictly exact across migrated and new rows.
			type row struct {
				id int64
				ts string
			}
			rows, err := tx.Query(`SELECT id, ts FROM audit_events WHERE length(ts) != 30`)
			if err != nil {
				return fmt.Errorf("scan legacy audit timestamps: %w", err)
			}
			var legacy []row
			for rows.Next() {
				var r row
				if err := rows.Scan(&r.id, &r.ts); err != nil {
					_ = rows.Close()
					return fmt.Errorf("read legacy audit timestamp: %w", err)
				}
				legacy = append(legacy, r)
			}
			if err := rows.Err(); err != nil {
				_ = rows.Close()
				return err
			}
			_ = rows.Close()

			if len(legacy) > 0 {
				stmt, err := tx.Prepare(`UPDATE audit_events SET ts = ? WHERE id = ?`)
				if err != nil {
					return fmt.Errorf("prepare audit timestamp normalize: %w", err)
				}
				defer stmt.Close()
				for _, r := range legacy {
					if parsed := parseTime(r.ts); !parsed.IsZero() {
						if _, err := stmt.Exec(parsed.UTC().Format(auditTimeLayout), r.id); err != nil {
							return fmt.Errorf("normalize audit timestamp id=%d: %w", r.id, err)
						}
					}
				}
			}

			if _, err := tx.Exec(`
DROP INDEX IF EXISTS idx_audit_action_ts;
CREATE INDEX IF NOT EXISTS idx_audit_action_ts ON audit_events(action, ts DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_audit_result_ts ON audit_events(result, ts DESC, id DESC);
`); err != nil {
				return fmt.Errorf("apply migration v7: %w", err)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// backupBeforeMigration snapshots the live SQLite database into
// <dbPath>.pre-v<targetVersion>.bak (mode 0600) before applying schema upgrades.
// Uses a unique temp file inside the 0700 data directory so concurrent openers
// never collide on a shared .tmp path.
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

	tmpFile, err := os.CreateTemp(filepath.Dir(s.path), fmt.Sprintf("keyway-pre-v%d-*.tmp", targetVersion))
	if err != nil {
		return fmt.Errorf("create temp backup file: %w", err)
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()
	_ = os.Remove(tmpPath)
	defer os.Remove(tmpPath)

	if _, err := s.db.Exec(`VACUUM INTO ?`, tmpPath); err != nil {
		return fmt.Errorf("vacuum into %s: %w", bakPath, err)
	}
	if err := os.Chmod(tmpPath, 0600); err != nil {
		return fmt.Errorf("chmod %s: %w", bakPath, err)
	}
	if err := os.Rename(tmpPath, bakPath); err != nil {
		return fmt.Errorf("rename %s: %w", bakPath, err)
	}
	return nil
}

func hasColumnTx(tx *sql.Tx, table, column string) (bool, error) {
	rows, err := tx.Query(`PRAGMA table_info(` + table + `)`)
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
