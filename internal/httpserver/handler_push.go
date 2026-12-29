package httpserver

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/auth"
	"github.com/geeyu/keyway/internal/domain"
)

// ---- /api/push/* ----

func (s *Server) handleAPIPushConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		writeDomainError(w, err)
		return
	}
	subs, err := s.store.ListPushSubscriptions()
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"vapid_public_key": settings.VAPIDPublicKey,
		"subscriptions":    subs,
		"health_alerts":    settings.PushHealthAlerts,
		"login_alerts":     settings.PushLoginAlerts,
		"public_origin":    s.router.Snapshot().Settings.PublicOrigin,
	})
}

func (s *Server) handleAPIPushSubscribe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256DH string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
		DeviceLabel string `json:"device_label"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeDecodeError(w, err)
		return
	}
	label := strings.TrimSpace(body.DeviceLabel)
	if label == "" {
		label = auth.ParseDeviceLabel(r.UserAgent())
	}
	sub, err := s.store.UpsertPushSubscription(body.Endpoint, body.Keys.P256DH, body.Keys.Auth, label, r.UserAgent())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	s.audit(domain.ActionPushSubscribed, sub.ID, domain.ResultOK, r, sub.DeviceLabel)
	writeJSON(w, http.StatusCreated, map[string]any{"subscription": sub})
}

func (s *Server) handleAPIPushSubscriptionByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, domain.SystemPrefix+"/api/push/subscriptions/")
	if id == "" || strings.Contains(id, "/") {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	if r.Method != http.MethodDelete {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if err := s.store.DeletePushSubscription(id); err != nil {
		writeDomainError(w, err)
		return
	}
	s.audit(domain.ActionPushUnsubscribed, id, domain.ResultOK, r, "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAPIPushTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	snap := s.router.Snapshot()
	title := snap.Settings.SiteTitle
	if title == "" {
		title = "Keyway"
	}
	res, err := s.push.SendAll(r.Context(), domain.PushPayload{
		Title: title + " · 通知已就绪",
		Body:  "系统推送通道工作正常，点此即可直接回到控制台。",
		URL:   domain.SystemPrefix + "/",
		Tag:   "keyway-test",
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "发送测试推送失败：" + err.Error()})
		return
	}
	if res.Total == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "还没有已订阅的设备，请先点击「开启本机通知」"})
		return
	}
	s.audit(domain.ActionPushSent, "test", domain.ResultOK, r, fmt.Sprintf("sent=%d failed=%d pruned=%d", res.Sent, res.Failed, res.Pruned))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res})
}

// handleAPIPushNotify accepts EITHER an authenticated owner browser session (with Same-Origin)
// OR a valid non-expired Keyway Access Token (Authorization: Bearer kw_...), enabling external
// scripts, CI pipelines, and Mac automations to push directly to the owner's phone.
func (s *Server) handleAPIPushNotify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	caller := ""
	if raw := extractBearerToken(r); raw != "" {
		tok, err := s.store.VerifyToken(raw)
		if err != nil || tok == nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "访问令牌无效或已过期"})
			return
		}
		caller = "token:" + tok.Name
	} else {
		if !auth.SameOriginRequest(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "跨站请求被拒绝"})
			return
		}
		sess := s.currentSession(r)
		if !sess.Valid {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "请先登录或提供有效的 Bearer Token"})
			return
		}
		s.maybeRefreshSession(w, r, sess)
		caller = "owner"
	}

	var body domain.PushPayload
	if err := decodeJSON(r, &body); err != nil {
		writeDecodeError(w, err)
		return
	}
	if strings.TrimSpace(body.Title) == "" && strings.TrimSpace(body.Body) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "title 或 body 至少填写一项"})
		return
	}
	res, err := s.push.SendAll(r.Context(), body)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "发送推送失败：" + err.Error()})
		return
	}
	s.audit(domain.ActionPushSent, caller, domain.ResultOK, r, fmt.Sprintf("%s (sent=%d failed=%d pruned=%d)", body.Title, res.Sent, res.Failed, res.Pruned))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res})
}

// sendPushAsync dispatches a background push notification without blocking the caller.
func (s *Server) sendPushAsync(payload domain.PushPayload) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := s.push.SendAll(ctx, payload); err != nil {
			log.Printf("[keyway] push delivery error: %v", err)
		}
	}()
}

func isLoopbackIP(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return true
	}
	ip := net.ParseIP(raw)
	if ip == nil {
		if host, _, err := net.SplitHostPort(raw); err == nil {
			ip = net.ParseIP(host)
		}
	}
	return ip != nil && ip.IsLoopback()
}
