package antiaccount

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSwitchClearsUnifiedSessionAndRollsBackOnFailure(t *testing.T) {
	base := t.TempDir()
	localGem := filepath.Join(base, "local-gem")
	localHub := filepath.Join(localGem, "antigravity")
	wslGem := filepath.Join(base, "wsl-gem")
	wslHub := filepath.Join(wslGem, "antigravity")
	for _, d := range []string{localHub, wslHub} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	oldAcc := Account{
		Email: "old@example.com",
		Token: Token{AccessToken: "at-old", RefreshToken: "rt-old", Expiry: 1_900_000_000},
	}
	newAcc := Account{
		Email: "new@example.com",
		Token: Token{AccessToken: "at-new", RefreshToken: "rt-new", IDToken: strings.Repeat("x", 1200), Expiry: 1_900_000_000},
	}

	if err := writeFallbackFileToDir(localGem, oldAcc); err != nil {
		t.Fatal(err)
	}
	if err := writeFallbackFileToDir(wslGem, oldAcc); err != nil {
		t.Fatal(err)
	}

	// 模拟 Antigravity 2.42+ Unified Google Login 留下的标记文件与统一槽位凭据（本机 + WSL）。
	unifiedRaw := keyringPayload(oldAcc)
	for _, dir := range []string{localGem, wslGem} {
		for _, p := range unifiedFlagPaths(dir) {
			if err := os.WriteFile(p, []byte("1\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		for _, p := range unifiedTokenFilePaths(dir) {
			if err := os.WriteFile(p, unifiedRaw, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}

	legacyKR := keyringPayload(oldAcc)
	unifiedKR := append([]byte(nil), unifiedRaw...)
	readKR := func() ([]byte, error) { return append([]byte(nil), legacyKR...), nil }
	writeKR := func(a Account) error { legacyKR = keyringPayload(a); return nil }
	writeKRRaw := func(b []byte) error { legacyKR = append([]byte(nil), b...); return nil }

	uOps := unifiedKeyringOps{
		read: func() ([]byte, error) {
			if len(unifiedKR) == 0 {
				return nil, os.ErrNotExist
			}
			return append([]byte(nil), unifiedKR...), nil
		},
		writeRaw: func(b []byte) error {
			unifiedKR = append([]byte(nil), b...)
			return nil
		},
		delete: func() error {
			unifiedKR = nil
			return nil
		},
	}

	// 1. WSL 路径不可写时，必须回滚传统凭据库、统一凭据库、本机统一标记与统一文件。
	blockedWSL := filepath.Join(base, "wsl-blocked")
	if err := os.WriteFile(blockedWSL, []byte("not-a-dir"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := applyResolvedCredentialsWithUnified(newAcc, nil, nil, localGem, blockedWSL, readKR, writeKR, writeKRRaw, uOps); err == nil {
		t.Fatal("expected error when WSL directory is blocked")
	}
	if e, _, _ := parseKeyringPayload(legacyKR); e != "old@example.com" {
		t.Fatalf("legacy keyring not rolled back: got %q", e)
	}
	if e, _, _ := parseKeyringPayload(unifiedKR); e != "old@example.com" {
		t.Fatalf("unified keyring not rolled back: got %q", e)
	}
	if !hasUnifiedSessionFlag(localGem) {
		t.Fatal("local unified flag was not restored on rollback")
	}
	if e, _, ok := readUnifiedFallbackFileFromDir(localGem); !ok || e != "old@example.com" {
		t.Fatalf("local unified token file not restored on rollback: ok=%v email=%q", ok, e)
	}

	// 2. 正常切号时：传统槽位切到新号，且本机 + WSL 的统一槽位标记与凭据全部清理干净。
	if err := applyResolvedCredentialsWithUnified(newAcc, nil, nil, localGem, wslGem, readKR, writeKR, writeKRRaw, uOps); err != nil {
		t.Fatal(err)
	}
	if e, _, _ := parseKeyringPayload(legacyKR); e != "new@example.com" {
		t.Fatalf("legacy keyring got %q, want new@example.com", e)
	}
	if len(unifiedKR) != 0 {
		t.Fatalf("unified keyring should be cleared, got %d bytes", len(unifiedKR))
	}
	for _, dir := range []string{localGem, wslGem} {
		if hasUnifiedSessionFlag(dir) {
			t.Fatalf("unified flag still exists in %s", dir)
		}
		for _, p := range unifiedTokenFilePaths(dir) {
			if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("unified token file %s still exists: err=%v", p, err)
			}
		}
		if e, _, ok := readFallbackFileFromDir(dir); !ok || e != "new@example.com" {
			t.Fatalf("fallback file in %s got ok=%v email=%q", dir, ok, e)
		}
	}

	// 3. keyringPayload 不再塞入 StoredToken 无用的 id_token，防止逼近 Windows CredWrite 2560B 上限。
	var rawMap map[string]any
	if err := json.Unmarshal(legacyKR, &rawMap); err != nil {
		t.Fatal(err)
	}
	if _, hasIDToken := rawMap["id_token"]; hasIDToken {
		t.Fatalf("keyringPayload should omit id_token, got %s", legacyKR)
	}
	if len(legacyKR) >= 512 {
		t.Fatalf("expected slim keyringPayload (<512B for test tokens), got %dB", len(legacyKR))
	}
}

func TestKeyringWriteFailureAbortsWhenLiveKeyringExists(t *testing.T) {
	localGem := t.TempDir()
	oldAcc := Account{
		Email: "old@example.com",
		Token: Token{AccessToken: "at-old", RefreshToken: "rt-old", Expiry: 1_900_000_000},
	}
	newAcc := Account{
		Email: "new@example.com",
		Token: Token{AccessToken: "at-new", RefreshToken: "rt-new", Expiry: 1_900_000_000},
	}
	if err := writeFallbackFileToDir(localGem, oldAcc); err != nil {
		t.Fatal(err)
	}

	// 场景 A：传统系统凭据库里已有活动凭据，此时写凭据库失败不得静默回退到文件，否则旧号继续生效。
	err := applyResolvedCredentialsWithUnified(
		newAcc, nil, nil, localGem, "",
		func() ([]byte, error) { return keyringPayload(oldAcc), nil },
		func(Account) error { return errors.New("credwrite failed") },
		nil,
		unifiedKeyringOps{},
	)
	if err == nil {
		t.Fatal("expected error when legacy keyring exists and writeKeyring fails")
	}
	if e, _, _ := readFallbackFileFromDir(localGem); e != "old@example.com" {
		t.Fatalf("local fallback should remain untouched on keyring abort, got %q", e)
	}

	// 场景 B：仅有统一槽位系统凭据，传统槽位写失败同样必须中止，不得删掉统一凭据后留空。
	unifiedDeleted := false
	err = applyResolvedCredentialsWithUnified(
		newAcc, nil, nil, localGem, "",
		func() ([]byte, error) { return nil, os.ErrNotExist },
		func(Account) error { return errors.New("credwrite failed") },
		nil,
		unifiedKeyringOps{
			read:   func() ([]byte, error) { return keyringPayload(oldAcc), nil },
			delete: func() error { unifiedDeleted = true; return nil },
		},
	)
	if err == nil {
		t.Fatal("expected error when unified keyring exists and writeKeyring fails")
	}
	if unifiedDeleted {
		t.Fatal("unified keyring must not be deleted after legacy keyring write failed")
	}

	// 场景 C：无头环境（传统与统一凭据库均不存在）仍允许回退写文件凭据。
	err = applyResolvedCredentialsWithUnified(
		newAcc, nil, nil, localGem, "",
		func() ([]byte, error) { return nil, os.ErrNotExist },
		func(Account) error { return errors.New("no dbus") },
		nil,
		unifiedKeyringOps{
			read:   func() ([]byte, error) { return nil, os.ErrNotExist },
			delete: func() error { return nil },
		},
	)
	if err != nil {
		t.Fatalf("headless fallback to file should succeed, got %v", err)
	}
	if e, _, ok := readFallbackFileFromDir(localGem); !ok || e != "new@example.com" {
		t.Fatalf("headless fallback file mismatch: ok=%v email=%q", ok, e)
	}
}

func TestAuthURLIncludesAICodeScope(t *testing.T) {
	u := authURL("cid-test", "http://127.0.0.1:1/callback", "state-1")
	if !strings.Contains(u, "googleapis.com%2Fauth%2Faicode") {
		t.Fatalf("auth URL missing aicode scope: %s", u)
	}
}
