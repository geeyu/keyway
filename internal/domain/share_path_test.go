package domain

import "testing"

func TestNormalizeAndScopeShareTargetPath(t *testing.T) {
	// Normalize cases
	got, err := NormalizeShareTargetPath("/p/reports/20261217-lecture-studio/", "/p/reports")
	if err != nil || got != "/20261217-lecture-studio/" {
		t.Fatalf("normalize dir = %q err=%v", got, err)
	}
	got, err = NormalizeShareTargetPath("/p/reports/20261221-%E7%BC%96%E6%8E%92.html", "/p/reports")
	if err != nil || got != "/20261221-编排.html" {
		t.Fatalf("normalize utf8 file = %q err=%v", got, err)
	}
	got, err = NormalizeShareTargetPath("/20261217-lecture-studio/compare?b=20261217-152340#top", "/p/reports")
	if err != nil || got != "/20261217-lecture-studio/compare?b=20261217-152340" {
		t.Fatalf("normalize query = %q err=%v", got, err)
	}
	if _, err := NormalizeShareTargetPath("/../etc/passwd", "/p/reports"); err == nil {
		t.Fatal("expected error for .. traversal")
	}

	// Redirect URL escaping
	if redir := BuildShareRedirectURL("/p/reports", "/20261221-编排.html"); redir != "/p/reports/20261221-%E7%BC%96%E6%8E%92.html" {
		t.Fatalf("redirect escaped = %q", redir)
	}

	// Directory scope enforcement
	if !SharePathAllowed("/20261217-lecture-studio/", "/20261217-lecture-studio/") {
		t.Fatal("dir itself must be allowed")
	}
	if !SharePathAllowed("/20261217-lecture-studio/", "/20261217-lecture-studio/design/home.html") {
		t.Fatal("nested asset must be allowed")
	}
	if !SharePathAllowed("/20261217-lecture-studio/", "/20261217-lecture-studio/compare") {
		t.Fatal("nested compare must be allowed")
	}
	if SharePathAllowed("/20261217-lecture-studio/", "/") {
		t.Fatal("root index must be DENIED for scoped dir share")
	}
	if SharePathAllowed("/20261217-lecture-studio/", "/20261217-other/") {
		t.Fatal("sibling report must be DENIED")
	}
	if SharePathAllowed("/20261217-lecture-studio/", "/api/items") {
		t.Fatal("/api/items must be DENIED")
	}

	// Single file scope enforcement
	if !SharePathAllowed("/20261221-编排.html", "/20261221-编排.html") {
		t.Fatal("exact file must be allowed")
	}
	if !SharePathAllowed("/20261221-编排.html", "/20261221-%E7%BC%96%E6%8E%92.html") {
		t.Fatal("percent-encoded exact file must be allowed")
	}
	if !SharePathAllowed("/20261221-编排.html", "/assets/logo.png") {
		t.Fatal("shared /assets/ must be allowed for file share")
	}
	if SharePathAllowed("/20261221-编排.html", "/") {
		t.Fatal("root index must be DENIED for single file share")
	}
	if SharePathAllowed("/20261221-编排.html", "/other.html") {
		t.Fatal("other file must be DENIED")
	}
}
