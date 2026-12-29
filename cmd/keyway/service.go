package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/storage"
)

// ---- service CLI commands (enables scripted/agent service registration) ----

func runServiceCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: keyway service <list|add|update|rm> [flags]")
	}
	sub := args[0]
	rest := args[1:]

	switch sub {
	case "list", "ls":
		fs := flag.NewFlagSet("service list", flag.ContinueOnError)
		dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
		asJSON := fs.Bool("json", false, "Output JSON")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		st, err := storage.Open(*dataDir)
		if err != nil {
			return err
		}
		defer st.Close()
		svcs, err := st.ListServices()
		if err != nil {
			return err
		}
		if *asJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(svcs)
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tNAME\tACCESS\tTARGET\tPROXY PATH\tCATEGORY\tFLAGS")
		for _, s := range svcs {
			var flags []string
			if s.WebSocket {
				flags = append(flags, "ws")
			}
			if s.PreserveHost {
				flags = append(flags, "preserve-host")
			}
			if len(s.RootPaths) > 0 {
				flags = append(flags, "root:"+strings.Join(s.RootPaths, ","))
			}
			target := fmt.Sprintf("%s://%s:%d%s", s.Scheme, s.Host, s.Port, s.BackendPath)
			if s.Scheme == domain.SchemeStatic {
				target = "static:" + s.BackendPath
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t/p%s/\t%s\t%s\n",
				s.ID, s.Name, s.EffectiveAccessMode(), target, s.Path, s.Category, strings.Join(flags, ","))
		}
		return tw.Flush()

	case "add":
		fs := flag.NewFlagSet("service add", flag.ContinueOnError)
		dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
		name := fs.String("name", "", "Service display name (required)")
		desc := fs.String("description", "", "Description")
		scheme := fs.String("scheme", "http", "Backend scheme (http, https, or static)")
		host := fs.String("host", "127.0.0.1", "Backend host (loopback or private IP/hostname)")
		port := fs.Int("port", 0, "Backend port 1-65535 (required for http/https)")
		staticPath := fs.String("static", "", "Host a local file or directory directly via Keyway (sets --scheme static)")
		path := fs.String("path", "", "Gateway path slug (e.g. /jupyter; auto-generated if empty)")
		backendPath := fs.String("backend-path", "", "Backend base path or entry HTML file")
		category := fs.String("category", "", "Category group")
		icon := fs.String("icon", "", "Service icon (empty=auto favicon, none=monogram, preset:<key>)")
		access := fs.String("access", "", "Access mode: private | lan | lan_only | public (default private)")
		ws := fs.Bool("websocket", true, "Allow WebSocket upgrade")
		preserveHost := fs.Bool("preserve-host", false, "Preserve client Host header")
		skipVerify := fs.Bool("insecure-skip-verify", false, "Skip TLS verification for HTTPS backend")
		noAuth := fs.Bool("no-auth", false, "Alias for --access public")
		rootPaths := fs.String("root-paths", "", "Comma-separated root path prefixes (e.g. /hook,/health)")
		bwLimit := fs.Int64("bw-limit", 0, "Shared service bandwidth cap in bytes/sec (0 = unlimited)")
		healthPath := fs.String("health-path", "", "Optional HTTP health check path (empty = TCP probe)")
		asJSON := fs.Bool("json", false, "Output created service as JSON")
		if err := fs.Parse(rest); err != nil {
			return err
		}

		var rps []string
		if strings.TrimSpace(*rootPaths) != "" {
			for _, p := range strings.Split(*rootPaths, ",") {
				if p = strings.TrimSpace(p); p != "" {
					rps = append(rps, p)
				}
			}
		}

		if strings.TrimSpace(*staticPath) != "" {
			absStatic, err := filepath.Abs(strings.TrimSpace(*staticPath))
			if err != nil {
				return err
			}
			if _, err := os.Stat(absStatic); err != nil {
				return fmt.Errorf("static path not found: %w", err)
			}
			*scheme = domain.SchemeStatic
			*backendPath = absStatic
			*ws = false
		}

		st, err := storage.Open(*dataDir)
		if err != nil {
			return err
		}
		defer st.Close()

		added, err := st.AddService(domain.Service{
			Name:               *name,
			Description:        *desc,
			Scheme:             *scheme,
			Host:               *host,
			Port:               *port,
			Path:               *path,
			BackendPath:        *backendPath,
			WebSocket:          *ws,
			PreserveHost:       *preserveHost,
			InsecureSkipVerify: *skipVerify,
			NoAuth:             *noAuth,
			AccessMode:         domain.AccessMode(*access),
			RootPaths:          rps,
			BWLimit:            *bwLimit,
			Category:           *category,
			HealthPath:         *healthPath,
			Icon:               *icon,
		}, cliSelfCheck())
		if err != nil {
			return err
		}
		_ = st.LogAudit(domain.AuditEvent{
			Action: domain.ActionServiceAdded,
			Target: added.ID,
			Result: domain.ResultOK,
			Detail: fmt.Sprintf("CLI: %s [%s] -> %s://%s:%d%s", added.Name, added.EffectiveAccessMode(), added.Scheme, added.Host, added.Port, added.Path),
		})
		if *asJSON {
			return json.NewEncoder(os.Stdout).Encode(added)
		}
		fmt.Printf("Added service id=%s access=%s path=/p%s/ target=%s://%s:%d%s\n",
			added.ID, added.EffectiveAccessMode(), added.Path, added.Scheme, added.Host, added.Port, added.BackendPath)
		return nil

	case "update":
		fs := flag.NewFlagSet("service update", flag.ContinueOnError)
		dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
		id := fs.String("id", "", "Service ID to update (or first positional arg)")
		name := fs.String("name", "", "New name")
		host := fs.String("host", "", "New host")
		port := fs.Int("port", 0, "New port")
		path := fs.String("path", "", "New path")
		backendPath := fs.String("backend-path", "", "New backend path")
		category := fs.String("category", "", "New category")
		icon := fs.String("icon", "", "New icon")
		access := fs.String("access", "", "New access mode (private | lan | lan_only | public)")
		noAuth := fs.Bool("no-auth", false, "Set no-auth (legacy alias)")
		ws := fs.Bool("websocket", true, "Set websocket")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		targetID := *id
		if targetID == "" && fs.NArg() > 0 {
			targetID = fs.Arg(0)
		}
		if targetID == "" {
			return fmt.Errorf("service id is required")
		}

		setFlags := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { setFlags[f.Name] = true })

		var patch domain.ServicePatch
		if setFlags["name"] {
			patch.Name = name
		}
		if setFlags["host"] {
			patch.Host = host
		}
		if setFlags["port"] {
			patch.Port = port
		}
		if setFlags["path"] {
			patch.Path = path
		}
		if setFlags["backend-path"] {
			patch.BackendPath = backendPath
		}
		if setFlags["category"] {
			patch.Category = category
		}
		if setFlags["icon"] {
			patch.Icon = icon
		}
		if setFlags["access"] {
			am := domain.AccessMode(*access)
			patch.AccessMode = &am
		}
		if setFlags["no-auth"] {
			patch.NoAuth = noAuth
		}
		if setFlags["websocket"] {
			patch.WebSocket = ws
		}

		st, err := storage.Open(*dataDir)
		if err != nil {
			return err
		}
		defer st.Close()

		updated, err := st.UpdateService(targetID, patch, cliSelfCheck())
		if err != nil {
			return err
		}
		_ = st.LogAudit(domain.AuditEvent{
			Action: domain.ActionServiceUpdated,
			Target: updated.ID,
			Result: domain.ResultOK,
			Detail: fmt.Sprintf("CLI: %s -> %s://%s:%d%s", updated.Name, updated.Scheme, updated.Host, updated.Port, updated.Path),
		})
		fmt.Printf("Updated service id=%s path=/p%s/ target=%s://%s:%d\n", updated.ID, updated.Path, updated.Scheme, updated.Host, updated.Port)
		return nil

	case "rm", "delete":
		fs := flag.NewFlagSet("service rm", flag.ContinueOnError)
		dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if fs.NArg() == 0 {
			return fmt.Errorf("usage: keyway service rm [--data-dir <dir>] <service-id>")
		}
		id := fs.Arg(0)
		st, err := storage.Open(*dataDir)
		if err != nil {
			return err
		}
		defer st.Close()
		if err := st.DeleteService(id); err != nil {
			return err
		}
		_ = st.LogAudit(domain.AuditEvent{
			Action: domain.ActionServiceDeleted,
			Target: id,
			Result: domain.ResultOK,
			Detail: "CLI",
		})
		fmt.Printf("Deleted service %q\n", id)
		return nil

	default:
		return fmt.Errorf("unknown service subcommand %q (use list, add, update, rm)", sub)
	}
}
