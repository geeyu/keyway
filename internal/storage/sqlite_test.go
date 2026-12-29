package storage

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestOpenCreates0600DBAndSessionSecret(t *testing.T) {
	s := openTestStore(t)

	info, err := os.Stat(s.Path())
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm&0077 != 0 {
		t.Fatalf("db permissions too open: %o", perm)
	}

	st, err := s.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.SessionSecret) != 64 {
		t.Fatalf("expected 64-char hex session_secret, got len=%d", len(st.SessionSecret))
	}
	if st.SiteTitle != domain.DefaultSiteTitle {
		t.Fatalf("default site title = %q", st.SiteTitle)
	}
}

func TestOwnerLifecycle(t *testing.T) {
	s := openTestStore(t)

	o, err := s.GetOwner()
	if err != nil || o != nil {
		t.Fatalf("expected nil owner, got %+v err=%v", o, err)
	}

	o, err = s.InitOwner("geeyu", "hash1", "SECRET1")
	if err != nil {
		t.Fatalf("init owner: %v", err)
	}
	if o.SessionVersion != 1 || !o.Has2FA() {
		t.Fatalf("unexpected owner: %+v", o)
	}

	// Second init must fail with ErrAlreadySetup.
	if _, err := s.InitOwner("other", "hash2", "SECRET2"); !errors.Is(err, domain.ErrAlreadySetup) {
		t.Fatalf("second init err = %v, want ErrAlreadySetup", err)
	}

	ver, err := s.UpdateOwnerPassword("hash2")
	if err != nil || ver != 2 {
		t.Fatalf("update password ver=%d err=%v", ver, err)
	}

	ver, err = s.UpdateOwnerTOTP("", true)
	if err != nil || ver != 3 {
		t.Fatalf("reset totp ver=%d err=%v", ver, err)
	}

	o, _ = s.GetOwner()
	if o.Has2FA() || o.SessionVersion != 3 || o.PasswordHash != "hash2" {
		t.Fatalf("unexpected owner after updates: %+v", o)
	}
}

func TestServicesCRUDLayoutAndRootPathUniqueness(t *testing.T) {
	s := openTestStore(t)

	a, err := s.AddService(domain.Service{
		Name:      "Jupyter",
		Port:      8888,
		WebSocket: true,
		RootPaths: []string{"/hook"},
		Category:  "Dev",
	}, nil)
	if err != nil {
		t.Fatalf("add a: %v", err)
	}
	b, err := s.AddService(domain.Service{
		Name: "Grafana",
		Port: 3000,
	}, nil)
	if err != nil {
		t.Fatalf("add b: %v", err)
	}

	// Duplicate root path rejected.
	_, err = s.AddService(domain.Service{
		Name:      "Dup",
		Port:      9000,
		RootPaths: []string{"/hook"},
	}, nil)
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected conflict on duplicate root_path, got %v", err)
	}

	// Transactional reorder.
	if err := s.UpdateServicesLayout([]domain.LayoutItem{
		{ID: b.ID, SortOrder: 0, Category: "Obs"},
		{ID: a.ID, SortOrder: 1, Category: "Dev"},
	}); err != nil {
		t.Fatalf("layout: %v", err)
	}
	list, err := s.ListServices()
	if err != nil || len(list) != 2 || list[0].ID != b.ID || list[0].Category != "Obs" {
		t.Fatalf("unexpected order after layout: %+v err=%v", list, err)
	}

	// Setting default_service_id and deleting the service clears it.
	_, err = s.UpdateSettings(domain.SettingsPatch{DefaultServiceID: &a.ID})
	if err != nil {
		t.Fatalf("set default service: %v", err)
	}
	if err := s.DeleteService(a.ID); err != nil {
		t.Fatalf("delete a: %v", err)
	}
	st, _ := s.GetSettings()
	if st.DefaultServiceID != "" {
		t.Fatalf("expected default_service_id cleared on delete, got %q", st.DefaultServiceID)
	}
}

func TestTokensAndAuditInSQLite(t *testing.T) {
	s := openTestStore(t)

	svc, err := s.AddService(domain.Service{Name: "API", Port: 8000}, nil)
	if err != nil {
		t.Fatal(err)
	}

	future := time.Now().UTC().Add(time.Hour)
	tok, raw, err := s.CreateToken("CLI Bot", svc.ID, true, &future)
	if err != nil {
		t.Fatalf("create token: %v", err)
	}

	got, err := s.VerifyToken(raw)
	if err != nil || got == nil || got.ID != tok.ID {
		t.Fatalf("verify token failed: got=%+v err=%v", got, err)
	}
	if bad, _ := s.VerifyToken("kw_invalid_token_value"); bad != nil {
		t.Fatal("invalid token must not verify")
	}

	// Expired token must fail.
	past := time.Now().UTC().Add(-time.Minute)
	_, expiredRaw, err := s.CreateToken("Expired", "", false, &past)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.VerifyToken(expiredRaw); got != nil {
		t.Fatal("expired token must be rejected")
	}

	// Audit log query, search & pagination.
	t1 := time.Now().UTC().Add(-2 * time.Hour)
	t2 := time.Now().UTC().Add(-10 * time.Minute)
	_ = s.LogAudit(domain.AuditEvent{Time: t1, Action: domain.ActionLoginFailed, Result: domain.ResultFailed, IP: "10.0.0.1", Detail: "wrong password"})
	_ = s.LogAudit(domain.AuditEvent{Time: t2, Action: domain.ActionServiceAdded, Target: "api", Result: domain.ResultOK, IP: "10.0.0.2", Detail: "API -> 127.0.0.1:8000/api"})

	events, total, err := s.QueryAudit(domain.AuditQuery{Since: time.Now().UTC().Add(-time.Hour), Search: "8000"})
	if err != nil || total != 1 || len(events) != 1 || events[0].Action != domain.ActionServiceAdded {
		t.Fatalf("unexpected audit query result: events=%+v total=%d err=%v", events, total, err)
	}
	actions, err := s.AuditActions()
	if err != nil || len(actions) != 2 {
		t.Fatalf("unexpected actions: %v err=%v", actions, err)
	}
}

func TestReadWriteSplitAndOffLockValidation(t *testing.T) {
	s := openTestStore(t)

	if _, err := s.AddService(domain.Service{Name: "Seed", Port: 8080}, nil); err != nil {
		t.Fatal(err)
	}

	// Simulate a slow DNS/selfCheck inside AddService and verify concurrent reads
	// via readDB complete immediately without waiting for the slow check or write lock.
	entered := make(chan struct{})
	release := make(chan struct{})
	errCh := make(chan error, 1)
	go func() {
		_, err := s.AddService(domain.Service{Name: "SlowDNS", Port: 9090}, func(host string, port int) error {
			close(entered)
			<-release
			return nil
		})
		errCh <- err
	}()

	<-entered
	start := time.Now()
	svcs, err := s.ListServices()
	if err != nil || len(svcs) != 1 {
		close(release)
		t.Fatalf("concurrent ListServices during slow AddService failed: len=%d err=%v", len(svcs), err)
	}
	if time.Since(start) > 500*time.Millisecond {
		close(release)
		t.Fatalf("read blocked behind slow selfCheck: took %v", time.Since(start))
	}
	close(release)
	if err := <-errCh; err != nil {
		t.Fatalf("slow AddService failed: %v", err)
	}

	// Maintenance & idempotent Close must not panic.
	s.RunMaintenance()
	if err := s.Close(); err != nil {
		t.Fatalf("first close: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("second close should be idempotent: %v", err)
	}
}
