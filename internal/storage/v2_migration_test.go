package storage

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/geeyu/keyway/internal/domain"
)

func TestMigrateV1ToV2PreservesData(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, DBFileName)

	// Manually seed a real schema v1 database (as running in Keyway v0.2.1).
	rawDB, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatalf("open raw v1 db: %v", err)
	}
	if _, err := rawDB.Exec(schemaV1); err != nil {
		t.Fatalf("exec schemaV1: %v", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := rawDB.Exec(
		`INSERT INTO owner (id, username, password_hash, totp_secret, session_version, created_at, updated_at)
		 VALUES (1, 'geeyu', 'hash-v1', 'TOTP-V1', 3, ?, ?)`, now, now,
	); err != nil {
		t.Fatalf("seed owner: %v", err)
	}
	if _, err := rawDB.Exec(
		`INSERT INTO settings (key, value, updated_at) VALUES
		 ('site_title', 'My Keyway', ?),
		 ('public_origin', 'https://gateway.example.com', ?),
		 ('session_secret', '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef', ?)`,
		now, now, now,
	); err != nil {
		t.Fatalf("seed settings: %v", err)
	}
	if _, err := rawDB.Exec(
		`INSERT INTO services (id, name, scheme, host, port, path, created_at, updated_at)
		 VALUES ('svc-v1', 'Grafana', 'http', '127.0.0.1', 3000, '/grafana', ?, ?)`,
		now, now,
	); err != nil {
		t.Fatalf("seed service: %v", err)
	}
	if _, err := rawDB.Exec(
		`INSERT INTO audit_events (ts, action, target, result, ip, detail)
		 VALUES (?, 'login', 'geeyu', 'ok', '127.0.0.1', 'v1 event')`, now,
	); err != nil {
		t.Fatalf("seed audit: %v", err)
	}
	if _, err := rawDB.Exec(`PRAGMA user_version = 1`); err != nil {
		t.Fatalf("set user_version=1: %v", err)
	}
	_ = rawDB.Close()

	// Re-open with storage.Open — must migrate v1 -> v2 transparently.
	st, err := Open(dir)
	if err != nil {
		t.Fatalf("Open(v1 dir): %v", err)
	}
	defer st.Close()

	var ver int
	if err := st.db.QueryRow(`PRAGMA user_version`).Scan(&ver); err != nil || ver != schemaVersion {
		t.Fatalf("user_version after migrate = %d (err=%v), want %d", ver, err, schemaVersion)
	}

	owner, err := st.GetOwner()
	if err != nil || owner == nil || owner.Username != "geeyu" || owner.SessionVersion != 3 {
		t.Fatalf("owner after migrate = %+v err=%v", owner, err)
	}
	settings, err := st.GetSettings()
	if err != nil || settings.SiteTitle != "My Keyway" || settings.PublicOrigin != "https://gateway.example.com" {
		t.Fatalf("settings after migrate = %+v err=%v", settings, err)
	}
	if settings.VAPIDPublicKey == "" || settings.VAPIDPrivateKey == "" {
		t.Fatalf("expected VAPID keypair auto-generated on open, got pub=%q priv_len=%d", settings.VAPIDPublicKey, len(settings.VAPIDPrivateKey))
	}
	// Ensure VAPIDPrivateKey is strictly excluded from JSON serialization.
	rawSettingsJSON, err := json.Marshal(settings)
	if err != nil {
		t.Fatalf("marshal settings: %v", err)
	}
	if strings.Contains(string(rawSettingsJSON), settings.VAPIDPrivateKey) {
		t.Fatalf("VAPIDPrivateKey leaked into settings JSON!")
	}
	svcs, err := st.ListServices()
	if err != nil || len(svcs) != 1 || svcs[0].ID != "svc-v1" || svcs[0].Icon != "" {
		t.Fatalf("services after migrate = %+v err=%v", svcs, err)
	}

	// Updating Icon column on migrated service must work.
	icon := "preset:chart"
	updated, err := st.UpdateService("svc-v1", domain.ServicePatch{Icon: &icon}, nil)
	if err != nil || updated.Icon != "preset:chart" {
		t.Fatalf("update icon after migrate = %+v err=%v", updated, err)
	}

	events, total, err := st.QueryAudit(domain.AuditQuery{Limit: 10})
	if err != nil || total != 1 || len(events) != 1 || events[0].Detail != "v1 event" {
		t.Fatalf("audit after migrate = %+v total=%d err=%v", events, total, err)
	}
}

func TestSessionsPasskeysSharesAndBackup(t *testing.T) {
	st := openTestStore(t)

	// 1. Tracked sessions
	s1, err := st.CreateSession(1, "10.0.0.1", "Mozilla/5.0 (Macintosh) Safari/605", "macOS · Safari", 3600)
	if err != nil {
		t.Fatalf("CreateSession s1: %v", err)
	}
	s2, err := st.CreateSession(1, "10.0.0.2", "Mozilla/5.0 (iPhone) Safari/605", "iPhone · Safari", 3600)
	if err != nil {
		t.Fatalf("CreateSession s2: %v", err)
	}
	if active, err := st.IsSessionActive(s1.ID, 1); err != nil || !active {
		t.Fatalf("s1 should be active: %v %v", active, err)
	}
	if active, _ := st.IsSessionActive(s1.ID, 2); active {
		t.Fatal("s1 must not match wrong session_version")
	}
	if err := st.RevokeSession(s2.ID); err != nil {
		t.Fatalf("RevokeSession s2: %v", err)
	}
	if active, _ := st.IsSessionActive(s2.ID, 1); active {
		t.Fatal("revoked s2 must be inactive")
	}
	activeList, err := st.ListActiveSessions(1)
	if err != nil || len(activeList) != 1 || activeList[0].ID != s1.ID {
		t.Fatalf("ListActiveSessions = %+v err=%v", activeList, err)
	}

	// 2. Passkeys
	if n, _ := st.CountPasskeys(); n != 0 {
		t.Fatalf("expected 0 passkeys initially, got %d", n)
	}
	pk, err := st.AddPasskey("MacBook Touch ID", "cred-abc-123", `{"id":"Y3JlZA=="}`)
	if err != nil {
		t.Fatalf("AddPasskey: %v", err)
	}
	if n, _ := st.CountPasskeys(); n != 1 {
		t.Fatalf("expected 1 passkey, got %d", n)
	}
	if err := st.UpdatePasskeyUsage("cred-abc-123", `{"id":"Y3JlZA==","signCount":2}`); err != nil {
		t.Fatalf("UpdatePasskeyUsage: %v", err)
	}
	pks, err := st.ListPasskeys()
	if err != nil || len(pks) != 1 || pks[0].LastUsedAt == nil {
		t.Fatalf("ListPasskeys = %+v err=%v", pks, err)
	}

	// 3. Share links (polymorphic decoupled shares + permanent + usage cap + cascade delete)
	svc, err := st.AddService(domain.Service{Name: "Notes", Port: 9100, Icon: "preset:doc"}, nil)
	if err != nil {
		t.Fatalf("AddService: %v", err)
	}
	link, raw, err := st.CreateShareLink(svc.ID, "Demo", false, 1, time.Hour)
	if err != nil {
		t.Fatalf("CreateShareLink: %v", err)
	}
	found, err := st.LookupShareByKey(raw)
	if err != nil || found == nil || found.ID != link.ID || found.UsedCount != 0 {
		t.Fatalf("LookupShareByKey = %+v err=%v", found, err)
	}
	if ok, err := st.ConsumeShareUse(link.ID); err != nil || !ok {
		t.Fatalf("first ConsumeShareUse = %v err=%v", ok, err)
	}
	if ok, err := st.ConsumeShareUse(link.ID); err != nil || ok {
		t.Fatalf("second ConsumeShareUse past max_uses should be false, got %v err=%v", ok, err)
	}
	// Permanent standalone upstream share (decoupled from services!)
	permLink, permKey, err := st.CreateShare(domain.CreateShareInput{
		Name:       "Permanent Upstream",
		Slug:       "perm-demo",
		TargetType: domain.ShareTargetUpstream,
		TargetURL:  "http://127.0.0.1:9100/demo/",
		Network:    domain.ShareNetworkPublic,
		Capability: domain.ShareCapReadOnly,
		TTL:        0,
	}, nil)
	if err != nil || permKey != "perm-demo" || !permLink.IsPermanent() {
		t.Fatalf("CreateShare permanent = %+v key=%q err=%v", permLink, permKey, err)
	}
	// lan_only service MUST reject network=public share
	lanOnlySvc, err := st.AddService(domain.Service{Name: "Secret LAN", Port: 9101, AccessMode: domain.AccessLANOnly}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.CreateShare(domain.CreateShareInput{
		TargetType: domain.ShareTargetService,
		ServiceID:  lanOnlySvc.ID,
		Network:    domain.ShareNetworkPublic,
	}, nil); err == nil {
		t.Fatal("expected lan_only service to reject network=public share")
	}

	// 4. DBStats & VACUUM INTO backup snapshot (counts truly active, non-exhausted shares only!)
	stats, err := st.DBStats(1)
	if err != nil {
		t.Fatalf("DBStats: %v", err)
	}
	if stats.FileBytes <= 0 || stats.Services != 2 || stats.ActiveSessions != 1 || stats.Passkeys != 1 || stats.ActiveShares != 1 {
		t.Fatalf("unexpected DBStats: %+v", stats)
	}

	snapPath := filepath.Join(t.TempDir(), "snap.db")
	if err := st.ExportSQLiteSnapshot(snapPath); err != nil {
		t.Fatalf("ExportSQLiteSnapshot: %v", err)
	}
	snapDB, err := sql.Open("sqlite", snapPath)
	if err != nil {
		t.Fatalf("open snapshot: %v", err)
	}
	defer snapDB.Close()
	var svcCount int
	if err := snapDB.QueryRow(`SELECT COUNT(*) FROM services`).Scan(&svcCount); err != nil || svcCount != 2 {
		t.Fatalf("snapshot services count = %d err=%v", svcCount, err)
	}

	// Cascade delete service share links when deleting service (standalone upstream share stays!).
	if err := st.DeleteService(svc.ID); err != nil {
		t.Fatalf("DeleteService: %v", err)
	}
	shares, err := st.ListShareLinks("")
	if err != nil || len(shares) != 1 || shares[0].ID != permLink.ID {
		t.Fatalf("expected only standalone share to remain, got %+v err=%v", shares, err)
	}
	if err := st.RevokeShareLink("perm-demo"); err != nil {
		t.Fatalf("RevokeShareLink by slug: %v", err)
	}
	if err := st.DeletePasskey(pk.ID); err != nil {
		t.Fatalf("DeletePasskey: %v", err)
	}

	// 5. Web Push subscriptions CRUD + upsert + validation
	if _, err := st.UpsertPushSubscription("http://insecure.example/push", "p256", "auth", "Bad", "UA"); err == nil {
		t.Fatal("expected non-https push endpoint to be rejected")
	}
	sub, err := st.UpsertPushSubscription("https://web.push.apple.com/test-sub-1", "BTestP256Key", "TestAuthSecret", "iPhone · Safari", "Mozilla/5.0 (iPhone)")
	if err != nil {
		t.Fatalf("UpsertPushSubscription: %v", err)
	}
	// Upsert same endpoint preserves ID and updates label
	sub2, err := st.UpsertPushSubscription("https://web.push.apple.com/test-sub-1", "BTestP256Key2", "TestAuthSecret2", "iPhone 16 · PWA", "Mozilla/5.0 (iPhone)")
	if err != nil || sub2.ID != sub.ID || sub2.DeviceLabel != "iPhone 16 · PWA" {
		t.Fatalf("upsert update = %+v err=%v", sub2, err)
	}
	if err := st.TouchPushSubscription(sub.ID); err != nil {
		t.Fatalf("TouchPushSubscription: %v", err)
	}
	subs, err := st.ListPushSubscriptions()
	if err != nil || len(subs) != 1 || subs[0].LastUsedAt == nil {
		t.Fatalf("ListPushSubscriptions = %+v err=%v", subs, err)
	}
	if err := st.DeletePushSubscription(sub.ID); err != nil {
		t.Fatalf("DeletePushSubscription: %v", err)
	}
	if n, _ := st.CountPushSubscriptions(); n != 0 {
		t.Fatalf("expected 0 push subscriptions after delete, got %d", n)
	}
}

func TestAuditOrderingSlugReclaimAndAtomicSessionRevoke(t *testing.T) {
	st := openTestStore(t)

	// 1. Fixed-width UTC audit timestamps order whole-second timestamps BEFORE sub-second timestamps in the same second.
	base := time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC)
	if err := st.LogAudit(domain.AuditEvent{Time: base, Action: domain.ActionLogin, Target: "whole-sec", Result: domain.ResultOK}); err != nil {
		t.Fatal(err)
	}
	if err := st.LogAudit(domain.AuditEvent{Time: base.Add(500 * time.Millisecond), Action: domain.ActionLogin, Target: "half-sec", Result: domain.ResultOK}); err != nil {
		t.Fatal(err)
	}
	evs, total, err := st.QueryAudit(domain.AuditQuery{Result: string(domain.ResultOK), Limit: 10})
	if err != nil || total != 2 || evs[0].Target != "half-sec" || evs[1].Target != "whole-sec" {
		t.Fatalf("unexpected audit ordering: total=%d evs=%+v err=%v", total, evs, err)
	}

	// 2. Exhausted custom slug share is automatically reclaimed when minting a new share with the same slug.
	s1, key1, err := st.CreateShare(domain.CreateShareInput{
		Name:       "One-shot",
		Slug:       "reclaim-me",
		TargetType: domain.ShareTargetUpstream,
		TargetURL:  "http://127.0.0.1:9100/",
		MaxUses:    1,
		TTL:        0,
	}, nil)
	if err != nil || key1 != "reclaim-me" {
		t.Fatalf("create s1: %v", err)
	}
	// While still active, same slug must conflict.
	if _, _, err := st.CreateShare(domain.CreateShareInput{
		Slug:       "reclaim-me",
		TargetType: domain.ShareTargetUpstream,
		TargetURL:  "http://127.0.0.1:9100/",
	}, nil); err == nil {
		t.Fatal("expected ErrConflict for active slug")
	}
	if ok, err := st.ConsumeShareUse(s1.ID); err != nil || !ok {
		t.Fatalf("consume s1: ok=%v err=%v", ok, err)
	}
	// Now exhausted -> slug must be reclaimed seamlessly.
	s2, key2, err := st.CreateShare(domain.CreateShareInput{
		Name:       "Reclaimed",
		Slug:       "reclaim-me",
		TargetType: domain.ShareTargetUpstream,
		TargetURL:  "http://127.0.0.1:9100/",
	}, nil)
	if err != nil || key2 != "reclaim-me" || s2.ID == s1.ID {
		t.Fatalf("expected reclaimed slug to succeed: s2=%+v err=%v", s2, err)
	}

	// 3. Updating owner password atomically revokes tracked sessions inside the same SQLite transaction.
	if _, err := st.InitOwner("owner", "hash-1", "SECRET1"); err != nil {
		t.Fatal(err)
	}
	sess, err := st.CreateSession(1, "127.0.0.1", "UA", "Desktop", 3600)
	if err != nil {
		t.Fatal(err)
	}
	newVer, err := st.UpdateOwnerPassword("hash-2")
	if err != nil || newVer != 2 {
		t.Fatalf("UpdateOwnerPassword: ver=%d err=%v", newVer, err)
	}
	if active, err := st.IsSessionActive(sess.ID, 1); err != nil || active {
		t.Fatalf("session should be revoked atomically on password change: active=%v err=%v", active, err)
	}
	if list, err := st.ListActiveSessions(1); err != nil || len(list) != 0 {
		t.Fatalf("expected 0 active sessions after password change, got %+v err=%v", list, err)
	}
}
