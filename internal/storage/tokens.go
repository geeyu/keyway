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

// TokenPrefix identifies Keyway scoped access tokens (canonical value lives in domain).
const TokenPrefix = domain.TokenPrefix

// CreateToken generates a new scoped access token, storing only its SHA-256 hash.
// Returns the stored metadata and the plaintext raw token (shown once to caller).
func (s *Store) CreateToken(name, serviceID string, allowWS bool, expiresAt *time.Time) (domain.AccessToken, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > domain.MaxTokenNameLen {
		return domain.AccessToken{}, "", fmt.Errorf("%w: token name must be 1-%d characters", domain.ErrInvalidInput, domain.MaxTokenNameLen)
	}
	serviceID = strings.TrimSpace(serviceID)

	idBytes := make([]byte, 8)
	secretBytes := make([]byte, 24)
	if _, err := rand.Read(idBytes); err != nil {
		return domain.AccessToken{}, "", err
	}
	if _, err := rand.Read(secretBytes); err != nil {
		return domain.AccessToken{}, "", err
	}

	id := hex.EncodeToString(idBytes)
	rawToken := TokenPrefix + hex.EncodeToString(secretBytes)
	hash := HashAccessToken(rawToken)
	now := time.Now().UTC()

	expStr := ""
	if expiresAt != nil && !expiresAt.IsZero() {
		expStr = expiresAt.UTC().Format(time.RFC3339)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return domain.AccessToken{}, "", err
	}
	defer tx.Rollback()

	if serviceID != "" {
		var exists int
		if err := tx.QueryRow(`SELECT COUNT(1) FROM services WHERE id = ?`, serviceID).Scan(&exists); err != nil {
			return domain.AccessToken{}, "", err
		}
		if exists == 0 {
			return domain.AccessToken{}, "", fmt.Errorf("%w: service %q does not exist", domain.ErrInvalidInput, serviceID)
		}
	}

	_, err = tx.Exec(`
		INSERT INTO access_tokens (id, name, token_hash, service_id, allow_ws, expires_at, last_used_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, '', ?)`,
		id, name, hash, serviceID, boolToInt(allowWS), expStr, now.Format(time.RFC3339),
	)
	if err != nil {
		return domain.AccessToken{}, "", fmt.Errorf("create token: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return domain.AccessToken{}, "", err
	}

	return domain.AccessToken{
		ID:        id,
		Name:      name,
		TokenHash: hash,
		ServiceID: serviceID,
		AllowWS:   allowWS,
		ExpiresAt: expiresAt,
		CreatedAt: now,
	}, rawToken, nil
}

// ListTokens returns all access tokens (hashes omitted in JSON).
func (s *Store) ListTokens() ([]domain.AccessToken, error) {
	rows, err := s.readDB.Query(`
		SELECT id, name, token_hash, service_id, allow_ws, expires_at, last_used_at, created_at
		FROM access_tokens ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list tokens: %w", err)
	}
	defer rows.Close()

	out := make([]domain.AccessToken, 0)
	for rows.Next() {
		var (
			tok      domain.AccessToken
			allowWS  int
			expStr   string
			lastUsed string
			created  string
		)
		if err := rows.Scan(&tok.ID, &tok.Name, &tok.TokenHash, &tok.ServiceID, &allowWS, &expStr, &lastUsed, &created); err != nil {
			return nil, err
		}
		tok.AllowWS = allowWS != 0
		tok.ExpiresAt = parseOptTime(expStr)
		tok.LastUsedAt = parseOptTime(lastUsed)
		tok.CreatedAt = parseTime(created)
		out = append(out, tok)
	}
	return out, rows.Err()
}

// VerifyToken checks rawToken against stored hashes, enforces expiration, and updates last_used_at.
func (s *Store) VerifyToken(rawToken string) (*domain.AccessToken, error) {
	if !strings.HasPrefix(rawToken, TokenPrefix) || len(rawToken) < len(TokenPrefix)+16 {
		return nil, nil
	}
	hash := HashAccessToken(rawToken)
	var (
		tok      domain.AccessToken
		allowWS  int
		expStr   string
		lastUsed string
		created  string
	)
	err := s.readDB.QueryRow(`
		SELECT id, name, token_hash, service_id, allow_ws, expires_at, last_used_at, created_at
		FROM access_tokens WHERE token_hash = ?`, hash,
	).Scan(&tok.ID, &tok.Name, &tok.TokenHash, &tok.ServiceID, &allowWS, &expStr, &lastUsed, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	tok.AllowWS = allowWS != 0
	tok.ExpiresAt = parseOptTime(expStr)
	tok.LastUsedAt = parseOptTime(lastUsed)
	tok.CreatedAt = parseTime(created)

	now := time.Now().UTC()
	if tok.ExpiresAt != nil && now.After(*tok.ExpiresAt) {
		return nil, nil
	}

	// Best-effort last_used_at update (throttled to avoid writing on every single request).
	if tok.LastUsedAt == nil || now.Sub(*tok.LastUsedAt) > time.Minute {
		s.mu.Lock()
		_, _ = s.db.Exec(`UPDATE access_tokens SET last_used_at = ? WHERE id = ?`, now.Format(time.RFC3339), tok.ID)
		s.mu.Unlock()
	}
	return &tok, nil
}

// DeleteToken revokes an access token by ID.
func (s *Store) DeleteToken(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	res, err := s.db.Exec(`DELETE FROM access_tokens WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: token %s", domain.ErrNotFound, id)
	}
	return nil
}

// HashAccessToken computes the hex SHA-256 digest of a raw token.
func HashAccessToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
