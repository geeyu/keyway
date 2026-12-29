package storage

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

// CreateShareLink creates a short-lived single-service share link (entire service).
func (s *Store) CreateShareLink(serviceID, name string, allowWS bool, maxUses int, ttl time.Duration) (domain.ShareLink, string, error) {
	return s.CreateShareLinkWithPath(serviceID, name, "", allowWS, maxUses, ttl)
}

// CreateShareLinkWithPath creates a short-lived share link optionally scoped to a specific targetPath within serviceID.
func (s *Store) CreateShareLinkWithPath(serviceID, name, targetPath string, allowWS bool, maxUses int, ttl time.Duration) (domain.ShareLink, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	serviceID = strings.TrimSpace(serviceID)
	if serviceID == "" {
		return domain.ShareLink{}, "", fmt.Errorf("%w: service_id is required", domain.ErrInvalidInput)
	}
	var svcPath string
	err := s.db.QueryRow(`SELECT path FROM services WHERE id = ?`, serviceID).Scan(&svcPath)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ShareLink{}, "", fmt.Errorf("%w: service %s", domain.ErrNotFound, serviceID)
	}
	if err != nil {
		return domain.ShareLink{}, "", err
	}

	normPath, err := domain.NormalizeShareTargetPath(targetPath, domain.ProxyPrefix+svcPath)
	if err != nil {
		return domain.ShareLink{}, "", err
	}

	name = strings.TrimSpace(name)
	if len([]rune(name)) > domain.MaxTokenNameLen {
		return domain.ShareLink{}, "", fmt.Errorf("%w: share name exceeds %d characters", domain.ErrInvalidInput, domain.MaxTokenNameLen)
	}
	if maxUses < 0 || maxUses > 10000 {
		return domain.ShareLink{}, "", fmt.Errorf("%w: max_uses must be between 0 and 10000", domain.ErrInvalidInput)
	}
	if ttl < time.Minute || ttl > 30*24*time.Hour {
		return domain.ShareLink{}, "", fmt.Errorf("%w: ttl must be between 1 minute and 30 days", domain.ErrInvalidInput)
	}

	idBytes := make([]byte, 8)
	rawBytes := make([]byte, 24)
	if _, err := rand.Read(idBytes); err != nil {
		return domain.ShareLink{}, "", err
	}
	if _, err := rand.Read(rawBytes); err != nil {
		return domain.ShareLink{}, "", err
	}

	rawToken := "kws_" + hex.EncodeToString(rawBytes)
	hash := sha256.Sum256([]byte(rawToken))
	now := time.Now().UTC()
	exp := now.Add(ttl)

	link := domain.ShareLink{
		ID:         "sh_" + hex.EncodeToString(idBytes),
		ServiceID:  serviceID,
		Name:       name,
		TargetPath: normPath,
		TokenHash:  hex.EncodeToString(hash[:]),
		AllowWS:    allowWS,
		MaxUses:    maxUses,
		UsedCount:  0,
		ExpiresAt:  exp,
		CreatedAt:  now,
	}

	_, err = s.db.Exec(`
		INSERT INTO share_links (id, service_id, name, target_path, token_hash, allow_ws, max_uses, used_count, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, ?)`,
		link.ID, link.ServiceID, link.Name, link.TargetPath, link.TokenHash, boolToInt(link.AllowWS),
		link.MaxUses, exp.Format(time.RFC3339), now.Format(time.RFC3339),
	)
	if err != nil {
		return domain.ShareLink{}, "", fmt.Errorf("insert share_link: %w", err)
	}
	return link, rawToken, nil
}

// ListShareLinks returns active (non-expired) share links, optionally filtered by serviceID.
func (s *Store) ListShareLinks(serviceID string) ([]domain.ShareLink, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	var (
		rows *sql.Rows
		err  error
	)
	if serviceID != "" {
		rows, err = s.db.Query(`
			SELECT id, service_id, name, target_path, allow_ws, max_uses, used_count, expires_at, created_at
			FROM share_links
			WHERE service_id = ? AND expires_at > ?
			ORDER BY created_at DESC`, serviceID, now)
	} else {
		rows, err = s.db.Query(`
			SELECT id, service_id, name, target_path, allow_ws, max_uses, used_count, expires_at, created_at
			FROM share_links
			WHERE expires_at > ?
			ORDER BY created_at DESC`, now)
	}
	if err != nil {
		return nil, fmt.Errorf("list share links: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ShareLink, 0)
	for rows.Next() {
		var (
			l       domain.ShareLink
			allowWS int
			exp     string
			created string
		)
		if err := rows.Scan(&l.ID, &l.ServiceID, &l.Name, &l.TargetPath, &allowWS, &l.MaxUses, &l.UsedCount, &exp, &created); err != nil {
			return nil, err
		}
		l.AllowWS = allowWS != 0
		l.ExpiresAt = parseTime(exp)
		l.CreatedAt = parseTime(created)
		out = append(out, l)
	}
	return out, rows.Err()
}

// RedeemShareLink validates a raw share token atomically, checks expiry and max_uses,
// increments used_count, and returns the share link record.
func (s *Store) RedeemShareLink(rawToken string) (*domain.ShareLink, error) {
	rawToken = strings.TrimSpace(rawToken)
	if !strings.HasPrefix(rawToken, "kws_") {
		return nil, nil
	}
	hash := sha256.Sum256([]byte(rawToken))
	hashHex := hex.EncodeToString(hash[:])

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var (
		l       domain.ShareLink
		allowWS int
		expStr  string
		creStr  string
	)
	err = tx.QueryRow(`
		SELECT id, service_id, name, target_path, allow_ws, max_uses, used_count, expires_at, created_at
		FROM share_links WHERE token_hash = ?`, hashHex).
		Scan(&l.ID, &l.ServiceID, &l.Name, &l.TargetPath, &allowWS, &l.MaxUses, &l.UsedCount, &expStr, &creStr)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("redeem share link: %w", err)
	}
	l.AllowWS = allowWS != 0
	l.ExpiresAt = parseTime(expStr)
	l.CreatedAt = parseTime(creStr)

	if time.Now().UTC().After(l.ExpiresAt) {
		return nil, nil
	}
	if l.MaxUses > 0 && l.UsedCount >= l.MaxUses {
		return nil, nil
	}
	l.UsedCount++
	if _, err := tx.Exec(`UPDATE share_links SET used_count = ? WHERE id = ?`, l.UsedCount, l.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &l, nil
}

// VerifyShare verifies a share link ID referenced by a kw_share cookie is still present,
// bound to serviceID, non-expired, and allows WebSocket if requireWS is true.
// It returns active and the optional TargetPath scope ("" = entire service).
func (s *Store) VerifyShare(shareID, serviceID string, requireWS bool) (bool, string, error) {
	if shareID == "" || serviceID == "" {
		return false, "", nil
	}
	var (
		svcID      string
		targetPath string
		allowWS    int
		expStr     string
	)
	err := s.db.QueryRow(
		`SELECT service_id, target_path, allow_ws, expires_at FROM share_links WHERE id = ?`,
		shareID,
	).Scan(&svcID, &targetPath, &allowWS, &expStr)
	if errors.Is(err, sql.ErrNoRows) {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	if svcID != serviceID {
		return false, "", nil
	}
	if requireWS && allowWS == 0 {
		return false, "", nil
	}
	exp := parseTime(expStr)
	if exp.IsZero() || !time.Now().UTC().Before(exp) {
		return false, "", nil
	}
	return true, targetPath, nil
}

// GetShareLink fetches a share link by ID without modifying used_count.
// Returns (nil, nil) if not found.
func (s *Store) GetShareLink(id string) (*domain.ShareLink, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, nil
	}
	var (
		l       domain.ShareLink
		allowWS int
		expStr  string
		creStr  string
	)
	err := s.db.QueryRow(`
		SELECT id, service_id, name, target_path, allow_ws, max_uses, used_count, expires_at, created_at
		FROM share_links WHERE id = ?`, id).
		Scan(&l.ID, &l.ServiceID, &l.Name, &l.TargetPath, &allowWS, &l.MaxUses, &l.UsedCount, &expStr, &creStr)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get share link: %w", err)
	}
	l.AllowWS = allowWS != 0
	l.ExpiresAt = parseTime(expStr)
	l.CreatedAt = parseTime(creStr)
	return &l, nil
}

// LookupShareLinkByToken inspects a raw share token (kws_...) without incrementing used_count.
// Returns (nil, nil) if not found or malformed.
func (s *Store) LookupShareLinkByToken(rawToken string) (*domain.ShareLink, error) {
	rawToken = strings.TrimSpace(rawToken)
	if !strings.HasPrefix(rawToken, "kws_") {
		return nil, nil
	}
	hash := sha256.Sum256([]byte(rawToken))
	hashHex := hex.EncodeToString(hash[:])
	var (
		l       domain.ShareLink
		allowWS int
		expStr  string
		creStr  string
	)
	err := s.db.QueryRow(`
		SELECT id, service_id, name, target_path, allow_ws, max_uses, used_count, expires_at, created_at
		FROM share_links WHERE token_hash = ?`, hashHex).
		Scan(&l.ID, &l.ServiceID, &l.Name, &l.TargetPath, &allowWS, &l.MaxUses, &l.UsedCount, &expStr, &creStr)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("lookup share link: %w", err)
	}
	l.AllowWS = allowWS != 0
	l.ExpiresAt = parseTime(expStr)
	l.CreatedAt = parseTime(creStr)
	return &l, nil
}

// IsShareActive verifies a share link ID referenced by a kw_share cookie is still present,
// bound to serviceID, non-expired, and allows WebSocket if requireWS is true.
func (s *Store) IsShareActive(shareID, serviceID string, requireWS bool) (bool, error) {
	ok, _, err := s.VerifyShare(shareID, serviceID, requireWS)
	return ok, err
}

// RevokeShareLink deletes a share link by ID, immediately invalidating both the link and any issued kw_share cookies.
func (s *Store) RevokeShareLink(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(`DELETE FROM share_links WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("revoke share link: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: share link %s", domain.ErrNotFound, id)
	}
	return nil
}

// PruneShareLinks deletes all expired or exhausted share links from SQLite and returns the count removed.
func (s *Store) PruneShareLinks() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(`
		DELETE FROM share_links
		WHERE expires_at <= ? OR (max_uses > 0 AND used_count >= max_uses)`, now)
	if err != nil {
		return 0, fmt.Errorf("prune share links: %w", err)
	}
	return res.RowsAffected()
}
