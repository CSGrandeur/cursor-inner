package antiaccount

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestStoreUpsertMergesByEmail(t *testing.T) {
	dir := t.TempDir()
	s, err := LoadStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.upsert("A@Example.com", "Ann", Token{RefreshToken: "r1", AccessToken: "a1"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.upsert(" a@example.com ", "", Token{RefreshToken: "r2", AccessToken: "a2"})
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID || second.Token.RefreshToken != "r2" || second.Name != "Ann" {
		t.Fatalf("merge: first=%+v second=%+v", first, second)
	}
	if err := s.remove(first.ID); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.List()) != 0 {
		t.Fatalf("remove did not persist: %+v", reloaded.List())
	}
	info, err := os.Stat(filepath.Join(dir, "antigravity-accounts.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("accounts file mode %o, want 600", info.Mode().Perm())
	}
}

func TestInjectFillsMissingKeysAndKeepsBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.vscdb")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE ItemTable (key TEXT UNIQUE, value BLOB)`); err != nil {
		t.Fatal(err)
	}
	extra := topicWithEntry(nil, "otherSentinel", []byte("keep-me"))
	oauth := topicWithEntry(extra, oauthSentinelKey, oauthInfo(Token{AccessToken: "old", RefreshToken: "old-r", Expiry: 10}))
	if _, err := db.Exec(`INSERT INTO ItemTable (key, value) VALUES (?, ?), (?, ?), (?, ?)`,
		"filler", []byte("stay"),
		keyLegacyInit, []byte("stale-user"),
		keyEnterprise, []byte("old-project"),
	); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO ItemTable (key, value) VALUES (?, ?)`, keyUnifiedOAuth, []byte(base64.StdEncoding.EncodeToString(oauth))); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	a := Account{
		Email: "person@example.com",
		Name:  "Person",
		Token: Token{AccessToken: "a-new", RefreshToken: "r-new", IDToken: "i-new", Expiry: 1_700_000_000},
	}
	if err := injectAccount(path, a); err != nil {
		t.Fatal(err)
	}

	bak, err := os.ReadFile(path + ".cursor-inner-bak")
	if err != nil {
		t.Fatal(err)
	}
	if len(bak) == 0 {
		t.Fatal("backup is empty")
	}
	old, err := sql.Open("sqlite", path+".cursor-inner-bak")
	if err != nil {
		t.Fatal(err)
	}
	var legacy string
	if err := old.QueryRow(`SELECT value FROM ItemTable WHERE key=?`, keyLegacyInit).Scan(&legacy); err != nil || legacy != "stale-user" {
		t.Fatalf("backup lost the pre-switch legacy value: %v %q", err, legacy)
	}
	_ = old.Close()

	email, name, token, ok, err := CurrentFromDB(path)
	if err != nil || !ok {
		t.Fatalf("re-read ok=%v err=%v", ok, err)
	}
	if email != a.Email || name != a.Name || token.AccessToken != a.Token.AccessToken || token.RefreshToken != a.Token.RefreshToken || token.IDToken != a.Token.IDToken {
		t.Fatalf("token mismatch email=%s name=%s token=%+v", email, name, token)
	}
	got, err := readStateDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer got.Close()
	if v, ok := got.Get("filler"); !ok || string(v) != "stay" {
		t.Fatalf("filler = %q ok=%v", v, ok)
	}
	if _, ok := got.Get(keyLegacyInit); ok {
		t.Fatal("legacy key was not deleted")
	}
	if _, ok := got.Get(keyEnterprise); ok {
		t.Fatal("enterprise preference was not deleted")
	}
	if v, ok := got.Get(keyOnboarding); !ok || string(v) != "true" {
		t.Fatalf("onboarding = %q ok=%v", v, ok)
	}
	raw, ok := got.Get(keyUnifiedOAuth)
	if !ok {
		t.Fatal("oauth key missing")
	}
	topic, err := base64.StdEncoding.DecodeString(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	var sawOther bool
	for _, e := range parseTopic(topic) {
		if e.key == "otherSentinel" && string(e.payload) == "keep-me" {
			sawOther = true
		}
	}
	if !sawOther {
		t.Fatal("other sentinel in the oauth topic was dropped")
	}
}

func TestSwitchOrder(t *testing.T) {
	oldSettle := postStopSettle
	postStopSettle = 0
	t.Cleanup(func() { postStopSettle = oldSettle })

	dir := t.TempDir()
	s, err := LoadStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	account, err := s.upsert("person@example.com", "Person", Token{
		AccessToken: "access", RefreshToken: "refresh", Expiry: time.Now().Unix() + 7200,
	})
	if err != nil {
		t.Fatal(err)
	}
	m := NewManager(s, nil)
	var order []string
	running := true
	m.SetHooks(
		func() error { order = append(order, "stop"); running = false; return nil },
		func() error { order = append(order, "start"); return nil },
		func() bool { return running },
		nil,
	)
	m.applyCreds = func(Account) error { order = append(order, "write"); return nil }
	if err := m.Switch(context.Background(), account.ID); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(order, ","); got != "stop,write,start" {
		t.Fatalf("order %s", got)
	}
	if s.CurrentID() != account.ID {
		t.Fatalf("current %s", s.CurrentID())
	}
}

func TestSwitchDoesNotWriteWhenStopFails(t *testing.T) {
	dir := t.TempDir()
	s, err := LoadStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	account, err := s.upsert("person@example.com", "", Token{
		AccessToken: "access", RefreshToken: "refresh", Expiry: time.Now().Unix() + 7200,
	})
	if err != nil {
		t.Fatal(err)
	}
	m := NewManager(s, nil)
	wrote := false
	m.SetHooks(
		func() error { return os.ErrPermission },
		func() error { t.Fatal("started after a failed stop"); return nil },
		func() bool { return true },
		nil,
	)
	m.applyCreds = func(Account) error { wrote = true; return nil }
	if err := m.Switch(context.Background(), account.ID); err == nil {
		t.Fatal("expected stop error")
	}
	if wrote {
		t.Fatal("credentials were written after stop failed")
	}
}

func TestAuthURLUsesIDEClient(t *testing.T) {
	u := authURL("cid-test", "http://127.0.0.1:1/callback", "state-1")
	for _, want := range []string{"cid-test", "cloud-platform", "cclog", "experimentsandconfigs", "access_type=offline", "prompt=consent", "state=state-1"} {
		if !strings.Contains(u, want) {
			t.Fatalf("auth URL missing %s: %s", want, u)
		}
	}
	if strings.Contains(u, "client_secret") {
		t.Fatal("auth URL must not carry the client credential")
	}
}

func TestStoreBOMAndQuotaPreservedAcrossUpsert(t *testing.T) {
	dir := t.TempDir()
	bomJSON := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"accounts":[{"id":"id1","email":"a@example.com","token":{"access_token":"a1","refresh_token":"r1","expiry":10},"quota":{"tier":"PRO","buckets":[{"label":"Gemini","percent":80}]},"status":"invalid_grant"}]}`)...)
	if err := os.WriteFile(filepath.Join(dir, "antigravity-accounts.json"), bomJSON, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := LoadStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	acc, err := s.upsert("A@Example.com", "", Token{AccessToken: "a2", RefreshToken: "r2", Expiry: 20})
	if err != nil {
		t.Fatal(err)
	}
	if acc.Status != "" {
		t.Fatalf("expected status cleared after upsert, got %q", acc.Status)
	}
	if acc.Quota == nil || acc.Quota.Tier != "PRO" || len(acc.Quota.Buckets) != 1 || acc.Quota.Buckets[0].Percent != 80 {
		t.Fatalf("expected existing quota preserved on token re-import, got %+v", acc.Quota)
	}
}

func TestWSLHomeResolutionAndFallbackFiles(t *testing.T) {
	root := t.TempDir()
	if d := parseWSLStateDistro([]byte(`{"distro":"Ubuntu-26.04"}`)); d != "Ubuntu-26.04" {
		t.Fatalf("distro=%q", d)
	}
	if d := parseWSLStateDistro([]byte(`{"distro":"../bad"}`)); d != "" {
		t.Fatalf("expected traversal distro rejected, got %q", d)
	}

	userHome := filepath.Join(root, "home", "alice")
	bobHome := filepath.Join(root, "home", "bob")
	for _, d := range []string{filepath.Join(root, "etc"), userHome, bobHome} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "etc", "wsl.conf"), []byte("[user]\ndefault = bob\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hp := "/" + "home/"
	passwd := "root:x:0:0:root:/var/root:/bin/bash\nalice:x:1000:1000::" + hp + "alice:/bin/bash\nbob:x:1001:1001::" + hp + "bob:/bin/bash\n"
	if err := os.WriteFile(filepath.Join(root, "etc", "passwd"), []byte(passwd), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := resolveWSLHomeFromRoot(root); got != bobHome {
		t.Fatalf("want wsl.conf default user home %q, got %q", bobHome, got)
	}

	// 写入 jetski 凭据时保留已有的 writer_id，并以 0600 权限落盘。
	gemDir := filepath.Join(bobHome, ".gemini")
	if err := os.MkdirAll(gemDir, 0o700); err != nil {
		t.Fatal(err)
	}
	jetskiPath := filepath.Join(gemDir, "jetski-standalone-oauth-token")
	if err := os.WriteFile(jetskiPath, []byte(`{"writer_id":"w-keep-1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := writeFallbackFileToDir(gemDir, Account{
		Email: "bob@example.com",
		Token: Token{AccessToken: "a1", RefreshToken: "r1", Expiry: time.Now().Unix() + 3600},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(jetskiPath)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil || doc["writer_id"] != "w-keep-1" {
		t.Fatalf("writer_id not preserved: %s err=%v", raw, err)
	}
	email, tok, ok := readFallbackFileFromDir(gemDir)
	if !ok || email != "bob@example.com" || tok.RefreshToken != "r1" {
		t.Fatalf("readFallbackFileFromDir got email=%q tok=%+v ok=%v", email, tok, ok)
	}
	// 移除 wsl.conf 与 passwd 后，仍可通过 .gemini 目录标记定位到 bobHome。
	_ = os.Remove(filepath.Join(root, "etc", "wsl.conf"))
	_ = os.Remove(filepath.Join(root, "etc", "passwd"))
	if got := resolveWSLHomeFromRoot(root); got != bobHome {
		t.Fatalf("want .gemini fallback home %q, got %q", bobHome, got)
	}
}

func TestListLiveEmailOverrideAndFallback(t *testing.T) {
	s, err := LoadStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a1, _ := s.upsert("one@example.com", "One", Token{RefreshToken: "r1", AccessToken: "a1"})
	a2, _ := s.upsert("two@example.com", "Two", Token{RefreshToken: "r2", AccessToken: "a2"})
	_ = s.setCurrent(a1.ID)

	m := NewManager(s, nil)
	live := "TWO@EXAMPLE.COM"
	m.liveEmailFn = func() string { return live }
	views := m.List()
	if views[0].Current || !views[1].Current || views[1].ID != a2.ID {
		t.Fatalf("expected live email to mark two@example.com current: %+v", views)
	}
	// 实机邮箱不在列表里时回退 CurrentID。
	live = "outside@example.com"
	m.invalidateLiveCache()
	views = m.List()
	if !views[0].Current || views[1].Current {
		t.Fatalf("expected fallback to CurrentID when live email not in store: %+v", views)
	}
}

func TestParseImportEntriesFormats(t *testing.T) {
	// Nested Antigravity-Manager export + BOM + duplicate refresh_token
	bom := []byte{0xEF, 0xBB, 0xBF}
	payload := append(bom, []byte(`{"accounts":[
		{"email":"one@example.com","custom_label":"Work","token":{"refresh_token":"r1"}},
		{"email":"dup@example.com","refresh_token":"r1"},
		{"email":"two@example.com","refresh_token":"r2"}
	]}`)...)
	entries, err := parseImportEntries(payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Name != "Work" || entries[0].RefreshToken != "r1" || entries[1].RefreshToken != "r2" {
		t.Fatalf("unexpected parsed entries: %+v", entries)
	}

	// Plain text 1// tokens
	rtA := "1//" + "aaa"
	rtB := "1//" + "bbb"
	entries, err = parseImportEntries([]byte(rtA + "\n" + rtB + ", " + rtA))
	if err != nil || len(entries) != 2 {
		t.Fatalf("plain text parse failed: entries=%+v err=%v", entries, err)
	}
}

func TestRefreshMarksInvalidGrantAndRefreshAll(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/tok" {
			http.NotFound(w, r)
			return
		}
		_ = r.ParseForm()
		switch r.Form.Get("refresh_token") {
		case "r-good":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at-new", "expires_in": 3600})
		case "r-bad":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
		default:
			http.Error(w, "bad", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	oldTokURL := googleTokenURL
	googleTokenURL = srv.URL + "/tok"
	t.Cleanup(func() { googleTokenURL = oldTokURL })

	s, err := LoadStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	aGood, _ := s.upsert("good@example.com", "", Token{RefreshToken: "r-good", AccessToken: "old", Expiry: time.Now().Unix() + 100})
	aBad, _ := s.upsert("bad@example.com", "", Token{RefreshToken: "r-bad", AccessToken: "old", Expiry: time.Now().Unix() + 100})

	m := NewManager(s, nil)
	m.oauthClientOverride = &oauthClient{ID: "cid-1", Cred: "cred-1"}
	m.fetchQuotaFn = func(context.Context, *http.Client, string, *QuotaInfo) *QuotaInfo {
		return &QuotaInfo{Tier: "PRO", Buckets: []QuotaBucket{{Label: "Gemini", Percent: 85}}}
	}

	oldGap := batchItemGap
	batchItemGap = func() time.Duration { return 0 }
	t.Cleanup(func() { batchItemGap = oldGap })

	okN, failN, firstErr := m.RefreshAll(context.Background())
	if okN != 1 || failN != 1 || firstErr == nil {
		t.Fatalf("RefreshAll got ok=%d fail=%d err=%v", okN, failN, firstErr)
	}
	badAcc, _ := s.get(aBad.ID)
	if badAcc.Status != "invalid_grant" {
		t.Fatalf("expected invalid_grant status marked on %q, got %q", aBad.Email, badAcc.Status)
	}
	goodAcc, _ := s.get(aGood.ID)
	if goodAcc.Token.AccessToken != "at-new" || goodAcc.Quota == nil || goodAcc.Quota.Tier != "PRO" {
		t.Fatalf("unexpected good account state: %+v", goodAcc)
	}
}

func TestCandidateStateDBPaths(t *testing.T) {
	home := filepath.Join(t.TempDir(), "u")
	appdata := filepath.Join(home, "AppData", "Roaming")
	exe := filepath.Join(home, "Apps", "Antigravity.exe")
	paths := candidateStateDBPaths("windows", home, appdata, exe)
	if len(paths) != 3 || !strings.Contains(paths[0], "data") || !strings.Contains(paths[1], "Antigravity") || !strings.Contains(paths[2], "Antigravity IDE") {
		t.Fatalf("unexpected windows candidate paths: %v", paths)
	}
}

func TestWSLSymlinkFstabMountResolutionAndWriterIDIsolation(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home", "alice")
	realGem := filepath.Join(root, "mntdata", "home", "alice", ".gemini")
	for _, d := range []string{filepath.Join(root, "etc"), home, realGem} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	fstab := "UUID=abc-123 /mntdata ext4 noatime 0 2\n"
	if err := os.WriteFile(filepath.Join(root, "etc", "fstab"), []byte(fstab), 0o644); err != nil {
		t.Fatal(err)
	}
	// 用普通文件占位 home/.gemini 模拟 Windows 9P 上不可按目录穿透的绝对软链条目（Stat 非目录，Lstat 存在）。
	if err := os.WriteFile(filepath.Join(home, ".gemini"), []byte("lx-symlink-placeholder"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := resolveWSLGeminiDir(root, home); got != realGem {
		t.Fatalf("resolveWSLGeminiDir got %q, want %q", got, realGem)
	}

	// 若软链存在但所有挂载点下均无目标目录，必须返回空串以阻断半边切号。
	brokenRoot := t.TempDir()
	brokenHome := filepath.Join(brokenRoot, "home", "bob")
	if err := os.MkdirAll(brokenHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(brokenHome, ".gemini"), []byte("dangling"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := resolveWSLGeminiDir(brokenRoot, brokenHome); got != "" {
		t.Fatalf("expected empty dir on unresolved symlink, got %q", got)
	}

	// 同账号保留 writer_id，跨账号切换清除旧账号 writer_id。
	if err := writeFallbackFileToDir(realGem, Account{
		Email: "alice@example.com",
		Token: Token{AccessToken: "a1", RefreshToken: "r1", Expiry: 1_900_000_000},
	}); err != nil {
		t.Fatal(err)
	}
	jetski := filepath.Join(realGem, "jetski-standalone-oauth-token")
	if err := os.WriteFile(jetski, []byte(`{"id_token_email":"alice@example.com","writer_id":"w-alice","token":{"access_token":"a1","refresh_token":"r1"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeFallbackFileToDir(realGem, Account{
		Email: "bob@example.com",
		Token: Token{AccessToken: "a2", RefreshToken: "r2", Expiry: 1_900_000_000},
	}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(jetski)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "w-alice") {
		t.Fatalf("cross-account switch leaked previous writer_id: %s", raw)
	}
}

func TestApplyResolvedCredentialsRollsBackOnWSLFailureAndSyncsAppStorage(t *testing.T) {
	base := t.TempDir()
	localGem := filepath.Join(base, "local-gem")
	if err := os.MkdirAll(localGem, 0o700); err != nil {
		t.Fatal(err)
	}
	oldAcc := Account{
		Email: "old@example.com",
		Token: Token{AccessToken: "at-old", RefreshToken: "rt-old", Expiry: 1_900_000_000},
	}
	if err := writeFallbackFileToDir(localGem, oldAcc); err != nil {
		t.Fatal(err)
	}
	appStorage := filepath.Join(base, "app_storage.json")
	if err := os.WriteFile(appStorage, []byte(`{"agy.onboarding.lastLoginUsername":"old@example.com","agy.onboarding.lastLoginIsGcpTos":"true","zoomLevel":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	keyringState := keyringPayload(oldAcc)
	readKR := func() ([]byte, error) { return append([]byte(nil), keyringState...), nil }
	writeKR := func(a Account) error { keyringState = keyringPayload(a); return nil }
	writeKRRaw := func(b []byte) error { keyringState = append([]byte(nil), b...); return nil }

	// 用普通文件挡住 wslGem 路径，使 WSL 写入失败并验证全量回滚。
	blockedWSL := filepath.Join(base, "wsl-blocked")
	if err := os.WriteFile(blockedWSL, []byte("not-a-dir"), 0o600); err != nil {
		t.Fatal(err)
	}
	newAcc := Account{
		Email: "new@example.com",
		Token: Token{AccessToken: "at-new", RefreshToken: "rt-new", Expiry: 1_900_000_000},
	}
	err := applyResolvedCredentials(newAcc, nil, []string{appStorage}, localGem, blockedWSL, readKR, writeKR, writeKRRaw)
	if err == nil {
		t.Fatal("expected WSL write failure")
	}
	if krEmail, _, _ := parseKeyringPayload(keyringState); krEmail != "old@example.com" {
		t.Fatalf("keyring was not rolled back on WSL failure: got %q", krEmail)
	}
	if fEmail, _, _ := readFallbackFileFromDir(localGem); fEmail != "old@example.com" {
		t.Fatalf("local fallback file was not rolled back on WSL failure: got %q", fEmail)
	}

	// 换用正常可写的 WSL 目录后，四处状态一致切到 new@example.com。
	wslGem := filepath.Join(base, "wsl-ok")
	if err := os.MkdirAll(wslGem, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := applyResolvedCredentials(newAcc, nil, []string{appStorage}, localGem, wslGem, readKR, writeKR, writeKRRaw); err != nil {
		t.Fatal(err)
	}
	if wEmail, _, ok := readFallbackFileFromDir(wslGem); !ok || wEmail != "new@example.com" {
		t.Fatalf("WSL fallback mismatch: ok=%v email=%q", ok, wEmail)
	}
	rawApp, err := os.ReadFile(appStorage)
	if err != nil {
		t.Fatal(err)
	}
	var appDoc map[string]any
	if err := json.Unmarshal(rawApp, &appDoc); err != nil {
		t.Fatal(err)
	}
	if appDoc["agy.onboarding.lastLoginUsername"] != "new@example.com" || appDoc["agy.onboarding.lastLoginIsGcpTos"] != "false" || appDoc["zoomLevel"] != float64(1) {
		t.Fatalf("unexpected app_storage.json after switch: %+v", appDoc)
	}
}

func TestRefreshReusesFreshTokenRetries401AndSerializesRefreshAll(t *testing.T) {
	oldGap := batchItemGap
	batchItemGap = func() time.Duration { return 0 }
	t.Cleanup(func() { batchItemGap = oldGap })

	var (
		tokMints      atomic.Int32
		rejectStaleAT atomic.Bool
		inFlight      atomic.Int32
		maxInFlight   atomic.Int32
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := inFlight.Add(1)
		for {
			prev := maxInFlight.Load()
			if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
				break
			}
		}
		time.Sleep(8 * time.Millisecond)
		defer inFlight.Add(-1)

		switch r.URL.Path {
		case "/tok":
			tokMints.Add(1)
			_ = r.ParseForm()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "minted-" + r.Form.Get("refresh_token"),
				"expires_in":   3600,
			})
		case "/load":
			if rejectStaleAT.Load() && strings.HasPrefix(r.Header.Get("Authorization"), "Bearer old") {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"paidTier": map[string]any{"id": "g1-ultra-tier"}})
		case "/summary":
			if rejectStaleAT.Load() && strings.HasPrefix(r.Header.Get("Authorization"), "Bearer old") {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"groups": []map[string]any{
					{"displayName": "Gemini", "buckets": []map[string]any{{"bucketId": "5h", "window": "5h", "remainingFraction": 0.91}}},
				},
			})
		case "/models":
			if rejectStaleAT.Load() && strings.HasPrefix(r.Header.Get("Authorization"), "Bearer old") {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"models": map[string]any{"gemini-pro": map[string]any{"disabled": false}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	oldTokURL := googleTokenURL
	googleTokenURL = srv.URL + "/tok"
	t.Cleanup(func() { googleTokenURL = oldTokURL })
	overrideQuotaEndpoints(t, []string{srv.URL + "/load"}, []string{srv.URL + "/summary"}, []string{srv.URL + "/models"})

	s, err := LoadStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	farFuture := time.Now().Unix() + 3500
	a1, _ := s.upsert("u1@example.com", "", Token{AccessToken: "old1", RefreshToken: "r1", Expiry: farFuture})
	_, _ = s.upsert("u2@example.com", "", Token{AccessToken: "old2", RefreshToken: "r2", Expiry: farFuture})
	_, _ = s.upsert("u3@example.com", "", Token{AccessToken: "old3", RefreshToken: "r3", Expiry: farFuture})

	m := NewManager(s, nil)
	m.oauthClientOverride = &oauthClient{ID: "cid", Cred: "cred"}

	// 1. 未临期 access_token 直接复用查配额，不打 /tok。
	v1, err := m.Refresh(context.Background(), a1.ID)
	if err != nil || v1.Tier != "ULTRA" || tokMints.Load() != 0 {
		t.Fatalf("expected 0 token mints with fresh token, got mints=%d v1=%+v err=%v", tokMints.Load(), v1, err)
	}

	// 2. 服务端提前吊销返回 401 时，自动换新票并重试一次成功。
	rejectStaleAT.Store(true)
	v1Retry, err := m.Refresh(context.Background(), a1.ID)
	if err != nil || v1Retry.Tier != "ULTRA" || tokMints.Load() != 1 {
		t.Fatalf("expected 1 token mint after 401 retry, got mints=%d v=%+v err=%v", tokMints.Load(), v1Retry, err)
	}

	// 3. RefreshAll 严格按账号串行（单个账号内部 3 路配额请求，绝不出现多账号 4*3=12 路叠加；/tok 并发 <= 1）。
	rejectStaleAT.Store(true)
	var tokConcurrent, maxTokConcurrent atomic.Int32
	srvTok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := tokConcurrent.Add(1)
		for {
			p := maxTokConcurrent.Load()
			if c <= p || maxTokConcurrent.CompareAndSwap(p, c) {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
		defer tokConcurrent.Add(-1)
		_ = r.ParseForm()
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ok-" + r.Form.Get("refresh_token"), "expires_in": 3600})
	}))
	defer srvTok.Close()
	googleTokenURL = srvTok.URL
	// 重置为 old* 触发每个账号逐个换票
	_, _ = s.upsert("u1@example.com", "", Token{AccessToken: "olda", RefreshToken: "ra", Expiry: farFuture})
	_, _ = s.upsert("u2@example.com", "", Token{AccessToken: "oldb", RefreshToken: "rb", Expiry: farFuture})
	_, _ = s.upsert("u3@example.com", "", Token{AccessToken: "oldc", RefreshToken: "rc", Expiry: farFuture})

	okN, failN, rerr := m.RefreshAll(context.Background())
	if okN != 3 || failN != 0 || rerr != nil {
		t.Fatalf("RefreshAll ok=%d fail=%d err=%v", okN, failN, rerr)
	}
	if maxTokConcurrent.Load() > 1 {
		t.Fatalf("expected serial token refresh across accounts (max=1), got %d", maxTokConcurrent.Load())
	}
}
