package main

import (
	"flag"
	"fmt"
	"os"
	"text/tabwriter"
	"time"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/storage"
)

// ---- token CLI commands ----

func runTokenCmd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: keyway token <list|create|revoke> [flags]")
	}
	sub := args[0]
	rest := args[1:]

	switch sub {
	case "list", "ls":
		fs := flag.NewFlagSet("token list", flag.ContinueOnError)
		dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		st, err := storage.Open(*dataDir)
		if err != nil {
			return err
		}
		defer st.Close()
		tokens, err := st.ListTokens()
		if err != nil {
			return err
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tNAME\tSCOPE\tWS\tEXPIRES\tLAST USED")
		for _, t := range tokens {
			scope := "all"
			if t.ServiceID != "" {
				scope = t.ServiceID
			}
			exp := "never"
			if t.ExpiresAt != nil {
				exp = t.ExpiresAt.Format("2006-01-02")
			}
			used := "-"
			if t.LastUsedAt != nil {
				used = t.LastUsedAt.Format(time.RFC3339)
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%v\t%s\t%s\n", t.ID, t.Name, scope, t.AllowWS, exp, used)
		}
		return tw.Flush()

	case "create":
		fs := flag.NewFlagSet("token create", flag.ContinueOnError)
		dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
		name := fs.String("name", "", "Token label (required)")
		serviceID := fs.String("service", "", "Restrict to service ID (empty = all services)")
		allowWS := fs.Bool("allow-ws", true, "Allow WebSocket upgrades")
		expireDays := fs.Int("expire-days", 0, "Expiration in days (0 = never)")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if err := domain.ValidateTokenExpireDays(*expireDays); err != nil {
			return err
		}
		var exp *time.Time
		if *expireDays > 0 {
			t := time.Now().UTC().AddDate(0, 0, *expireDays)
			exp = &t
		}
		st, err := storage.Open(*dataDir)
		if err != nil {
			return err
		}
		defer st.Close()
		tok, raw, err := st.CreateToken(*name, *serviceID, *allowWS, exp)
		if err != nil {
			return err
		}
		_ = st.LogAudit(domain.AuditEvent{
			Action: domain.ActionTokenCreated,
			Target: tok.ID,
			Result: domain.ResultOK,
			Detail: "CLI: " + tok.Name,
		})
		fmt.Printf("Created token id=%s name=%q\n", tok.ID, tok.Name)
		fmt.Printf("Token (shown once): %s\n", raw)
		return nil

	case "revoke", "rm":
		fs := flag.NewFlagSet("token revoke", flag.ContinueOnError)
		dataDir := fs.String("data-dir", defaultDataDir(), "Data directory")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if fs.NArg() == 0 {
			return fmt.Errorf("usage: keyway token revoke [--data-dir <dir>] <token-id>")
		}
		id := fs.Arg(0)
		st, err := storage.Open(*dataDir)
		if err != nil {
			return err
		}
		defer st.Close()
		if err := st.DeleteToken(id); err != nil {
			return err
		}
		_ = st.LogAudit(domain.AuditEvent{
			Action: domain.ActionTokenRevoked,
			Target: id,
			Result: domain.ResultOK,
			Detail: "CLI",
		})
		fmt.Printf("Revoked token %q\n", id)
		return nil

	default:
		return fmt.Errorf("unknown token subcommand %q (use list, create, revoke)", sub)
	}
}
