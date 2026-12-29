package storage

import (
	"fmt"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

// DefaultAuditLimit bounds a single audit page query.
const DefaultAuditLimit = 50

// LogAudit appends a security/administration event to SQLite.
func (s *Store) LogAudit(ev domain.AuditEvent) error {
	if s == nil {
		return nil
	}
	if ev.Time.IsZero() {
		ev.Time = time.Now().UTC()
	}
	if ev.Result == "" {
		ev.Result = domain.ResultOK
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec(`
		INSERT INTO audit_events (ts, action, target, result, ip, detail)
		VALUES (?, ?, ?, ?, ?, ?)`,
		ev.Time.UTC().Format(time.RFC3339Nano),
		string(ev.Action), ev.Target, string(ev.Result), ev.IP, ev.Detail,
	)
	if err != nil {
		return fmt.Errorf("insert audit event: %w", err)
	}

	// Periodic retention pruning every 500 writes using an indexed primary-key boundary.
	s.audits++
	if s.audits%500 == 0 {
		_, _ = s.db.Exec(`
			DELETE FROM audit_events WHERE id < (
				SELECT id FROM audit_events ORDER BY id DESC LIMIT 1 OFFSET ?
			)`, maxAuditRows-1)
	}
	return nil
}

// QueryAudit filters and paginates audit events newest-first directly in SQLite.
func (s *Store) QueryAudit(q domain.AuditQuery) ([]domain.AuditEvent, int, error) {
	if q.Limit <= 0 || q.Limit > 500 {
		q.Limit = DefaultAuditLimit
	}
	if q.Offset < 0 {
		q.Offset = 0
	}

	var conds []string
	var args []any

	if a := strings.TrimSpace(q.Action); a != "" {
		conds = append(conds, `action = ?`)
		args = append(args, a)
	}
	if r := strings.TrimSpace(q.Result); r != "" {
		conds = append(conds, `result = ?`)
		args = append(args, r)
	}
	if !q.Since.IsZero() {
		conds = append(conds, `ts >= ?`)
		args = append(args, q.Since.UTC().Format(time.RFC3339Nano))
	}
	if search := strings.ToLower(strings.TrimSpace(q.Search)); search != "" {
		like := "%" + search + "%"
		conds = append(conds, `(LOWER(action) LIKE ? OR LOWER(target) LIKE ? OR LOWER(detail) LIKE ? OR LOWER(ip) LIKE ?)`)
		args = append(args, like, like, like, like)
	}

	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	if err := s.readDB.QueryRow(`SELECT COUNT(1) FROM audit_events`+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count audit events: %w", err)
	}
	if total == 0 || q.Offset >= total {
		return []domain.AuditEvent{}, total, nil
	}

	pageArgs := append(append([]any{}, args...), q.Limit, q.Offset)
	rows, err := s.readDB.Query(`
		SELECT id, ts, action, target, result, ip, detail
		FROM audit_events`+where+`
		ORDER BY ts DESC, id DESC LIMIT ? OFFSET ?`, pageArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("query audit events: %w", err)
	}
	defer rows.Close()

	out := make([]domain.AuditEvent, 0, q.Limit)
	for rows.Next() {
		var (
			ev     domain.AuditEvent
			tsStr  string
			action string
			result string
		)
		if err := rows.Scan(&ev.ID, &tsStr, &action, &ev.Target, &result, &ev.IP, &ev.Detail); err != nil {
			return nil, 0, err
		}
		ev.Time = parseTime(tsStr)
		ev.Action = domain.AuditAction(action)
		ev.Result = domain.AuditResult(result)
		out = append(out, ev)
	}
	return out, total, rows.Err()
}

// AuditActions returns the sorted distinct action names recorded in SQLite.
func (s *Store) AuditActions() ([]string, error) {
	rows, err := s.readDB.Query(`SELECT DISTINCT action FROM audit_events ORDER BY action ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
