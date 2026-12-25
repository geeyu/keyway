package storage

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

// UpsertPushSubscription inserts or updates a Web Push subscription keyed by endpoint.
func (s *Store) UpsertPushSubscription(endpoint, p256dh, authKey, deviceLabel, userAgent string) (domain.PushSubscription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	endpoint = strings.TrimSpace(endpoint)
	p256dh = strings.TrimSpace(p256dh)
	authKey = strings.TrimSpace(authKey)
	if endpoint == "" || p256dh == "" || authKey == "" {
		return domain.PushSubscription{}, fmt.Errorf("%w: endpoint, p256dh, and auth are required", domain.ErrInvalidInput)
	}
	u, err := url.Parse(endpoint)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" {
		return domain.PushSubscription{}, fmt.Errorf("%w: push endpoint must be a valid https URL", domain.ErrInvalidInput)
	}

	deviceLabel = strings.TrimSpace(deviceLabel)
	if len([]rune(deviceLabel)) > 80 {
		deviceLabel = string([]rune(deviceLabel)[:80])
	}
	if deviceLabel == "" {
		deviceLabel = "已订阅设备"
	}
	if len(userAgent) > 300 {
		userAgent = userAgent[:300]
	}

	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339)

	// Check if endpoint already exists so we preserve its ID and created_at.
	var existingID, existingCreated string
	err = s.db.QueryRow(`SELECT id, created_at FROM push_subscriptions WHERE endpoint = ?`, endpoint).Scan(&existingID, &existingCreated)
	if err == nil && existingID != "" {
		_, uerr := s.db.Exec(
			`UPDATE push_subscriptions SET p256dh = ?, auth = ?, device_label = ?, user_agent = ? WHERE id = ?`,
			p256dh, authKey, deviceLabel, userAgent, existingID,
		)
		if uerr != nil {
			return domain.PushSubscription{}, fmt.Errorf("update push subscription: %w", uerr)
		}
		return domain.PushSubscription{
			ID:          existingID,
			Endpoint:    endpoint,
			P256DH:      p256dh,
			Auth:        authKey,
			DeviceLabel: deviceLabel,
			UserAgent:   userAgent,
			CreatedAt:   parseTime(existingCreated),
		}, nil
	}

	idBytes := make([]byte, 8)
	if _, err := rand.Read(idBytes); err != nil {
		return domain.PushSubscription{}, fmt.Errorf("generate push id: %w", err)
	}
	id := "push_" + hex.EncodeToString(idBytes)

	_, err = s.db.Exec(
		`INSERT INTO push_subscriptions (id, endpoint, p256dh, auth, device_label, user_agent, created_at, last_used_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, '')`,
		id, endpoint, p256dh, authKey, deviceLabel, userAgent, nowStr,
	)
	if err != nil {
		return domain.PushSubscription{}, fmt.Errorf("insert push subscription: %w", err)
	}
	return domain.PushSubscription{
		ID:          id,
		Endpoint:    endpoint,
		P256DH:      p256dh,
		Auth:        authKey,
		DeviceLabel: deviceLabel,
		UserAgent:   userAgent,
		CreatedAt:   now,
	}, nil
}

// ListPushSubscriptions returns all registered Web Push subscriptions newest first.
func (s *Store) ListPushSubscriptions() ([]domain.PushSubscription, error) {
	rows, err := s.db.Query(
		`SELECT id, endpoint, p256dh, auth, device_label, user_agent, created_at, last_used_at
		 FROM push_subscriptions ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list push subscriptions: %w", err)
	}
	defer rows.Close()

	out := make([]domain.PushSubscription, 0)
	for rows.Next() {
		var (
			sub             domain.PushSubscription
			created, lastAt string
		)
		if err := rows.Scan(&sub.ID, &sub.Endpoint, &sub.P256DH, &sub.Auth, &sub.DeviceLabel, &sub.UserAgent, &created, &lastAt); err != nil {
			return nil, err
		}
		sub.CreatedAt = parseTime(created)
		sub.LastUsedAt = parseOptTime(lastAt)
		out = append(out, sub)
	}
	return out, rows.Err()
}

// DeletePushSubscription removes a push subscription by its ID.
func (s *Store) DeletePushSubscription(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(`DELETE FROM push_subscriptions WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete push subscription: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("%w: push subscription %q", domain.ErrNotFound, id)
	}
	return nil
}

// DeletePushSubscriptionByEndpoint removes a stale/expired push subscription by endpoint.
func (s *Store) DeletePushSubscriptionByEndpoint(endpoint string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM push_subscriptions WHERE endpoint = ?`, endpoint)
	return err
}

// TouchPushSubscription records the last successful delivery timestamp.
func (s *Store) TouchPushSubscription(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.Exec(`UPDATE push_subscriptions SET last_used_at = ? WHERE id = ?`, now, id)
	return err
}

// CountPushSubscriptions returns the number of active subscribed devices.
func (s *Store) CountPushSubscriptions() (int, error) {
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM push_subscriptions`).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}
