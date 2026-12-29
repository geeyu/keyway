package storage

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

// GetSettings loads gateway settings from the key-value settings table with defaults applied.
func (s *Store) GetSettings() (domain.Settings, error) {
	rows, err := s.readDB.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return domain.Settings{}, fmt.Errorf("load settings: %w", err)
	}
	defer rows.Close()

	kv := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return domain.Settings{}, err
		}
		kv[k] = v
	}
	if err := rows.Err(); err != nil {
		return domain.Settings{}, err
	}

	st := domain.Settings{
		SiteTitle:        kv["site_title"],
		SessionSecret:    kv["session_secret"],
		SessionTTL:       domain.DefaultSessionTTL,
		PublicOrigin:     kv["public_origin"],
		TrustedProxy:     kv["trusted_proxy"],
		DefaultServiceID: kv["default_service_id"],
		SSOUserHeader:    kv["sso_user_header"],
		SSOHMACSecret:    kv["sso_hmac_secret"],
		VAPIDPublicKey:   kv["vapid_public_key"],
		VAPIDPrivateKey:  kv["vapid_private_key"],
		PushHealthAlerts: kv["push_health_alerts"] != "0",
		PushLoginAlerts:  kv["push_login_alerts"] != "0",
	}
	if st.SiteTitle == "" {
		st.SiteTitle = domain.DefaultSiteTitle
	}
	if ttlStr := kv["session_ttl"]; ttlStr != "" {
		if n, err := strconv.Atoi(ttlStr); err == nil && n >= 300 && n <= 30*86400 {
			st.SessionTTL = n
		}
	}
	st.SSOHMACSet = st.SSOHMACSecret != ""
	return st, nil
}

// UpdateSettings validates and persists partial settings updates atomically.
func (s *Store) UpdateSettings(patch domain.SettingsPatch) (domain.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	updates := make(map[string]string)

	if patch.SiteTitle != nil {
		title := strings.TrimSpace(*patch.SiteTitle)
		if title == "" {
			title = domain.DefaultSiteTitle
		}
		if len([]rune(title)) > 80 {
			return domain.Settings{}, fmt.Errorf("%w: site_title too long (max 80 chars)", domain.ErrInvalidInput)
		}
		updates["site_title"] = title
	}
	if patch.SessionTTL != nil {
		ttl := *patch.SessionTTL
		if ttl < 300 || ttl > 30*86400 {
			return domain.Settings{}, fmt.Errorf("%w: session_ttl must be between 300 and 2592000 seconds", domain.ErrInvalidInput)
		}
		updates["session_ttl"] = strconv.Itoa(ttl)
	}
	if patch.PublicOrigin != nil {
		norm, err := domain.ValidatePublicOrigin(*patch.PublicOrigin)
		if err != nil {
			return domain.Settings{}, err
		}
		updates["public_origin"] = norm
	}
	if patch.TrustedProxy != nil {
		norm, err := domain.ValidateTrustedProxy(*patch.TrustedProxy)
		if err != nil {
			return domain.Settings{}, err
		}
		updates["trusted_proxy"] = norm
	}
	if patch.DefaultServiceID != nil {
		sid := strings.TrimSpace(*patch.DefaultServiceID)
		if sid != "" {
			var count int
			if err := s.db.QueryRow(`SELECT COUNT(1) FROM services WHERE id = ?`, sid).Scan(&count); err != nil {
				return domain.Settings{}, err
			}
			if count == 0 {
				return domain.Settings{}, fmt.Errorf("%w: default service %q does not exist", domain.ErrInvalidInput, sid)
			}
		}
		updates["default_service_id"] = sid
	}
	if patch.SSOUserHeader != nil {
		h := strings.TrimSpace(*patch.SSOUserHeader)
		if h != "" && !domain.IsValidHeaderName(h) {
			return domain.Settings{}, fmt.Errorf("%w: invalid sso_user_header %q", domain.ErrInvalidInput, h)
		}
		updates["sso_user_header"] = h
		if h == "" {
			updates["sso_hmac_secret"] = ""
		}
	}
	if patch.SSOHMACSecret != nil {
		updates["sso_hmac_secret"] = strings.TrimSpace(*patch.SSOHMACSecret)
	}
	if patch.PushHealthAlerts != nil {
		if *patch.PushHealthAlerts {
			updates["push_health_alerts"] = "1"
		} else {
			updates["push_health_alerts"] = "0"
		}
	}
	if patch.PushLoginAlerts != nil {
		if *patch.PushLoginAlerts {
			updates["push_login_alerts"] = "1"
		} else {
			updates["push_login_alerts"] = "0"
		}
	}

	if len(updates) > 0 {
		tx, err := s.db.Begin()
		if err != nil {
			return domain.Settings{}, err
		}
		defer tx.Rollback()

		now := time.Now().UTC().Format(time.RFC3339)
		stmt, err := tx.Prepare(`INSERT OR REPLACE INTO settings (key, value, updated_at) VALUES (?, ?, ?)`)
		if err != nil {
			return domain.Settings{}, err
		}
		defer stmt.Close()
		for k, v := range updates {
			if _, err := stmt.Exec(k, v, now); err != nil {
				return domain.Settings{}, err
			}
		}
		if err := tx.Commit(); err != nil {
			return domain.Settings{}, err
		}
	}

	return s.GetSettings()
}
