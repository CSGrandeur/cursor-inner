package provider

import (
	"regexp"
	"strings"
	"time"

	"cursor-inner/internal/config"
)

// Family 是按模型名与接口主机归类的适配档位。
type Family string

const (
	FamilyDeepSeek Family = "deepseek"
	FamilyQwen     Family = "qwen"
	FamilyKimi     Family = "kimi"
	FamilyGLM      Family = "glm"
	FamilyGemini   Family = "gemini"
	FamilyGPT      Family = "gpt"
	FamilyClaude   Family = "claude"
	FamilyMiMo     Family = "mimo"
	FamilyOther    Family = "other"
)

// Profile 描述某一家族在请求与探测上的默认行为。
type Profile struct {
	Family            Family
	ReasoningEcho     bool // OpenAI 兼容请求需回传 reasoning_content
	EmptyReasoning    string
	SupportsTools     bool
	SupportsImages    bool
	SupportsCache     bool
	DefaultContext    int
	DefaultMaxOut     int
	ParallelToolCalls bool // OpenAI 兼容请求里带 parallel_tool_calls=true（有工具时）
	ThinkTagSplit     bool // 流式 content 里的 <think>…</think> 推理标签需剥离到思考通道
}

var profiles = map[Family]Profile{
	FamilyDeepSeek: {Family: FamilyDeepSeek, ReasoningEcho: true, EmptyReasoning: " ", SupportsTools: true, SupportsImages: true, SupportsCache: true, DefaultContext: 128000, DefaultMaxOut: 8192},
	FamilyQwen:     {Family: FamilyQwen, ReasoningEcho: false, SupportsTools: true, SupportsImages: true, SupportsCache: true, DefaultContext: 262144, DefaultMaxOut: 32768, ParallelToolCalls: true, ThinkTagSplit: true},
	FamilyKimi:     {Family: FamilyKimi, ReasoningEcho: true, EmptyReasoning: " ", SupportsTools: true, SupportsImages: true, SupportsCache: true, DefaultContext: 262144, DefaultMaxOut: 8192},
	FamilyGLM:      {Family: FamilyGLM, ReasoningEcho: false, SupportsTools: true, SupportsImages: true, SupportsCache: false, DefaultContext: 128000, DefaultMaxOut: 16384},
	FamilyGemini:   {Family: FamilyGemini, ReasoningEcho: false, SupportsTools: true, SupportsImages: true, SupportsCache: true, DefaultContext: 1000000, DefaultMaxOut: 8192},
	FamilyGPT:      {Family: FamilyGPT, ReasoningEcho: false, SupportsTools: true, SupportsImages: true, SupportsCache: true, DefaultContext: 128000, DefaultMaxOut: 16384},
	FamilyClaude:   {Family: FamilyClaude, ReasoningEcho: false, SupportsTools: true, SupportsImages: true, SupportsCache: true, DefaultContext: 200000, DefaultMaxOut: 8192},
	FamilyMiMo:     {Family: FamilyMiMo, ReasoningEcho: true, EmptyReasoning: " ", SupportsTools: true, SupportsImages: false, SupportsCache: false, DefaultContext: 128000, DefaultMaxOut: 8192},
	FamilyOther:    {Family: FamilyOther, SupportsTools: true, SupportsImages: false, SupportsCache: false, DefaultContext: 128000, DefaultMaxOut: 4096},
}

// DetectFamily 按模型名优先、BaseURL 主机兜底判定家族。
// 百炼等聚合网关可同时托管 Qwen、Kimi、GLM、DeepSeek，必须先认模型名，避免被共享域名一律归为 Qwen。
func DetectFamily(m config.Model) Family {
	blob := strings.ToLower(m.Model + " " + m.DisplayName)
	host := requestHost(m.BaseURL)
	switch {
	case strings.Contains(blob, "deepseek"):
		return FamilyDeepSeek
	case strings.Contains(blob, "qwen") || strings.Contains(blob, "qwq"):
		return FamilyQwen
	case strings.Contains(blob, "kimi") || strings.Contains(blob, "moonshot"):
		return FamilyKimi
	case strings.Contains(blob, "glm") || strings.Contains(blob, "chatglm"):
		return FamilyGLM
	case strings.Contains(blob, "gemini"):
		return FamilyGemini
	case strings.Contains(blob, "claude"):
		return FamilyClaude
	case strings.Contains(blob, "gpt") || strings.Contains(blob, "o1") || strings.Contains(blob, "o3") || strings.Contains(blob, "o4"):
		return FamilyGPT
	case strings.Contains(blob, "mimo"):
		return FamilyMiMo
	case hostMatches(host, "api.deepseek.com"):
		return FamilyDeepSeek
	case hostMatches(host, "dashscope.aliyuncs.com") || hostMatches(host, "dashscope-intl.aliyuncs.com") || hostMatches(host, "qianwenaiapi.com") || hostMatches(host, "qwencloudapi.com"):
		return FamilyQwen
	case hostMatches(host, "api.kimi.com") || hostMatches(host, "moonshot.ai") || hostMatches(host, "moonshot.cn"):
		return FamilyKimi
	case hostMatches(host, "open.bigmodel.cn"):
		return FamilyGLM
	case hostMatches(host, "generativelanguage.googleapis.com"):
		return FamilyGemini
	case hostMatches(host, "api.anthropic.com") || m.Type == "anthropic":
		return FamilyClaude
	case hostMatches(host, "api.openai.com"):
		return FamilyGPT
	case hostMatches(host, "xiaomimimo.com"):
		return FamilyMiMo
	default:
		return FamilyOther
	}
}

// ProfileOf 返回模型所属家族的配置档。
func ProfileOf(m config.Model) Profile {
	p, ok := profiles[DetectFamily(m)]
	if !ok {
		return profiles[FamilyOther]
	}
	return p
}

// qwenTieredFamily 报告这个模型属于分级 effort 家族：qwen4 全系、qwen3.8-max 一带、
// 邀请制的 qwen-latest-series-*。它们直接读 reasoning_effort（low…max 透传，none 关闭），
// 不认 enable_thinking，也不要 thinking_budget（与 reasoning_effort 同时出现会被拒）。
func qwenTieredFamily(model string) bool {
	n := strings.ToLower(strings.TrimSpace(model))
	if i := strings.LastIndex(n, "/"); i >= 0 {
		n = n[i+1:]
	}
	if i := strings.Index(n, ":"); i >= 0 {
		n = n[:i]
	}
	return strings.HasPrefix(n, "qwen4") ||
		strings.HasPrefix(n, "qwen3.8") ||
		strings.HasPrefix(n, "qwen-latest-series-")
}

// qwenEnableThinking 仅对 Qwen3 混合思考系列（排除始终思考的 QwQ 与分级 effort 家族）返回 enable_thinking：
// 用户开了推理为 true，否则 false，避免 Qwen3 在非推理调用里默认思考拖慢、串出 reasoning。
// 其它家族返回 nil，请求里不带该字段。分级 effort 家族关思考走 reasoning_effort=none，
// 见 qwenTieredEffortOff。
func qwenEnableThinking(m config.Model) *bool {
	if DetectFamily(m) != FamilyQwen {
		return nil
	}
	name := strings.ToLower(m.Model)
	if !strings.Contains(name, "qwen3") || strings.Contains(name, "qwq") || qwenTieredFamily(m.Model) {
		return nil
	}
	v := m.Reasoning
	return &v
}

// qwenTieredEffortOff 报告这个 Qwen 模型关思考时要用 reasoning_effort=none，
// 而不是省略字段或发 enable_thinking=false。这些模型默认思考，省略字段等于开着。
// 2026-11-17 在 token-plan 网关的 qwen4-max 上实测：none 返回 200 且 reasoning token 为 0。
func qwenTieredEffortOff(m config.Model) bool {
	return DetectFamily(m) == FamilyQwen && !m.Reasoning && qwenTieredFamily(m.Model)
}

// DeepSeek V4 的思考可能长时间没有新数据，参考实现允许单次流读取空闲 5 分钟。
const deepseekStreamIdle = 300 * time.Second

// qwen4NonThinkingMaxOut 是 qwen4-max 关闭思考时的服务端 max_tokens 硬上限；
// 思考模式允许 262,144（preview 为 393,216），关思考超过 131,072 会报 400 范围错误。
const qwen4NonThinkingMaxOut = 131072

func qwen4MaxModel(model string) bool {
	return strings.HasPrefix(canonicalModelName(model), "qwen4-max")
}

// clampQwenMaxOut 在 qwen4-max 关思考时把 max_tokens / max_output_tokens 收口到 131,072 以内，避免 400。
func clampQwenMaxOut(m config.Model, maxTokens int) int {
	if maxTokens > qwen4NonThinkingMaxOut && qwenTieredEffortOff(m) && qwen4MaxModel(m.Model) {
		return qwen4NonThinkingMaxOut
	}
	return maxTokens
}

// deepseekVariantLimits 按模型名给出 DeepSeek 各代的输入上下文与单次输出上限。
// V4.1（deepseek-flash）和 V4 Pro 是 1,000,000 上下文、256,000 输出；reasoner 为 128K/64K；
// V3 仍是 128K/8K，留空时由家族默认值兜底。
func deepseekVariantLimits(model string) (contextWindow, maxOut int) {
	n := canonicalModelName(model)
	switch {
	case strings.Contains(n, "v4") || strings.Contains(n, "flash"):
		return 1000000, 256000
	case strings.Contains(n, "reasoner"):
		return 128000, 65536
	}
	return 0, 0
}

var reQwen3Dot = regexp.MustCompile(`^qwen3\.\d`)

// qwenVariantLimits 按模型名给出 Qwen 各变体的输入上下文与单次输出上限（参考 qwen-code tokenLimits）。
// 不是 Qwen 时返回 0,0。用户已显式设置的窗口/输出优先，不被覆盖。
func qwenVariantLimits(model string) (contextWindow, maxOut int) {
	n := strings.ToLower(strings.TrimSpace(model))
	if i := strings.LastIndex(n, "/"); i >= 0 {
		n = n[i+1:]
	}
	if i := strings.Index(n, ":"); i >= 0 { // 去掉 Ollama/OpenRouter 标签，如 :32b、:free
		n = n[:i]
	}
	switch {
	case n == "qwen4-max-preview" || strings.HasPrefix(n, "qwen4-max-preview-"):
		// Ali Model Studio / Qwen Cloud text-generation docs (updated 2026-11-11):
		// Token Plan only; context 1,000,000; max output 393,216 (thinking + output).
		// Do not treat a hand-filled 256000 or the generic qwen4 64K as this model's official max.
		return 1000000, 393216
	case strings.HasPrefix(n, "qwen4-max"):
		// qwen4-max: max_tokens caps thinking + answer together (262,144 in thinking mode).
		return 1000000, 262144
	case strings.HasPrefix(n, "qwen4"): // qwen-code: 1M is the forward default for qwen4
		return 1000000, 65536
	case strings.HasPrefix(n, "qwen3-coder-plus"), strings.HasPrefix(n, "qwen3-coder-flash"):
		return 1000000, 65536
	case strings.HasPrefix(n, "qwen3-coder"):
		return 262144, 65536
	case strings.HasPrefix(n, "qwen3-max"):
		return 262144, 32768
	// 邀请制 latest-series 别名（如 qwen-latest-series-invite-202610-m4）名字里没有代号，
	// 会落到最后的 qwen 兜底行算成 256K；整个系列是 1M。分支放在 qwen 兜底之前，
	// 尾部连字符避免误伤只是开头相同的模型。
	case strings.HasPrefix(n, "qwen-latest-series-"):
		return 1000000, 65536
	case reQwen3Dot.MatchString(n): // qwen3.5 等
		return 1000000, 65536
	case n == "qwen-plus-latest", n == "qwen-flash-latest":
		return 1000000, 32768
	case strings.HasPrefix(n, "qwq"):
		return 131072, 32768
	case strings.HasPrefix(n, "qwen"):
		return 262144, 32768
	}
	return 0, 0
}

var reKimiK3 = regexp.MustCompile(`(?:^|[^a-z0-9])(?:kimi-)?k3(?:[.-]|$)`)

// kimiVariantLimits 按模型名给出 Kimi/Moonshot 各变体的输入上下文与单次输出上限
// （对齐 qwen-code tokenLimits：K3 一代 1M/128K，k3-256k 仍 256K，K2.5 输出 32K，其余 Kimi 256K/8K）。
// 不是 Kimi 时返回 0,0。用户已显式设置的窗口/输出优先，不被覆盖。
func kimiVariantLimits(model string) (contextWindow, maxOut int) {
	n := strings.ToLower(strings.TrimSpace(model))
	if i := strings.LastIndex(n, "/"); i >= 0 {
		n = n[i+1:]
	}
	if i := strings.Index(n, ":"); i >= 0 {
		n = n[:i]
	}
	switch {
	case n == "k3-256k" || n == "kimi-k3-256k":
		return 262144, 8192
	case reKimiK3.MatchString(n) || strings.HasPrefix(n, "kimi-k3") || strings.HasPrefix(n, "k3."):
		return 1000000, 131072
	case strings.Contains(n, "kimi-k2.5") || strings.Contains(n, "kimi-k2-5") || strings.HasPrefix(n, "k2.5") || strings.HasPrefix(n, "k2-5"):
		return 262144, 32768
	case strings.HasPrefix(n, "kimi") || strings.HasPrefix(n, "moonshot"):
		return 262144, 8192
	}
	return 0, 0
}

// glmVariantLimits 按模型名给出 GLM 各变体的输入上下文与单次输出上限（参考 qwen-code tokenLimits）。
func glmVariantLimits(model string) (contextWindow, maxOut int) {
	n := strings.ToLower(strings.TrimSpace(model))
	if i := strings.LastIndex(n, "/"); i >= 0 {
		n = n[i+1:]
	}
	if i := strings.Index(n, ":"); i >= 0 {
		n = n[:i]
	}
	switch {
	case strings.HasPrefix(n, "glm-5.2") || strings.HasPrefix(n, "glm-5.3") || strings.HasPrefix(n, "glm-5.4"):
		return 1000000, 131072
	case strings.HasPrefix(n, "glm-5"):
		return 202752, 131072
	case strings.HasPrefix(n, "glm-4.7") || strings.HasPrefix(n, "glm-4.6") || strings.HasPrefix(n, "glm-4.5"):
		return 202752, 16384
	}
	return 0, 0
}

// geminiVariantLimits 按模型名给出 Gemini 3/4 代的默认上下文与输出上限。
func geminiVariantLimits(model string) (contextWindow, maxOut int) {
	n := canonicalModelName(model)
	switch {
	case strings.HasPrefix(n, "gemini-4") || strings.HasPrefix(n, "gemini-3"):
		return 1000000, 65536
	}
	return 0, 0
}

// minimaxVariantLimits 按模型名给出 MiniMax 各代的上下文与输出上限。
func minimaxVariantLimits(model string) (contextWindow, maxOut int) {
	n := canonicalModelName(model)
	switch {
	case strings.HasPrefix(n, "minimax-m4"):
		return 1000000, 131072
	case strings.HasPrefix(n, "minimax-m3"):
		return 1000000, 65536
	case strings.HasPrefix(n, "minimax-m2.5"):
		return 196608, 65536
	case strings.HasPrefix(n, "minimax-"):
		return 200000, 32768
	}
	return 0, 0
}

// qwenThinkingBudget 仅在 Qwen3 混合思考且推理开启、且设了 effort 档时，给 DashScope 的 thinking_budget 一个上限，
// 避免思考 token 失控。effort 未设时返回 nil（不发该字段，由服务端默认）。
func qwenThinkingBudget(m config.Model) *int {
	return qwenThinkingBudgetCapped(m, 0)
}

// qwenThinkingBudgetCapped 同 qwenThinkingBudget，并在设置了 maxTokens 时将预算压到 maxTokens 以下，
// 至少为回答留出余量。
func qwenThinkingBudgetCapped(m config.Model, maxTokens int) *int {
	if qwenEnableThinking(m) == nil || !m.Reasoning {
		return nil
	}
	var b int
	switch strings.ToLower(m.Effort) {
	case "low":
		b = 1024
	case "medium":
		b = 8192
	case "high":
		b = 24576
	default:
		return nil
	}
	if maxTokens > 0 && b >= maxTokens {
		room := min(8192, maxTokens/2)
		if capB := maxTokens - room; capB > 0 {
			b = capB
		}
	}
	return &b
}
