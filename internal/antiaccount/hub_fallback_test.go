package antiaccount

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestHubFallbackSyncAndRead(t *testing.T) {
	dir := t.TempDir()
	acc := Account{
		Email: "user@example.com",
		Token: Token{AccessToken: "at-1", RefreshToken: "rt-1", Expiry: 2000000000},
	}

	// antigravity 子目录不存在时不凭空创建
	if err := writeFallbackFileToDir(dir, acc); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(hubFallbackPath(dir)); !os.IsNotExist(err) {
		t.Fatalf("should not create antigravity dir when absent, err=%v", err)
	}

	// antigravity 子目录已存在时同步写入并可读取
	if err := os.MkdirAll(filepath.Join(dir, "antigravity"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeFallbackFileToDir(dir, acc); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "jetski-standalone-oauth-token")); err != nil {
		t.Fatal(err)
	}
	email, tok, ok := readFallbackFileFromDir(dir)
	if !ok || email != "user@example.com" || tok.RefreshToken != "rt-1" {
		t.Fatalf("readFallbackFileFromDir got (%q, %q, %v)", email, tok.RefreshToken, ok)
	}
}

func TestQueryTierRecognizesPlus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"paidTier": map[string]any{"id": "g1-plus-tier"},
		})
	}))
	defer srv.Close()

	oldURLs := loadCodeAssistURLs
	loadCodeAssistURLs = []string{srv.URL}
	defer func() { loadCodeAssistURLs = oldURLs }()

	tier, ok, unauth := queryTier(context.Background(), srv.Client(), "tok", "ua")
	if !ok || unauth || tier != "PLUS" {
		t.Fatalf("got tier=%q ok=%v unauth=%v, want PLUS", tier, ok, unauth)
	}
}
