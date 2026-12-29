package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/storage"
)

const (
	defaultUpgradeRepo    = "geeyu/keyway"
	defaultGitHubAPIBase  = "https://api.github.com"
	maxExtractBinaryBytes = 128 << 20 // 128 MiB
	maxDownloadBytes      = 144 << 20 // 144 MiB
)

type githubRelease struct {
	TagName string        `json:"tag_name"`
	Name    string        `json:"name"`
	HTMLURL string        `json:"html_url"`
	Assets  []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

var (
	repoSlugRe    = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	gitDescribeRe = regexp.MustCompile(`^(?:(.+)-)?(\d+)-g[0-9a-fA-F]+(?:-dirty)?$`)
	sha256HexRe   = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
)

func runUpgradeCmd(args []string) error {
	fs := flag.NewFlagSet("upgrade", flag.ContinueOnError)
	checkOnly := fs.Bool("check", false, "Check for updates without downloading or installing")
	targetVersion := fs.String("version", "", "Install a specific release tag (e.g. v1.2.0; default latest)")
	repo := fs.String("repo", defaultUpgradeRepo, "GitHub repository in owner/repo format")
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory containing keyway.db for pre-upgrade backup")
	noRestart := fs.Bool("no-restart", false, "Do not restart installed background daemon after replacing binary")
	apiBase := fs.String("api-base", defaultGitHubAPIBase, "GitHub API base URL")
	port := fs.Int("port", 0, "Gateway port for post-restart /_/healthz verification (0 = auto-detect)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	setFlags := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { setFlags[f.Name] = true })

	repoSlug := strings.TrimSpace(*repo)
	if !repoSlugRe.MatchString(repoSlug) || strings.Contains(repoSlug, "..") {
		return fmt.Errorf("invalid --repo %q (expected owner/repo)", repoSlug)
	}
	baseURL := strings.TrimRight(strings.TrimSpace(*apiBase), "/")
	if baseURL == "" {
		baseURL = defaultGitHubAPIBase
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	rel, err := fetchGitHubRelease(ctx, baseURL, repoSlug, strings.TrimSpace(*targetVersion))
	if err != nil {
		return err
	}
	if strings.TrimSpace(rel.TagName) == "" {
		return fmt.Errorf("release response missing tag_name")
	}

	cmp := compareSemver(version, rel.TagName)
	if *checkOnly {
		fmt.Printf("Current version: %s\n", version)
		if strings.TrimSpace(*targetVersion) != "" {
			fmt.Printf("Target version:  %s\n", rel.TagName)
		} else {
			fmt.Printf("Latest version:  %s\n", rel.TagName)
		}
		switch {
		case cmp < 0:
			fmt.Printf("Update available: %s -> %s (run `keyway upgrade` to install)\n", version, rel.TagName)
		case cmp == 0:
			fmt.Printf("Already up to date (%s).\n", version)
		default:
			fmt.Printf("Current build (%s) is newer than release %s.\n", version, rel.TagName)
		}
		if rel.HTMLURL != "" {
			fmt.Printf("Release URL:     %s\n", rel.HTMLURL)
		}
		return nil
	}

	if strings.TrimSpace(*targetVersion) == "" && cmp >= 0 {
		fmt.Printf("Already up to date (%s).\n", version)
		return nil
	}

	archiveAsset, checksumAsset, err := findReleaseAssets(rel, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}

	tmpDir, err := os.MkdirTemp("", "keyway-upgrade-*")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	fmt.Printf("Upgrading Keyway: %s -> %s (%s/%s)\n", version, rel.TagName, runtime.GOOS, runtime.GOARCH)

	sumsPath := filepath.Join(tmpDir, checksumAsset.Name)
	fmt.Printf("Downloading %s...\n", checksumAsset.Name)
	if err := downloadFile(checksumAsset.BrowserDownloadURL, sumsPath, 1<<20); err != nil {
		return fmt.Errorf("download %s: %w", checksumAsset.Name, err)
	}
	sumsRaw, err := os.ReadFile(sumsPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", checksumAsset.Name, err)
	}
	sums := parseSHA256Sums(string(sumsRaw))
	expectedHash, ok := sums[archiveAsset.Name]
	if !ok {
		return fmt.Errorf("checksum for %q not found in %s", archiveAsset.Name, checksumAsset.Name)
	}

	archivePath := filepath.Join(tmpDir, archiveAsset.Name)
	fmt.Printf("Downloading %s...\n", archiveAsset.Name)
	if err := downloadFile(archiveAsset.BrowserDownloadURL, archivePath, maxDownloadBytes); err != nil {
		return fmt.Errorf("download %s: %w", archiveAsset.Name, err)
	}

	fmt.Printf("Verifying SHA-256 checksum...\n")
	if err := verifyFileSHA256(archivePath, expectedHash); err != nil {
		return fmt.Errorf("checksum verification failed for %s: %w", archiveAsset.Name, err)
	}

	// Backup SQLite database if present before replacing the binary.
	resolvedDataDir := expandHomePath(*dataDir)
	dbPath := filepath.Join(resolvedDataDir, storage.DBFileName)
	if _, err := os.Stat(dbPath); os.IsNotExist(err) && !setFlags["data-dir"] {
		if daemonDir := detectDaemonDataDir(); daemonDir != "" {
			altPath := filepath.Join(expandHomePath(daemonDir), storage.DBFileName)
			if _, serr := os.Stat(altPath); serr == nil {
				resolvedDataDir = expandHomePath(daemonDir)
				dbPath = altPath
			}
		}
	}
	if _, err := os.Stat(dbPath); err == nil {
		bakPath, err := backupDatabaseBeforeUpgrade(resolvedDataDir, dbPath, version)
		if err != nil {
			return fmt.Errorf("backup database before upgrade: %w", err)
		}
		fmt.Printf("Database backed up to %s\n", bakPath)
	}

	// Extract new binary alongside current executable for atomic same-filesystem rename.
	exePath, err := resolveExecutablePath()
	if err != nil {
		return err
	}
	newPath := exePath + ".new"
	prevPath := exePath + ".prev"
	_ = os.Remove(newPath)

	binName := "keyway"
	if runtime.GOOS == "windows" {
		binName = "keyway.exe"
	}

	if strings.HasSuffix(strings.ToLower(archiveAsset.Name), ".zip") {
		err = extractBinaryFromZip(archivePath, binName, newPath)
	} else {
		err = extractBinaryFromTarGz(archivePath, binName, newPath)
	}
	if err != nil {
		_ = os.Remove(newPath)
		return fmt.Errorf("extract binary: %w", err)
	}

	if err := swapExecutable(exePath, newPath, prevPath); err != nil {
		_ = os.Remove(newPath)
		return err
	}

	// Restart installed daemon and verify /_/healthz, with automatic rollback on failure.
	if !*noRestart && isDaemonInstalled() {
		checkPort := *port
		if checkPort <= 0 {
			checkPort = detectDaemonPort()
		}
		fmt.Printf("Restarting background daemon and verifying http://127.0.0.1:%d/_/healthz...\n", checkPort)
		restartErr := restartInstalledDaemon()
		var healthVer string
		if restartErr == nil {
			healthVer, restartErr = waitForHealthz(checkPort, 5*time.Second)
		}
		if restartErr != nil {
			fmt.Fprintf(os.Stderr, "Upgrade health check failed (%v); rolling back to previous binary...\n", restartErr)
			if rbErr := rollbackExecutable(exePath, prevPath); rbErr != nil {
				return fmt.Errorf("upgrade failed (%v) AND rollback failed (%v); previous binary at %s", restartErr, rbErr, prevPath)
			}
			_ = restartInstalledDaemon()
			return fmt.Errorf("upgrade rolled back after post-restart verification failed: %w", restartErr)
		}
		_ = os.Remove(prevPath)
		fmt.Printf("Upgraded Keyway to %s and verified /_/healthz (version=%s).\n", rel.TagName, healthVer)
		return nil
	}

	_ = os.Remove(prevPath)
	fmt.Printf("Upgraded Keyway binary at %s to %s.\n", exePath, rel.TagName)
	if isDaemonInstalled() && *noRestart {
		fmt.Println("Note: --no-restart was set; run `keyway daemon restart` when ready.")
	}
	return nil
}

func fetchGitHubRelease(ctx context.Context, apiBase, repo, targetVersion string) (*githubRelease, error) {
	var endpoint string
	if targetVersion == "" {
		endpoint = fmt.Sprintf("%s/repos/%s/releases/latest", apiBase, repo)
	} else {
		endpoint = fmt.Sprintf("%s/repos/%s/releases/tags/%s", apiBase, repo, url.PathEscape(targetVersion))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "keyway-cli/"+version)
	if tok := strings.TrimSpace(os.Getenv("GITHUB_TOKEN")); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch release metadata from %s: %w", endpoint, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		bodySnippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("GitHub API %s returned HTTP %d: %s", endpoint, resp.StatusCode, strings.TrimSpace(string(bodySnippet)))
	}

	var rel githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		return nil, fmt.Errorf("decode release JSON: %w", err)
	}
	return &rel, nil
}

func findReleaseAssets(rel *githubRelease, goos, goarch string) (githubAsset, githubAsset, error) {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	tag := strings.TrimSpace(rel.TagName)
	tagNoV := strings.TrimPrefix(tag, "v")
	candidates := []string{
		fmt.Sprintf("keyway_%s_%s_%s%s", tag, goos, goarch, ext),
		fmt.Sprintf("keyway_%s_%s_%s%s", tagNoV, goos, goarch, ext),
	}

	var archiveAsset, checksumAsset githubAsset
	for _, want := range candidates {
		for _, a := range rel.Assets {
			if a.Name == want {
				archiveAsset = a
				break
			}
		}
		if archiveAsset.Name != "" {
			break
		}
	}
	for _, a := range rel.Assets {
		if a.Name == "SHA256SUMS.txt" {
			checksumAsset = a
			break
		}
	}
	if checksumAsset.Name == "" {
		for _, a := range rel.Assets {
			lower := strings.ToLower(a.Name)
			if lower == "sha256sums.txt" || lower == "checksums.txt" {
				checksumAsset = a
				break
			}
		}
	}

	if archiveAsset.Name == "" {
		var names []string
		for _, a := range rel.Assets {
			names = append(names, a.Name)
		}
		return githubAsset{}, githubAsset{}, fmt.Errorf("release %s does not contain asset %s (available: %s)",
			rel.TagName, candidates[0], strings.Join(names, ", "))
	}
	if checksumAsset.Name == "" {
		return githubAsset{}, githubAsset{}, fmt.Errorf("release %s does not contain SHA256SUMS.txt; refusing unverified install", rel.TagName)
	}
	return archiveAsset, checksumAsset, nil
}

func downloadFile(rawURL, destPath string, limit int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "keyway-cli/"+version)

	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d downloading %s", resp.StatusCode, rawURL)
	}

	f, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(f, io.LimitReader(resp.Body, limit+1))
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(destPath)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(destPath)
		return closeErr
	}
	if n > limit {
		_ = os.Remove(destPath)
		return fmt.Errorf("download exceeded maximum allowed size (%d bytes)", limit)
	}
	return nil
}

func backupDatabaseBeforeUpgrade(dataDir, dbPath, curVer string) (string, error) {
	ts := time.Now().UTC().Format("20060102-150405")
	bakName := fmt.Sprintf("%s.bak-%s-%s", storage.DBFileName, sanitizeVersionTag(curVer), ts)
	bakPath := filepath.Join(dataDir, bakName)

	// Prefer WAL-consistent hot snapshot via VACUUM INTO.
	if st, err := storage.Open(dataDir); err == nil {
		snapErr := st.ExportSQLiteSnapshot(bakPath)
		_ = st.Close()
		if snapErr == nil {
			_ = os.Chmod(bakPath, 0600)
			return bakPath, nil
		}
	}

	// Fallback to safe direct file copy with mode 0600.
	if err := copyFileMode(dbPath, bakPath, 0600); err != nil {
		return "", err
	}
	return bakPath, nil
}

func sanitizeVersionTag(v string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(v) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "._-")
	if out == "" {
		return "unknown"
	}
	return out
}

func swapExecutable(exePath, newPath, prevPath string) error {
	if err := os.Chmod(newPath, 0755); err != nil {
		return fmt.Errorf("chmod %s: %w", newPath, err)
	}
	_ = os.Remove(prevPath)

	if runtime.GOOS == "windows" {
		if err := os.Rename(exePath, prevPath); err != nil {
			return fmt.Errorf("backup current executable to %s: %w", prevPath, err)
		}
		if err := os.Rename(newPath, exePath); err != nil {
			_ = os.Rename(prevPath, exePath)
			return fmt.Errorf("replace executable %s: %w", exePath, err)
		}
		return nil
	}

	if err := copyFileMode(exePath, prevPath, 0755); err != nil {
		return fmt.Errorf("backup current executable to %s: %w", prevPath, err)
	}
	if err := os.Rename(newPath, exePath); err != nil {
		_ = os.Remove(prevPath)
		return fmt.Errorf("replace executable %s: %w", exePath, err)
	}
	return nil
}

func rollbackExecutable(exePath, prevPath string) error {
	if runtime.GOOS == "windows" {
		_ = os.Remove(exePath + ".failed")
		_ = os.Rename(exePath, exePath+".failed")
		if err := os.Rename(prevPath, exePath); err != nil {
			return err
		}
		_ = os.Remove(exePath + ".failed")
		return nil
	}
	return os.Rename(prevPath, exePath)
}

func copyFileMode(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dst)
		return err
	}
	return os.Chmod(dst, mode)
}

// ---- pure testable helpers ----

type parsedSemver struct {
	valid      bool
	major      int
	minor      int
	patch      int
	pre        string
	gitCommits int
}

func parseSemver(raw string) parsedSemver {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "dev") || strings.EqualFold(s, "unknown") {
		return parsedSemver{valid: false}
	}
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}

	core := s
	suffix := ""
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		core = s[:idx]
		suffix = s[idx+1:]
	}

	parts := strings.Split(core, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return parsedSemver{valid: false}
	}
	major, err := strconv.Atoi(parts[0])
	if err != nil || major < 0 {
		return parsedSemver{valid: false}
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil || minor < 0 {
		return parsedSemver{valid: false}
	}
	patch := 0
	if len(parts) == 3 {
		patch, err = strconv.Atoi(parts[2])
		if err != nil || patch < 0 {
			return parsedSemver{valid: false}
		}
	}

	res := parsedSemver{
		valid: true,
		major: major,
		minor: minor,
		patch: patch,
	}
	if suffix != "" {
		if m := gitDescribeRe.FindStringSubmatch(suffix); len(m) == 3 {
			res.pre = m[1]
			res.gitCommits, _ = strconv.Atoi(m[2])
		} else if suffix != "dirty" {
			res.pre = strings.TrimSuffix(suffix, "-dirty")
		}
	}
	return res
}

// compareSemver compares two version strings (returning -1, 0, or 1).
// Supports standard semver (v1.2.3, v1.2.3-rc.1), git-describe offsets (v1.2.3-7-gabc),
// and development builds ("dev", treated as older than any tagged release).
func compareSemver(a, b string) int {
	pa := parseSemver(a)
	pb := parseSemver(b)
	if !pa.valid && !pb.valid {
		return 0
	}
	if !pa.valid {
		return -1
	}
	if !pb.valid {
		return 1
	}
	if pa.major != pb.major {
		return cmpInt(pa.major, pb.major)
	}
	if pa.minor != pb.minor {
		return cmpInt(pa.minor, pb.minor)
	}
	if pa.patch != pb.patch {
		return cmpInt(pa.patch, pb.patch)
	}

	// Prerelease precedes final release.
	if pa.pre != pb.pre {
		if pa.pre == "" {
			return 1
		}
		if pb.pre == "" {
			return -1
		}
		if c := comparePrerelease(pa.pre, pb.pre); c != 0 {
			return c
		}
	}

	if pa.gitCommits != pb.gitCommits {
		return cmpInt(pa.gitCommits, pb.gitCommits)
	}
	return 0
}

func comparePrerelease(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	n := len(pa)
	if len(pb) < n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		if pa[i] == pb[i] {
			continue
		}
		na, errA := strconv.Atoi(pa[i])
		nb, errB := strconv.Atoi(pb[i])
		switch {
		case errA == nil && errB == nil:
			return cmpInt(na, nb)
		case errA == nil:
			return -1
		case errB == nil:
			return 1
		default:
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	return cmpInt(len(pa), len(pb))
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// parseSHA256Sums parses a standard SHA256SUMS.txt file into a map of filename -> lowercase hex digest.
func parseSHA256Sums(content string) map[string]string {
	out := make(map[string]string)
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		digest := strings.ToLower(strings.TrimSpace(fields[0]))
		if !sha256HexRe.MatchString(digest) {
			continue
		}
		name := strings.TrimSpace(strings.TrimPrefix(line, fields[0]))
		name = strings.TrimPrefix(name, "*")
		name = strings.TrimPrefix(name, "./")
		if name != "" {
			out[name] = digest
		}
	}
	return out
}

// verifyFileSHA256 verifies that the file at path matches expectedHex (64 hex chars).
func verifyFileSHA256(path, expectedHex string) error {
	expected := strings.ToLower(strings.TrimSpace(expectedHex))
	if !sha256HexRe.MatchString(expected) {
		return fmt.Errorf("invalid expected SHA-256 hex %q", expectedHex)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	actual := hex.EncodeToString(h.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(actual), []byte(expected)) != 1 {
		return fmt.Errorf("SHA-256 mismatch: expected %s, got %s", expected, actual)
	}
	return nil
}

func validateArchiveEntryPath(raw string) (string, error) {
	if raw == "" || strings.ContainsRune(raw, '\x00') {
		return "", fmt.Errorf("archive contains empty or NUL path")
	}
	if strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, `\`) || filepath.IsAbs(raw) {
		return "", fmt.Errorf("archive contains absolute path %q", raw)
	}
	// Reject Windows drive-letter paths (e.g. C:\foo or C:/foo) on any OS.
	if len(raw) >= 2 && raw[1] == ':' && ((raw[0] >= 'a' && raw[0] <= 'z') || (raw[0] >= 'A' && raw[0] <= 'Z')) {
		return "", fmt.Errorf("archive contains drive-letter path %q", raw)
	}
	norm := strings.ReplaceAll(raw, `\`, "/")
	for _, seg := range strings.Split(norm, "/") {
		if seg == ".." {
			return "", fmt.Errorf("archive contains path traversal %q", raw)
		}
	}
	cleaned := path.Clean(norm)
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", fmt.Errorf("archive contains unsafe path %q", raw)
	}
	return cleaned, nil
}

// extractBinaryFromTarGz extracts binaryName from a .tar.gz archive directly to destPath
// using pure Go stdlib (no external tar binary). Rejects path traversal and limits size to 128MB.
func extractBinaryFromTarGz(tgzPath, binaryName, destPath string) error {
	f, err := os.Open(tgzPath)
	if err != nil {
		return err
	}
	defer f.Close()

	gzr, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("open gzip: %w", err)
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	found := false

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			if found {
				_ = os.Remove(destPath)
			}
			return fmt.Errorf("read tar header: %w", err)
		}

		cleaned, verr := validateArchiveEntryPath(hdr.Name)
		if verr != nil {
			if found {
				_ = os.Remove(destPath)
			}
			return verr
		}

		if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink {
			if _, lerr := validateArchiveEntryPath(hdr.Linkname); lerr != nil {
				if found {
					_ = os.Remove(destPath)
				}
				return fmt.Errorf("archive contains unsafe link target %q", hdr.Linkname)
			}
			continue
		}

		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			continue
		}
		if found || path.Base(cleaned) != binaryName {
			continue
		}
		if hdr.Size > maxExtractBinaryBytes {
			return fmt.Errorf("binary %q exceeds %d-byte limit (%d bytes)", binaryName, maxExtractBinaryBytes, hdr.Size)
		}

		if err := writeLimitedExecutable(tr, destPath, maxExtractBinaryBytes); err != nil {
			return err
		}
		found = true
	}

	if !found {
		return fmt.Errorf("binary %q not found in archive %s", binaryName, filepath.Base(tgzPath))
	}
	return nil
}

// extractBinaryFromZip extracts binaryName from a .zip archive directly to destPath,
// rejecting path traversal and enforcing the 128MB size cap.
func extractBinaryFromZip(zipPath, binaryName, destPath string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("open zip: %w", err)
	}
	defer zr.Close()

	found := false
	for _, zf := range zr.File {
		cleaned, verr := validateArchiveEntryPath(zf.Name)
		if verr != nil {
			if found {
				_ = os.Remove(destPath)
			}
			return verr
		}
		if zf.FileInfo().IsDir() || found || path.Base(cleaned) != binaryName {
			continue
		}
		if zf.UncompressedSize64 > uint64(maxExtractBinaryBytes) {
			return fmt.Errorf("binary %q exceeds %d-byte limit", binaryName, maxExtractBinaryBytes)
		}
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		werr := writeLimitedExecutable(rc, destPath, maxExtractBinaryBytes)
		_ = rc.Close()
		if werr != nil {
			return werr
		}
		found = true
	}
	if !found {
		return fmt.Errorf("binary %q not found in archive %s", binaryName, filepath.Base(zipPath))
	}
	return nil
}

func writeLimitedExecutable(r io.Reader, destPath string, limit int64) error {
	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return fmt.Errorf("create %s: %w", destPath, err)
	}
	n, copyErr := io.Copy(out, io.LimitReader(r, limit+1))
	syncErr := out.Sync()
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(destPath)
		return copyErr
	}
	if syncErr != nil {
		_ = os.Remove(destPath)
		return syncErr
	}
	if closeErr != nil {
		_ = os.Remove(destPath)
		return closeErr
	}
	if n > limit {
		_ = os.Remove(destPath)
		return fmt.Errorf("extracted binary exceeds %d-byte limit", limit)
	}
	return os.Chmod(destPath, 0755)
}
