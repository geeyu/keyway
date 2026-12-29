package httpserver

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/geeyu/keyway/internal/domain"
)

// ---- /_/api/services* ----

func (s *Server) handleAPIServices(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		svcs := s.router.Snapshot().Services
		if svcs == nil {
			svcs = []domain.Service{}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"services": svcs,
			"health":   s.health.Snapshot(),
		})
	case http.MethodPost:
		var body struct {
			Name               string            `json:"name"`
			Description        string            `json:"description"`
			Scheme             string            `json:"scheme"`
			Host               string            `json:"host"`
			Port               int               `json:"port"`
			Path               string            `json:"path"`
			BackendPath        string            `json:"backend_path"`
			WebSocket          *bool             `json:"websocket"`
			PreserveHost       bool              `json:"preserve_host"`
			InsecureSkipVerify bool              `json:"insecure_skip_verify"`
			NoAuth             bool              `json:"no_auth"`
			AccessMode         domain.AccessMode `json:"access_mode"`
			RootPaths          []string          `json:"root_paths"`
			BWLimit            int64             `json:"bw_limit"`
			Category           string            `json:"category"`
			HealthPath         string            `json:"health_path"`
			Icon               string            `json:"icon"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeDecodeError(w, err)
			return
		}
		ws := true
		if body.WebSocket != nil {
			ws = *body.WebSocket
		}
		added, err := s.store.AddService(domain.Service{
			Name:               body.Name,
			Description:        body.Description,
			Scheme:             body.Scheme,
			Host:               body.Host,
			Port:               body.Port,
			Path:               body.Path,
			BackendPath:        body.BackendPath,
			WebSocket:          ws,
			PreserveHost:       body.PreserveHost,
			InsecureSkipVerify: body.InsecureSkipVerify,
			NoAuth:             body.NoAuth,
			AccessMode:         body.AccessMode,
			RootPaths:          body.RootPaths,
			BWLimit:            body.BWLimit,
			Category:           body.Category,
			HealthPath:         body.HealthPath,
			Icon:               body.Icon,
		}, s.proxy.Dialer().AssertNotSelfTarget)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		_ = s.Reload()
		s.triggerProbeAsync()
		s.audit(domain.ActionServiceAdded, added.ID, domain.ResultOK, r,
			fmt.Sprintf("%s -> %s://%s:%d%s", added.Name, added.Scheme, added.Host, added.Port, added.Path))
		writeJSON(w, http.StatusCreated, map[string]any{"service": added})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleAPIServicesLayout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Items []domain.LayoutItem `json:"items"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeDecodeError(w, err)
		return
	}
	if err := s.store.UpdateServicesLayout(body.Items); err != nil {
		writeDomainError(w, err)
		return
	}
	_ = s.Reload()
	svcs := s.router.Snapshot().Services
	s.audit(domain.ActionServiceLayout, "", domain.ResultOK, r, fmt.Sprintf("%d services reordered", len(svcs)))
	writeJSON(w, http.StatusOK, map[string]any{"services": svcs})
}

// handleAPIServicesTest probes a candidate backend target on-demand before saving.
func (s *Server) handleAPIServicesTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Scheme             string `json:"scheme"`
		Host               string `json:"host"`
		Port               int    `json:"port"`
		BackendPath        string `json:"backend_path"`
		HealthPath         string `json:"health_path"`
		InsecureSkipVerify bool   `json:"insecure_skip_verify"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeDecodeError(w, err)
		return
	}
	sc := strings.ToLower(strings.TrimSpace(body.Scheme))
	if sc == "" {
		sc = "http"
	}
	if sc == domain.SchemeStatic {
		bp, err := domain.ValidateStaticBackendPath(body.BackendPath)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		res := s.health.TestConnectivity(r.Context(), domain.Service{
			Scheme:      domain.SchemeStatic,
			BackendPath: bp,
		})
		writeJSON(w, http.StatusOK, res)
		return
	}
	if sc != "http" && sc != "https" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "协议必须是 http、https 或 static"})
		return
	}
	host := strings.TrimSpace(body.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	if err := domain.ValidateHost(host); err != nil {
		writeDomainError(w, err)
		return
	}
	if body.Port < 1 || body.Port > 65535 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "端口必须在 1–65535 之间"})
		return
	}
	if err := s.proxy.Dialer().AssertNotSelfTarget(host, body.Port); err != nil {
		writeDomainError(w, err)
		return
	}
	bp, err := domain.ValidateBackendPath(body.BackendPath)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	hp, err := domain.ValidateBackendPath(body.HealthPath)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	res := s.health.TestConnectivity(r.Context(), domain.Service{
		Scheme:             sc,
		Host:               host,
		Port:               body.Port,
		BackendPath:        bp,
		HealthPath:         hp,
		InsecureSkipVerify: body.InsecureSkipVerify,
	})
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleAPIServicesSub(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, domain.SystemPrefix+"/api/services/")
	if rest == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	// GET /_/api/services/<id>/icon — proxy-cached safe raster favicon for a service.
	if strings.HasSuffix(rest, "/icon") {
		id := strings.TrimSuffix(rest, "/icon")
		if id != "" && !strings.Contains(id, "/") {
			s.requireAPI(func(rw http.ResponseWriter, req *http.Request) {
				if req.Method != http.MethodGet && req.Method != http.MethodHead {
					writeJSON(rw, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
					return
				}
				var target *domain.Service
				for i := range s.router.Snapshot().Services {
					if s.router.Snapshot().Services[i].ID == id {
						svc := s.router.Snapshot().Services[i]
						target = &svc
						break
					}
				}
				if target == nil {
					http.NotFound(rw, req)
					return
				}
				data, ct, ok := s.health.FetchFavicon(req.Context(), *target)
				if !ok || len(data) == 0 {
					rw.Header().Set("Cache-Control", "private, max-age=300")
					http.NotFound(rw, req)
					return
				}
				rw.Header().Set("Content-Type", ct)
				rw.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
				rw.Header().Set("X-Content-Type-Options", "nosniff")
				rw.Header().Set("Cache-Control", "private, max-age=900")
				rw.WriteHeader(http.StatusOK)
				if req.Method != http.MethodHead {
					_, _ = rw.Write(data)
				}
			})(w, r)
			return
		}
	}
	id := rest
	if strings.Contains(id, "/") {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	s.requireAPI(func(rw http.ResponseWriter, req *http.Request) {
		switch req.Method {
		case http.MethodPut:
			var patch domain.ServicePatch
			if err := decodeJSON(req, &patch); err != nil {
				writeDecodeError(rw, err)
				return
			}
			updated, err := s.store.UpdateService(id, patch, s.proxy.Dialer().AssertNotSelfTarget)
			if err != nil {
				writeDomainError(rw, err)
				return
			}
			s.health.InvalidateFavicon(id)
			_ = s.Reload()
			s.triggerProbeAsync()
			s.audit(domain.ActionServiceUpdated, id, domain.ResultOK, req,
				fmt.Sprintf("%s -> %s://%s:%d%s", updated.Name, updated.Scheme, updated.Host, updated.Port, updated.Path))
			writeJSON(rw, http.StatusOK, map[string]any{"service": updated})
		case http.MethodDelete:
			if err := s.store.DeleteService(id); err != nil {
				writeDomainError(rw, err)
				return
			}
			s.health.InvalidateFavicon(id)
			_ = s.Reload()
			s.triggerProbeAsync()
			s.audit(domain.ActionServiceDeleted, id, domain.ResultOK, req, "")
			writeJSON(rw, http.StatusOK, map[string]any{"ok": true})
		default:
			writeJSON(rw, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	})(w, r)
}
