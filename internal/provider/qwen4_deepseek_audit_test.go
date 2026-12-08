package provider

import (
	"encoding/json"
	"net/http"
	"testing"

	"cursor-inner/internal/config"
)

func TestQwen4MaxNonThinkingOutputCap(t *testing.T) {
	m := config.Model{
		Type:            "openai-chat",
		Model:           "qwen4-max",
		Reasoning:       false,
		MaxOutputTokens: 262144,
	}
	raw, err := openAIBody(m, chatRequest{
		Messages:  []Message{{Role: "user", Content: "hi"}},
		MaxTokens: 262144,
	})
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		MaxTokens       int    `json:"max_tokens"`
		ReasoningEffort string `json:"reasoning_effort"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.ReasoningEffort != "none" || doc.MaxTokens != 131072 {
		t.Fatalf("qwen4-max off chat: got max_tokens=%d effort=%q, want 131072/none", doc.MaxTokens, doc.ReasoningEffort)
	}

	// Responses API 同样收口到 131072
	m.Type = "openai-responses"
	rawResp, err := responsesBody(m, chatRequest{
		Messages:  []Message{{Role: "user", Content: "hi"}},
		MaxTokens: 393216,
	})
	if err != nil {
		t.Fatal(err)
	}
	var rdoc struct {
		MaxOutputTokens int `json:"max_output_tokens"`
		Reasoning       *struct {
			Effort string `json:"effort"`
		} `json:"reasoning"`
	}
	if err := json.Unmarshal(rawResp, &rdoc); err != nil {
		t.Fatal(err)
	}
	if rdoc.MaxOutputTokens != 131072 || rdoc.Reasoning == nil || rdoc.Reasoning.Effort != "none" {
		t.Fatalf("qwen4-max off responses: got max_output_tokens=%d reasoning=%+v", rdoc.MaxOutputTokens, rdoc.Reasoning)
	}

	// 开启思考时保留完整 262144
	m.Type = "openai-chat"
	m.Reasoning = true
	rawOn, err := openAIBody(m, chatRequest{
		Messages:  []Message{{Role: "user", Content: "hi"}},
		MaxTokens: 262144,
	})
	if err != nil {
		t.Fatal(err)
	}
	var docOn struct {
		MaxTokens int `json:"max_tokens"`
	}
	if err := json.Unmarshal(rawOn, &docOn); err != nil {
		t.Fatal(err)
	}
	if docOn.MaxTokens != 262144 {
		t.Fatalf("qwen4-max on: got max_tokens=%d, want 262144", docOn.MaxTokens)
	}
}

func TestQwen3ThinkingBudgetClampedUnderMaxTokens(t *testing.T) {
	m := config.Model{
		Type:      "openai-chat",
		Model:     "qwen3-235b-a22b",
		Reasoning: true,
		Effort:    "high", // 24576
	}
	b := qwenThinkingBudgetCapped(m, 16384)
	if b == nil || *b >= 16384 || *b != 8192 {
		t.Fatalf("got budget=%v, want 8192", b)
	}
}

func TestDeepSeekAnthropicThinkingAndUnsignedReplay(t *testing.T) {
	ds := config.Model{
		Type:      "anthropic",
		Model:     "deepseek-v4-pro",
		Reasoning: true,
		Effort:    "xhigh",
	}
	raw, err := anthropicBody(ds, chatRequest{
		MaxTokens: 8192,
		Messages: []Message{
			{Role: "user", Content: "solve"},
			{Role: "assistant", Reasoning: "step 1", Content: "draft"},
			{Role: "user", Content: "continue"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Thinking *struct {
			Type string `json:"type"`
		} `json:"thinking"`
		OutputConfig map[string]string `json:"output_config"`
		Messages     []struct {
			Role    string `json:"role"`
			Content []struct {
				Type     string `json:"type"`
				Thinking string `json:"thinking"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Thinking == nil || doc.Thinking.Type != "enabled" {
		t.Fatalf("deepseek thinking=%+v, want enabled", doc.Thinking)
	}
	if doc.OutputConfig["effort"] != "max" {
		t.Fatalf("deepseek effort=%q, want max", doc.OutputConfig["effort"])
	}
	foundThinking := false
	for _, msg := range doc.Messages {
		if msg.Role == "assistant" {
			for _, c := range msg.Content {
				if c.Type == "thinking" && c.Thinking == "step 1" {
					foundThinking = true
				}
			}
		}
	}
	if !foundThinking {
		t.Fatal("DeepSeek Anthropic body dropped unsigned thinking block")
	}

	// 关闭思考时发送 disabled 且不发 output_config
	ds.Reasoning = false
	rawOff, err := anthropicBody(ds, chatRequest{MaxTokens: 8192, Messages: []Message{{Role: "user", Content: "hi"}}})
	if err != nil {
		t.Fatal(err)
	}
	var docOff struct {
		Thinking *struct {
			Type string `json:"type"`
		} `json:"thinking"`
		OutputConfig map[string]string `json:"output_config"`
	}
	if err := json.Unmarshal(rawOff, &docOff); err != nil {
		t.Fatal(err)
	}
	if docOff.Thinking == nil || docOff.Thinking.Type != "disabled" || len(docOff.OutputConfig) != 0 {
		t.Fatalf("deepseek off: thinking=%+v output_config=%+v", docOff.Thinking, docOff.OutputConfig)
	}

	// Claude 仍严格要求有 signature 才回放 thinking
	cl := config.Model{Type: "anthropic", Model: "claude-opus-4-6", Reasoning: true}
	rawClaude, err := anthropicBody(cl, chatRequest{
		MaxTokens: 8192,
		Messages: []Message{
			{Role: "user", Content: "hi"},
			{Role: "assistant", Reasoning: "unsigned", Content: "ok"},
			{Role: "user", Content: "next"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(rawClaude) != "" && json.Valid(rawClaude) {
		var cdoc struct {
			Messages []struct {
				Role    string `json:"role"`
				Content []struct {
					Type string `json:"type"`
				} `json:"content"`
			} `json:"messages"`
		}
		_ = json.Unmarshal(rawClaude, &cdoc)
		for _, msg := range cdoc.Messages {
			for _, c := range msg.Content {
				if c.Type == "thinking" {
					t.Fatal("Claude must not replay unsigned thinking block")
				}
			}
		}
	}
}

func TestOverflowCodesAndByteCap(t *testing.T) {
	cases := []string{
		`{"error":{"code":"context_window_exceeded","message":"request was rejected by the upstream gateway"}}`,
		`{"error":{"code":"context_length_exceeded","message":"invalid request body"}}`,
		`{"error":{"code":"max_tokens_exceeded","message":"bad request"}}`,
		`{"error":{"type":"invalid_request_error","message":"decoded body exceeds 50331648 bytes"}}`,
	}
	for _, body := range cases {
		err := statusError(http.StatusBadRequest, []byte(body), nil)
		if !Overflow(err) {
			t.Errorf("expected KindContextOverflow for %s, got %v", body, err)
		}
	}
}

func TestExtraVariantLimits(t *testing.T) {
	if c, o := deepseekVariantLimits("deepseek-reasoner"); c != 128000 || o != 65536 {
		t.Fatalf("deepseek-reasoner: (%d,%d)", c, o)
	}
	if c, o := geminiVariantLimits("gemini-4-pro"); c != 1000000 || o != 65536 {
		t.Fatalf("gemini-4-pro: (%d,%d)", c, o)
	}
	if c, o := minimaxVariantLimits("MiniMax-M4"); c != 1000000 || o != 131072 {
		t.Fatalf("MiniMax-M4: (%d,%d)", c, o)
	}
}
