package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/proxy"
	"github.com/geeyu/keyway/internal/storage"
)

var (
	version   = "dev"
	commit    = "none"
	buildDate = "unknown"
)

const rootUsage = `Keyway %s — Single-owner authenticated reverse proxy gateway

Usage:
  keyway serve [flags]             Start the gateway server (foreground)
  keyway init [flags]              Initialize owner password & TOTP in SQLite
  keyway passwd [flags]            Reset owner password in SQLite (revokes sessions)
  keyway 2fa-reset [flags]         Reset TOTP in SQLite (next login forces re-enroll)
  keyway service <subcommand>      Manage proxied/static services (list | add | update | rm)
  keyway share <target|subcmd>     Unified sharing: URL, port, local file/dir, service, list, check, verify, revoke, clean
  keyway token <subcommand>        Manage scoped access tokens (list | create | revoke)
  keyway ports [flags]             List active local listening TCP ports on this host
  keyway notify [flags]            Send a Web Push notification to all subscribed devices
  keyway expose <port> [flags]     Expose a local Mac/dev port via SSH tunnel to gateway
  keyway remote <subcommand>       Manage remote gateway over SSH (init | ls | add | rm | ports | share | notify | status | upgrade)
  keyway doctor [flags]            Diagnose binary, database, gateway health, daemon & network
  keyway daemon <subcommand>       Manage background service (install | status | restart | logs | uninstall)
  keyway upgrade [flags]           Check or install the latest Keyway release from GitHub
  keyway version                   Print build version info

Run "keyway <command> --help" for detailed flags.
`

func main() {
	log.SetFlags(log.LstdFlags)
	log.SetPrefix("[keyway] ")

	args := os.Args[1:]
	if len(args) == 0 {
		if err := runServe(nil); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	cmd := args[0]
	rest := args[1:]

	var err error
	switch cmd {
	case "-h", "--help", "help":
		fmt.Printf(rootUsage, version)
		return
	case "-V", "--version", "version":
		fmt.Printf("Keyway %s (commit=%s built=%s)\n", version, commit, buildDate)
		return
	case "serve":
		err = runServe(rest)
	case "init":
		err = runInit(rest)
	case "passwd":
		err = runPasswd(rest)
	case "2fa-reset":
		err = run2FAReset(rest)
	case "service":
		err = runServiceCmd(rest)
	case "share":
		err = runShareCmd(rest)
	case "token":
		err = runTokenCmd(rest)
	case "ports":
		err = runPortsCmd(rest)
	case "notify":
		err = runNotifyCmd(rest)
	case "expose":
		err = runExposeCmd(rest)
	case "remote":
		err = runRemoteCmd(rest)
	case "doctor":
		err = runDoctorCmd(rest)
	case "daemon":
		err = runDaemonCmd(rest)
	case "upgrade":
		err = runUpgradeCmd(rest)
	default:
		if strings.HasPrefix(cmd, "-") {
			err = runServe(args)
		} else {
			fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", cmd)
			fmt.Printf(rootUsage, version)
			os.Exit(1)
		}
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func defaultDataDir() string {
	if v := strings.TrimSpace(os.Getenv("KEYWAY_DATA_DIR")); v != "" {
		return v
	}
	if dir := detectDaemonDataDir(); dir != "" {
		return dir
	}
	if exe, err := os.Executable(); err == nil {
		exeData := filepath.Join(filepath.Dir(exe), "data")
		if _, serr := os.Stat(filepath.Join(exeData, storage.DBFileName)); serr == nil {
			return exeData
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".local", "share", "keyway")
	}
	wd, _ := os.Getwd()
	return filepath.Join(wd, "data")
}

func cliSelfCheck() domain.HostCheckFunc {
	return proxy.NewSafeDialer(detectDaemonPort()).AssertNotSelfTarget
}
