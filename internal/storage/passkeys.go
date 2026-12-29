package storage

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

// AddPasskey stores a newly attested WebAuthn credential in SQLite.
func (s *Store) AddPasskey(name, credentialID, credentialJSON string) (domain.Passkey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	name = strings.TrimSpace(name)
	if name == "" {
		name = "Passkey"
	}
	if len([]rune(name)) > domain.MaxTokenNameLen {
		return domain.Passkey{}, fmt.Errorf("%w: passkey name exceeds %d characters", domain.ErrInvalidInput, domain.MaxTokenNameLen)
	}
	if credentialID == "" || credentialJSON == "" {
		return domain.Passkey{}, fmt.Errorf("%w: credential payload is required", domain.ErrInvalidInput)
	}

	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return domain.Passkey{}, fmt.Errorf("generate passkey id: %w", err)
	}
	now := time.Now().UTC()
	pk := domain.Passkey{
		ID:             "pk_" + hex.EncodeToString(raw),
		Name:           name,
		CredentialID:   credentialID,
		CredentialJSON: credentialJSON,
		CreatedAt:      now,
	}

	_, err := s.db.Exec(`
		INSERT INTO passkeys (id, name, credential_id, credential_json, created_at, last_used_at)
		VALUES (?, ?, ?, ?, ?, '')`,
		pk.ID, pk.Name, pk.CredentialID, pk.CredentialJSON, now.Format(time.RFC3339),
	)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return domain.Passkey{}, fmt.Errorf("%w: passkey credential already registered", domain.ErrConflict)
		}
		return domain.Passkey{}, fmt.Errorf("insert passkey: %w", err)
	}
	return pk, nil
}

// ListPasskeys returns all enrolled passkeys newest-first.
func (s *Store) ListPasskeys() ([]domain.Passkey, error) {
	rows, err := s.readDB.Query(`
		SELECT id, name, credential_id, credential_json, created_at, last_used_at
		FROM passkeys ORDER BY created_at DESC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list passkeys: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Passkey, 0)
	for rows.Next() {
		var (
			pk       domain.Passkey
			created  string
			lastUsed string
		)
		if err := rows.Scan(&pk.ID, &pk.Name, &pk.CredentialID, &pk.CredentialJSON, &created, &lastUsed); err != nil {
			return nil, err
		}
		pk.CreatedAt = parseTime(created)
		pk.LastUsedAt = parseOptTime(lastUsed)
		out = append(out, pk)
	}
	return out, rows.Err()
}

// CountPasskeys returns the number of enrolled passkeys.
func (s *Store) CountPasskeys() (int, error) {
	var n int
	if err := s.readDB.QueryRow(`SELECT COUNT(*) FROM passkeys`).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// UpdatePasskeyUsage updates the stored credential JSON (signCount/flags) and last_used_at after login.
func (s *Store) UpdatePasskeyUsage(credentialID, credentialJSON string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.Exec(
		`UPDATE passkeys SET credential_json = ?, last_used_at = ? WHERE credential_id = ?`,
		credentialJSON, now, credentialID,
	)
	return err
}

// DeletePasskey removes a passkey by ID.
func (s *Store) DeletePasskey(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(`DELETE FROM passkeys WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete passkey: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: passkey %s", domain.ErrNotFound, id)
	}
	return nil
}
