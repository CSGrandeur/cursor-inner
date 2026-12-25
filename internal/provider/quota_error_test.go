package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"cursor-inner/internal/config"
	"cursor-inner/internal/dialer"
)

func TestAllocationQuotaDoesNotRetryAndExplainsClearly(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"code":"Throttling.AllocationQuota","message":"<429> Throttling.AllocationQuota: Your token-plan 1-month quota has been exhausted. The quota will reset at 01-12 16:00:00 UTC.","request_id":"req-quota-1"}}`))
	}))
	t.Cleanup(srv.Close)

	m := config.Model{Type: "openai-chat", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "demo-model"}
	_, err := Chat(context.Background(), m, dialer.Direct(), "", []Message{{Role: "user", Content: "hi"}}, nil, func(string) error { return nil }, nil)
	if err == nil {
		t.Fatal("expected quota error")
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("quota exhausted must not retry, upstream hit %d times", got)
	}
	if Retryable(err) {
		t.Fatalf("Retryable must be false for AllocationQuota: %v", err)
	}
	if !IsQuotaExhausted(err) {
		t.Fatalf("IsQuotaExhausted must be true: %v", err)
	}
	if Retries(err) != 0 {
		t.Fatalf("Retries = %d, want 0", Retries(err))
	}
	got := Explain(err)
	if !strings.Contains(got, "额度已用完") || strings.Contains(got, "429 限流") || strings.Contains(got, "重试") {
		t.Fatalf("Explain = %q", got)
	}
}

func TestParseResetTimeRolloverAndFormats(t *testing.T) {
	shanghai := time.FixedZone("CST", 8*3600)

	t.Run("year-rollover-dec-to-jan", func(t *testing.T) {
		now := time.Date(2026, 12, 25, 12, 0, 0, 0, shanghai)
		got, raw, ok := ParseResetTime("The quota will reset at 01-12 16:00:00 UTC.", now, shanghai)
		if !ok {
			t.Fatal("expected match")
		}
		if raw != "01-12 16:00:00 UTC" {
			t.Fatalf("raw = %q", raw)
		}
		if want := "2027-01-13 00:00"; got.Format("2006-01-02 15:04") != want {
			t.Fatalf("got %s, want %s", got.Format("2006-01-02 15:04"), want)
		}
	})

	t.Run("same-year-jan-to-jan", func(t *testing.T) {
		now := time.Date(2027, 1, 5, 10, 0, 0, 0, shanghai)
		got, _, ok := ParseResetTime("reset at 01-12 16:00:00 UTC", now, shanghai)
		if !ok || got.Format("2006-01-02 15:04") != "2027-01-13 00:00" {
			t.Fatalf("ok=%v got=%v", ok, got)
		}
	})

	t.Run("full-utc-and-rfc3339", func(t *testing.T) {
		now := time.Date(2026, 12, 25, 12, 0, 0, 0, shanghai)
		got1, raw1, ok1 := ParseResetTime("resets at 2027-02-01 00:00:00 UTC", now, shanghai)
		if !ok1 || raw1 != "2027-02-01 00:00:00 UTC" || got1.Format("2006-01-02 15:04") != "2027-02-01 08:00" {
			t.Fatalf("full utc: ok=%v raw=%q got=%v", ok1, raw1, got1)
		}
		got2, raw2, ok2 := ParseResetTime("reset_at=2027-02-01T00:00:00Z", now, shanghai)
		if !ok2 || raw2 != "2027-02-01T00:00:00Z" || got2.Format("2006-01-02 15:04") != "2027-02-01 08:00" {
			t.Fatalf("rfc3339: ok=%v raw=%q got=%v", ok2, raw2, got2)
		}
	})
}
