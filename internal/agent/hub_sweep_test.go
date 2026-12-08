package agent

import (
	"testing"
	"time"
)

func TestHubSweepProtectsActiveAndRecentSlots(t *testing.T) {
	h := New(nil, nil)
	old := time.Now().Add(-7 * time.Hour)

	// 1. 正在运行的旧 slot 必须保留
	runningSess := &Session{}
	runningSess.running.Store(1)
	h.slots["running"] = &slot{session: runningSess, born: old, active: old, ready: make(chan struct{})}

	// 2. 创建超过 6 小时但最近活跃的 slot 必须保留
	h.slots["recent"] = &slot{born: old, active: time.Now().Add(-10 * time.Minute), ready: make(chan struct{})}

	// 3. 空闲超过 6 小时的旧 slot 应当清理
	h.slots["stale"] = &slot{born: old, active: old, ready: make(chan struct{})}

	h.mu.Lock()
	h.sweepLocked()
	h.mu.Unlock()

	if _, ok := h.slots["running"]; !ok {
		t.Fatal("running slot was evicted")
	}
	if _, ok := h.slots["recent"]; !ok {
		t.Fatal("recently active slot was evicted")
	}
	if _, ok := h.slots["stale"]; ok {
		t.Fatal("stale idle slot should be evicted")
	}
}
