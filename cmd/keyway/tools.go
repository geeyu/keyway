package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/push"
	"github.com/geeyu/keyway/internal/storage"
	"github.com/geeyu/keyway/internal/sysports"
)

// ---- local listening ports CLI ----

func runPortsCmd(args []string) error {
	fs := flag.NewFlagSet("ports", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	excludePort := fs.Int("exclude", domain.DefaultPort, "Gateway listen port to exclude")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var existing []domain.Service
	if _, statErr := os.Stat(filepath.Join(*dataDir, storage.DBFileName)); statErr == nil {
		if st, err := storage.Open(*dataDir); err == nil {
			existing, _ = st.ListServices()
			_ = st.Close()
		}
	}
	ports := sysports.DiscoverListening(context.Background(), *excludePort, existing)
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(ports)
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "PORT\tBIND\tPROCESS\tSTATUS")
	for _, p := range ports {
		status := "available"
		if p.Registered {
			status = "registered (" + p.ServiceName + ")"
		}
		proc := p.Process
		if proc == "" {
			proc = "-"
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\n", p.Port, p.Bind, proc, status)
	}
	return tw.Flush()
}

// ---- Web Push notification CLI ----

func runNotifyCmd(args []string) error {
	fs := flag.NewFlagSet("notify", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
	title := fs.String("title", "", "Notification title")
	body := fs.String("body", "", "Notification body text")
	targetURL := fs.String("url", "/_/", "Target URL path inside Keyway (e.g. /_/ or /_/app/demo)")
	tag := fs.String("tag", "", "Optional notification collapse tag")
	asJSON := fs.Bool("json", false, "Output delivery result as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*title) == "" && strings.TrimSpace(*body) == "" {
		if fs.NArg() > 0 {
			*body = strings.Join(fs.Args(), " ")
		} else {
			return fmt.Errorf("usage: keyway notify --title <title> --body <message> [--url /_/app/...]")
		}
	}

	st, err := storage.Open(*dataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	sender := push.NewSender(st)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res, err := sender.SendAll(ctx, domain.PushPayload{
		Title: *title,
		Body:  *body,
		URL:   *targetURL,
		Tag:   *tag,
	})
	if err != nil {
		return err
	}
	_ = st.LogAudit(domain.AuditEvent{
		Action: domain.ActionPushSent,
		Target: "cli",
		Result: domain.ResultOK,
		Detail: fmt.Sprintf("%s (sent=%d failed=%d pruned=%d)", *title, res.Sent, res.Failed, res.Pruned),
	})
	if *asJSON {
		return json.NewEncoder(os.Stdout).Encode(res)
	}
	if res.Total == 0 {
		fmt.Println("No subscribed devices yet. Open Keyway on your phone (Add to Home Screen) and enable notifications in Security.")
		return nil
	}
	fmt.Printf("Push delivered: sent=%d failed=%d pruned=%d (total=%d)\n", res.Sent, res.Failed, res.Pruned, res.Total)
	return nil
}
