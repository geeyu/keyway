package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/geeyu/keyway/internal/auth"
	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/storage"
)

// ---- account CLI commands (operate directly on SQLite) ----

func runInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory containing keyway.db")
	username := fs.String("username", "owner", "Owner username")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if !domain.IsValidUsername(*username) {
		return fmt.Errorf("invalid username %q", *username)
	}

	st, err := storage.Open(*dataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	if existing, err := st.GetOwner(); err != nil {
		return err
	} else if existing != nil {
		return fmt.Errorf("gateway is already initialized (owner=%s); use `keyway passwd` or `keyway 2fa-reset`", existing.Username)
	}

	pw, err := promptNewPassword()
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		return err
	}

	owner, err := st.InitOwner(*username, hash, secret)
	if err != nil {
		return err
	}
	_ = st.LogAudit(domain.AuditEvent{
		Action: domain.ActionSetupCompleted,
		Target: owner.Username,
		Result: domain.ResultOK,
		Detail: "initialized via CLI",
	})

	fmt.Printf("Initialized owner %q in %s\n\n", owner.Username, st.Path())
	fmt.Printf("TOTP Secret: %s\n", secret)
	fmt.Printf("TOTP URI:    %s\n\n", auth.TOTPURI(owner.Username, secret))
	fmt.Println("Add this secret to your authenticator app before logging in.")
	return nil
}

func runPasswd(args []string) error {
	fs := flag.NewFlagSet("passwd", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory containing keyway.db")
	if err := fs.Parse(args); err != nil {
		return err
	}

	st, err := storage.Open(*dataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	owner, err := st.GetOwner()
	if err != nil {
		return err
	}
	if owner == nil {
		return fmt.Errorf("gateway not initialized yet; run `keyway init` or open /_/auth/setup in browser")
	}

	pw, err := promptNewPassword()
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	if _, err := st.UpdateOwnerPassword(hash); err != nil {
		return err
	}
	_ = st.ClearTrackedSessions()
	_ = st.LogAudit(domain.AuditEvent{
		Action: domain.ActionPasswordChanged,
		Target: owner.Username,
		Result: domain.ResultOK,
		Detail: "reset via CLI",
	})
	fmt.Printf("Password updated for %q; all existing sessions revoked.\n", owner.Username)
	return nil
}

func run2FAReset(args []string) error {
	fs := flag.NewFlagSet("2fa-reset", flag.ContinueOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "Data directory containing keyway.db")
	if err := fs.Parse(args); err != nil {
		return err
	}

	st, err := storage.Open(*dataDir)
	if err != nil {
		return err
	}
	defer st.Close()

	owner, err := st.GetOwner()
	if err != nil {
		return err
	}
	if owner == nil {
		return fmt.Errorf("gateway not initialized yet")
	}
	if _, err := st.UpdateOwnerTOTP("", true); err != nil {
		return err
	}
	_ = st.ClearTrackedSessions()
	_ = st.LogAudit(domain.AuditEvent{
		Action: domain.ActionTwoFAReset,
		Target: owner.Username,
		Result: domain.ResultOK,
		Detail: "TOTP reset via CLI; next login requires enrollment",
	})
	fmt.Printf("TOTP reset for %q; all sessions revoked. Next login will require re-enrolling 2FA.\n", owner.Username)
	return nil
}

// ---- portable password prompt (works on macOS/Linux/Windows TTY + piped stdin) ----

var stdinReader = bufio.NewReader(os.Stdin)

func promptNewPassword() (string, error) {
	pw, err := readPasswordLine("Enter password (min 8 chars): ")
	if err != nil {
		return "", err
	}
	if len(pw) < domain.MinPasswordLen {
		return "", fmt.Errorf("password must be at least %d characters", domain.MinPasswordLen)
	}
	confirm, err := readPasswordLine("Confirm password: ")
	if err != nil {
		return "", err
	}
	if pw != confirm {
		return "", fmt.Errorf("passwords do not match")
	}
	return pw, nil
}

func readPasswordLine(prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
	line, err := stdinReader.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
