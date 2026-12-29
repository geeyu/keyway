package httpserver

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/sysports"
)

// ---- /_/api/shares & /_/api/shares/:id (Control Plane) ----

func (s *Server) handleAPIShares(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		svcID := strings.TrimSpace(r.URL.Query().Get("service_id"))
		list, err := s.store.ListShareLinks(svcID)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"shares": list})

	case http.MethodPost:
		var body struct {
			TargetType string `json:"target_type"` // "service" | "upstream" | "static"
			ServiceID  string `json:"service_id"`
			TargetPath string `json:"target_path"`
			TargetURL  string `json:"target_url"`
			Name       string `json:"name"`
			Slug       string `json:"slug"`
			Network    string `json:"network"`    // "public" | "lan"
			Capability string `json:"capability"` // "readonly" | "interactive" | "realtime"
			Passcode   string `json:"passcode"`   // "" | "auto" | 4-64 chars
			MaxUses    int    `json:"max_uses"`
			TTLMinutes int    `json:"ttl_minutes"`
			TTLSeconds int    `json:"ttl_seconds"`
			Permanent  bool   `json:"permanent"`
			AllowWS    *bool  `json:"allow_ws"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeDecodeError(w, err)
			return
		}

		// Determine TTL: permanent => 0; explicit ttl_seconds/ttl_minutes => exact; otherwise default 7d.
		var ttl time.Duration
		switch {
		case body.Permanent:
			ttl = 0
		case body.TTLSeconds > 0:
			ttl = time.Duration(body.TTLSeconds) * time.Second
		case body.TTLMinutes > 0:
			ttl = time.Duration(body.TTLMinutes) * time.Minute
		default:
			ttl = 7 * 24 * time.Hour
		}

		capMode := domain.ShareCapability(strings.TrimSpace(body.Capability))
		if capMode == "" && body.AllowWS != nil && *body.AllowWS {
			capMode = domain.ShareCapRealtime
		}

		passcode := strings.TrimSpace(body.Passcode)
		generatedPasscode := ""
		if strings.EqualFold(passcode, "auto") {
			code, err := domain.GeneratePasscode(6)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "生成随机口令失败"})
				return
			}
			passcode = code
			generatedPasscode = code
		}

		link, rawKey, err := s.store.CreateShare(domain.CreateShareInput{
			Name:       body.Name,
			Slug:       body.Slug,
			TargetType: domain.ShareTargetType(strings.TrimSpace(body.TargetType)),
			ServiceID:  body.ServiceID,
			TargetPath: body.TargetPath,
			TargetURL:  body.TargetURL,
			Network:    domain.ShareNetwork(strings.TrimSpace(body.Network)),
			Capability: capMode,
			Passcode:   passcode,
			MaxUses:    body.MaxUses,
			TTL:        ttl,
		}, s.proxy.Dialer().AssertNotSelfTarget)
		if err != nil {
			writeDomainError(w, err)
			return
		}

		sharePath := domain.SharePrefix + "/" + rawKey + "/"
		pubOrigin := strings.TrimRight(s.router.Snapshot().Settings.PublicOrigin, "/")
		if pubOrigin == "" && !s.isDirectLANRequest(r) {
			pubOrigin = s.forwardedProto(r) + "://" + s.forwardedHost(r)
		}
		lanOrigins := sysports.DetectLANOrigins(s.opts.ListenPort)
		lanURL := ""
		if len(lanOrigins) > 0 {
			lanURL = strings.TrimRight(lanOrigins[0], "/") + sharePath
		}
		pubURL := ""
		if link.EffectiveNetwork() == domain.ShareNetworkPublic && pubOrigin != "" {
			pubURL = pubOrigin + sharePath
		}
		primaryURL := pubURL
		if primaryURL == "" {
			primaryURL = lanURL
		}
		if primaryURL == "" {
			primaryURL = s.forwardedProto(r) + "://" + s.forwardedHost(r) + sharePath
		}

		auditTarget := link.ServiceID
		if auditTarget == "" {
			auditTarget = link.TargetURL
		}
		ttlLabel := "permanent"
		if ttl > 0 {
			ttlLabel = ttl.String()
		}
		s.audit(domain.ActionShareCreated, auditTarget, domain.ResultOK, r,
			fmt.Sprintf("id=%s type=%s net=%s gate=%s cap=%s ttl=%s max_uses=%d",
				link.ID, link.TargetType, link.Network, link.Gate, link.Capability, ttlLabel, link.MaxUses))

		resp := map[string]any{
			"share":      link,
			"raw_key":    rawKey,
			"share_path": sharePath,
			"share_url":  primaryURL,
			"lan_url":    lanURL,
		}
		if pubURL != "" {
			resp["public_url"] = pubURL
		}
		if generatedPasscode != "" {
			resp["passcode"] = generatedPasscode
		}
		writeJSON(w, http.StatusCreated, resp)

	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleAPISharesClean(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	n, err := s.store.PruneShareLinks()
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if n > 0 {
		s.audit(domain.ActionSharePruned, "", domain.ResultOK, r, fmt.Sprintf("pruned=%d", n))
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "pruned": n})
}

func (s *Server) handleAPIShareByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, domain.SystemPrefix+"/api/shares/")
	if id == "" || strings.Contains(id, "/") {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	if r.Method != http.MethodDelete {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if err := s.store.RevokeShareLink(id); err != nil {
		writeDomainError(w, err)
		return
	}
	s.audit(domain.ActionShareRevoked, id, domain.ResultOK, r, "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
