package httpserver

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/geeyu/keyway/internal/sysports"
)

const (
	maxQRURLLength           = 512
	defaultUpdateCheckURL    = "https://api.github.com/repos/geeyu/keyway/releases/latest"
	defaultReleaseTagBaseURL = "https://github.com/geeyu/keyway/releases/tag/"
	defaultUpgradeCmd        = "keyway upgrade"
	maxUpdateResponseBytes   = 256 << 10
)

type systemUpdateCheckResponse struct {
	Current    string `json:"current"`
	Latest     string `json:"latest"`
	HasUpdate  bool   `json:"has_update"`
	ReleaseURL string `json:"release_url"`
	UpgradeCmd string `json:"upgrade_cmd"`
	CheckedAt  string `json:"checked_at"`
	Error      string `json:"error"`
}

// handleAPISystemPorts returns currently listening local TCP ports on the host
// so the user can pick a running service with one click in the New Service modal.
func (s *Server) handleAPISystemPorts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	snap := s.router.Snapshot()
	ports := sysports.DiscoverListening(r.Context(), s.opts.ListenPort, snap.Services)
	writeJSON(w, http.StatusOK, map[string]any{
		"ports":       ports,
		"lan_origins": sysports.DetectLANOrigins(s.opts.ListenPort),
	})
}

// handleSystemQR renders a 256x256 PNG QR code for a validated HTTP(S) URL.
// Falls back to the configured PublicOrigin or current request origin when ?url= is omitted.
func (s *Server) handleSystemQR(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	rawURL := strings.TrimSpace(r.URL.Query().Get("url"))
	if rawURL == "" {
		origin := strings.TrimSpace(s.router.Snapshot().Settings.PublicOrigin)
		if origin == "" {
			origin = s.forwardedProto(r) + "://" + s.forwardedHost(r)
		}
		rawURL = strings.TrimRight(origin, "/") + "/"
	}

	if err := validateQRURL(rawURL); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	pngBytes, err := qrcode.Encode(rawURL, qrcode.Medium, 256)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "qr generation failed"})
		return
	}

	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pngBytes)
}

// handleSystemUpdateCheck performs an explicit on-demand check against the configured
// GitHub releases endpoint (never invoked automatically in background).
func (s *Server) handleSystemUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	checkURL := strings.TrimSpace(s.opts.UpdateCheckURL)
	if checkURL == "" {
		checkURL = defaultUpdateCheckURL
	}
	current := strings.TrimSpace(s.opts.Version)
	if current == "" {
		current = "dev"
	}

	out := systemUpdateCheckResponse{
		Current:    current,
		UpgradeCmd: defaultUpgradeCmd,
		CheckedAt:  time.Now().UTC().Format(time.RFC3339),
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, checkURL, nil)
	if err != nil {
		out.Error = "invalid update check URL"
		writeJSON(w, http.StatusOK, out)
		return
	}
	req.Header.Set("User-Agent", "Keyway/"+current)
	req.Header.Set("Accept", "application/vnd.github+json")

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		out.Error = "unable to reach update server"
		writeJSON(w, http.StatusOK, out)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		out.Error = fmt.Sprintf("update server returned HTTP %d", resp.StatusCode)
		writeJSON(w, http.StatusOK, out)
		return
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxUpdateResponseBytes+1))
	if err != nil || len(body) > maxUpdateResponseBytes {
		out.Error = "failed to read release metadata"
		writeJSON(w, http.StatusOK, out)
		return
	}

	var release struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.Unmarshal(body, &release); err != nil {
		out.Error = "invalid release metadata from update server"
		writeJSON(w, http.StatusOK, out)
		return
	}

	latest := strings.TrimSpace(release.TagName)
	if latest == "" {
		out.Error = "release metadata missing tag_name"
		writeJSON(w, http.StatusOK, out)
		return
	}

	releaseURL := strings.TrimSpace(release.HTMLURL)
	if !isValidHTTPURL(releaseURL) {
		releaseURL = defaultReleaseTagBaseURL + url.PathEscape(latest)
	}

	out.Latest = latest
	out.ReleaseURL = releaseURL
	out.HasUpdate = compareVersionTags(current, latest) < 0
	writeJSON(w, http.StatusOK, out)
}

func validateQRURL(rawURL string) error {
	if rawURL == "" {
		return fmt.Errorf("url is required")
	}
	if len(rawURL) > maxQRURLLength {
		return fmt.Errorf("url exceeds maximum length of %d characters", maxQRURLLength)
	}
	if !isValidHTTPURL(rawURL) {
		return fmt.Errorf("url must be a valid http or https URL with a host")
	}
	return nil
}

func isValidHTTPURL(rawURL string) bool {
	if rawURL == "" || strings.ContainsAny(rawURL, "\r\n") {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	return u.Host != "" && strings.TrimSpace(u.Hostname()) != ""
}

type semverTag struct {
	major        int
	minor        int
	patch        int
	prerelease   string
	commitsAhead int
	valid        bool
}

// compareVersionTags compares two version tags (e.g. "v1.1.0", "v1.1.0-3-gabc1234-dirty", "dev").
// Returns -1 if current < latest, 0 if equal or non-comparable (e.g. "dev"), +1 if current > latest.
func compareVersionTags(current, latest string) int {
	cur := parseVersionTag(current)
	lat := parseVersionTag(latest)
	if !cur.valid || !lat.valid {
		return 0
	}
	if c := cmpInt(cur.major, lat.major); c != 0 {
		return c
	}
	if c := cmpInt(cur.minor, lat.minor); c != 0 {
		return c
	}
	if c := cmpInt(cur.patch, lat.patch); c != 0 {
		return c
	}
	if c := comparePrerelease(cur.prerelease, lat.prerelease); c != 0 {
		return c
	}
	return cmpInt(cur.commitsAhead, lat.commitsAhead)
}

func parseVersionTag(raw string) semverTag {
	s := strings.TrimSpace(raw)
	if s == "" {
		return semverTag{}
	}
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSuffix(s, "-dirty")
	if s == "" || strings.EqualFold(s, "dev") {
		return semverTag{}
	}
	if strings.HasPrefix(s, "v") || strings.HasPrefix(s, "V") {
		s = s[1:]
	}

	var commitsAhead int
	s, commitsAhead = stripGitDescribe(s)

	core := s
	prerelease := ""
	if dash := strings.IndexByte(s, '-'); dash >= 0 {
		core = s[:dash]
		prerelease = s[dash+1:]
	}

	parts := strings.Split(core, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return semverTag{}
	}
	major, ok := parseNonNegInt(parts[0])
	if !ok {
		return semverTag{}
	}
	minor, ok := parseNonNegInt(parts[1])
	if !ok {
		return semverTag{}
	}
	patch := 0
	if len(parts) == 3 {
		patch, ok = parseNonNegInt(parts[2])
		if !ok {
			return semverTag{}
		}
	}
	return semverTag{
		major:        major,
		minor:        minor,
		patch:        patch,
		prerelease:   prerelease,
		commitsAhead: commitsAhead,
		valid:        true,
	}
}

func stripGitDescribe(s string) (string, int) {
	gIdx := strings.LastIndex(s, "-g")
	if gIdx <= 0 {
		return s, 0
	}
	hash := s[gIdx+2:]
	if len(hash) < 4 || !isHexString(hash) {
		return s, 0
	}
	prefix := s[:gIdx]
	nIdx := strings.LastIndexByte(prefix, '-')
	if nIdx <= 0 {
		return s, 0
	}
	n, ok := parseNonNegInt(prefix[nIdx+1:])
	if !ok {
		return s, 0
	}
	return prefix[:nIdx], n
}

func comparePrerelease(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" {
		return 1
	}
	if b == "" {
		return -1
	}
	aParts := strings.Split(a, ".")
	bParts := strings.Split(b, ".")
	limit := len(aParts)
	if len(bParts) < limit {
		limit = len(bParts)
	}
	for i := 0; i < limit; i++ {
		ap, bp := aParts[i], bParts[i]
		if ap == bp {
			continue
		}
		aNum, aIsNum := parseNonNegInt(ap)
		bNum, bIsNum := parseNonNegInt(bp)
		switch {
		case aIsNum && bIsNum:
			return cmpInt(aNum, bNum)
		case aIsNum && !bIsNum:
			return -1
		case !aIsNum && bIsNum:
			return 1
		default:
			return strings.Compare(ap, bp)
		}
	}
	return cmpInt(len(aParts), len(bParts))
}

func parseNonNegInt(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 0 {
		return 0, false
	}
	return v, true
}

func isHexString(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isDigit := c >= '0' && c <= '9'
		isLower := c >= 'a' && c <= 'f'
		isUpper := c >= 'A' && c <= 'F'
		if !isDigit && !isLower && !isUpper {
			return false
		}
	}
	return true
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
