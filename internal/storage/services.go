package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

const serviceCols = `
	id, name, description, scheme, host, port, path, backend_path,
	websocket, preserve_host, insecure_skip_verify, no_auth, access_mode,
	root_paths, bw_limit, category, sort_order, health_path, icon,
	created_at, updated_at`

// ListServices returns all services ordered by sort_order, id.
func (s *Store) ListServices() ([]domain.Service, error) {
	rows, err := s.readDB.Query(`SELECT ` + serviceCols + ` FROM services ORDER BY sort_order ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list services: %w", err)
	}
	defer rows.Close()
	return scanServices(rows)
}

// GetService returns a single service by ID, or (nil, nil) if not found.
func (s *Store) GetService(id string) (*domain.Service, error) {
	row := s.readDB.QueryRow(`SELECT `+serviceCols+` FROM services WHERE id = ?`, id)
	svc, err := scanServiceRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get service %s: %w", id, err)
	}
	return &svc, nil
}

// ResolveService finds a service by exact ID first, then by normalized proxy path slug
// (accepting "reports", "/reports", or "/p/reports/"). Returns (nil, nil) if not found.
func (s *Store) ResolveService(idOrPath string) (*domain.Service, error) {
	key := strings.TrimSpace(idOrPath)
	if key == "" {
		return nil, nil
	}
	if svc, err := s.GetService(key); err != nil || svc != nil {
		return svc, err
	}
	p := key
	if strings.HasPrefix(p, domain.ProxyPrefix+"/") {
		p = strings.TrimPrefix(p, domain.ProxyPrefix)
	}
	p = "/" + strings.Trim(p, "/")
	if p == "/" {
		return nil, nil
	}
	row := s.readDB.QueryRow(`SELECT `+serviceCols+` FROM services WHERE path = ?`, p)
	svc, err := scanServiceRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("resolve service %s: %w", idOrPath, err)
	}
	return &svc, nil
}

// AddService validates, assigns ID/path/sort_order, and inserts a service in a transaction.
// Slow network/DNS validation and selfCheck always run off-lock before entering SQLite.
func (s *Store) AddService(svc domain.Service, selfCheck domain.HostCheckFunc) (domain.Service, error) {
	sc := strings.ToLower(strings.TrimSpace(svc.Scheme))
	if sc == "" {
		sc = "http"
	}
	if sc != domain.SchemeStatic {
		host := strings.TrimSpace(svc.Host)
		if host == "" {
			host = "127.0.0.1"
		}
		if err := domain.ValidateHost(host); err != nil {
			return domain.Service{}, err
		}
		if svc.Port < 1 || svc.Port > 65535 {
			return domain.Service{}, fmt.Errorf("%w: port must be between 1 and 65535", domain.ErrInvalidInput)
		}
		if selfCheck != nil {
			if err := selfCheck(host, svc.Port); err != nil {
				return domain.Service{}, err
			}
			selfCheck = nil
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return domain.Service{}, err
	}
	defer tx.Rollback()

	existing, err := listServicesTx(tx)
	if err != nil {
		return domain.Service{}, err
	}
	prepared, err := domain.PrepareNewService(existing, svc, selfCheck)
	if err != nil {
		return domain.Service{}, err
	}

	now := time.Now().UTC()
	prepared.CreatedAt = now
	prepared.UpdatedAt = now
	rpJSON, err := encodeJSONStrings(prepared.RootPaths)
	if err != nil {
		return domain.Service{}, err
	}

	_, err = tx.Exec(`
		INSERT INTO services (`+serviceCols+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		prepared.ID, prepared.Name, prepared.Description, prepared.Scheme,
		prepared.Host, prepared.Port, prepared.Path, prepared.BackendPath,
		boolToInt(prepared.WebSocket), boolToInt(prepared.PreserveHost),
		boolToInt(prepared.InsecureSkipVerify), boolToInt(prepared.NoAuth),
		string(prepared.EffectiveAccessMode()),
		rpJSON, prepared.BWLimit, prepared.Category, prepared.SortOrder,
		prepared.HealthPath, prepared.Icon, now.Format(time.RFC3339), now.Format(time.RFC3339),
	)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return domain.Service{}, fmt.Errorf("%w: service path %s is already in use", domain.ErrConflict, prepared.Path)
		}
		return domain.Service{}, fmt.Errorf("insert service: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return domain.Service{}, err
	}
	return prepared, nil
}

// UpdateService validates and persists a partial update to an existing service.
// Slow network/DNS host checks and selfCheck always run off-lock before entering the write tx.
func (s *Store) UpdateService(id string, patch domain.ServicePatch, selfCheck domain.HostCheckFunc) (domain.Service, error) {
	var (
		checkedHost string
		checkedPort int
		preChecked  bool
	)
	if patch.Host != nil || patch.Port != nil || patch.Scheme != nil || selfCheck != nil {
		cur, err := s.GetService(id)
		if err != nil {
			return domain.Service{}, err
		}
		if cur == nil {
			return domain.Service{}, fmt.Errorf("%w: service %s", domain.ErrNotFound, id)
		}
		sc := cur.Scheme
		if patch.Scheme != nil {
			sc = strings.ToLower(strings.TrimSpace(*patch.Scheme))
		}
		if sc != domain.SchemeStatic {
			host := cur.Host
			if patch.Host != nil {
				host = strings.TrimSpace(*patch.Host)
			}
			port := cur.Port
			if patch.Port != nil {
				port = *patch.Port
			}
			if host != "" {
				if err := domain.ValidateHost(host); err != nil {
					return domain.Service{}, err
				}
			}
			if selfCheck != nil && host != "" && port >= 1 && port <= 65535 {
				if err := selfCheck(host, port); err != nil {
					return domain.Service{}, err
				}
				checkedHost = host
				checkedPort = port
				preChecked = true
			}
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return domain.Service{}, err
	}
	defer tx.Rollback()

	existing, err := listServicesTx(tx)
	if err != nil {
		return domain.Service{}, err
	}
	txCheck := selfCheck
	if preChecked {
		txCheck = func(host string, port int) error {
			if host == checkedHost && port == checkedPort {
				return nil
			}
			return selfCheck(host, port)
		}
	}
	updated, err := domain.ApplyServicePatch(existing, id, patch, txCheck)
	if err != nil {
		return domain.Service{}, err
	}

	now := time.Now().UTC()
	updated.UpdatedAt = now
	rpJSON, err := encodeJSONStrings(updated.RootPaths)
	if err != nil {
		return domain.Service{}, err
	}

	res, err := tx.Exec(`
		UPDATE services SET
			name = ?, description = ?, scheme = ?, host = ?, port = ?, path = ?,
			backend_path = ?, websocket = ?, preserve_host = ?, insecure_skip_verify = ?,
			no_auth = ?, access_mode = ?, root_paths = ?, bw_limit = ?, category = ?, health_path = ?, icon = ?, updated_at = ?
		WHERE id = ?`,
		updated.Name, updated.Description, updated.Scheme, updated.Host, updated.Port, updated.Path,
		updated.BackendPath, boolToInt(updated.WebSocket), boolToInt(updated.PreserveHost),
		boolToInt(updated.InsecureSkipVerify), boolToInt(updated.NoAuth), string(updated.EffectiveAccessMode()), rpJSON,
		updated.BWLimit, updated.Category, updated.HealthPath, updated.Icon, now.Format(time.RFC3339), id,
	)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return domain.Service{}, fmt.Errorf("%w: service path %s is already in use", domain.ErrConflict, updated.Path)
		}
		return domain.Service{}, fmt.Errorf("update service: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.Service{}, fmt.Errorf("%w: service %s", domain.ErrNotFound, id)
	}
	if err := tx.Commit(); err != nil {
		return domain.Service{}, err
	}
	return updated, nil
}

// DeleteService deletes a service and clears default_service_id if it pointed here.
func (s *Store) DeleteService(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`DELETE FROM services WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete service: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: service %s", domain.ErrNotFound, id)
	}
	// Clean up scoped tokens and temporary shares tied strictly to this deleted service.
	if _, err := tx.Exec(`DELETE FROM access_tokens WHERE service_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM share_links WHERE service_id = ?`, id); err != nil {
		return err
	}
	// Clear default_service_id if it referenced the deleted service.
	if _, err := tx.Exec(`UPDATE settings SET value = '', updated_at = ? WHERE key = 'default_service_id' AND value = ?`,
		time.Now().UTC().Format(time.RFC3339), id); err != nil {
		return err
	}
	return tx.Commit()
}

// UpdateServicesLayout atomically updates sort_order and category for services in one transaction.
func (s *Store) UpdateServicesLayout(items []domain.LayoutItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339)
	stmt, err := tx.Prepare(`UPDATE services SET sort_order = ?, category = ?, updated_at = ? WHERE id = ?`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, it := range items {
		cat := strings.TrimSpace(it.Category)
		if len([]rune(cat)) > domain.MaxCategoryLen {
			return fmt.Errorf("%w: category exceeds %d characters", domain.ErrInvalidInput, domain.MaxCategoryLen)
		}
		if _, err := stmt.Exec(it.SortOrder, cat, now, it.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func listServicesTx(tx *sql.Tx) ([]domain.Service, error) {
	rows, err := tx.Query(`SELECT ` + serviceCols + ` FROM services ORDER BY sort_order ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanServices(rows)
}

type rowScanner interface{ Scan(dest ...any) error }

func scanServices(rows *sql.Rows) ([]domain.Service, error) {
	out := make([]domain.Service, 0)
	for rows.Next() {
		svc, err := scanServiceRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, svc)
	}
	return out, rows.Err()
}

func scanServiceRow(r rowScanner) (domain.Service, error) {
	var (
		svc        domain.Service
		ws         int
		preserve   int
		skipVerify int
		noAuth     int
		accessMode string
		rootPaths  string
		created    string
		updated    string
	)
	if err := r.Scan(
		&svc.ID, &svc.Name, &svc.Description, &svc.Scheme, &svc.Host, &svc.Port,
		&svc.Path, &svc.BackendPath, &ws, &preserve, &skipVerify, &noAuth, &accessMode,
		&rootPaths, &svc.BWLimit, &svc.Category, &svc.SortOrder, &svc.HealthPath,
		&svc.Icon, &created, &updated,
	); err != nil {
		return domain.Service{}, err
	}
	svc.WebSocket = ws != 0
	svc.PreserveHost = preserve != 0
	svc.InsecureSkipVerify = skipVerify != 0
	svc.NoAuth = noAuth != 0
	svc.AccessMode = domain.AccessMode(accessMode)
	svc.AccessMode = svc.EffectiveAccessMode()
	svc.NoAuth = svc.AccessMode == domain.AccessPublic
	if rootPaths != "" && rootPaths != "[]" {
		if err := json.Unmarshal([]byte(rootPaths), &svc.RootPaths); err != nil {
			return domain.Service{}, fmt.Errorf("decode root_paths for %s: %w", svc.ID, err)
		}
	}
	svc.CreatedAt = parseTime(created)
	svc.UpdatedAt = parseTime(updated)
	return svc, nil
}

func encodeJSONStrings(v []string) (string, error) {
	if len(v) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
