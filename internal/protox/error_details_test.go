package protox

import (
	"encoding/base64"
	"encoding/json"
	"testing"
)

func TestEncodeErrorDetailsFields(t *testing.T) {
	raw := EncodeErrorDetails(ErrorCard{
		Title:               "自定义模型 DemoModel 额度用完了",
		Detail:              "预计 2027-01-13 00:00 重置。",
		IsRetryable:         true,
		ShowRequestID:       false,
		ShouldShowImmediate: true,
		AdditionalInfo:      map[string]string{"hideKeybindings": "true"},
		Buttons: []ErrorButton{
			{Label: "打开模型配置", URL: "http://127.0.0.1:18080/#models"},
			{Label: "切换至 Auto", SwitchModel: "default"},
		},
		ActionRequired: "quota",
	})

	enumVal, ok := VarintField(raw, 1)
	if !ok || enumVal != ErrorCodeCustomMessage {
		t.Fatalf("error enum = %d ok=%v", enumVal, ok)
	}
	custom := Child(raw, 2)
	if got := StringField(custom, 1); got != "自定义模型 DemoModel 额度用完了" {
		t.Fatalf("title = %q", got)
	}
	if got := StringField(custom, 2); got != "预计 2027-01-13 00:00 重置。" {
		t.Fatalf("detail = %q", got)
	}
	if v, ok := VarintField(custom, 4); !ok || v != 1 {
		t.Fatalf("is_retryable = %d ok=%v", v, ok)
	}
	if v, ok := VarintField(custom, 5); !ok || v != 0 {
		t.Fatalf("show_request_id = %d ok=%v", v, ok)
	}
	if v, ok := VarintField(custom, 6); !ok || v != 1 {
		t.Fatalf("should_show_immediate_error = %d ok=%v", v, ok)
	}
	info := Child(custom, 7)
	if StringField(info, 1) != "hideKeybindings" || StringField(info, 2) != "true" {
		t.Fatalf("additional_info = %q=%q", StringField(info, 1), StringField(info, 2))
	}
	btns := Children(custom, 8)
	if len(btns) != 2 {
		t.Fatalf("buttons len = %d", len(btns))
	}
	if StringField(btns[0], 1) != "打开模型配置" || StringField(Child(btns[0], 5), 1) != "http://127.0.0.1:18080/#models" {
		t.Fatalf("button 0 mismatch: label=%q url=%q", StringField(btns[0], 1), StringField(Child(btns[0], 5), 1))
	}
	if StringField(btns[1], 1) != "切换至 Auto" || StringField(Child(btns[1], 3), 1) != "default" {
		t.Fatalf("button 1 mismatch: label=%q model=%q", StringField(btns[1], 1), StringField(Child(btns[1], 3), 1))
	}
	if got := StringField(Child(custom, 10), 1); got != "quota" {
		t.Fatalf("action_required = %q", got)
	}
}

func TestEncodeAgentRunEndErrorAndEndErrorDetails(t *testing.T) {
	ed := EncodeErrorDetails(ErrorCard{Title: "T", Detail: "D", IsRetryable: false})

	wsFrame := EncodeAgentRunEndError("run-9", "req-9", ConnectCodeFailedPrecondition, "quota exhausted", ed)
	runEnd := Child(wsFrame, 4)
	ident := Child(runEnd, 1)
	if StringField(ident, 1) != "run-9" || StringField(ident, 2) != "req-9" {
		t.Fatalf("identity mismatch: %q %q", StringField(ident, 1), StringField(ident, 2))
	}
	wsErr := Child(runEnd, 3)
	if code, ok := VarintField(wsErr, 1); !ok || code != ConnectCodeFailedPrecondition {
		t.Fatalf("code = %d ok=%v", code, ok)
	}
	if got := StringField(wsErr, 2); got != "quota exhausted" {
		t.Fatalf("raw_message = %q", got)
	}
	det := Child(wsErr, 4)
	if StringField(det, 1) != ErrorDetailsType || len(Child(det, 2)) != len(ed) {
		t.Fatalf("detail mismatch: type=%q len=%d", StringField(det, 1), len(Child(det, 2)))
	}

	sseFrame := EndErrorDetails("failed_precondition", "quota exhausted", ed)
	if len(sseFrame) < 6 || sseFrame[0] != 0x02 {
		t.Fatalf("bad sse frame header: %x", sseFrame[:min(5, len(sseFrame))])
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
	if err := json.Unmarshal(sseFrame[5:], &env); err != nil {
		t.Fatalf("unmarshal sse error: %v", err)
	}
	if env.Error.Code != "failed_precondition" || len(env.Error.Details) != 1 || env.Error.Details[0].Type != ErrorDetailsType {
		t.Fatalf("unexpected env: %+v", env)
	}
	decoded, err := base64.RawStdEncoding.DecodeString(env.Error.Details[0].Value)
	if err != nil || len(decoded) != len(ed) {
		t.Fatalf("base64 decode err=%v len=%d", err, len(decoded))
	}
}
