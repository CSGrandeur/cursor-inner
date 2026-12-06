package web

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"cursor-inner/internal/autostart"
	"cursor-inner/internal/config"
	"cursor-inner/internal/i18n"
	"cursor-inner/internal/provider"
)

type fake struct {
	strict            *bool
	scope             string
	tunnel            *bool
	view              View
	autostart         bool
	takeover          bool
	quit              bool
	opened            bool
	openedGrok        bool
	openedCodex       bool
	openedAntigravity bool
	openedGemini      bool
	discover          []string
	discoverErr       error
	discoverType      string
	discoverURL       string
	discoverKey       string
	discoverID        string
	discoverGroupID   string
	discoverProxy     bool
	added             *config.Model
	updated           *config.Model
	draft             *config.Model
}

func (f *fake) State() (View, error) {
	f.view.Takeover = f.takeover
	f.view.Autostart.Enabled = f.autostart
	if f.view.Models == nil {
		f.view.Models = []ModelView{}
	}
	if f.view.Groups == nil {
		f.view.Groups = []GroupView{}
	}
	return f.view, nil
}
func (f *fake) SetTakeover(target string, enabled bool) error {
	switch target {
	case "grok":
		f.view.TakeoverGrok = enabled
		return nil
	case "codex":
		f.view.TakeoverCodex = enabled
		return nil
	case "antigravity":
		f.view.TakeoverAntigravity = enabled
		return nil
	case "gemini":
		f.view.TakeoverGemini = enabled
		return nil
	}
	f.takeover = enabled
	return nil
}
func (f *fake) SetProxy(bool, string) error { return nil }
func (f *fake) SetProxyScope(scope string) error {
	f.scope = scope
	return nil
}
func (f *fake) SetImage(baseURL, apiKey, model string) error {
	f.view.Image = ImageView{BaseURL: baseURL, Model: model, KeyHint: apiKey}
	return nil
}
func (f *fake) SetAutostart(enabled bool) error {
	f.autostart = enabled
	f.view.Autostart = autostart.State{Enabled: enabled, Mode: "logon-task", Detail: i18n.T("已写入", "Written")}
	return nil
}
func (f *fake) SetDesktop(background, notify *bool) error {
	if background != nil {
		f.view.Desktop.Background = *background
	}
	if notify != nil {
		f.view.Desktop.Notify = *notify
	}
	return nil
}
func (f *fake) AddModel(m config.Model) error {
	f.added = &m
	return nil
}
func (f *fake) UpdateModel(_ string, m config.Model) error {
	f.updated = &m
	return nil
}
func (f *fake) DeleteModel(string) error { return nil }
func (f *fake) AddGroup(g config.Group) error {
	f.view.Groups = append(f.view.Groups, GroupView{ID: "g-new", Name: g.Name, Type: g.Type, BaseURL: g.BaseURL, UseProxy: g.UseProxy, Reasoning: g.Reasoning, KeyHint: "····key"})
	return nil
}
func (f *fake) UpdateGroup(id string, g config.Group) error {
	for i := range f.view.Groups {
		if f.view.Groups[i].ID == id {
			f.view.Groups[i].Name = g.Name
			return nil
		}
	}
	return i18n.E("没有这个分组", "No such group")
}
func (f *fake) DeleteGroup(id string) error {
	for i := range f.view.Groups {
		if f.view.Groups[i].ID == id {
			f.view.Groups = append(f.view.Groups[:i], f.view.Groups[i+1:]...)
			return nil
		}
	}
	return i18n.E("没有这个分组", "No such group")
}
func (f *fake) SetGroupProfile(id, profileID string) error {
	for i := range f.view.Groups {
		if f.view.Groups[i].ID == id {
			f.view.Groups[i].ActiveProfile = profileID
			return nil
		}
	}
	return i18n.E("没有这个分组", "No such group")
}
func (f *fake) GroupKey(id string) (string, error) {
	for _, g := range f.view.Groups {
		if g.ID == id {
			return "sk-group-test", nil
		}
	}
	return "", i18n.E("没有这个分组", "No such group")
}
func (f *fake) ResetModelOverrides(string, []string) error { return nil }
func (f *fake) ModelKey(id string) (string, error) {
	if id != "m1" {
		return "", i18n.E("没有这个模型", "No such model")
	}
	return "sk-test", nil
}

func (f *fake) DiscoverModels(modelType, baseURL, apiKey string, useProxy bool, reuseID, groupID string) ([]string, error) {
	f.discoverType = modelType
	f.discoverURL = baseURL
	f.discoverKey = apiKey
	f.discoverProxy = useProxy
	f.discoverID = reuseID
	f.discoverGroupID = groupID
	if f.discoverErr != nil {
		return nil, f.discoverErr
	}
	if f.discover == nil {
		return []string{}, nil
	}
	return append([]string(nil), f.discover...), nil
}
func (f *fake) SetModelProxy(string, bool) error     { return nil }
func (f *fake) SetModelReasoning(string, bool) error { return nil }
func (f *fake) SetModelFast(string, bool) error      { return nil }
func (f *fake) SetModelLimits(_ string, contextWindow, maxOutput *int) error {
	if len(f.view.Models) == 0 {
		f.view.Models = []ModelView{{}}
	}
	if contextWindow != nil {
		f.view.Models[0].ContextWindow = *contextWindow
	}
	if maxOutput != nil {
		f.view.Models[0].MaxOutputTokens = *maxOutput
	}
	return nil
}
func (f *fake) TestDraft(_ context.Context, m config.Model, progress func(provider.Progress)) provider.Result {
	f.draft = &m
	return fakeTestProgress(progress)
}
func (f *fake) TestSaved(_ context.Context, _ string, progress func(provider.Progress)) provider.Result {
	return fakeTestProgress(progress)
}

func fakeTestProgress(progress func(provider.Progress)) provider.Result {
	if progress != nil {
		progress(provider.Progress{Plan: []string{provider.StageTools, provider.StageSpeed}})
		progress(provider.Progress{Stage: provider.StageTools, State: "start"})
		progress(provider.Progress{Stage: provider.StageTools, State: "done", OK: true})
		progress(provider.Progress{Stage: provider.StageSpeed, State: "start"})
		progress(provider.Progress{Stage: provider.StageSpeed, State: "tokens", Tokens: 3})
	}
	return provider.Result{OK: true, DurationMS: 1, TokensPerSecond: 1}
}
func (f *fake) Quit() error            { f.quit = true; return nil }
func (f *fake) OpenCursor() error      { f.opened = true; return nil }
func (f *fake) OpenGrok() error        { f.openedGrok = true; return nil }
func (f *fake) OpenCodex() error       { f.openedCodex = true; return nil }
func (f *fake) OpenAntigravity() error { f.openedAntigravity = true; return nil }
func (f *fake) OpenGemini() error      { f.openedGemini = true; return nil }
func (f *fake) OpenLogs() error        { return nil }
func (f *fake) RunLeakCheck() error    { return nil }

func TestOpenCursorEndpoint(t *testing.T) {
	f := &fake{}
	srv := httptest.NewServer(Handler(f))
	defer srv.Close()
	res, err := http.Post(srv.URL+"/api/cursor", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 || !f.opened {
		t.Fatalf("status %d opened %v", res.StatusCode, f.opened)
	}
}

func TestOpenGrokEndpoint(t *testing.T) {
	f := &fake{}
	srv := httptest.NewServer(Handler(f))
	defer srv.Close()
	res, err := http.Post(srv.URL+"/api/grok", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 || !f.openedGrok {
		t.Fatalf("status %d opened %v", res.StatusCode, f.openedGrok)
	}
}

func TestOpenAntigravityEndpoint(t *testing.T) {
	f := &fake{}
	srv := httptest.NewServer(Handler(f))
	defer srv.Close()
	res, err := http.Post(srv.URL+"/api/antigravity", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 || !f.openedAntigravity {
		t.Fatalf("status %d opened %v", res.StatusCode, f.openedAntigravity)
	}
}

func TestOpenGeminiEndpoint(t *testing.T) {
	f := &fake{}
	srv := httptest.NewServer(Handler(f))
	defer srv.Close()
	res, err := http.Post(srv.URL+"/api/gemini", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 || !f.openedGemini {
		t.Fatalf("status %d opened %v", res.StatusCode, f.openedGemini)
	}
}

func TestLogsEndpoint(t *testing.T) {
	f := &fake{}
	srv := httptest.NewServer(Handler(f))
	defer srv.Close()
	res, err := http.Post(srv.URL+"/api/logs", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
}

func TestLeakCheckEndpoint(t *testing.T) {
	f := &fake{}
	srv := httptest.NewServer(Handler(f))
	defer srv.Close()
	res, err := http.Post(srv.URL+"/api/leakcheck", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
}

func TestQuitEndpoint(t *testing.T) {
	f := &fake{}
	srv := httptest.NewServer(Handler(f))
	defer srv.Close()
	res, err := http.Post(srv.URL+"/api/quit", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 || !f.quit {
		t.Fatalf("status %d quit %v", res.StatusCode, f.quit)
	}
}

// 页面新增表单字段时，服务端结构体必须一起认这个键，否则整张表单被判成「请求内容无法解析」。
// 这里把 formModel() 里实际写进 body 的键逐个对回 modelBody 的 json 标签。
func TestFormFieldsAreDeclaredInModelBody(t *testing.T) {
	src := pageSource(t)
	start := strings.Index(src, "function formModel()")
	end := strings.Index(src[start:], "return body;")
	if start < 0 || end < 0 {
		t.Fatal("formModel() not found in page.html")
	}
	block := src[start : start+end]
	keys := map[string]bool{}
	for _, re := range []*regexp.Regexp{
		regexp.MustCompile(`(?m)^\s{4}([a-z_]+):`), // body 字面量里的键
		regexp.MustCompile(`\bbody\.([a-z_]+) =`),  // 之后再赋上去的键
		regexp.MustCompile(`\bbody\.([a-z_]+)\.`),  // 嵌套赋值，例如 body.fallback.ids
	} {
		for _, m := range re.FindAllStringSubmatch(block, -1) {
			keys[m[1]] = true
		}
	}
	if len(keys) < 5 {
		t.Fatalf("only parsed %d form keys, the matcher is out of date: %v", len(keys), keys)
	}
	declared := map[string]bool{}
	typ := reflect.TypeOf(modelBody{})
	for i := 0; i < typ.NumField(); i++ {
		name := strings.Split(typ.Field(i).Tag.Get("json"), ",")[0]
		if name != "" {
			declared[name] = true
		}
	}
	for key := range keys {
		if !declared[key] {
			t.Errorf("page.html sends %q but modelBody has no such field; adding it to the form means adding it here too", key)
		}
	}
}

// 页面把整张模型表单一次提交：除配置外还带 id、overrides、prompt_cache_key 和 fallback。
// 少认一个键就会回「请求内容无法解析」，所以这里按页面实际的 payload 走一遍。
func TestModelFormPayloadIsAccepted(t *testing.T) {
	const form = `{"id":"m1","display_name":"甲","group_id":"g1","type":"openai-chat",
		"base_url":"https://api.example.com/v1","api_key":"sk-test","model":"qwen-max",
		"use_proxy":true,"reasoning":false,"fast":true,"context_window":1000000,
		"max_output_tokens":256000,"max_images":20,"image_budget_mb":24,
		"prompt_cache_key":"cache-1","fallback":["m2"],"overrides":["type","use_proxy"]}`
	f := &fake{}
	srv := httptest.NewServer(Handler(f))
	defer srv.Close()

	post := func(path, body string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	res := post("/api/models", form)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || f.added == nil {
		t.Fatalf("add: status %d", res.StatusCode)
	}
	if got := f.added; got.DisplayName != "甲" || got.GroupID != "g1" || got.PromptCacheKey != "cache-1" ||
		len(got.Fallback) != 1 || got.Fallback[0] != "m2" || !got.TypeSet || !got.UseProxySet || got.ReasoningSet {
		t.Fatalf("add: %+v", got)
	}

	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/models/m1", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK || f.updated == nil {
		t.Fatalf("update: status %d", res.StatusCode)
	}
	if got := f.updated; got.ContextWindow != 1000000 || got.MaxImages != 20 || got.MaxOutputTokens != 256000 {
		t.Fatalf("update: %+v", got)
	}

	res = post("/api/models/test", form)
	io.Copy(io.Discard, res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK || f.draft == nil || f.draft.ID != "m1" {
		t.Fatalf("test: status %d draft %+v", res.StatusCode, f.draft)
	}
}

func TestModelLimitsUpdate(t *testing.T) {
	f := &fake{}
	srv := httptest.NewServer(Handler(f))
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/models/m", strings.NewReader(`{"context_window":4000,"max_output_tokens":128}`))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 || f.view.Models[0].ContextWindow != 4000 || f.view.Models[0].MaxOutputTokens != 128 {
		t.Fatalf("status %d %+v", res.StatusCode, f.view.Models)
	}
	req, _ = http.NewRequest(http.MethodPut, srv.URL+"/api/models/m", strings.NewReader(`{"context_window":-1}`))
	req.Header.Set("Content-Type", "application/json")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 400 {
		t.Fatal(res.StatusCode)
	}
}

func TestModelKeyEndpoint(t *testing.T) {
	f := &fake{}
	srv := httptest.NewServer(Handler(f))
	defer srv.Close()
	res, err := http.Get(srv.URL + "/api/models/m1/key")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body := make([]byte, 256)
	n, _ := res.Body.Read(body)
	if res.StatusCode != 200 || !strings.Contains(string(body[:n]), `"sk-test"`) {
		t.Fatalf("status %d body %s", res.StatusCode, body[:n])
	}
	if got := res.Header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("cache-control %q", got)
	}
	missing, err := http.Get(srv.URL + "/api/models/nope/key")
	if err != nil {
		t.Fatal(err)
	}
	missing.Body.Close()
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("missing model: status %d", missing.StatusCode)
	}
}

func TestModelTestStreamsProgress(t *testing.T) {
	f := &fake{}
	srv := httptest.NewServer(Handler(f))
	defer srv.Close()
	res, err := http.Post(srv.URL+"/api/models/m1/test", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/x-ndjson; charset=utf-8" {
		t.Fatalf("status %d type %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	var events []testEvent
	dec := json.NewDecoder(res.Body)
	for {
		var ev testEvent
		if err := dec.Decode(&ev); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		events = append(events, ev)
	}
	if len(events) != 6 {
		t.Fatalf("want 6 events, got %d: %+v", len(events), events)
	}
	if len(events[0].Plan) != 2 || events[0].Plan[0] != provider.StageTools {
		t.Fatalf("plan %+v", events[0])
	}
	if events[4].State != "tokens" || events[4].Tokens != 3 {
		t.Fatalf("token event %+v", events[4])
	}
	if last := events[len(events)-1]; last.Result == nil || !last.Result.OK {
		t.Fatalf("result %+v", last)
	}
}

func TestPageAndAutostartToggle(t *testing.T) {
	f := &fake{view: View{ListenURL: "http://127.0.0.1:9", CA: "missing"}}
	srv := httptest.NewServer(Handler(f))
	defer srv.Close()
	res, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body := make([]byte, 1<<20)
	n, _ := res.Body.Read(body)
	page := string(body[:n])
	if !strings.Contains(page, "开机启动") || !strings.Contains(page, ">接管 Cursor<") || !strings.Contains(page, ">接管 Grok<") || !strings.Contains(page, ">接管 Codex<") || !strings.Contains(page, ">接管反重力<") || !strings.Contains(page, ">接管 Gemini<") || !strings.Contains(page, "reveal-key") || !strings.Contains(page, "::-ms-reveal") || !strings.Contains(page, "上次测试") || !strings.Contains(page, "/icon.svg") || !strings.Contains(page, `id="image-url"`) || !strings.Contains(page, `name="context_window"`) || !strings.Contains(page, `id="open-cursor"`) || !strings.Contains(page, `id="open-grok"`) || !strings.Contains(page, `id="open-codex"`) || !strings.Contains(page, `id="open-antigravity"`) || !strings.Contains(page, `id="open-gemini"`) || !strings.Contains(page, `id="form-clear"`) || !strings.Contains(page, `data-i18n-tip="tipModel"`) || !strings.Contains(page, `data-help="context"`) || !strings.Contains(page, `data-help="maxOut"`) || !strings.Contains(page, `href="https://github.com/CSGrandeur/cursor-inner"`) {
		t.Fatalf("page missing sections n=%d head=%q", n, page[:min(180, n)])
	}
	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/autostart", strings.NewReader(`{"enabled":true}`))
	req.Header.Set("Content-Type", "application/json")
	res2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res2.Body.Close()
	if res2.StatusCode != 200 || !f.autostart {
		t.Fatalf("status %d enabled %v", res2.StatusCode, f.autostart)
	}
	for _, tc := range []struct {
		body string
		want bool
		grok bool
	}{
		{`{"target":"cursor","enabled":true}`, true, false},
		{`{"target":"grok","enabled":false}`, true, false},
		{`{"target":"codex","enabled":true}`, true, false},
	} {
		req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/takeover", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		res3, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res3.Body.Close()
		if res3.StatusCode != 200 || f.takeover != tc.want || f.view.TakeoverGrok != tc.grok {
			t.Fatalf("%s status %d cursor %v grok %v", tc.body, res3.StatusCode, f.takeover, f.view.TakeoverGrok)
		}
	}
	if !f.view.TakeoverCodex {
		t.Fatal("codex takeover was not stored")
	}
	reqA, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/takeover", strings.NewReader(`{"target":"antigravity","enabled":true}`))
	reqA.Header.Set("Content-Type", "application/json")
	resA, err := http.DefaultClient.Do(reqA)
	if err != nil {
		t.Fatal(err)
	}
	defer resA.Body.Close()
	if resA.StatusCode != 200 || !f.view.TakeoverAntigravity {
		t.Fatalf("antigravity takeover status %d stored %v", resA.StatusCode, f.view.TakeoverAntigravity)
	}
	reqG, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/takeover", strings.NewReader(`{"target":"gemini","enabled":true}`))
	reqG.Header.Set("Content-Type", "application/json")
	resG, err := http.DefaultClient.Do(reqG)
	if err != nil {
		t.Fatal(err)
	}
	defer resG.Body.Close()
	if resG.StatusCode != 200 || !f.view.TakeoverGemini {
		t.Fatalf("gemini takeover status %d stored %v", resG.StatusCode, f.view.TakeoverGemini)
	}
}
func (f *fake) SetStrictEgress(enabled bool) error { f.strict = &enabled; return nil }
func (f *fake) SetTunnel(enabled bool) error       { f.tunnel = &enabled; return nil }

func TestTunnelEndpoint(t *testing.T) {
	f := &fake{}
	srv := httptest.NewServer(Handler(f))
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/tunnel", strings.NewReader(`{"enabled":true}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || f.tunnel == nil || !*f.tunnel {
		t.Fatalf("status %d tunnel %v", resp.StatusCode, f.tunnel)
	}
}

func TestStrictEndpoint(t *testing.T) {
	f := &fake{}
	srv := httptest.NewServer(Handler(f))
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/strict", strings.NewReader(`{"enabled":true}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || f.strict == nil || !*f.strict {
		t.Fatalf("status %d strict %v", resp.StatusCode, f.strict)
	}
}

func TestProxyScopeEndpoint(t *testing.T) {
	f := &fake{}
	srv := httptest.NewServer(Handler(f))
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/proxy/scope", strings.NewReader(`{"scope":"official"}`))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 || f.scope != "official" {
		t.Fatalf("status %d scope %q", res.StatusCode, f.scope)
	}
}

func TestDesktopSettingsOnlyChangeWhatIsSent(t *testing.T) {
	f := &fake{view: View{Desktop: DesktopView{Tray: true, Notify: true}}}
	srv := httptest.NewServer(Handler(f))
	defer srv.Close()
	put := func(body string) *http.Response {
		req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/desktop", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", srv.URL)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res
	}
	if res := put(`{"background":true}`); res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	if !f.view.Desktop.Background || !f.view.Desktop.Notify {
		t.Fatalf("background only: %+v", f.view.Desktop)
	}
	put(`{"notify":false}`)
	if !f.view.Desktop.Background || f.view.Desktop.Notify {
		t.Fatalf("notify only: %+v", f.view.Desktop)
	}
}
