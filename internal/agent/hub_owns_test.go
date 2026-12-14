package agent

import (
	"testing"
	"time"

	"cursor-inner/internal/cursorpb"
)

func TestHubOwnsOnlyLocalSessions(t *testing.T) {
	h := New(nil, nil)
	h.slots["local"] = &slot{session: &Session{}, born: time.Now()}
	h.slots["official"] = &slot{decided: true, born: time.Now()}
	h.finished["done"] = &finished{session: &Session{}, at: time.Now()}
	for id, want := range map[string]bool{"local": true, "done": true, "official": false, "unknown": false, "": false} {
		if got := h.Owns(id); got != want {
			t.Errorf("Owns(%q)=%v, want %v", id, got, want)
		}
	}
}

func TestHubKnowsConversation(t *testing.T) {
	dir := t.TempDir()
	hist := NewHistory(dir)
	h := New(nil, hist)
	cid := "conv-local"
	h.byConv[cid] = &finished{session: &Session{run: &cursorpb.AgentRunRequest{ConversationId: &cid}}, at: time.Now()}
	if !h.KnowsConversation(cid) {
		t.Fatal("byConv should be known")
	}
	if h.KnowsConversation("unknown") {
		t.Fatal("unknown must be false")
	}
	if h.KnowsConversation("") {
		t.Fatal("empty must be false")
	}
	other := "conv-disk"
	if err := hist.SaveState(other, &cursorpb.ConversationStateStructure{}); err != nil {
		t.Fatal(err)
	}
	if !h.KnowsConversation(other) {
		t.Fatal("history LoadState should be known")
	}
}

func TestLateKvClientMessageOnFinishedLocalRunStaysLocal(t *testing.T) {
	dir := t.TempDir()
	hist := NewHistory(dir)
	h := New(nil, hist)

	fin := &Session{RequestID: "run-done"}
	fin.finished.Store(true)
	h.finished["run-done"] = &finished{session: fin, at: time.Now()}
	h.slots["run-official"] = &slot{decided: true, ready: make(chan struct{}), born: time.Now()}
	if err := hist.SaveRunModel("run-disk", "conv-disk", "m1"); err != nil {
		t.Fatal(err)
	}

	kvAck := &cursorpb.AgentClientMessage{
		Message: &cursorpb.AgentClientMessage_KvClientMessage{
			KvClientMessage: &cursorpb.KvClientMessage{
				Id:      1,
				Message: &cursorpb.KvClientMessage_SetBlobResult{SetBlobResult: &cursorpb.SetBlobResult{}},
			},
		},
	}

	// 1. Finished local run (same request id): claimed locally and does not create a stray slot.
	route, err := h.BidiWithOriginal(bidi(t, "run-done", kvAck), "")
	if err != nil || !route.Local {
		t.Fatalf("finished local run KV ack: route=%+v err=%v", route, err)
	}
	if _, leaked := h.slots["run-done"]; leaked {
		t.Fatal("late KV ack on finished run must not leave a stray slot")
	}

	// 2. Disk-recorded local run (after hot-swap): claimed locally without stray slot.
	route, err = h.BidiWithOriginal(bidi(t, "run-disk", kvAck), "")
	if err != nil || !route.Local {
		t.Fatalf("disk local run KV ack: route=%+v err=%v", route, err)
	}
	if _, leaked := h.slots["run-disk"]; leaked {
		t.Fatal("late KV ack on disk run must not leave a stray slot")
	}

	// 3. Finished local run via X-Original-Request-Id (e.g. reconnect id): claimed locally.
	route, err = h.BidiWithOriginal(bidi(t, "run-reconn", kvAck), "run-done")
	if err != nil || !route.Local {
		t.Fatalf("finished local run via original header: route=%+v err=%v", route, err)
	}

	// 4. Disk-recorded local run via X-Original-Request-Id: claimed locally.
	route, err = h.BidiWithOriginal(bidi(t, "run-reconn-disk", kvAck), "run-disk")
	if err != nil || !route.Local {
		t.Fatalf("disk local run via original header: route=%+v err=%v", route, err)
	}

	// 5. Known official run (even with bogus original header) and unknown run must stay official.
	route, err = h.BidiWithOriginal(bidi(t, "run-official", kvAck), "run-done")
	if err != nil || route.Local {
		t.Fatalf("known official run must not be claimed: route=%+v err=%v", route, err)
	}
	route, err = h.BidiWithOriginal(bidi(t, "run-unknown", kvAck), "")
	if err != nil || route.Local {
		t.Fatalf("unknown run must not be claimed: route=%+v err=%v", route, err)
	}
}
