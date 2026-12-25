package main

import (
	"crypto/tls"
	"crypto/x509"
	"os"
	"path/filepath"
	"testing"

	"github.com/geeyu/keyway/internal/storage"
)

func TestEnsureSelfSignedCert(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tls")
	certPath, keyPath, err := ensureSelfSignedCert(dir)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0077 != 0 {
		t.Fatalf("key permissions too open: %o", info.Mode().Perm())
	}
	pair, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(leaf.DNSNames) == 0 || len(leaf.IPAddresses) < 2 {
		t.Fatalf("missing SANs: dns=%v ip=%v", leaf.DNSNames, leaf.IPAddresses)
	}
}

func TestCLIServiceAndTokenLifecycle(t *testing.T) {
	dir := t.TempDir()
	if err := runServiceCmd([]string{"add", "--data-dir", dir, "--name", "Jupyter", "--port", "8888", "--category", "Dev"}); err != nil {
		t.Fatalf("service add: %v", err)
	}
	if err := runServiceCmd([]string{"update", "--data-dir", dir, "--id", "jupyter", "--port", "8889"}); err != nil {
		t.Fatalf("service update: %v", err)
	}
	if err := runTokenCmd([]string{"create", "--data-dir", dir, "--name", "CI", "--service", "jupyter"}); err != nil {
		t.Fatalf("token create: %v", err)
	}

	st, err := storage.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	svcs, err := st.ListServices()
	if err != nil || len(svcs) != 1 || svcs[0].Port != 8889 {
		t.Fatalf("unexpected services: %+v err=%v", svcs, err)
	}
	toks, err := st.ListTokens()
	if err != nil || len(toks) != 1 || toks[0].ServiceID != "jupyter" {
		t.Fatalf("unexpected tokens: %+v err=%v", toks, err)
	}

	if err := runServiceCmd([]string{"rm", "--data-dir", dir, "jupyter"}); err != nil {
		t.Fatalf("service rm: %v", err)
	}
	svcs, _ = st.ListServices()
	if len(svcs) != 0 {
		t.Fatalf("service not deleted: %+v", svcs)
	}
}
