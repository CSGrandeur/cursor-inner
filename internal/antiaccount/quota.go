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
)

type modelFallbackQuota struct {
	percent int
	resetAt int64
	has     bool
}

type summaryBucketRaw struct {
	BucketID          string   `json:"bucketId"`
	Window            string   `json:"window"`
	RemainingFraction *float64 `json:"remainingFraction"`
	ResetTime         string   `json:"resetTime"`
}

type summaryGroupRaw struct {
	DisplayName string             `json:"displayName"`
	Buckets     []summaryBucketRaw `json:"buckets"`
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

	var gemini, claude *QuotaBucket
	if sumOK && len(groups) > 0 {
		gemini, claude = extractSummaryBuckets(groups, modelsOK, has3P)
	}
	if gemini == nil && fbGemini.has {
		gemini = &QuotaBucket{Label: "Gemini", Percent: fbGemini.percent, ResetAt: fbGemini.resetAt}
	}
	if claude == nil && fbClaude.has {
		claude = &QuotaBucket{Label: "Claude", Percent: fbClaude.percent, ResetAt: fbClaude.resetAt}
	}

	var buckets []QuotaBucket
	if gemini != nil {
		buckets = append(buckets, *gemini)
	}
	if claude != nil {
		buckets = append(buckets, *claude)
	}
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
		if info.QuotaInfo == nil || info.QuotaInfo.RemainingFraction == nil {
			continue
		}
		pct := clampPercent(*info.QuotaInfo.RemainingFraction)
		resetAt := parseExpiry(info.QuotaInfo.ResetTime)
		target := &fbGemini
		if is3P {
			target = &fbClaude
		}
		if !target.has || pct < target.percent {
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
		Groups []summaryGroupRaw `json:"groups"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return nil, false, false
	}
	return doc.Groups, true, false
}

func extractSummaryBuckets(groups []summaryGroupRaw, modelsOK, has3P bool) (gemini, claude *QuotaBucket) {
	for _, g := range groups {
		if len(g.Buckets) == 0 {
			continue
		}
		gname := strings.ToLower(g.DisplayName)
		isClaude := !strings.Contains(gname, "argon") &&
			(strings.Contains(gname, "claude") || strings.Contains(gname, "gpt") || strings.Contains(gname, "3p"))
		if isClaude && modelsOK && !has3P {
			continue
		}
		chosen, win := pickGroupBucket(g.Buckets)
		if chosen == nil || chosen.RemainingFraction == nil {
			continue
		}
		label := "Gemini"
		if isClaude {
			label = "Claude"
		}
		cand := QuotaBucket{
			Label:   label,
			Percent: clampPercent(*chosen.RemainingFraction),
			ResetAt: parseExpiry(chosen.ResetTime),
			Window:  win,
		}
		if isClaude {
			claude = stricterBucket(claude, cand)
		} else {
			gemini = stricterBucket(gemini, cand)
		}
	}
	return gemini, claude
}

func pickGroupBucket(buckets []summaryBucketRaw) (chosen *summaryBucketRaw, win string) {
	var b5h, bWeek *summaryBucketRaw
	for i := range buckets {
		b := &buckets[i]
		if b.RemainingFraction == nil {
			continue
		}
		w := strings.ToLower(b.Window)
		bid := strings.ToLower(b.BucketID)
		if b5h == nil && (strings.Contains(w, "5h") || strings.Contains(bid, "5h") || strings.Contains(w, "hour") || strings.Contains(bid, "hour")) {
			b5h = b
		}
		if bWeek == nil && (strings.Contains(w, "week") || strings.Contains(bid, "week") || strings.Contains(w, "7d") || strings.Contains(bid, "7d")) {
			bWeek = b
		}
	}
	switch {
	case b5h != nil && bWeek != nil:
		if *bWeek.RemainingFraction <= 0.001 || *bWeek.RemainingFraction < *b5h.RemainingFraction {
			return bWeek, "7d"
		}
		return b5h, "5h"
	case b5h != nil:
		return b5h, "5h"
	case bWeek != nil:
		return bWeek, "7d"
	default:
		for i := range buckets {
			if buckets[i].RemainingFraction != nil {
				return &buckets[i], ""
			}
		}
		return nil, ""
	}
}

func stricterBucket(cur *QuotaBucket, cand QuotaBucket) *QuotaBucket {
	if cur == nil || cand.Percent < cur.Percent {
		return &cand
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
