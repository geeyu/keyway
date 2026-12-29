package proxy

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestInjectHTMLTagBoundaries(t *testing.T) {
	// <header> must NOT be confused with <head>.
	htmlWithHeaderOnly := []byte(`<html><body><header><h1>Hi</h1></header><p>Body</p></body></html>`)
	got := string(injectHTMLSnippet(htmlWithHeaderOnly, []byte(`<base href="/p/app/">`)))
	if strings.Contains(got, `<header><base`) {
		t.Fatalf("<head falsely matched <header>: %s", got)
	}
	if !strings.Contains(got, `<base href="/p/app/"><body`) {
		t.Fatalf("expected injection before <body>, got: %s", got)
	}

	// <baseline> must NOT suppress <base> detection.
	if findTagOpening([]byte(`<baseline>x</baseline>`), "base") != -1 {
		t.Fatal("<base falsely matched <baseline>")
	}
	if findTagOpening([]byte(`<BASE href="/">`), "base") == -1 {
		t.Fatal("failed to detect uppercase <BASE>")
	}

	// Standard <head> injection.
	std := []byte(`<!doctype html><html><head lang="en"><title>T</title></head></html>`)
	out := string(injectHTMLSnippet(std, []byte(`<base href="/p/x/">`)))
	if !strings.Contains(out, `<head lang="en"><base href="/p/x/"><title>`) {
		t.Fatalf("unexpected head injection: %s", out)
	}
}

func TestMultiReadCloserClosesUnderlyingBody(t *testing.T) {
	closed := false
	orig := &closeTracker{r: strings.NewReader("world"), onClose: func() { closed = true }}
	m := &multiReadCloser{
		r: io.MultiReader(bytes.NewReader([]byte("hello ")), orig),
		c: orig,
	}
	data, err := io.ReadAll(m)
	if err != nil || string(data) != "hello world" {
		t.Fatalf("read got %q err=%v", string(data), err)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	if !closed {
		t.Fatal("underlying ReadCloser was not closed")
	}
}

func TestRewriteLocationAndJoinBackendPath(t *testing.T) {
	if got, ok := rewriteLocation("/lab/tree", "", "/p/jupyter", "127.0.0.1:8888"); !ok || got != "/p/jupyter/lab/tree" {
		t.Fatalf("got %q ok=%v", got, ok)
	}
	if got, ok := rewriteLocation("http://localhost:8888/api/v1/login", "/api/v1", "/p/app", "127.0.0.1:8888"); !ok || got != "/p/app/login" {
		t.Fatalf("got %q ok=%v", got, ok)
	}
	if _, ok := rewriteLocation("https://example.org/ext", "", "/p/app", "127.0.0.1:8888"); ok {
		t.Fatal("external redirect must not be rewritten")
	}
	if got := joinBackendPath("/report/index.html", "/assets/a.js"); got != "/report/assets/a.js" {
		t.Fatalf("joinBackendPath file base = %q", got)
	}
	if got := joinBackendPath("/report/index.html", "/"); got != "/report/index.html" {
		t.Fatalf("joinBackendPath file root = %q", got)
	}
	if got := joinBackendPath("/reports/demo/", "/"); got != "/reports/demo/" {
		t.Fatalf("joinBackendPath dir trailing slash = %q, want /reports/demo/", got)
	}
	if got := joinBackendPath("/reports/demo/", "/sub/"); got != "/reports/demo/sub/" {
		t.Fatalf("joinBackendPath nested dir trailing slash = %q, want /reports/demo/sub/", got)
	}
	if got, ok := rewriteLocation("/reports/demo/login", "/reports/demo/", "/p/demo", "127.0.0.1:8899"); !ok || got != "/p/demo/login" {
		t.Fatalf("rewriteLocation trailing-slash backendPath got %q ok=%v", got, ok)
	}
	if got, ok := rewriteLocation("/api/v10/foo", "/api/v1", "/p/app", "127.0.0.1:8888"); !ok || got != "/p/app/api/v10/foo" {
		t.Fatalf("rewriteLocation prefix boundary got %q ok=%v", got, ok)
	}
}

func TestBaseForPathPreservesFileFragmentAnchors(t *testing.T) {
	if got := BaseForPath("/p/reports", "/"); got != "/p/reports/" {
		t.Fatalf("dir root base = %q, want /p/reports/", got)
	}
	if got := BaseForPath("/p/reports", "/20261217-lecture-studio/"); got != "/p/reports/20261217-lecture-studio/" {
		t.Fatalf("subdir base = %q", got)
	}
	if got := BaseForPath("/p/reports", "/20261221-report.html"); got != "" {
		t.Fatalf("html file path must not inject parent <base> (breaks #anchor links), got %q", got)
	}
	if got := BaseForPath("/p/app", "/hello"); got != "/p/app/" {
		t.Fatalf("extensionless SPA route base = %q, want /p/app/", got)
	}
}

type closeTracker struct {
	r       io.Reader
	onClose func()
}

func (c *closeTracker) Read(p []byte) (int, error) { return c.r.Read(p) }
func (c *closeTracker) Close() error {
	c.onClose()
	return nil
}
