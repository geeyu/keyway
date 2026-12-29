package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/storage"
)

func captureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	os.Stdout = w

	runErr := fn()

	_ = w.Close()
	os.Stdout = orig

	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	return buf.String(), runErr
}

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v1.2.3", "v1.2.3", 0},
		{"1.2.3", "v1.2.3", 0},
		{"v1.2.3", "v1.2.4", -1},
		{"v1.2.10", "v1.2.9", 1},
		{"v2.0.0", "v1.9.9", 1},
		{"v1.2.3-7-gabc1234", "v1.2.3", 1},
		{"v1.2.3", "v1.2.3-7-gabc1234", -1},
		{"v1.2.3-7-gabc1234", "v1.2.4", -1},
		{"v1.2.3-7-gabc1234", "v1.2.3-12-gdef5678", -1},
		{"v1.2.3-rc.1", "v1.2.3", -1},
		{"v1.2.3", "v1.2.3-rc.1", 1},
		{"v1.2.3-rc.1", "v1.2.3-rc.2", -1},
		{"v1.2.3-alpha.1", "v1.2.3-beta.1", -1},
		{"dev", "v0.1.0", -1},
		{"v0.1.0", "dev", 1},
		{"dev", "dev", 0},
		{"", "v1.0.0", -1},
	}
	for _, tc := range cases {
		if got := compareSemver(tc.a, tc.b); got != tc.want {
			t.Errorf("compareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestParseSHA256SumsAndVerifyFileSHA256(t *testing.T) {
	dir := t.TempDir()
	payload := []byte("keyway-release-binary-payload-v1.2.3")
	filePath := filepath.Join(dir, "keyway_v1.2.3_linux_amd64.tar.gz")
	if err := os.WriteFile(filePath, payload, 0600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	sumsText := fmt.Sprintf(`
# Release checksums
%s  keyway_v1.2.3_linux_amd64.tar.gz
%s *keyway_v1.2.3_darwin_arm64.tar.gz
%s  ./keyway_v1.2.3_windows_amd64.zip
not-a-valid-line
deadbeef  too-short.tar.gz
`, strings.ToUpper(hexSum), hexSum, hexSum)

	parsed := parseSHA256Sums(sumsText)
	if len(parsed) != 3 {
		t.Fatalf("expected 3 checksum entries, got %d: %+v", len(parsed), parsed)
	}
	if parsed["keyway_v1.2.3_linux_amd64.tar.gz"] != hexSum {
		t.Fatalf("unexpected linux checksum: %q", parsed["keyway_v1.2.3_linux_amd64.tar.gz"])
	}
	if parsed["keyway_v1.2.3_darwin_arm64.tar.gz"] != hexSum {
		t.Fatalf("unexpected darwin checksum: %q", parsed["keyway_v1.2.3_darwin_arm64.tar.gz"])
	}
	if parsed["keyway_v1.2.3_windows_amd64.zip"] != hexSum {
		t.Fatalf("unexpected windows checksum: %q", parsed["keyway_v1.2.3_windows_amd64.zip"])
	}

	// Happy path
	if err := verifyFileSHA256(filePath, strings.ToUpper(hexSum)); err != nil {
		t.Fatalf("verifyFileSHA256 valid failed: %v", err)
	}

	// Mismatch
	wrongHex := strings.Repeat("0", 64)
	if err := verifyFileSHA256(filePath, wrongHex); err == nil {
		t.Fatal("expected SHA-256 mismatch error, got nil")
	}

	// Malformed expected hex
	if err := verifyFileSHA256(filePath, "not-hex"); err == nil {
		t.Fatal("expected invalid hex error, got nil")
	}
}

func makeTarGz(t *testing.T, entries []struct {
	name     string
	body     string
	typeflag byte
	linkname string
}) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "archive.tar.gz")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		tf := e.typeflag
		if tf == 0 {
			tf = tar.TypeReg
		}
		hdr := &tar.Header{
			Name:     e.name,
			Mode:     0755,
			Size:     int64(len(e.body)),
			Typeflag: tf,
			Linkname: e.linkname,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if tf == tar.TypeReg {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestExtractBinaryFromTarGz(t *testing.T) {
	t.Run("happy path nested directory", func(t *testing.T) {
		tgz := makeTarGz(t, []struct {
			name     string
			body     string
			typeflag byte
			linkname string
		}{
			{name: "keyway_v1.2.0_linux_amd64/README.md", body: "readme"},
			{name: "keyway_v1.2.0_linux_amd64/keyway", body: "#!/bin/sh\necho ok\n"},
		})
		dest := filepath.Join(t.TempDir(), "keyway")
		if err := extractBinaryFromTarGz(tgz, "keyway", dest); err != nil {
			t.Fatalf("extractBinaryFromTarGz failed: %v", err)
		}
		got, err := os.ReadFile(dest)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "#!/bin/sh\necho ok\n" {
			t.Fatalf("unexpected extracted content: %q", string(got))
		}
		if runtime.GOOS != "windows" {
			fi, err := os.Stat(dest)
			if err != nil {
				t.Fatal(err)
			}
			if fi.Mode().Perm()&0100 == 0 {
				t.Fatalf("expected executable permission, got %o", fi.Mode().Perm())
			}
		}
	})

	t.Run("reject path traversal", func(t *testing.T) {
		traversalCases := [][]struct {
			name     string
			body     string
			typeflag byte
			linkname string
		}{
			{{name: "../keyway", body: "evil"}},
			{{name: "subdir/../../keyway", body: "evil"}},
			{{name: "/usr/local/bin/keyway", body: "evil"}},
			{{name: "keyway", body: "ok"}, {name: "escape", typeflag: tar.TypeSymlink, linkname: "../../etc/passwd"}},
		}
		for i, entries := range traversalCases {
			tgz := makeTarGz(t, entries)
			dest := filepath.Join(t.TempDir(), "keyway")
			if err := extractBinaryFromTarGz(tgz, "keyway", dest); err == nil {
				t.Errorf("case %d: expected path traversal error, got nil", i)
			}
			if _, err := os.Stat(dest); !os.IsNotExist(err) {
				t.Errorf("case %d: dest file should not remain after rejected extraction", i)
			}
		}
	})

	t.Run("missing binary returns error", func(t *testing.T) {
		tgz := makeTarGz(t, []struct {
			name     string
			body     string
			typeflag byte
			linkname string
		}{
			{name: "README.md", body: "hello"},
		})
		dest := filepath.Join(t.TempDir(), "keyway")
		if err := extractBinaryFromTarGz(tgz, "keyway", dest); err == nil {
			t.Fatal("expected error when binary is missing from archive")
		}
	})
}

func TestRenderSystemdUnitAndLaunchdPlist(t *testing.T) {
	cfg := daemonConfig{
		BinaryPath:   "/home/alice/.local/bin/keyway",
		Host:         "0.0.0.0",
		Port:         1314,
		DataDir:      "/home/alice/.local/share/keyway",
		Title:        "Home & Lab",
		PublicOrigin: "https://gateway.example.com",
		TrustedProxy: "127.0.0.1/32",
	}

	unit := renderSystemdUnit(cfg)
	for _, want := range []string{
		"ExecStart=/home/alice/.local/bin/keyway serve --host 0.0.0.0 --port 1314 --data-dir /home/alice/.local/share/keyway --title \"Home & Lab\" --public-origin https://gateway.example.com --trusted-proxy 127.0.0.1/32",
		"ExecReload=/bin/kill -HUP $MAINPID",
		"Restart=always",
		"RestartSec=2",
		"Environment=KEYWAY_DATA_DIR=/home/alice/.local/share/keyway",
		"WantedBy=default.target",
	} {
		if !strings.Contains(unit, want) {
			t.Errorf("systemd unit missing %q:\n%s", want, unit)
		}
	}
	if strings.Contains(unit, "~/") {
		t.Errorf("systemd unit should use absolute paths, not tilde:\n%s", unit)
	}

	plist := renderLaunchdPlist(cfg)
	for _, want := range []string{
		"<string>com.keyway.gateway</string>",
		"<string>/home/alice/.local/bin/keyway</string>",
		"<string>serve</string>",
		"<string>--port</string>",
		"<string>1314</string>",
		"<string>Home &amp; Lab</string>",
		"<string>https://gateway.example.com</string>",
		"<string>127.0.0.1/32</string>",
		"<key>RunAtLoad</key>",
		"<key>KeepAlive</key>",
		filepath.Join(cfg.DataDir, "keyway.log"),
	} {
		if !strings.Contains(plist, want) {
			t.Errorf("launchd plist missing %q:\n%s", want, plist)
		}
	}
	if strings.Contains(plist, "~/") {
		t.Errorf("launchd plist should use absolute paths, not tilde:\n%s", plist)
	}
	// Verify plist is well-formed XML.
	dec := xml.NewDecoder(strings.NewReader(plist))
	for {
		if _, err := dec.Token(); err != nil {
			if err == io.EOF {
				break
			}
			t.Fatalf("launchd plist is not valid XML: %v\n%s", err, plist)
		}
	}
}

func TestRemoteBinExprAndDefaults(t *testing.T) {
	if got := remoteBinExpr("keyway"); got != `PATH="$HOME/.local/bin:$PATH" keyway` {
		t.Errorf("remoteBinExpr(keyway) = %q, want PATH-safe command", got)
	}
	if got := remoteBinExpr(""); got != `PATH="$HOME/.local/bin:$PATH" keyway` {
		t.Errorf("remoteBinExpr('') = %q, want PATH-safe command", got)
	}
	if got := remoteBinExpr("~/bin/keyway"); got != `$HOME/'bin/keyway'` {
		t.Errorf("remoteBinExpr(~/bin/keyway) = %q, want $HOME expansion", got)
	}
	if got := remoteBinExpr("/usr/local/bin/keyway"); got != `'/usr/local/bin/keyway'` {
		t.Errorf("remoteBinExpr(/usr/local/bin/keyway) = %q, want quoted absolute path", got)
	}

	// Verify default remote config does not contain any personal path.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("KEYWAY_SSH_HOST", "")
	t.Setenv("KEYWAY_REMOTE_BIN", "")
	cfg := loadRemoteConfig()
	if cfg.RemoteBin != "keyway" {
		t.Errorf("default RemoteBin = %q, want %q", cfg.RemoteBin, "keyway")
	}
}

func findUnusedLocalPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestRunDoctorCmdJSON(t *testing.T) {
	t.Setenv("KEYWAY_PUBLIC_ORIGIN", "")

	t.Run("uninitialized dir does not create DB", func(t *testing.T) {
		emptyDir := t.TempDir()
		unusedPort := findUnusedLocalPort(t)

		out, err := captureStdout(t, func() error {
			return runDoctorCmd([]string{"--json", "--data-dir", emptyDir, "--port", strconv.Itoa(unusedPort)})
		})
		if err != nil {
			t.Fatalf("runDoctorCmd uninitialized failed: %v\nout=%s", err, out)
		}

		// Must NOT create keyway.db simply by running doctor.
		dbPath := filepath.Join(emptyDir, storage.DBFileName)
		if _, statErr := os.Stat(dbPath); !os.IsNotExist(statErr) {
			t.Fatalf("doctor must not create %s on uninitialized directory", dbPath)
		}

		var rep doctorReport
		if err := json.Unmarshal([]byte(out), &rep); err != nil {
			t.Fatalf("decode doctor JSON: %v\nraw=%s", err, out)
		}
		if !rep.OK {
			t.Fatalf("expected ok=true when no fail checks, got %+v", rep)
		}
		if rep.OS != runtime.GOOS || rep.Arch != runtime.GOARCH {
			t.Errorf("unexpected platform: %s/%s", rep.OS, rep.Arch)
		}

		byName := make(map[string]doctorCheck)
		for _, c := range rep.Checks {
			byName[c.Name] = c
		}
		for _, req := range []string{"binary", "database", "gateway_health", "daemon", "network"} {
			if _, ok := byName[req]; !ok {
				t.Errorf("missing check %q in report", req)
			}
		}
		if byName["database"].Status != "warn" || !strings.Contains(byName["database"].Detail, "尚未初始化") {
			t.Errorf("unexpected database check: %+v", byName["database"])
		}
		if byName["gateway_health"].Status != "warn" {
			t.Errorf("expected gateway_health warn on unused port, got %+v", byName["gateway_health"])
		}
		if byName["network"].Status != "warn" || !strings.Contains(byName["network"].Hint, "Tailscale") {
			t.Errorf("unexpected network check: %+v", byName["network"])
		}
	})

	t.Run("initialized DB with HTTPS origin and healthy gateway", func(t *testing.T) {
		dir := t.TempDir()
		st, err := storage.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.InitOwner("alice", "hash-placeholder", "TOTP-PLACEHOLDER"); err != nil {
			t.Fatal(err)
		}
		if _, err := st.AddService(domain.Service{Name: "App", Port: 8080}, nil); err != nil {
			t.Fatal(err)
		}
		pub := "https://gateway.example.com"
		proxy := "127.0.0.1/32"
		if _, err := st.UpdateSettings(domain.SettingsPatch{
			PublicOrigin: &pub,
			TrustedProxy: &proxy,
		}); err != nil {
			t.Fatal(err)
		}
		_ = st.Close()

		// Start a mock /_/healthz listener on localhost.
		mux := http.NewServeMux()
		mux.HandleFunc("/_/healthz", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true,"version":"v1.2.3"}`))
		})
		ts := httptest.NewServer(mux)
		defer ts.Close()
		mockPort := ts.Listener.Addr().(*net.TCPAddr).Port

		out, err := captureStdout(t, func() error {
			return runDoctorCmd([]string{"--json", "--data-dir", dir, "--port", strconv.Itoa(mockPort)})
		})
		if err != nil {
			t.Fatalf("runDoctorCmd initialized failed: %v\nout=%s", err, out)
		}

		var rep doctorReport
		if err := json.Unmarshal([]byte(out), &rep); err != nil {
			t.Fatalf("decode doctor JSON: %v\nraw=%s", err, out)
		}
		if !rep.OK {
			t.Fatalf("expected ok=true, got %+v", rep)
		}
		if rep.PublicOrigin != pub {
			t.Errorf("PublicOrigin = %q, want %q", rep.PublicOrigin, pub)
		}

		byName := make(map[string]doctorCheck)
		for _, c := range rep.Checks {
			byName[c.Name] = c
		}
		if byName["database"].Status != "ok" || !strings.Contains(byName["database"].Detail, "services=1") || !strings.Contains(byName["database"].Detail, "alice") {
			t.Errorf("unexpected database check: %+v", byName["database"])
		}
		if byName["gateway_health"].Status != "ok" || !strings.Contains(byName["gateway_health"].Detail, "v1.2.3") {
			t.Errorf("unexpected gateway_health check: %+v", byName["gateway_health"])
		}
		if byName["network"].Status != "ok" || !strings.Contains(byName["network"].Detail, "已配置 HTTPS") {
			t.Errorf("unexpected network check: %+v", byName["network"])
		}

		// Verify loose DB permissions trigger a warning on Unix.
		if runtime.GOOS != "windows" {
			dbPath := filepath.Join(dir, storage.DBFileName)
			if err := os.Chmod(dbPath, 0644); err != nil {
				t.Fatal(err)
			}
			dbCheck, _ := checkDoctorDatabase(dir)
			if dbCheck.Status != "warn" || !strings.Contains(dbCheck.Hint, "0600") {
				t.Errorf("expected permission warning for 0644 DB, got %+v", dbCheck)
			}
		}
	})
}

func TestUpgradeCheckModeMockGitHub(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/acme/keyway/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(githubRelease{
			TagName: "v9.9.9",
			HTMLURL: "https://github.com/acme/keyway/releases/tag/v9.9.9",
		})
	})
	mux.HandleFunc("/repos/acme/keyway/releases/tags/v1.0.0", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(githubRelease{
			TagName: "v1.0.0",
			HTMLURL: "https://github.com/acme/keyway/releases/tag/v1.0.0",
		})
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()

	origVersion := version
	t.Cleanup(func() { version = origVersion })

	t.Run("update available", func(t *testing.T) {
		version = "v1.0.0"
		out, err := captureStdout(t, func() error {
			return runUpgradeCmd([]string{"--check", "--repo", "acme/keyway", "--api-base", ts.URL})
		})
		if err != nil {
			t.Fatalf("upgrade --check failed: %v", err)
		}
		if !strings.Contains(out, "Update available: v1.0.0 -> v9.9.9") {
			t.Errorf("unexpected output:\n%s", out)
		}
	})

	t.Run("already up to date", func(t *testing.T) {
		version = "v9.9.9"
		out, err := captureStdout(t, func() error {
			return runUpgradeCmd([]string{"--check", "--repo", "acme/keyway", "--api-base", ts.URL})
		})
		if err != nil {
			t.Fatalf("upgrade --check failed: %v", err)
		}
		if !strings.Contains(out, "Already up to date") {
			t.Errorf("unexpected output:\n%s", out)
		}
	})

	t.Run("specific version tag check", func(t *testing.T) {
		version = "v1.0.0"
		out, err := captureStdout(t, func() error {
			return runUpgradeCmd([]string{"--check", "--version", "v1.0.0", "--repo", "acme/keyway", "--api-base", ts.URL})
		})
		if err != nil {
			t.Fatalf("upgrade --check --version failed: %v", err)
		}
		if !strings.Contains(out, "Target version:  v1.0.0") || !strings.Contains(out, "Already up to date") {
			t.Errorf("unexpected output:\n%s", out)
		}
	})
}

func TestSQLitePreMigrationBackup(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, storage.DBFileName)

	// Seed a minimal schema v1 database.
	rawDB, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	stmts := []string{
		`CREATE TABLE owner (id INTEGER PRIMARY KEY CHECK (id = 1), username TEXT NOT NULL, password_hash TEXT NOT NULL, totp_secret TEXT NOT NULL DEFAULT '', session_version INTEGER NOT NULL DEFAULT 1, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE services (id TEXT PRIMARY KEY, name TEXT NOT NULL, description TEXT NOT NULL DEFAULT '', scheme TEXT NOT NULL DEFAULT 'http', host TEXT NOT NULL DEFAULT '127.0.0.1', port INTEGER NOT NULL, path TEXT NOT NULL UNIQUE, backend_path TEXT NOT NULL DEFAULT '', websocket INTEGER NOT NULL DEFAULT 1, preserve_host INTEGER NOT NULL DEFAULT 0, insecure_skip_verify INTEGER NOT NULL DEFAULT 0, no_auth INTEGER NOT NULL DEFAULT 0, root_paths TEXT NOT NULL DEFAULT '[]', bw_limit INTEGER NOT NULL DEFAULT 0, category TEXT NOT NULL DEFAULT '', sort_order INTEGER NOT NULL DEFAULT 0, health_path TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE access_tokens (id TEXT PRIMARY KEY, name TEXT NOT NULL, token_hash TEXT NOT NULL UNIQUE, service_id TEXT NOT NULL DEFAULT '', allow_ws INTEGER NOT NULL DEFAULT 1, expires_at TEXT NOT NULL DEFAULT '', last_used_at TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL)`,
		`CREATE TABLE audit_events (id INTEGER PRIMARY KEY AUTOINCREMENT, ts TEXT NOT NULL, action TEXT NOT NULL, target TEXT NOT NULL DEFAULT '', result TEXT NOT NULL, ip TEXT NOT NULL DEFAULT '', detail TEXT NOT NULL DEFAULT '')`,
		fmt.Sprintf(`INSERT INTO owner (id, username, password_hash, totp_secret, session_version, created_at, updated_at) VALUES (1, 'alice', 'hash-v1', 'TOTP-V1', 1, '%s', '%s')`, now, now),
		`PRAGMA user_version = 1`,
	}
	for _, q := range stmts {
		if _, err := rawDB.Exec(q); err != nil {
			t.Fatalf("seed v1 (%s): %v", q, err)
		}
	}
	_ = rawDB.Close()

	// Opening via storage.Open must create keyway.db.pre-v<SchemaVersion>.bak BEFORE migrating.
	st, err := storage.Open(dir)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	_ = st.Close()

	bakPath := fmt.Sprintf("%s.pre-v%d.bak", dbPath, storage.SchemaVersion)
	fi, err := os.Stat(bakPath)
	if err != nil {
		t.Fatalf("expected pre-migration backup %s: %v", bakPath, err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm()&0077 != 0 {
		t.Fatalf("backup permissions too open: %04o", fi.Mode().Perm())
	}

	// Verify backup contains the pre-migration v1 schema and data.
	bakDB, err := sql.Open("sqlite", bakPath)
	if err != nil {
		t.Fatal(err)
	}
	defer bakDB.Close()
	var ver int
	if err := bakDB.QueryRow(`PRAGMA user_version`).Scan(&ver); err != nil || ver != 1 {
		t.Fatalf("backup user_version = %d (err=%v), want 1", ver, err)
	}
	var username string
	if err := bakDB.QueryRow(`SELECT username FROM owner WHERE id = 1`).Scan(&username); err != nil || username != "alice" {
		t.Fatalf("backup owner = %q (err=%v), want alice", username, err)
	}
}
