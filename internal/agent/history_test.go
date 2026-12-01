package agent

import (
	"testing"

	"cursor-inner/internal/provider"
)

func TestHistoryStoresCursorBlobs(t *testing.T) {
	h := NewHistory(t.TempDir())
	messages := []provider.Message{{Role: "user", Content: "one"}, {Role: "assistant", Content: "two"}}
	if err := h.Save("c", messages); err != nil {
		t.Fatal(err)
	}
	got := h.Load("c")
	if len(got) != 2 || got[0].Content != "one" || got[1].Content != "two" {
		t.Fatalf("%+v", got)
	}
	state := h.LoadState("c")
	if state == nil || len(state.GetTurns()) != 1 || len(state.GetTurns()[0]) != 32 {
		t.Fatalf("%v", state)
	}

	// Unrelated conversation blobs must not be loaded into another conversation's StateBlobs/RootBlobs.
	if err := h.Save("other", []provider.Message{{Role: "user", Content: "unrelated"}}); err != nil {
		t.Fatal(err)
	}
	scoped := h.StateBlobs(state)
	all := h.Blobs()
	if len(scoped) == 0 || len(scoped) >= len(all) {
		t.Fatalf("expected StateBlobs to load only referenced blobs: scoped=%d all=%d", len(scoped), len(all))
	}
	roots := h.RootBlobs(state)
	if len(roots) != len(state.GetRootPromptMessagesJson()) {
		t.Fatalf("expected RootBlobs=%d, got %d", len(state.GetRootPromptMessagesJson()), len(roots))
	}
}
