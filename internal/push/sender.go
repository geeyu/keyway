package push

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/storage"
)

// SendResult summarizes one broadcast push delivery across subscribed devices.
type SendResult struct {
	Total  int `json:"total"`
	Sent   int `json:"sent"`
	Failed int `json:"failed"`
	Pruned int `json:"pruned"`
}

// Sender dispatches RFC 8291/8292 Web Push notifications to all subscribed owner devices.
type Sender struct {
	store  *storage.Store
	client *http.Client
}

// NewSender creates a Web Push sender backed by SQLite settings & push_subscriptions.
func NewSender(store *storage.Store) *Sender {
	return &Sender{
		store: store,
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// SendAll encrypts and delivers payload to every subscribed device concurrently,
// automatically pruning endpoints that return HTTP 404 or 410 (Gone).
func (s *Sender) SendAll(ctx context.Context, payload domain.PushPayload) (SendResult, error) {
	settings, err := s.store.GetSettings()
	if err != nil {
		return SendResult{}, fmt.Errorf("load settings: %w", err)
	}
	if settings.VAPIDPublicKey == "" || settings.VAPIDPrivateKey == "" {
		return SendResult{}, fmt.Errorf("vapid keys not initialized")
	}

	subs, err := s.store.ListPushSubscriptions()
	if err != nil {
		return SendResult{}, fmt.Errorf("list push subscriptions: %w", err)
	}
	res := SendResult{Total: len(subs)}
	if len(subs) == 0 {
		return res, nil
	}

	payload = sanitizePayload(payload, settings.SiteTitle)
	rawBody, err := json.Marshal(payload)
	if err != nil {
		return res, err
	}

	subscriber := "owner@keyway.local"
	if strings.HasPrefix(settings.PublicOrigin, "https://") {
		subscriber = settings.PublicOrigin
	}

	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		sem = make(chan struct{}, 6)
	)
	for _, sub := range subs {
		wg.Add(1)
		go func(target domain.PushSubscription) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				mu.Lock()
				res.Failed++
				mu.Unlock()
				return
			}

			resp, serr := webpush.SendNotificationWithContext(ctx, rawBody, &webpush.Subscription{
				Endpoint: target.Endpoint,
				Keys: webpush.Keys{
					P256dh: target.P256DH,
					Auth:   target.Auth,
				},
			}, &webpush.Options{
				HTTPClient:      s.client,
				Subscriber:      subscriber,
				VAPIDPublicKey:  settings.VAPIDPublicKey,
				VAPIDPrivateKey: settings.VAPIDPrivateKey,
				TTL:             3600,
				Urgency:         webpush.UrgencyHigh,
			})
			if resp != nil {
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
				_ = resp.Body.Close()
			}
			if serr != nil {
				mu.Lock()
				res.Failed++
				mu.Unlock()
				return
			}
			switch {
			case resp.StatusCode >= 200 && resp.StatusCode < 300:
				_ = s.store.TouchPushSubscription(target.ID)
				mu.Lock()
				res.Sent++
				mu.Unlock()
			case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
				_ = s.store.DeletePushSubscription(target.ID)
				mu.Lock()
				res.Pruned++
				mu.Unlock()
			default:
				mu.Lock()
				res.Failed++
				mu.Unlock()
			}
		}(sub)
	}
	wg.Wait()
	return res, nil
}

func sanitizePayload(p domain.PushPayload, siteTitle string) domain.PushPayload {
	p.Title = strings.TrimSpace(p.Title)
	if p.Title == "" {
		if siteTitle != "" {
			p.Title = siteTitle
		} else {
			p.Title = "Keyway 通知"
		}
	}
	if len([]rune(p.Title)) > 100 {
		p.Title = string([]rune(p.Title)[:100])
	}
	p.Body = strings.TrimSpace(p.Body)
	if len([]rune(p.Body)) > 500 {
		p.Body = string([]rune(p.Body)[:500])
	}
	p.URL = strings.TrimSpace(p.URL)
	if !strings.HasPrefix(p.URL, "/") || strings.HasPrefix(p.URL, "//") || strings.ContainsAny(p.URL, "\r\n") {
		p.URL = "/"
	}
	p.Tag = strings.TrimSpace(p.Tag)
	if len(p.Tag) > 64 {
		p.Tag = p.Tag[:64]
	}
	p.Icon = strings.TrimSpace(p.Icon)
	if p.Icon == "" || !strings.HasPrefix(p.Icon, "/") || strings.HasPrefix(p.Icon, "//") {
		p.Icon = "/_/icon-192.png"
	}
	return p
}
