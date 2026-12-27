package antiaccount

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func overrideQuotaEndpoints(t *testing.T, loadURLs, sumURLs, modURLs []string) {
	t.Helper()
	oldLoad, oldSum, oldMod := loadCodeAssistURLs, quotaSummaryURLs, availableModelsURLs
	loadCodeAssistURLs, quotaSummaryURLs, availableModelsURLs = loadURLs, sumURLs, modURLs
	t.Cleanup(func() {
		loadCodeAssistURLs, quotaSummaryURLs, availableModelsURLs = oldLoad, oldSum, oldMod
	})
}

func TestFetchQuotaSummaryKeepsBoth5hAndWeeklyAndFiltersGhost3P(t *testing.T) {
	resetSoon := time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
	resetWeek := time.Now().Add(5 * 24 * time.Hour).UTC().Format(time.RFC3339)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok-1" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/load":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"currentTier": map[string]any{"id": "free-tier"},
				"paidTier":    map[string]any{"id": "g1-pro-tier"},
			})
		case "/models":
			// 没有开启 Claude / GPT 模型 -> summary 里虚假的 Claude 分组应被过滤
			_ = json.NewEncoder(w).Encode(map[string]any{
				"models": map[string]any{
					"gemini-3.8-pro":    map[string]any{"disabled": false},
					"claude-old":        map[string]any{"disabled": true},
					"claude-5-disabled": map[string]any{},
				},
			})
		case "/summary":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"groups": []map[string]any{
					{
						"displayName": "Gemini Models",
						"buckets": []map[string]any{
							{"bucketId": "gemini-5h", "window": "5h", "remainingFraction": 0.88, "resetTime": resetSoon},
							{"bucketId": "gemini-weekly", "window": "weekly", "remainingFraction": 0.92, "resetTime": resetWeek},
						},
					},
					{
						"displayName": "Argon Models",
						"buckets": []map[string]any{
							{"bucketId": "argon-weekly", "window": "weekly", "remainingFraction": 0.45, "resetTime": resetWeek},
						},
					},
					{
						"displayName": "Claude and GPT models",
						"buckets": []map[string]any{
							{"bucketId": "3p-5h", "window": "5h", "remainingFraction": 1.0, "resetTime": resetSoon},
							{"bucketId": "3p-weekly", "window": "weekly", "remainingFraction": 0.70, "resetTime": resetWeek},
						},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	overrideQuotaEndpoints(t,
		[]string{srv.URL + "/load"},
		[]string{srv.URL + "/summary"},
		[]string{srv.URL + "/models"},
	)

	q := fetchQuota(context.Background(), srv.Client(), "tok-1", nil)
	if q == nil {
		t.Fatal("expected quota info")
	}
	if q.Tier != "PRO" || q.Forbidden {
		t.Fatalf("unexpected tier/forbidden: %+v", q)
	}
	// 通用 Gemini 应同时保留 5h(88%) 和 7d(92%)，不被专用 Argon 覆盖，且过滤无权限的虚假 3P。
	if len(q.Buckets) != 2 {
		t.Fatalf("want 2 Gemini buckets (5h + 7d), got %+v", q.Buckets)
	}
	if q.Buckets[0].Label != "Gemini" || q.Buckets[0].Window != "5h" || q.Buckets[0].Percent != 88 || q.Buckets[0].ResetAt == 0 {
		t.Fatalf("bucket[0] = %+v", q.Buckets[0])
	}
	if q.Buckets[1].Label != "Gemini" || q.Buckets[1].Window != "7d" || q.Buckets[1].Percent != 92 || q.Buckets[1].ResetAt == 0 {
		t.Fatalf("bucket[1] = %+v", q.Buckets[1])
	}
}

func TestFetchQuotaDualWindowsAndOmittedZeroFraction(t *testing.T) {
	reset5h := time.Now().Add(3 * time.Hour).UTC().Format(time.RFC3339)
	reset7d := time.Now().Add(6 * 24 * time.Hour).UTC().Format(time.RFC3339)

	var sumCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/load":
			_ = json.NewEncoder(w).Encode(map[string]any{"paidTier": map[string]any{"id": "g1-ultra-tier"}})
		case "/models":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"models": map[string]any{
					"claude-sonnet": map[string]any{
						"quotaInfo": map[string]any{"remainingFraction": 0.62, "resetTime": reset5h},
					},
				},
			})
		case "/summary-fail":
			http.Error(w, "busy", http.StatusServiceUnavailable)
		case "/summary":
			sumCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"groups": []map[string]any{
					{
						"displayName": "Gemini",
						"buckets": []map[string]any{
							{"bucketId": "gemini-5h", "window": "5h", "remainingFraction": 0.90, "resetTime": reset5h},
							// proto3 JSON 省略 0 值的 remainingFraction：仅带 resetTime/window 时应还原为 0%。
							{"bucketId": "gemini-weekly", "window": "weekly", "resetTime": reset7d},
						},
					},
					{
						"displayName": "Claude and GPT models",
						"buckets": []map[string]any{
							{"bucketId": "3p-5h", "window": "5h", "remainingFraction": 1.0},
							{"bucketId": "3p-weekly", "window": "weekly", "remainingFraction": 0.29, "resetTime": reset7d},
						},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	overrideQuotaEndpoints(t,
		[]string{srv.URL + "/load"},
		[]string{srv.URL + "/summary-fail", srv.URL + "/summary"},
		[]string{srv.URL + "/models"},
	)

	q := fetchQuota(context.Background(), srv.Client(), "tok-1", nil)
	if q == nil || q.Tier != "ULTRA" || sumCalls.Load() != 1 {
		t.Fatalf("unexpected q=%+v sumCalls=%d", q, sumCalls.Load())
	}
	if len(q.Buckets) != 4 {
		t.Fatalf("want 4 buckets (Gemini 5h/7d + Claude 5h/7d), got %+v", q.Buckets)
	}
	if q.Buckets[0].Label != "Gemini" || q.Buckets[0].Window != "5h" || q.Buckets[0].Percent != 90 {
		t.Fatalf("b0=%+v", q.Buckets[0])
	}
	if q.Buckets[1].Label != "Gemini" || q.Buckets[1].Window != "7d" || q.Buckets[1].Percent != 0 || q.Buckets[1].ResetAt == 0 {
		t.Fatalf("b1 (proto3 omitted zero)=%+v", q.Buckets[1])
	}
	if q.Buckets[2].Label != "Claude" || q.Buckets[2].Window != "5h" || q.Buckets[2].Percent != 100 || q.Buckets[2].ResetAt == 0 {
		t.Fatalf("b2 (claude 5h enriched reset)=%+v", q.Buckets[2])
	}
	if q.Buckets[3].Label != "Claude" || q.Buckets[3].Window != "7d" || q.Buckets[3].Percent != 29 || q.Buckets[3].ResetAt == 0 {
		t.Fatalf("b3=%+v", q.Buckets[3])
	}
}

func TestFetchQuotaFallbackModelsInfersWindowAndHandlesOmittedZero(t *testing.T) {
	reset5h := time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
	reset7d := time.Now().Add(4 * 24 * time.Hour).UTC().Format(time.RFC3339)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/load":
			_ = json.NewEncoder(w).Encode(map[string]any{"paidTier": map[string]any{"id": "g1-ultra-tier"}})
		case "/summary":
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
		case "/models":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"models": map[string]any{
					"gemini-pro":    map[string]any{"quotaInfo": map[string]any{"resetTime": reset5h}},
					"claude-sonnet": map[string]any{"quotaInfo": map[string]any{"remainingFraction": 0.41, "resetTime": reset7d}},
				},
			})
		}
	}))
	defer srv.Close()

	overrideQuotaEndpoints(t,
		[]string{srv.URL + "/load"},
		[]string{srv.URL + "/summary"},
		[]string{srv.URL + "/models"},
	)

	q := fetchQuota(context.Background(), srv.Client(), "tok-1", nil)
	if q == nil || len(q.Buckets) != 2 {
		t.Fatalf("unexpected fallback q=%+v", q)
	}
	if q.Buckets[0].Label != "Gemini" || q.Buckets[0].Percent != 0 || q.Buckets[0].Window != "5h" {
		t.Fatalf("gemini fallback = %+v", q.Buckets[0])
	}
	if q.Buckets[1].Label != "Claude" || q.Buckets[1].Percent != 41 || q.Buckets[1].Window != "7d" {
		t.Fatalf("claude fallback = %+v", q.Buckets[1])
	}
}

func TestFetchQuotaForbiddenAndNetworkPreservePrev(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/load":
			_ = json.NewEncoder(w).Encode(map[string]any{"currentTier": map[string]any{"id": "free-tier"}})
		case "/models":
			http.Error(w, "forbidden", http.StatusForbidden)
		case "/summary":
			http.Error(w, "forbidden", http.StatusForbidden)
		}
	}))
	overrideQuotaEndpoints(t,
		[]string{srv.URL + "/load"},
		[]string{srv.URL + "/summary"},
		[]string{srv.URL + "/models"},
	)

	q := fetchQuota(context.Background(), srv.Client(), "tok-1", nil)
	srv.Close()
	if q == nil || !q.Forbidden || q.Tier != "FREE" {
		t.Fatalf("want Forbidden=true Tier=FREE, got %+v", q)
	}

	// 网络全断时保留 prev 缓存快照。
	prev := &QuotaInfo{Tier: "PRO", Buckets: []QuotaBucket{{Label: "Gemini", Percent: 77}}}
	overrideQuotaEndpoints(t, []string{srv.URL + "/load"}, []string{srv.URL + "/summary"}, []string{srv.URL + "/models"})
	got := fetchQuota(context.Background(), srv.Client(), "tok-1", prev)
	if got != prev {
		t.Fatalf("expected prev pointer preserved on total network failure, got %+v", got)
	}
}
