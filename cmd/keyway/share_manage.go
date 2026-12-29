package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/storage"
	"github.com/geeyu/keyway/internal/sysports"
)

// ---- Finalize + live verification + output ----

type shareCLIOutput struct {
	Share      domain.ShareLink `json:"share"`
	RawKey     string           `json:"raw_key"`
	SharePath  string           `json:"share_path"`
	ShareURL   string           `json:"share_url"`
	PublicURL  string           `json:"public_url,omitempty"`
	LANURL     string           `json:"lan_url,omitempty"`
	Passcode   string           `json:"passcode,omitempty"`
	Verified   string           `json:"verified"`
	LANChecked bool             `json:"lan_isolation_checked,omitempty"`
}

func finishCLIShare(st *storage.Store, link domain.ShareLink, rawKey, passcode, generatedPasscode string, noVerify, asJSON bool) error {
	auditTarget := link.ServiceID
	if auditTarget == "" {
		auditTarget = link.TargetURL
	}
	ttlDesc := "permanent"
	if link.ExpiresAt != nil {
		ttlDesc = link.ExpiresAt.Format(time.RFC3339)
	}
	_ = st.LogAudit(domain.AuditEvent{
		Action: domain.ActionShareCreated,
		Target: auditTarget,
		Result: domain.ResultOK,
		Detail: fmt.Sprintf("CLI id=%s type=%s net=%s gate=%s cap=%s exp=%s", link.ID, link.TargetType, link.Network, link.Gate, link.Capability, ttlDesc),
	})

	settings, _ := st.GetSettings()
	gwPort := detectDaemonPort()
	sharePath := domain.SharePrefix + "/" + rawKey + "/"
	pubOrigin := strings.TrimRight(strings.TrimSpace(settings.PublicOrigin), "/")
	lanOrigins := sysports.DetectLANOrigins(gwPort)

	lanURL := ""
	if len(lanOrigins) > 0 {
		lanURL = strings.TrimRight(lanOrigins[0], "/") + sharePath
	}
	pubURL := ""
	if link.EffectiveNetwork() == domain.ShareNetworkPublic && pubOrigin != "" {
		pubURL = pubOrigin + sharePath
	}
	primaryURL := pubURL
	if primaryURL == "" {
		primaryURL = lanURL
	}
	if primaryURL == "" {
		primaryURL = fmt.Sprintf("http://127.0.0.1:%d%s", gwPort, sharePath)
	}

	verified := "skipped"
	lanChecked := false
	if !noVerify {
		switch {
		case link.MaxUses > 0:
			verified = "skipped_limited_uses"
		case link.EffectiveNetwork() == domain.ShareNetworkLAN:
			localProbe := fmt.Sprintf("http://127.0.0.1:%d%s", gwPort, sharePath)
			if err := verifyShareHTTPWithRetry(localProbe, passcode, nil); err != nil {
				return fmt.Errorf("LAN live verification failed for %s: %w", localProbe, err)
			}
			if pubOrigin != "" {
				pubProbe := pubOrigin + sharePath
				if err := assertSharePublicBlocked(pubProbe); err != nil {
					return fmt.Errorf("LAN isolation check failed for %s: %w", pubProbe, err)
				}
				lanChecked = true
			}
			verified = "lan_http_200"
		case pubURL != "":
			if err := verifyShareHTTPWithRetry(pubURL, passcode, nil); err != nil {
				return fmt.Errorf("public live verification failed for %s: %w", pubURL, err)
			}
			if passcode != "" {
				verified = "public_passcode_200"
			} else {
				verified = "public_http_200"
			}
		default:
			verified = "local_created"
		}
	}

	out := shareCLIOutput{
		Share:      link,
		RawKey:     rawKey,
		SharePath:  sharePath,
		ShareURL:   primaryURL,
		PublicURL:  pubURL,
		LANURL:     lanURL,
		Passcode:   generatedPasscode,
		Verified:   verified,
		LANChecked: lanChecked,
	}

	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	}

	expStr := "permanent (never expires)"
	if link.ExpiresAt != nil {
		expStr = link.ExpiresAt.Local().Format(time.RFC3339)
	}
	usesStr := "unlimited"
	if link.MaxUses > 0 {
		usesStr = strconv.Itoa(link.MaxUses)
	}
	fmt.Printf("Created share id=%s type=%s network=%s gate=%s cap=%s uses=%s expires=%s\n",
		link.ID, link.TargetType, link.Network, link.Gate, link.Capability, usesStr, expStr)
	if pubURL != "" {
		fmt.Printf("Public URL : %s\n", pubURL)
	}
	if lanURL != "" {
		fmt.Printf("LAN URL    : %s\n", lanURL)
	}
	if pubURL == "" && lanURL == "" {
		fmt.Printf("Share URL  : %s\n", primaryURL)
	}
	if link.EffectiveNetwork() == domain.ShareNetworkLAN {
		fmt.Printf("Public Edge: BLOCKED (403 lan-only)\n")
	}
	if generatedPasscode != "" {
		fmt.Printf("Passcode   : %s\n", generatedPasscode)
	} else if passcode != "" {
		fmt.Printf("Passcode   : (custom passcode set)\n")
	}
	fmt.Printf("Verified   : %s\n", verified)
	return nil
}

// ---- keyway share list ----

func runShareList(args []string) error {
	args = reorderFlagArgs(args, commonShareValueFlags)
	fs := flag.NewFlagSet("share list", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	serviceRef := fs.String("service", "", "Filter by service ID or path slug")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := storage.Open(*dataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	filterID := strings.TrimSpace(*serviceRef)
	if filterID != "" {
		if svc, err := st.ResolveService(filterID); err == nil && svc != nil {
			filterID = svc.ID
		}
	}

	shares, err := st.ListShareLinks(filterID)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(shares)
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tKEY/SLUG\tTYPE\tNET\tGATE\tCAP\tTARGET\tUSES\tEXPIRES\tNAME")
	for _, sh := range shares {
		keyDisp := "(secret)"
		if sh.Slug != "" {
			keyDisp = "/s/" + sh.Slug + "/"
		}
		target := sh.TargetURL
		if sh.EffectiveTargetType() == domain.ShareTargetService {
			target = sh.ServiceID
			if sh.TargetPath != "" {
				target += sh.TargetPath
			}
		}
		uses := fmt.Sprintf("%d/inf", sh.UsedCount)
		if sh.MaxUses > 0 {
			uses = fmt.Sprintf("%d/%d", sh.UsedCount, sh.MaxUses)
		}
		exp := "permanent"
		if sh.ExpiresAt != nil {
			exp = sh.ExpiresAt.Local().Format("2006-01-02 15:04")
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			sh.ID, keyDisp, sh.EffectiveTargetType(), sh.EffectiveNetwork(), sh.Gate, sh.EffectiveCapability(),
			target, uses, exp, sh.Name)
	}
	return tw.Flush()
}

// ---- keyway share check ----

type shareCheckReport struct {
	OK          bool              `json:"ok"`
	Share       *domain.ShareLink `json:"share,omitempty"`
	BackendCode int               `json:"backend_code,omitempty"`
	Active      bool              `json:"active"`
	Expired     bool              `json:"expired"`
	Exhausted   bool              `json:"exhausted"`
	Warnings    []string          `json:"warnings,omitempty"`
	Errors      []string          `json:"errors,omitempty"`
}

func runShareCheck(args []string) error {
	args = reorderFlagArgs(args, commonShareValueFlags)
	fs := flag.NewFlagSet("share check", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("usage: keyway share check [--json] <share-id | share-url | slug | token>")
	}
	ref := strings.TrimSpace(fs.Arg(0))

	st, err := storage.Open(*dataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	link, err := resolveShareRef(st, ref)
	if err != nil {
		return err
	}
	rep := shareCheckReport{}
	if link == nil {
		rep.Errors = append(rep.Errors, fmt.Sprintf("share %q not found or already revoked", ref))
		return emitShareCheck(rep, *asJSON)
	}

	rep.Share = link
	now := time.Now().UTC()
	rep.Expired = link.IsExpired(now)
	rep.Exhausted = link.IsExhausted()
	rep.Active = !rep.Expired && !rep.Exhausted
	if rep.Expired && link.ExpiresAt != nil {
		rep.Errors = append(rep.Errors, fmt.Sprintf("share expired at %s", link.ExpiresAt.Local().Format(time.RFC3339)))
	}
	if rep.Exhausted {
		rep.Errors = append(rep.Errors, fmt.Sprintf("share reached max_uses (%d/%d)", link.UsedCount, link.MaxUses))
	}

	switch link.EffectiveTargetType() {
	case domain.ShareTargetStatic:
		if _, statErr := os.Stat(link.TargetURL); statErr != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("static path missing: %s", link.TargetURL))
		} else {
			rep.BackendCode = http.StatusOK
		}
	case domain.ShareTargetUpstream:
		_, code, probeErr := probeAndNormalizeUpstreamURL(link.TargetURL)
		rep.BackendCode = code
		if probeErr != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("upstream check failed: %v", probeErr))
		}
	case domain.ShareTargetService:
		svc, err := st.GetService(link.ServiceID)
		if err != nil {
			return err
		}
		if svc == nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("target service %q no longer exists", link.ServiceID))
			break
		}
		if svc.Scheme == domain.SchemeStatic {
			p := svc.BackendPath
			if link.TargetPath != "" {
				p = filepath.Join(svc.BackendPath, filepath.FromSlash(strings.TrimPrefix(link.TargetPath, "/")))
			}
			if _, statErr := os.Stat(p); statErr != nil {
				rep.Errors = append(rep.Errors, fmt.Sprintf("static path missing: %s", p))
			} else {
				rep.BackendCode = http.StatusOK
			}
		} else {
			_, code, probeErr := probeAndNormalizeServiceSubpath(*svc, link.TargetPath)
			rep.BackendCode = code
			if probeErr != nil {
				rep.Errors = append(rep.Errors, fmt.Sprintf("backend check failed: %v", probeErr))
			}
		}
	}

	rep.OK = len(rep.Errors) == 0
	return emitShareCheck(rep, *asJSON)
}

func emitShareCheck(rep shareCheckReport, asJSON bool) error {
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
	} else if rep.OK {
		exp := "permanent"
		if rep.Share.ExpiresAt != nil {
			exp = rep.Share.ExpiresAt.Local().Format("2006-01-02 15:04")
		}
		fmt.Printf("OK share=%s type=%s net=%s gate=%s cap=%s backend=HTTP %d uses=%d/%s expires=%s\n",
			rep.Share.ID, rep.Share.TargetType, rep.Share.Network, rep.Share.Gate, rep.Share.Capability,
			rep.BackendCode, rep.Share.UsedCount, formatMaxUses(rep.Share.MaxUses), exp)
		for _, w := range rep.Warnings {
			fmt.Printf("WARN: %s\n", w)
		}
	} else {
		for _, e := range rep.Errors {
			fmt.Fprintf(os.Stderr, "FAIL: %s\n", e)
		}
		for _, w := range rep.Warnings {
			fmt.Fprintf(os.Stderr, "WARN: %s\n", w)
		}
	}
	if !rep.OK {
		return fmt.Errorf("share check failed")
	}
	return nil
}

// ---- keyway share revoke & clean ----

func runShareRevoke(args []string) error {
	args = reorderFlagArgs(args, commonShareValueFlags)
	fs := flag.NewFlagSet("share revoke", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("usage: keyway share revoke <share-id | slug>")
	}
	id := fs.Arg(0)
	st, err := storage.Open(*dataDir)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.RevokeShareLink(id); err != nil {
		return err
	}
	_ = st.LogAudit(domain.AuditEvent{
		Action: domain.ActionShareRevoked,
		Target: id,
		Result: domain.ResultOK,
		Detail: "CLI",
	})
	fmt.Printf("Revoked share %q\n", id)
	return nil
}

func runShareClean(args []string) error {
	args = reorderFlagArgs(args, commonShareValueFlags)
	fs := flag.NewFlagSet("share clean", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := storage.Open(*dataDir)
	if err != nil {
		return err
	}
	defer st.Close()
	n, err := st.PruneShareLinks()
	if err != nil {
		return err
	}
	fmt.Printf("Cleaned %d expired/exhausted share link(s)\n", n)
	return nil
}

// ---- Shared lifecycle helpers ----

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func parseShareDuration(raw string) (time.Duration, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == "0" || s == "never" || s == "permanent" || s == "forever" || s == "inf" {
		return 0, nil
	}
	// Support day suffix like "7d", "30d", "365d" in addition to Go's time.ParseDuration.
	if strings.HasSuffix(s, "d") {
		numStr := strings.TrimSuffix(s, "d")
		days, err := strconv.Atoi(numStr)
		if err != nil || days < 0 {
			return 0, fmt.Errorf("invalid duration %q (examples: 15m, 1h, 24h, 7d, 30d, permanent)", raw)
		}
		return time.Duration(days) * 24 * time.Hour, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return 0, fmt.Errorf("invalid duration %q (examples: 15m, 1h, 24h, 7d, 30d, permanent)", raw)
	}
	return d, nil
}

func resolveShareRef(st *storage.Store, ref string) (*domain.ShareLink, error) {
	ref = strings.TrimSpace(ref)
	if strings.HasPrefix(ref, domain.ShareIDPrefix) {
		return st.GetShareLink(ref)
	}
	key := extractShareKey(ref)
	if key != "" {
		if l, err := st.LookupShareByKey(key); err != nil || l != nil {
			return l, err
		}
	}
	if l, err := st.LookupShareByKey(ref); err != nil || l != nil {
		return l, err
	}
	return st.GetShareLink(ref)
}

func extractShareKey(ref string) string {
	ref = strings.TrimSpace(ref)
	if idx := strings.Index(ref, "/s/"); idx >= 0 {
		rest := ref[idx+3:]
		rest = strings.SplitN(strings.SplitN(rest, "?", 2)[0], "#", 2)[0]
		rest = strings.TrimPrefix(rest, "/")
		if slash := strings.IndexByte(rest, '/'); slash >= 0 {
			rest = rest[:slash]
		}
		return rest
	}
	return ""
}

func displaySharePath(p string) string {
	if p == "" {
		return "/"
	}
	return p
}

func formatMaxUses(n int) string {
	if n <= 0 {
		return "inf"
	}
	return strconv.Itoa(n)
}
