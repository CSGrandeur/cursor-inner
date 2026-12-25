package mitm

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"cursor-inner/internal/catalog"
	"cursor-inner/internal/config"
	"cursor-inner/internal/cursorpb"
	"cursor-inner/internal/protox"
	"cursor-inner/internal/provider"
)

func TestBuildErrorCardQuotaMultiPlanAndStandalone(t *testing.T) {
	shanghai := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, shanghai)
	err := &provider.APIError{
		Kind:      provider.KindQuota,
		Status:    429,
		Code:      "Throttling.AllocationQuota",
		Detail:    "<429> Throttling.AllocationQuota: Your token-plan 1-month quota has been exhausted. The quota will reset at 01-12 16:00:00 UTC.",
		RequestID: "bdfd98fa-846a-960c-bb96-1b5f776e9448",
	}
	model := config.Model{ID: "demo-1", DisplayName: "DemoModel", GroupID: "grp-1"}

	t.Run("multi-plan-group", func(t *testing.T) {
		grp := config.Group{
			ID:            "grp-1",
			Name:          "ProviderA",
			ActiveProfile: "p1",
			Profiles: []config.GroupProfile{
				{ID: "p1", Name: "Token Plan", Type: "openai-chat", BaseURL: "https://example.invalid/a", APIKey: "k1"},
				{ID: "p2", Name: "按量付费", Type: "openai-chat", BaseURL: "https://example.invalid/b", APIKey: "k2"},
			},
		}
		card := BuildErrorCard(err, model, ErrorCardOptions{
			SettingsURL: "http://127.0.0.1:18080",
			Group:       &grp,
			Now:         now,
			Loc:         shanghai,
		})
		if !strings.Contains(card.Title, "DemoModel") || !strings.Contains(card.Title, "额度用完了") {
			t.Fatalf("title = %q", card.Title)
		}
		for _, want := range []string{"Token Plan", "2027-01-13 00:00", "01-12 16:00:00 UTC", "按量付费", "Throttling.AllocationQuota", "bdfd98fa-846a-960c-bb96-1b5f776e9448"} {
			if !strings.Contains(card.Detail, want) {
				t.Fatalf("detail missing %q: %s", want, card.Detail)
			}
		}
		if strings.Contains(card.Detail, "429 限流") || strings.Contains(card.Detail, "次后失败") {
			t.Fatalf("detail should not contain rate-limit/retry noise: %s", card.Detail)
		}
		if !card.IsRetryable || card.ActionRequired != "quota" || card.ShowRequestID || !card.ShouldShowImmediate {
			t.Fatalf("flags mismatch: %+v", card)
		}
		if len(card.Buttons) != 1 || card.Buttons[0].URL != "http://127.0.0.1:18080/#models" {
			t.Fatalf("buttons = %+v", card.Buttons)
		}
	})

	t.Run("standalone-model", func(t *testing.T) {
		card := BuildErrorCard(err, config.Model{ID: "demo-1", DisplayName: "DemoModel"}, ErrorCardOptions{
			SettingsURL: "http://127.0.0.1:18080/",
			Now:         now,
			Loc:         shanghai,
		})
		if card.IsRetryable || card.ActionRequired != "quota" {
			t.Fatalf("standalone flags mismatch: %+v", card)
		}
		if len(card.Buttons) != 2 || card.Buttons[0].URL != "http://127.0.0.1:18080/#models" || card.Buttons[1].SwitchModel != "default" {
			t.Fatalf("standalone buttons = %+v", card.Buttons)
		}
	})
}

func TestWebSocketLocalModelErrorSendsNativeRunEndErrorDetails(t *testing.T) {
	var hits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"code":"Throttling.AllocationQuota","message":"<429> Throttling.AllocationQuota: Your token-plan 1-month quota has been exhausted. The quota will reset at 01-12 16:00:00 UTC.","request_id":"req-ws-1"}}`))
	}))
	t.Cleanup(upstream.Close)

	m := config.Model{ID: "m-ws", DisplayName: "DemoWS", Type: "openai-chat", BaseURL: upstream.URL + "/v1", APIKey: "k", Model: "m"}
	s := New(
		func() config.Proxy { return config.Proxy{} },
		func() []catalog.Entry { return []catalog.Entry{{ID: m.ID, DisplayName: m.DisplayName}} },
		func(id string) (config.Model, bool) {
			if id == m.ID {
				return m, true
			}
			return config.Model{}, false
		},
		nil,
	)
	s.SetSettingsURL(func() string { return "http://127.0.0.1:18080" })

	client, server := net.Pipe()
	t.Cleanup(func() { _ = client.Close(); _ = server.Close() })

	req := &cursorpb.AgentClientMessage{
		Message: &cursorpb.AgentClientMessage_RunRequest{
			RunRequest: &cursorpb.AgentRunRequest{
				ConversationId: proto.String("conv-ws-err"),
				ModelDetails:   &cursorpb.ModelDetails{ModelId: m.ID},
				Action: &cursorpb.ConversationAction{
					Action: &cursorpb.ConversationAction_UserMessageAction{
						UserMessageAction: &cursorpb.UserMessageAction{
							UserMessage:    &cursorpb.UserMessage{Text: "hello"},
							RequestContext: &cursorpb.RequestContext{Env: &cursorpb.RequestContextEnv{}},
						},
					},
				},
			},
		},
	}
	_, session, _ := s.hub.Client("req-ws-1", req)

	done := make(chan struct{})
	go func() {
		defer close(done)
		s.serveLocalAgent(server, session, "req-ws-1", "run-ws-1", "req-ws-1", true, nil, nil)
	}()

	// Expect RunAccepted (field 2), then RunEnd (field 4) with ErrorDetails — NOT TextDelta.
	_ = client.SetReadDeadline(time.Now().Add(5 * time.Second))
	var gotRunEnd []byte
	for i := 0; i < 32; i++ {
		op, payload, _, err := readWSFrame(client)
		if err != nil {
			t.Fatalf("read frame %d: %v", i, err)
		}
		if op != 0x2 {
			continue
		}
		if protox.HasChild(payload, 3) {
			// Ensure no raw TextDelta error text is injected into assistant stream.
			item := protox.Child(payload, 3)
			var msg cursorpb.AgentServerMessage
			if proto.Unmarshal(protox.Child(item, 3), &msg) == nil && msg.GetInteractionUpdate().GetTextDelta() != nil {
				t.Fatalf("unexpected TextDelta on error: %q", msg.GetInteractionUpdate().GetTextDelta().GetText())
			}
		}
		if protox.HasChild(payload, 4) {
			gotRunEnd = protox.Child(payload, 4)
			break
		}
	}
	_ = client.Close()
	<-done

	if got := hits.Load(); got != 1 {
		t.Fatalf("expected exactly 1 upstream request (no quota retries), got %d", got)
	}

	if len(gotRunEnd) == 0 {
		t.Fatal("did not receive AgentWebSocketRunEnd frame")
	}
	ident := protox.Child(gotRunEnd, 1)
	if protox.StringField(ident, 1) != "run-ws-1" || protox.StringField(ident, 2) != "req-ws-1" {
		t.Fatalf("run_end identity mismatch: %q %q", protox.StringField(ident, 1), protox.StringField(ident, 2))
	}
	wsErr := protox.Child(gotRunEnd, 3)
	if code, ok := protox.VarintField(wsErr, 1); !ok || code != protox.ConnectCodeFailedPrecondition {
		t.Fatalf("connect code = %d ok=%v", code, ok)
	}
	det := protox.Child(wsErr, 4)
	if protox.StringField(det, 1) != protox.ErrorDetailsType {
		t.Fatalf("detail type = %q", protox.StringField(det, 1))
	}
	ed := protox.Child(det, 2)
	if enumVal, ok := protox.VarintField(ed, 1); !ok || enumVal != protox.ErrorCodeCustomMessage {
		t.Fatalf("error enum = %d ok=%v", enumVal, ok)
	}
	custom := protox.Child(ed, 2)
	if title := protox.StringField(custom, 1); !strings.Contains(title, "DemoWS") || !strings.Contains(title, "额度用完了") {
		t.Fatalf("title = %q", title)
	}
	if detail := protox.StringField(custom, 2); !strings.Contains(detail, "Throttling.AllocationQuota") || !strings.Contains(detail, "req-ws-1") {
		t.Fatalf("detail = %q", detail)
	}
	if len(protox.Children(custom, 8)) != 2 {
		t.Fatalf("expected 2 native action buttons, got %d", len(protox.Children(custom, 8)))
	}
}

func TestRunSSELocalModelErrorSendsNativeErrorDetails(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"code":"InvalidApiKey","message":"bad api key","request_id":"req-sse-1"}}`))
	}))
	t.Cleanup(upstream.Close)

	m := config.Model{ID: "m-sse", DisplayName: "DemoSSE", Type: "openai-chat", BaseURL: upstream.URL + "/v1", APIKey: "k", Model: "m"}
	s := New(
		func() config.Proxy { return config.Proxy{} },
		func() []catalog.Entry { return []catalog.Entry{{ID: m.ID, DisplayName: m.DisplayName}} },
		func(id string) (config.Model, bool) {
			if id == m.ID {
				return m, true
			}
			return config.Model{}, false
		},
		nil,
	)
	s.SetSettingsURL(func() string { return "http://127.0.0.1:18080" })

	clientMsg, err := proto.Marshal(&cursorpb.AgentClientMessage{
		Message: &cursorpb.AgentClientMessage_RunRequest{
			RunRequest: &cursorpb.AgentRunRequest{
				ConversationId: proto.String("conv-sse-err"),
				ModelDetails:   &cursorpb.ModelDetails{ModelId: m.ID},
				Action: &cursorpb.ConversationAction{
					Action: &cursorpb.ConversationAction_UserMessageAction{
						UserMessageAction: &cursorpb.UserMessageAction{
							UserMessage:    &cursorpb.UserMessage{Text: "hello"},
							RequestContext: &cursorpb.RequestContext{Env: &cursorpb.RequestContextEnv{}},
						},
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	bidiBody := protox.AppendString(nil, 1, hex.EncodeToString(clientMsg))
	bidiBody = protox.AppendBytes(bidiBody, 2, protox.AppendString(nil, 1, "req-sse-1"))
	rec1 := httptest.NewRecorder()
	s.route(rec1, httptest.NewRequest(http.MethodPost, "https://api2.cursor.sh/aiserver.v1.BidiService/BidiAppend", bytes.NewReader(protox.Frame(0, bidiBody))))
	if rec1.Code != http.StatusOK {
		t.Fatalf("BidiAppend status=%d", rec1.Code)
	}

	rec2 := httptest.NewRecorder()
	runSSEBody := protox.Frame(0, protox.AppendString(nil, 1, "req-sse-1"))
	s.route(rec2, httptest.NewRequest(http.MethodPost, "https://api2.cursor.sh/agent.v1.AgentService/RunSSE", bytes.NewReader(runSSEBody)))
	raw := rec2.Body.Bytes()
	// Find trailing 0x02 end-stream frame.
	var endPayload []byte
	for pos := 0; pos+5 <= len(raw); {
		flags := raw[pos]
		n := int(raw[pos+1])<<24 | int(raw[pos+2])<<16 | int(raw[pos+3])<<8 | int(raw[pos+4])
		if pos+5+n > len(raw) {
			break
		}
		if flags == 0x02 {
			endPayload = raw[pos+5 : pos+5+n]
		}
		pos += 5 + n
	}
	if len(endPayload) == 0 {
		t.Fatalf("missing Connect end-stream frame in %x", raw)
	}
	var env struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Details []struct {
				Type  string `json:"type"`
				Value string `json:"value"`
			} `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(endPayload, &env); err != nil {
		t.Fatalf("unmarshal end frame: %v", err)
	}
	if env.Error.Code != "failed_precondition" || len(env.Error.Details) != 1 || env.Error.Details[0].Type != protox.ErrorDetailsType {
		t.Fatalf("unexpected RunSSE error env: %+v", env)
	}
	ed, err := base64.RawStdEncoding.DecodeString(env.Error.Details[0].Value)
	if err != nil {
		t.Fatal(err)
	}
	custom := protox.Child(ed, 2)
	if title := protox.StringField(custom, 1); !strings.Contains(title, "DemoSSE") || !strings.Contains(title, "密钥被拒绝") {
		t.Fatalf("title = %q", title)
	}
	if got := protox.StringField(protox.Child(custom, 10), 1); got != "config" {
		t.Fatalf("action_required = %q", got)
	}
}
