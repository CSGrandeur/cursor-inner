package antiaccount

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"
)

// 云端配额与订阅档位端点。独立实现的 HTTP 查询；测试可覆盖端点切片指向 httptest。
// 与反重力客户端保持同一套 Daily → Sandbox 顺序，不回退旧 Prod（cloudcode-pa.googleapis.com 返回配额与 Daily 不一致）。
var (
	loadCodeAssistURLs = []string{
		"https://daily-cloudcode-pa.googleapis.com/v1internal:loadCodeAssist",
		"https://daily-cloudcode-pa.sandbox.googleapis.com/v1internal:loadCodeAssist",
	}
	quotaSummaryURLs = []string{
		"https://daily-cloudcode-pa.googleapis.com/v1internal:retrieveUserQuotaSummary",
		"https://daily-cloudcode-pa.sandbox.googleapis.com/v1internal:retrieveUserQuotaSummary",
	}
	availableModelsURLs = []string{
		"https://daily-cloudcode-pa.googleapis.com/v1internal:fetchAvailableModels",
		"https://daily-cloudcode-pa.sandbox.googleapis.com/v1internal:fetchAvailableModels",
	}
)

const (
	defaultHubUserAgent = "antigravity/hub/2.37.0 (aidev_client; os_type=windows; arch=amd64; cl=1033035865)"
	quotaSubTimeout     = 12 * time.Second
	weeklyThresholdSec  = 12 * 3600
)

type modelFallbackQuota struct {
	percent int
	resetAt int64
	has     bool
}

type summaryBucketRaw struct {
	BucketID          string   `json:"bucketId"`
	DisplayName       string   `json:"displayName"`
	Window            string   `json:"window"`
	RemainingFraction *float64 `json:"remainingFraction"`
	Disabled          bool     `json:"disabled"`
	ResetTime         string   `json:"resetTime"`
}

type summaryGroupRaw struct {
	DisplayName string             `json:"displayName"`
	Buckets     []summaryBucketRaw `json:"buckets"`
}

// familyWindows 保存单个模型家族的 5 小时滚动窗口与 7 天周额度窗口。
type familyWindows struct {
	w5h  *QuotaBucket
	w7d  *QuotaBucket
	wAny *QuotaBucket
}

// fetchQuota 并发查询订阅档位（ULTRA/PRO/FREE）、模型配额分组与 403 状态。
// 三路全因网络错误失败时保留 prev，不把暂态抖动抹成空数据。
func fetchQuota(ctx context.Context, client *http.Client, accessToken string, prev *QuotaInfo) *QuotaInfo {
	q, _ := fetchQuotaDetailed(ctx, client, accessToken, defaultHubUserAgent, prev)
	return q
}

func fetchQuotaDetailed(ctx context.Context, client *http.Client, accessToken, userAgent string, prev *QuotaInfo) (info *QuotaInfo, unauthorized bool) {
	if client == nil || strings.TrimSpace(accessToken) == "" {
		return prev, false
	}
	if strings.TrimSpace(userAgent) == "" {
		userAgent = defaultHubUserAgent
	}
	qctx, cancel := context.WithTimeout(ctx, quotaSubTimeout)
	defer cancel()

	var (
		tierOK     bool
		tierUnauth bool
		tier       string
		modelsOK   bool
		modUnauth  bool
		forbidden  bool
		has3P      bool
		fbGemini   modelFallbackQuota
		fbClaude   modelFallbackQuota
		sumOK      bool
		sumUnauth  bool
		groups     []summaryGroupRaw
	)

	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		tier, tierOK, tierUnauth = queryTier(qctx, client, accessToken, userAgent)
	}()
	go func() {
		defer wg.Done()
		modelsOK, forbidden, modUnauth, has3P, fbGemini, fbClaude = queryAvailableModels(qctx, client, accessToken, userAgent)
	}()
	go func() {
		defer wg.Done()
		groups, sumOK, sumUnauth = queryQuotaSummary(qctx, client, accessToken, userAgent)
	}()
	wg.Wait()

	if !tierOK && !modelsOK && !sumOK && !forbidden {
		return prev, tierUnauth || modUnauth || sumUnauth
	}

	if !tierOK && prev != nil {
		tier = prev.Tier
	}
	now := time.Now().Unix()
	if forbidden {
		return &QuotaInfo{
			Tier:      tier,
			Forbidden: true,
			UpdatedAt: now,
		}, false
	}

	var gemini, claude familyWindows
	if sumOK && len(groups) > 0 {
		gemini, claude = extractSummaryWindows(groups, modelsOK, has3P, now)
	}
	applyFallbackWindow(&gemini, "Gemini", fbGemini, now)
	applyFallbackWindow(&claude, "Claude", fbClaude, now)

	var buckets []QuotaBucket
	buckets = appendFamilyWindows(buckets, gemini)
	buckets = appendFamilyWindows(buckets, claude)
	return &QuotaInfo{
		Tier:      tier,
		Buckets:   buckets,
		UpdatedAt: now,
	}, false
}

func postQuotaJSON(ctx context.Context, client *http.Client, urls []string, accessToken, userAgent string, payload []byte) (status int, body []byte, ok bool) {
	if strings.TrimSpace(userAgent) == "" {
		userAgent = defaultHubUserAgent
	}
	for i, ep := range urls {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, bytes.NewReader(payload))
		if err != nil {
			continue
		}
		req.Header.Set("Authorization", "Bearer "+accessToken)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", userAgent)
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		raw, rerr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_ = resp.Body.Close()
		if rerr != nil {
			continue
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return resp.StatusCode, raw, true
		}
		if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized {
			return resp.StatusCode, raw, false
		}
		if i+1 < len(urls) && (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500) {
			continue
		}
		return resp.StatusCode, raw, false
	}
	return 0, nil, false
}

func queryTier(ctx context.Context, client *http.Client, accessToken, userAgent string) (tier string, ok, unauth bool) {
	status, raw, ok := postQuotaJSON(ctx, client, loadCodeAssistURLs, accessToken, userAgent, []byte(`{"metadata":{"ideType":"ANTIGRAVITY"}}`))
	if status == http.StatusUnauthorized {
		return "", false, true
	}
	if !ok || status == 0 {
		return "", false, false
	}
	type tierObj struct {
		ID             string `json:"id"`
		Name           string `json:"name"`
		IsDefault      bool   `json:"is_default"`
		IsDefaultCamel bool   `json:"isDefault"`
	}
	var doc struct {
		CurrentTier  *tierObj  `json:"currentTier"`
		PaidTier     *tierObj  `json:"paidTier"`
		AllowedTiers []tierObj `json:"allowedTiers"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return "", false, false
	}
	rawTier := ""
	pick := func(t *tierObj) string {
		if t == nil {
			return ""
		}
		if s := strings.TrimSpace(t.ID); s != "" {
			return s
		}
		return strings.TrimSpace(t.Name)
	}
	if s := pick(doc.PaidTier); s != "" {
		rawTier = s
	} else if s := pick(doc.CurrentTier); s != "" {
		rawTier = s
	} else {
		for i := range doc.AllowedTiers {
			at := &doc.AllowedTiers[i]
			if strings.EqualFold(at.ID, "free-tier") || at.IsDefault || at.IsDefaultCamel {
				rawTier = pick(at)
				break
			}
		}
	}
	if rawTier == "" {
		rawTier = "free-tier"
	}
	low := strings.ToLower(rawTier)
	switch {
	case strings.Contains(low, "ultra"):
		return "ULTRA", true, false
	case strings.Contains(low, "pro"):
		return "PRO", true, false
	case strings.Contains(low, "plus"):
		return "PLUS", true, false
	default:
		return "FREE", true, false
	}
}

func queryAvailableModels(ctx context.Context, client *http.Client, accessToken, userAgent string) (ok, forbidden, unauth, has3P bool, fbGemini, fbClaude modelFallbackQuota) {
	status, raw, reqOK := postQuotaJSON(ctx, client, availableModelsURLs, accessToken, userAgent, []byte(`{}`))
	if status == http.StatusUnauthorized {
		return false, false, true, false, fbGemini, fbClaude
	}
	if status == http.StatusForbidden {
		return false, true, false, false, fbGemini, fbClaude
	}
	if !reqOK {
		return false, false, false, false, fbGemini, fbClaude
	}
	var doc struct {
		Models map[string]struct {
			Disabled  bool `json:"disabled"`
			QuotaInfo *struct {
				RemainingFraction *float64 `json:"remainingFraction"`
				ResetTime         string   `json:"resetTime"`
			} `json:"quotaInfo"`
		} `json:"models"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return false, false, false, false, fbGemini, fbClaude
	}
	for name, info := range doc.Models {
		low := strings.ToLower(strings.TrimSpace(name))
		if info.Disabled || strings.Contains(low, "-disabled") || strings.HasSuffix(low, "_disabled") {
			continue
		}
		is3P := strings.HasPrefix(low, "claude") || strings.HasPrefix(low, "gpt")
		if is3P {
			has3P = true
		}
		if info.QuotaInfo == nil {
			continue
		}
		var pct int
		if info.QuotaInfo.RemainingFraction != nil {
			pct = clampPercent(*info.QuotaInfo.RemainingFraction)
		} else if strings.TrimSpace(info.QuotaInfo.ResetTime) != "" {
			// proto3 JSON 省略 0 值：只带 resetTime、省略 remainingFraction 表示已耗尽（0%）。
			pct = 0
		} else {
			continue
		}
		resetAt := parseExpiry(info.QuotaInfo.ResetTime)
		target := &fbGemini
		if is3P {
			target = &fbClaude
		}
		if !target.has || pct < target.percent || (pct == target.percent && target.resetAt == 0 && resetAt > 0) {
			target.has = true
			target.percent = pct
			target.resetAt = resetAt
		}
	}
	return true, false, false, has3P, fbGemini, fbClaude
}

func queryQuotaSummary(ctx context.Context, client *http.Client, accessToken, userAgent string) (groups []summaryGroupRaw, ok, unauth bool) {
	status, raw, ok := postQuotaJSON(ctx, client, quotaSummaryURLs, accessToken, userAgent, []byte(`{}`))
	if status == http.StatusUnauthorized {
		return nil, false, true
	}
	if !ok {
		return nil, false, false
	}
	var doc struct {
		Groups  []summaryGroupRaw  `json:"groups"`
		Buckets []summaryBucketRaw `json:"buckets"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return nil, false, false
	}
	if len(doc.Groups) > 0 {
		return doc.Groups, true, false
	}
	if len(doc.Buckets) > 0 {
		return synthesizeGroups(doc.Buckets), true, false
	}
	return nil, true, false
}

func synthesizeGroups(buckets []summaryBucketRaw) []summaryGroupRaw {
	var gem, third []summaryBucketRaw
	for _, b := range buckets {
		if isThirdPartyText(b.BucketID + " " + b.DisplayName) {
			third = append(third, b)
		} else {
			gem = append(gem, b)
		}
	}
	var out []summaryGroupRaw
	if len(gem) > 0 {
		out = append(out, summaryGroupRaw{DisplayName: "Gemini", Buckets: gem})
	}
	if len(third) > 0 {
		out = append(out, summaryGroupRaw{DisplayName: "Claude", Buckets: third})
	}
	return out
}

func isThirdPartyText(s string) bool {
	low := strings.ToLower(s)
	if strings.Contains(low, "argon") {
		return false
	}
	return strings.Contains(low, "claude") || strings.Contains(low, "gpt") || strings.Contains(low, "3p")
}

func isClaudeGroup(g summaryGroupRaw) bool {
	if isThirdPartyText(g.DisplayName) {
		return true
	}
	for _, b := range g.Buckets {
		if isThirdPartyText(b.BucketID + " " + b.DisplayName) {
			return true
		}
	}
	return false
}

func isDedicatedGeminiGroup(g summaryGroupRaw) bool {
	if strings.Contains(strings.ToLower(g.DisplayName), "argon") {
		return true
	}
	for _, b := range g.Buckets {
		if strings.Contains(strings.ToLower(b.BucketID+" "+b.DisplayName), "argon") {
			return true
		}
	}
	return false
}

// extractSummaryWindows 从 retrieveUserQuotaSummary 提取 Gemini 和 Claude 各自的 5h 与 7d（周）双周期配额。
// 通用 Gemini 组优先于专用代号组（如 Argon），仅在通用组缺少对应窗口时由专用组补位。
func extractSummaryWindows(groups []summaryGroupRaw, modelsOK, has3P bool, now int64) (gemini, claude familyWindows) {
	var dedicatedGemini familyWindows
	for _, g := range groups {
		if len(g.Buckets) == 0 {
			continue
		}
		isClaude := isClaudeGroup(g)
		if isClaude && modelsOK && !has3P {
			continue
		}
		label := "Gemini"
		target := &gemini
		if isClaude {
			label = "Claude"
			target = &claude
		} else if isDedicatedGeminiGroup(g) {
			target = &dedicatedGemini
		}
		for i := range g.Buckets {
			cand, ok := parseSummaryBucket(g.Buckets[i], label, now)
			if !ok {
				continue
			}
			mergeFamilyWindow(target, cand)
		}
	}
	if gemini.w5h == nil && dedicatedGemini.w5h != nil {
		gemini.w5h = dedicatedGemini.w5h
	}
	if gemini.w7d == nil && dedicatedGemini.w7d != nil {
		gemini.w7d = dedicatedGemini.w7d
	}
	if gemini.w5h == nil && gemini.w7d == nil && gemini.wAny == nil && dedicatedGemini.wAny != nil {
		gemini.wAny = dedicatedGemini.wAny
	}
	return gemini, claude
}

func parseSummaryBucket(b summaryBucketRaw, label string, now int64) (QuotaBucket, bool) {
	if b.Disabled {
		return QuotaBucket{}, false
	}
	resetAt := parseExpiry(b.ResetTime)
	var pct int
	switch {
	case b.RemainingFraction != nil:
		pct = clampPercent(*b.RemainingFraction)
	case strings.TrimSpace(b.ResetTime) != "" || (strings.TrimSpace(b.BucketID) != "" && strings.TrimSpace(b.Window) != ""):
		// proto3 JSON 省略值为 0 的 remainingFraction：仍带 resetTime 或 bucketId+window 时按已耗尽 0% 还原。
		pct = 0
	default:
		return QuotaBucket{}, false
	}
	win := classifyBucketWindow(b.Window, b.BucketID, b.DisplayName, resetAt, now)
	return QuotaBucket{
		Label:   label,
		Percent: pct,
		ResetAt: resetAt,
		Window:  win,
	}, true
}

func classifyBucketWindow(window, bucketID, displayName string, resetAt, now int64) string {
	s := strings.ToLower(window + " " + bucketID + " " + displayName)
	switch {
	case strings.Contains(s, "week") || strings.Contains(s, "7d") || strings.Contains(s, "7_day") || strings.Contains(s, "7-day"):
		return "7d"
	case strings.Contains(s, "5h") || strings.Contains(s, "hour") || strings.Contains(s, "rolling"):
		return "5h"
	default:
		return inferWindowFromReset(resetAt, now)
	}
}

func inferWindowFromReset(resetAt, now int64) string {
	if resetAt <= 0 || now <= 0 || resetAt <= now {
		return ""
	}
	if resetAt-now > weeklyThresholdSec {
		return "7d"
	}
	return "5h"
}

func mergeFamilyWindow(fw *familyWindows, cand QuotaBucket) {
	switch cand.Window {
	case "5h":
		fw.w5h = stricterBucket(fw.w5h, cand)
	case "7d":
		fw.w7d = stricterBucket(fw.w7d, cand)
	default:
		fw.wAny = stricterBucket(fw.wAny, cand)
	}
}

func applyFallbackWindow(fw *familyWindows, label string, fb modelFallbackQuota, now int64) {
	if !fb.has {
		return
	}
	// 如果 summary 里 5h 窗口存在但未带重置时刻（例如满额），且模型列表给了 5h 内重置时刻，则顺手补齐。
	if fw.w5h != nil || fw.w7d != nil || fw.wAny != nil {
		if fw.w5h != nil && fw.w5h.ResetAt == 0 && fb.resetAt > now && fb.resetAt-now <= weeklyThresholdSec {
			fw.w5h.ResetAt = fb.resetAt
		}
		return
	}
	cand := QuotaBucket{
		Label:   label,
		Percent: fb.percent,
		ResetAt: fb.resetAt,
		Window:  inferWindowFromReset(fb.resetAt, now),
	}
	mergeFamilyWindow(fw, cand)
}

func appendFamilyWindows(dst []QuotaBucket, fw familyWindows) []QuotaBucket {
	if fw.w5h != nil {
		dst = append(dst, *fw.w5h)
	}
	if fw.w7d != nil {
		dst = append(dst, *fw.w7d)
	}
	if fw.w5h == nil && fw.w7d == nil && fw.wAny != nil {
		dst = append(dst, *fw.wAny)
	}
	return dst
}

func stricterBucket(cur *QuotaBucket, cand QuotaBucket) *QuotaBucket {
	if cur == nil || cand.Percent < cur.Percent {
		c := cand
		return &c
	}
	if cand.Percent == cur.Percent && cur.ResetAt == 0 && cand.ResetAt > 0 {
		c := cand
		return &c
	}
	return cur
}

func clampPercent(fraction float64) int {
	p := int(math.Round(fraction * 100))
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}
