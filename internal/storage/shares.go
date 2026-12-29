package storage

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/geeyu/keyway/internal/domain"
)

const shareSelectColumns = `
	id, name, slug, target_type, service_id, target_path, target_url,
	network, gate, capability, token_hash, passcode_hash, max_uses, used_count, expires_at, created_at
`

func scanShareRow(scan func(dest ...any) error) (domain.ShareLink, error) {
	var (
		l      domain.ShareLink
		tType  string
		netStr string
		gate   string
		capStr string
		expStr string
		creStr string
	)
	if err := scan(
		&l.ID, &l.Name, &l.Slug, &tType, &l.ServiceID, &l.TargetPath, &l.TargetURL,
		&netStr, &gate, &capStr, &l.TokenHash, &l.PasscodeHash, &l.MaxUses, &l.UsedCount, &expStr, &creStr,
	); err != nil {
		return domain.ShareLink{}, err
	}
	l.TargetType = domain.ShareTargetType(tType)
	l.Network = domain.ShareNetwork(netStr)
	l.Gate = domain.ShareGate(gate)
	l.Capability = domain.ShareCapability(capStr)
	l.HasPasscode = l.PasscodeHash != ""
	l.AllowWS = l.EffectiveCapability() == domain.ShareCapRealtime
	l.ExpiresAt = parseOptTime(expStr)
	l.CreatedAt = parseTime(creStr)
	return l, nil
}

// CreateShare creates a first-class, decoupled Share mounted natively at /s/<key>/.
// Returns the persisted ShareLink and the raw key (either the custom slug or generated kws_<hex>).
// Slow operations (DNS/selfCheck, filesystem validation, and bcrypt hashing) execute
// before acquiring s.mu so SQLite writes never stall behind network or CPU work.
func (s *Store) CreateShare(in domain.CreateShareInput, selfCheck domain.HostCheckFunc) (domain.ShareLink, string, error) {
	netMode, err := domain.ValidateShareNetwork(in.Network)
	if err != nil {
		return domain.ShareLink{}, "", err
	}
	capMode, err := domain.ValidateShareCapability(in.Capability)
	if err != nil {
		return domain.ShareLink{}, "", err
	}
	slug, err := domain.ValidateShareSlug(in.Slug)
	if err != nil {
		return domain.ShareLink{}, "", err
	}
	passcode, err := domain.ValidateSharePasscode(in.Passcode)
	if err != nil {
		return domain.ShareLink{}, "", err
	}

	name := strings.TrimSpace(in.Name)
	if len([]rune(name)) > domain.MaxTokenNameLen {
		return domain.ShareLink{}, "", fmt.Errorf("%w: share name exceeds %d characters", domain.ErrInvalidInput, domain.MaxTokenNameLen)
	}
	if in.MaxUses < 0 || in.MaxUses > 100000 {
		return domain.ShareLink{}, "", fmt.Errorf("%w: max_uses must be between 0 and 100000", domain.ErrInvalidInput)
	}
	if in.TTL < 0 {
		return domain.ShareLink{}, "", fmt.Errorf("%w: ttl cannot be negative", domain.ErrInvalidInput)
	}
	if in.TTL > 0 && in.TTL < time.Minute {
		return domain.ShareLink{}, "", fmt.Errorf("%w: ttl must be 0 (permanent) or at least 1 minute", domain.ErrInvalidInput)
	}

	targetType := in.TargetType
	if targetType == "" {
		switch {
		case strings.TrimSpace(in.ServiceID) != "":
			targetType = domain.ShareTargetService
		case strings.HasPrefix(strings.TrimSpace(in.TargetURL), "/"):
			targetType = domain.ShareTargetStatic
		default:
			targetType = domain.ShareTargetUpstream
		}
	}

	var (
		serviceID  string
		targetPath string
		targetURL  string
	)
	switch targetType {
	case domain.ShareTargetService:
		serviceID = strings.TrimSpace(in.ServiceID)
		if serviceID == "" {
			return domain.ShareLink{}, "", fmt.Errorf("%w: service_id is required for service share", domain.ErrInvalidInput)
		}
		// Fast off-lock precheck against readDB so invalid service IDs fail before bcrypt.
		var (
			svcPath    string
			accessMode string
			noAuth     int
		)
		err := s.readDB.QueryRow(`SELECT path, access_mode, no_auth FROM services WHERE id = ?`, serviceID).Scan(&svcPath, &accessMode, &noAuth)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ShareLink{}, "", fmt.Errorf("%w: service %s", domain.ErrNotFound, serviceID)
		}
		if err != nil {
			return domain.ShareLink{}, "", err
		}
		effAccess := domain.Service{AccessMode: domain.AccessMode(accessMode), NoAuth: noAuth != 0}.EffectiveAccessMode()
		if effAccess == domain.AccessLANOnly && netMode != domain.ShareNetworkLAN {
			return domain.ShareLink{}, "", fmt.Errorf("%w: service %q is lan_only and cannot be shared with network=public (use --lan)", domain.ErrForbidden, serviceID)
		}
		normPath, nerr := domain.NormalizeShareTargetPath(in.TargetPath, domain.ProxyPrefix+svcPath)
		if nerr != nil {
			return domain.ShareLink{}, "", nerr
		}
		targetPath = normPath

	case domain.ShareTargetUpstream:
		validated, verr := domain.ValidateShareUpstreamURL(in.TargetURL, selfCheck)
		if verr != nil {
			return domain.ShareLink{}, "", verr
		}
		targetURL = validated

	case domain.ShareTargetStatic:
		validated, verr := domain.ValidateStaticBackendPath(in.TargetURL)
		if verr != nil {
			return domain.ShareLink{}, "", verr
		}
		targetURL = validated
		// Static file hosting is inherently read-only.
		capMode = domain.ShareCapReadOnly

	default:
		return domain.ShareLink{}, "", fmt.Errorf("%w: invalid target_type %q", domain.ErrInvalidInput, targetType)
	}

	// Determine key, gate, and passcode hash before taking s.mu.
	rawKey := slug
	gate := domain.ShareGateOpen
	if rawKey == "" {
		rawBytes := make([]byte, 24)
		if _, err := rand.Read(rawBytes); err != nil {
			return domain.ShareLink{}, "", err
		}
		rawKey = domain.ShareKeyPrefix + hex.EncodeToString(rawBytes)
		gate = domain.ShareGateSecret
	}
	var passcodeHash string
	if passcode != "" {
		gate = domain.ShareGatePasscode
		h, err := bcrypt.GenerateFromPassword([]byte(passcode), bcrypt.DefaultCost)
		if err != nil {
			return domain.ShareLink{}, "", fmt.Errorf("hash passcode: %w", err)
		}
		passcodeHash = string(h)
	}

	keyHashBytes := sha256.Sum256([]byte(rawKey))
	keyHash := hex.EncodeToString(keyHashBytes[:])

	idBytes := make([]byte, 8)
	if _, err := rand.Read(idBytes); err != nil {
		return domain.ShareLink{}, "", err
	}

	// Acquire write lock only for the fast transactional uniqueness checks & INSERT.
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return domain.ShareLink{}, "", err
	}
	defer tx.Rollback()

	if targetType == domain.ShareTargetService {
		var (
			svcPath    string
			accessMode string
			noAuth     int
		)
		err := tx.QueryRow(`SELECT path, access_mode, no_auth FROM services WHERE id = ?`, serviceID).Scan(&svcPath, &accessMode, &noAuth)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ShareLink{}, "", fmt.Errorf("%w: service %s", domain.ErrNotFound, serviceID)
		}
		if err != nil {
			return domain.ShareLink{}, "", err
		}
		effAccess := domain.Service{AccessMode: domain.AccessMode(accessMode), NoAuth: noAuth != 0}.EffectiveAccessMode()
		if effAccess == domain.AccessLANOnly && netMode != domain.ShareNetworkLAN {
			return domain.ShareLink{}, "", fmt.Errorf("%w: service %q is lan_only and cannot be shared with network=public (use --lan)", domain.ErrForbidden, serviceID)
		}
		normPath, nerr := domain.NormalizeShareTargetPath(in.TargetPath, domain.ProxyPrefix+svcPath)
		if nerr != nil {
			return domain.ShareLink{}, "", nerr
		}
		targetPath = normPath
	}

	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339)

	if slug != "" {
		var (
			existingID  string
			existingExp string
			existingMax int
			existingUse int
		)
		err := tx.QueryRow(
			`SELECT id, expires_at, max_uses, used_count FROM share_links WHERE slug = ? OR token_hash = ?`,
			slug, keyHash,
		).Scan(&existingID, &existingExp, &existingMax, &existingUse)
		if err == nil && existingID != "" {
			// Automatically reclaim slug if the occupying share is already expired or exhausted.
			expired := existingExp != "" && existingExp <= nowStr
			exhausted := existingMax > 0 && existingUse >= existingMax
			if expired || exhausted {
				if _, derr := tx.Exec(`DELETE FROM share_links WHERE id = ?`, existingID); derr != nil {
					return domain.ShareLink{}, "", fmt.Errorf("reclaim expired share slug: %w", derr)
				}
			} else {
				return domain.ShareLink{}, "", fmt.Errorf("%w: share slug %q is already in use", domain.ErrConflict, slug)
			}
		} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return domain.ShareLink{}, "", err
		}
	}

	var expPtr *time.Time
	expStr := ""
	if in.TTL > 0 {
		t := now.Add(in.TTL)
		expPtr = &t
		expStr = t.Format(time.RFC3339)
	}

	link := domain.ShareLink{
		ID:           domain.ShareIDPrefix + hex.EncodeToString(idBytes),
		Name:         name,
		Slug:         slug,
		TargetType:   targetType,
		ServiceID:    serviceID,
		TargetPath:   targetPath,
		TargetURL:    targetURL,
		Network:      netMode,
		Gate:         gate,
		Capability:   capMode,
		HasPasscode:  passcodeHash != "",
		TokenHash:    keyHash,
		PasscodeHash: passcodeHash,
		AllowWS:      capMode == domain.ShareCapRealtime,
		MaxUses:      in.MaxUses,
		UsedCount:    0,
		ExpiresAt:    expPtr,
		CreatedAt:    now,
	}

	_, err = tx.Exec(`
		INSERT INTO share_links (
			id, name, slug, target_type, service_id, target_path, target_url,
			network, gate, capability, token_hash, passcode_hash, max_uses, used_count, expires_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?)`,
		link.ID, link.Name, link.Slug, string(link.TargetType), link.ServiceID, link.TargetPath, link.TargetURL,
		string(link.Network), string(link.Gate), string(link.Capability),
		link.TokenHash, link.PasscodeHash, link.MaxUses, expStr, nowStr,
	)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return domain.ShareLink{}, "", fmt.Errorf("%w: share slug %q is already in use", domain.ErrConflict, slug)
		}
		return domain.ShareLink{}, "", fmt.Errorf("insert share_link: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return domain.ShareLink{}, "", err
	}
	return link, rawKey, nil
}

// CreateShareLink is a convenience helper creating a service-scoped secret share.
func (s *Store) CreateShareLink(serviceID, name string, allowWS bool, maxUses int, ttl time.Duration) (domain.ShareLink, string, error) {
	return s.CreateShareLinkWithPath(serviceID, name, "", allowWS, maxUses, ttl)
}

// CreateShareLinkWithPath is a convenience helper creating a service/subpath secret share.
func (s *Store) CreateShareLinkWithPath(serviceID, name, targetPath string, allowWS bool, maxUses int, ttl time.Duration) (domain.ShareLink, string, error) {
	capMode := domain.ShareCapReadOnly
	if allowWS {
		capMode = domain.ShareCapRealtime
	}
	return s.CreateShare(domain.CreateShareInput{
		Name:       name,
		TargetType: domain.ShareTargetService,
		ServiceID:  serviceID,
		TargetPath: targetPath,
		Network:    domain.ShareNetworkPublic,
		Capability: capMode,
		MaxUses:    maxUses,
		TTL:        ttl,
	}, nil)
}

// ListShareLinks returns active (non-expired or permanent) shares, optionally filtered by serviceID.
func (s *Store) ListShareLinks(serviceID string) ([]domain.ShareLink, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	var (
		rows *sql.Rows
		err  error
	)
	if serviceID != "" {
		rows, err = s.readDB.Query(`
			SELECT `+shareSelectColumns+`
			FROM share_links
			WHERE service_id = ? AND (expires_at = '' OR expires_at > ?)
			ORDER BY created_at DESC`, serviceID, now)
	} else {
		rows, err = s.readDB.Query(`
			SELECT `+shareSelectColumns+`
			FROM share_links
			WHERE expires_at = '' OR expires_at > ?
			ORDER BY created_at DESC`, now)
	}
	if err != nil {
		return nil, fmt.Errorf("list share links: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ShareLink, 0)
	for rows.Next() {
		l, err := scanShareRow(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// LookupShareByKey fetches a ShareLink by its raw URL key (custom slug OR kws_<hex>) via O(1) SHA-256 lookup
// without mutating used_count. Returns (nil, nil) if not found.
func (s *Store) LookupShareByKey(rawKey string) (*domain.ShareLink, error) {
	rawKey = strings.TrimSpace(rawKey)
	if rawKey == "" {
		return nil, nil
	}
	hash := sha256.Sum256([]byte(rawKey))
	hashHex := hex.EncodeToString(hash[:])

	row := s.readDB.QueryRow(`SELECT `+shareSelectColumns+` FROM share_links WHERE token_hash = ?`, hashHex)
	l, err := scanShareRow(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("lookup share by key: %w", err)
	}
	return &l, nil
}

// GetShareLink fetches a ShareLink by ID without modifying used_count.
func (s *Store) GetShareLink(id string) (*domain.ShareLink, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, nil
	}
	row := s.readDB.QueryRow(`SELECT `+shareSelectColumns+` FROM share_links WHERE id = ?`, id)
	l, err := scanShareRow(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get share link: %w", err)
	}
	return &l, nil
}

// ConsumeShareUse atomically increments used_count iff the share exists, is not expired,
// and has remaining capacity (max_uses == 0 OR used_count < max_uses).
func (s *Store) ConsumeShareUse(id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(`
		UPDATE share_links
		SET used_count = used_count + 1
		WHERE id = ?
		  AND (expires_at = '' OR expires_at > ?)
		  AND (max_uses = 0 OR used_count < max_uses)`,
		id, now,
	)
	if err != nil {
		return false, fmt.Errorf("consume share use: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// TouchShareUse increments used_count for unlimited-use shares (best-effort analytics).
func (s *Store) TouchShareUse(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.db.Exec(`UPDATE share_links SET used_count = used_count + 1 WHERE id = ?`, id)
}

// RevokeShareLink deletes a share link by ID or slug, immediately invalidating access.
func (s *Store) RevokeShareLink(idOrSlug string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ref := strings.TrimSpace(idOrSlug)
	res, err := s.db.Exec(`DELETE FROM share_links WHERE id = ? OR (slug != '' AND slug = ?)`, ref, ref)
	if err != nil {
		return fmt.Errorf("revoke share link: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("%w: share link %s", domain.ErrNotFound, ref)
	}
	return nil
}

// PruneShareLinks deletes all expired (non-permanent) or exhausted share links from SQLite.
func (s *Store) PruneShareLinks() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(`
		DELETE FROM share_links
		WHERE (expires_at != '' AND expires_at <= ?)
		   OR (max_uses > 0 AND used_count >= max_uses)`, now)
	if err != nil {
		return 0, fmt.Errorf("prune share links: %w", err)
	}
	return res.RowsAffected()
}
