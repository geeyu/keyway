package version

import (
	"strconv"
	"strings"
)

// Semver represents a parsed semantic version tag with optional prerelease
// identifiers and git-describe commit offset (e.g. v1.2.3-7-gabc1234-dirty).
type Semver struct {
	Valid        bool
	Major        int
	Minor        int
	Patch        int
	Prerelease   string
	CommitsAhead int
}

// Parse parses a version string into a Semver.
// Empty strings, "dev", "dev-dirty", and "unknown" return Semver{Valid: false}.
func Parse(raw string) Semver {
	s := strings.TrimSpace(raw)
	if s == "" {
		return Semver{}
	}
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	s = strings.TrimSuffix(s, "-dirty")
	if s == "" || strings.EqualFold(s, "dev") || strings.EqualFold(s, "unknown") {
		return Semver{}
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
		return Semver{}
	}
	major, ok := parseNonNegInt(parts[0])
	if !ok {
		return Semver{}
	}
	minor, ok := parseNonNegInt(parts[1])
	if !ok {
		return Semver{}
	}
	patch := 0
	if len(parts) == 3 {
		patch, ok = parseNonNegInt(parts[2])
		if !ok {
			return Semver{}
		}
	}

	return Semver{
		Valid:        true,
		Major:        major,
		Minor:        minor,
		Patch:        patch,
		Prerelease:   prerelease,
		CommitsAhead: commitsAhead,
	}
}

// Compare compares two version strings, returning -1 if a < b, 0 if equal, +1 if a > b.
// When devIsOlder is true (CLI upgrade mode), an invalid/dev version is treated as older
// than any valid release; when false (UI update badge mode), non-comparable pairs return 0.
func Compare(a, b string, devIsOlder bool) int {
	pa := Parse(a)
	pb := Parse(b)
	if !pa.Valid || !pb.Valid {
		if !devIsOlder || (!pa.Valid && !pb.Valid) {
			return 0
		}
		if !pa.Valid {
			return -1
		}
		return 1
	}
	if c := cmpInt(pa.Major, pb.Major); c != 0 {
		return c
	}
	if c := cmpInt(pa.Minor, pb.Minor); c != 0 {
		return c
	}
	if c := cmpInt(pa.Patch, pb.Patch); c != 0 {
		return c
	}
	if c := comparePrerelease(pa.Prerelease, pb.Prerelease); c != 0 {
		return c
	}
	return cmpInt(pa.CommitsAhead, pb.CommitsAhead)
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
