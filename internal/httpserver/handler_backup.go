package httpserver

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

// ---- /api/backup/* ----

func (s *Server) handleAPIBackupStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var ver int64
	if owner := s.router.Snapshot().Owner; owner != nil {
		ver = owner.SessionVersion
	}
	st, err := s.store.DBStats(ver)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"db": st})
}

func (s *Server) handleAPIBackupConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		writeDomainError(w, err)
		return
	}
	services, err := s.store.ListServices()
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if services == nil {
		services = []domain.Service{}
	}
	// Secret-free configuration export (settings already omits SessionSecret and SSOHMACSecret via json:"-").
	payload := map[string]any{
		"exported_at": time.Now().UTC().Format(time.RFC3339),
		"version":     s.opts.Version,
		"settings":    settings,
		"services":    services,
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "导出配置失败"})
		return
	}
	s.audit(domain.ActionBackupExported, "config.json", domain.ResultOK, r, fmt.Sprintf("%d services", len(services)))
	fname := fmt.Sprintf("keyway-config-%s.json", time.Now().UTC().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+fname+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handleAPIBackupDB(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	tmpDir, err := os.MkdirTemp("", "keyway-snap-*")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "创建临时备份目录失败"})
		return
	}
	defer os.RemoveAll(tmpDir)
	tmpPath := filepath.Join(tmpDir, "snapshot.db")

	if err := s.store.ExportSQLiteSnapshot(tmpPath); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "生成 SQLite 备份快照失败"})
		return
	}
	f, err := os.Open(tmpPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "读取备份文件失败"})
		return
	}
	defer f.Close()

	fi, _ := f.Stat()
	var size int64
	if fi != nil {
		size = fi.Size()
	}
	s.audit(domain.ActionBackupExported, "keyway.db", domain.ResultOK, r, fmt.Sprintf("%d bytes", size))

	fname := fmt.Sprintf("keyway-backup-%s.db", time.Now().UTC().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/vnd.sqlite3")
	w.Header().Set("Content-Disposition", `attachment; filename="`+fname+`"`)
	w.Header().Set("Cache-Control", "no-store")
	if fi != nil {
		w.Header().Set("Content-Length", fmt.Sprintf("%d", size))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
}
