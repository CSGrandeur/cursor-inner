package protox

import (
	"encoding/base64"
	"encoding/json"
	"sort"
	"strings"
)

const (
	ErrorDetailsType = "aiserver.v1.ErrorDetails"

	// ErrorCodeCustomMessage 对应 aiserver.v1.ErrorDetails.Error.CUSTOM_MESSAGE(29)。
	ErrorCodeCustomMessage uint64 = 29

	// Connect 错误码枚举（与 AgentWebSocketConnectError.code / ConnectRPC 一致）。
	ConnectCodeResourceExhausted  uint64 = 8
	ConnectCodeFailedPrecondition uint64 = 9
	ConnectCodeUnavailable        uint64 = 14
)

// ErrorButton 对应 CustomErrorDetails.buttons 中的一项原生操作按钮。
// URL 非空时编码为 UrlAction（field 5）；SwitchModel 非空时编码为 SwitchModelAction（field 3）。
type ErrorButton struct {
	Label       string
	URL         string
	SwitchModel string
}

// ErrorCard 描述要交给 Cursor 原生错误卡片渲染的内容（aiserver.v1.ErrorDetails）。
type ErrorCard struct {
	Title               string
	Detail              string
	IsRetryable         bool
	ShowRequestID       bool
	ShouldShowImmediate bool
	AdditionalInfo      map[string]string
	Buttons             []ErrorButton
	// ActionRequired 非空时写入 analytics_metadata.action_required，
	// 让客户端将其归为 ActionRequiredError（不触发后台静默重试，同时保留界面手动重试按钮）。
	ActionRequired string
}

// EncodeErrorDetails 编码 aiserver.v1.ErrorDetails（error=CUSTOM_MESSAGE + CustomErrorDetails）。
func EncodeErrorDetails(card ErrorCard) []byte {
	var custom []byte
	if card.Title != "" {
		custom = AppendString(custom, 1, card.Title)
	}
	if card.Detail != "" {
		custom = AppendString(custom, 2, card.Detail)
	}
	// proto3 optional bool 需要显式写出 0/1，客户端据此区分 false 与未设置。
	custom = AppendVarint(custom, 4, boolVarint(card.IsRetryable))
	custom = AppendVarint(custom, 5, boolVarint(card.ShowRequestID))
	if card.ShouldShowImmediate {
		custom = AppendVarint(custom, 6, 1)
	}
	if len(card.AdditionalInfo) > 0 {
		keys := make([]string, 0, len(card.AdditionalInfo))
		for k := range card.AdditionalInfo {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			var entry []byte
			entry = AppendString(entry, 1, k)
			entry = AppendString(entry, 2, card.AdditionalInfo[k])
			custom = AppendBytes(custom, 7, entry)
		}
	}
	for _, btn := range card.Buttons {
		if b := encodeErrorButton(btn); len(b) > 0 {
			custom = AppendBytes(custom, 8, b)
		}
	}
	if strings.TrimSpace(card.ActionRequired) != "" {
		meta := AppendString(nil, 1, strings.TrimSpace(card.ActionRequired))
		custom = AppendBytes(custom, 10, meta)
	}
	var ed []byte
	ed = AppendVarint(ed, 1, ErrorCodeCustomMessage)
	ed = AppendBytes(ed, 2, custom)
	return ed
}

func encodeErrorButton(btn ErrorButton) []byte {
	label := strings.TrimSpace(btn.Label)
	if label == "" {
		return nil
	}
	switch {
	case strings.TrimSpace(btn.SwitchModel) != "":
		var out []byte
		out = AppendString(out, 1, label)
		act := AppendString(nil, 1, strings.TrimSpace(btn.SwitchModel))
		out = AppendBytes(out, 3, act)
		return out
	case strings.TrimSpace(btn.URL) != "":
		var out []byte
		out = AppendString(out, 1, label)
		act := AppendString(nil, 1, strings.TrimSpace(btn.URL))
		out = AppendBytes(out, 5, act)
		return out
	default:
		return nil
	}
}

func boolVarint(v bool) uint64 {
	if v {
		return 1
	}
	return 0
}

// EndErrorDetails 编码带 aiserver.v1.ErrorDetails 的 Connect 服务端流结束帧（flags=0x02）。
func EndErrorDetails(connectCode, message string, errorDetails []byte) []byte {
	if strings.TrimSpace(connectCode) == "" {
		connectCode = "failed_precondition"
	}
	errObj := map[string]any{
		"code":    connectCode,
		"message": message,
	}
	if len(errorDetails) > 0 {
		errObj["details"] = []map[string]string{{
			"type":  ErrorDetailsType,
			"value": base64.RawStdEncoding.EncodeToString(errorDetails),
		}}
	}
	payload, _ := json.Marshal(map[string]any{"error": errObj})
	return Frame(0x02, payload)
}
