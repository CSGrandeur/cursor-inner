package agent

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"cursor-inner/internal/config"
	"cursor-inner/internal/cursorpb"
	"cursor-inner/internal/dialer"
	"cursor-inner/internal/provider"
	"cursor-inner/internal/tools"
)

func TestMarkExecAppliedHandlesClippedCompactedRemindedAndSummarizedResults(t *testing.T) {
	root := t.TempDir()
	history := NewHistory(root)
	conv := "conv-applied-transforms"
	run := &cursorpb.AgentRunRequest{ConversationId: &conv}
	s := newSession("req-transforms", config.Model{ID: "mine", ContextWindow: 128000}, run, history)

	largeText := strings.Repeat("line-of-glob-output-0123456789abcdef\n", 1400) // > 48 KB -> clipped by ClipForModel
	compactedRaw := strings.Repeat("header-segment-", 80) + "\n" + strings.Repeat("middle-segment-", 120) + "\n" + strings.Repeat("footer-segment-", 80)
	remindedRaw := "exact read content"
	summarizedRaw := "earlier summarized output"
	danglingRaw := "finished before disconnect but never appended"

	calls := []provider.ToolCall{
		{ID: "call_clipped", Name: "Glob", Arguments: `{"glob_pattern":"**/*.go"}`},
		{ID: "call_compacted", Name: "Read", Arguments: `{"path":"/w/a.go"}`},
		{ID: "call_reminded", Name: "Read", Arguments: `{"path":"/w/b.go"}`},
		{ID: "call_summarized", Name: "Grep", Arguments: `{"pattern":" needle "}`},
		{ID: "call_dangling", Name: "Read", Arguments: `{"path":"/w/c.go"}`},
	}
	rawTexts := []string{largeText, compactedRaw, remindedRaw, summarizedRaw, danglingRaw}
	for idx, c := range calls {
		id := uint32(idx + 1)
		s.beginExecJob(c, id)
		s.execDispatched(&cursorpb.ExecServerMessage{Id: id, ExecId: c.ID + "-1"})
		s.finishExecJob(toolOutcome{call: c, text: rawTexts[idx]})
	}

	// Simulate call_summarized committed earlier and then folded into conversation summary.
	s.noteExecCommitted("call_summarized")
	s.summaries = 1
	s.summaryText = "summary covering call_summarized"

	remindedOut := toolOutcome{call: calls[2], text: appendLoopReminder(remindedRaw, "loop-warning")}
	messages := []provider.Message{
		{Role: "user", Content: "inspect files"},
		{Role: "assistant", ToolCalls: []provider.ToolCall{calls[0], calls[1], calls[2]}},
		toolResult(toolOutcome{call: calls[0], text: largeText}),
		toolResult(toolOutcome{call: calls[1], text: compactedRaw}),
		toolResult(remindedOut),
		{Role: "assistant", Content: "step 1"},
		{Role: "user", Content: "step 2"},
		{Role: "assistant", Content: "step 3"},
		{Role: "user", Content: "step 4"},
		{Role: "assistant", Content: "step 5"},
		{Role: "user", Content: "next step"},
		{Role: "assistant", ToolCalls: []provider.ToolCall{calls[4]}},
	}
	s.noteExecCommitted("call_clipped")
	s.noteExecCommitted("call_compacted")
	s.noteExecCommitted("call_reminded")

	// Compact earlier tool outputs and close dangling call_dangling with interrupted placeholder.
	messages = compactMessages(messages, 1000)
	if !strings.Contains(messages[3].Content, "[earlier tool output compacted]") {
		t.Fatalf("expected compacted marker in messages[3], got len=%d", len(messages[3].Content))
	}
	closed := provider.CloseDangling(messages)

	if err := s.checkpoint(func(*cursorpb.AgentServerMessage) error { return nil }, conv, "sys", closed, s.summaryText, cursorpb.AgentMode_AGENT_MODE_UNSPECIFIED); err != nil {
		t.Fatal(err)
	}

	b := s.book()
	b.mu.Lock()
	for _, id := range []string{"call_clipped", "call_compacted", "call_reminded", "call_summarized"} {
		if !b.jobs[id].Applied {
			b.mu.Unlock()
			t.Fatalf("expected %s to be marked applied despite content transformation", id)
		}
	}
	if b.jobs["call_dangling"].Applied {
		b.mu.Unlock()
		t.Fatal("dangling interrupted placeholder must not mark call_dangling applied")
	}
	b.mu.Unlock()
	if !s.hasPendingExec() {
		t.Fatal("call_dangling is still unapplied; pending marker must remain")
	}

	// Now commit call_dangling's real clipped result and simulate a legacy journal on disk
	// where complete was written without applied, while SaveState + Save succeeded.
	legacyConv := "conv-legacy-heal"
	legacyRun := &cursorpb.AgentRunRequest{ConversationId: &legacyConv}
	legacy := newSession("req-legacy", config.Model{ID: "mine"}, legacyRun, history)
	legacyCall := provider.ToolCall{ID: "legacy_glob", Name: "Glob", Arguments: `{"glob_pattern":"**/*"}`}
	legacy.beginExecJob(legacyCall, 1)
	legacy.execDispatched(&cursorpb.ExecServerMessage{Id: 1, ExecId: "legacy_glob-1"})
	legacy.finishExecJob(toolOutcome{call: legacyCall, text: largeText})
	legacyMsgs := []provider.Message{
		{Role: "user", Content: "find files"},
		{Role: "assistant", ToolCalls: []provider.ToolCall{legacyCall}},
		toolResult(toolOutcome{call: legacyCall, text: largeText}),
		{Role: "assistant", Content: "all done"},
	}
	if err := history.Save(legacyConv, legacyMsgs); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(legacy.pendingExecPath()); err != nil {
		t.Fatalf("expected legacy pending marker before reload: %v", err)
	}

	reloadedHub := New(func(id string) (config.Model, bool) {
		return config.Model{ID: "mine"}, id == "mine"
	}, NewHistory(root))
	if reloadedHub.finished["req-legacy"] != nil {
		t.Fatal("healed legacy completed journal should not be restored as pending owner")
	}
	if _, err := os.Stat(legacy.pendingExecPath()); !os.IsNotExist(err) {
		t.Fatalf("expected healed legacy pending marker to be removed, stat err=%v", err)
	}
}

func TestPausedExecIdleResumeSkipsRewaitUntilLateFramesArrive(t *testing.T) {
	prev := toolWaitLimit
	toolWaitLimit = 120 * time.Millisecond
	t.Cleanup(func() { toolWaitLimit = prev })

	fm := &fakeModel{responses: []string{
		sse(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_read_1","function":{"name":"Read","arguments":"{\"path\":\"/w/slow.txt\"}"}}]}}]}`),
		sse(`{"choices":[{"delta":{"content":"recovered final answer"}}]}`),
	}}
	srv := fm.server(t)
	model := config.Model{ID: "mine", DisplayName: "Mine", Type: "openai-chat", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m"}
	hub := New(func(id string) (config.Model, bool) { return model, id == "mine" }, NewHistory(t.TempDir()))
	conv := "conv-paused-resume"
	env := &cursorpb.RequestContextEnv{WorkspacePaths: []string{"/w"}, OsVersion: "linux"}

	if _, err := hub.Bidi(bidi(t, "run-1", runRequest("mine", conv, "read slow.txt", env))); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	session, err := hub.Wait(ctx, "run-1")
	if err != nil || session == nil {
		t.Fatalf("session=%v err=%v", session, err)
	}

	var readExecID uint32
	runSession := func(reqID string, sess *Session) (string, int) {
		t.Helper()
		out := make(chan *cursorpb.AgentServerMessage, 64)
		done := make(chan error, 1)
		go func() {
			done <- sess.Run(ctx, dialer.Direct(), func(m *cursorpb.AgentServerMessage) error {
				out <- m
				return nil
			})
		}()
		var text strings.Builder
		dispatchedReads := 0
		for {
			select {
			case m := <-out:
				if delta := m.GetInteractionUpdate().GetTextDelta(); delta != nil {
					text.WriteString(delta.GetText())
				}
				exec := m.GetExecServerMessage()
				if exec == nil {
					continue
				}
				if exec.GetRequestContextArgs() != nil {
					_, err := hub.Bidi(bidi(t, reqID, execResult(exec.GetId(), &cursorpb.ExecClientMessage{Message: &cursorpb.ExecClientMessage_RequestContextResult{RequestContextResult: &cursorpb.RequestContextResult{
						Result: &cursorpb.RequestContextResult_Success{Success: &cursorpb.RequestContextSuccess{RequestContext: &cursorpb.RequestContext{Env: env}}},
					}}})))
					if err != nil {
						t.Fatal(err)
					}
				}
				if exec.GetReadArgs() != nil {
					readExecID = exec.GetId()
					dispatchedReads++
				}
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
				for len(out) > 0 {
					m := <-out
					if delta := m.GetInteractionUpdate().GetTextDelta(); delta != nil {
						text.WriteString(delta.GetText())
					}
				}
				return text.String(), dispatchedReads
			case <-ctx.Done():
				t.Fatal("session timed out")
			}
		}
	}

	firstText, dispatched := runSession("run-1", session)
	hub.Done("run-1")
	if dispatched != 1 || !strings.Contains(firstText, "Paused: an editor execution has no confirmed terminal result") {
		t.Fatalf("expected initial pause notice, dispatched=%d text=%q", dispatched, firstText)
	}
	if !session.HasQueuedInput() {
		t.Fatal("paused session must still report queued/pending execution")
	}
	if session.HasResumableInput() {
		t.Fatal("paused session without new frames must not report resumable input for idle background resume")
	}

	// Routine background ResumeAction with zero late frames must NOT re-wait or emit a second pause notice.
	resumeMsg := &cursorpb.AgentClientMessage{Message: &cursorpb.AgentClientMessage_RunRequest{RunRequest: &cursorpb.AgentRunRequest{
		ConversationId: &conv,
		Action:         &cursorpb.ConversationAction{Action: &cursorpb.ConversationAction_ResumeAction{ResumeAction: &cursorpb.ResumeAction{RequestContext: &cursorpb.RequestContext{Env: env}}}},
	}}}
	if _, err := hub.BidiWithOriginal(bidi(t, "resume-idle", resumeMsg), "run-1"); err != nil {
		t.Fatal(err)
	}
	idleSess, err := hub.Wait(ctx, "resume-idle")
	if err != nil || idleSess != session {
		t.Fatalf("idleSess=%v err=%v", idleSess, err)
	}
	if idleSess.HasResumableInput() {
		t.Fatal("idle resume unexpectedly marked session resumable")
	}
	idleText, idleDispatched := runSession("resume-idle", idleSess)
	hub.Done("resume-idle")
	if idleDispatched != 0 || strings.Contains(idleText, "Paused:") {
		t.Fatalf("idle resume duplicated pause notice or redispatched: dispatched=%d text=%q", idleDispatched, idleText)
	}

	// Now deliver the late ReadResult frame; session becomes resumable and finishes without re-dispatching Read.
	lateFrame := execResult(readExecID, &cursorpb.ExecClientMessage{
		Message: &cursorpb.ExecClientMessage_ReadResult{ReadResult: &cursorpb.ReadResult{
			Result: &cursorpb.ReadResult_Success{Success: &cursorpb.ReadSuccess{
				Path:       "/w/slow.txt",
				TotalLines: 1,
				Output:     &cursorpb.ReadSuccess_Content{Content: "late-file-contents"},
			}},
		}},
	})
	if _, err := hub.BidiWithOriginal(bidi(t, "late-io", lateFrame), "run-1"); err != nil {
		t.Fatal(err)
	}
	if !session.HasResumableInput() {
		t.Fatal("session should become resumable once late result frame arrives")
	}

	if _, err := hub.BidiWithOriginal(bidi(t, "resume-recover", resumeMsg), "run-1"); err != nil {
		t.Fatal(err)
	}
	recSess, err := hub.Wait(ctx, "resume-recover")
	if err != nil || recSess != session {
		t.Fatalf("recSess=%v err=%v", recSess, err)
	}
	recText, recDispatched := runSession("resume-recover", recSess)
	hub.Done("resume-recover")
	if recDispatched != 0 || !strings.Contains(recText, "recovered final answer") {
		t.Fatalf("expected recovered final answer without redispatch, dispatched=%d text=%q", recDispatched, recText)
	}
	if session.HasQueuedInput() || session.HasResumableInput() {
		t.Fatal("recovered session should have cleared pending execution state")
	}
	fm.mu.Lock()
	defer fm.mu.Unlock()
	if len(fm.requests) != 2 || !strings.Contains(fm.requests[1], "late-file-contents") {
		t.Fatalf("expected 2 model requests with recovered content, got %d", len(fm.requests))
	}
	// Trailing pause placeholder must be stripped before resuming the model from the recovered tool output.
	if strings.Contains(fm.requests[1], "Paused: an editor execution has no confirmed terminal result") {
		t.Fatalf("stale pause notice remained in resumed model request: %s", fm.requests[1])
	}
}

func TestUserContinuationAndModelSwitchAfterPausedExecUnblocksConversation(t *testing.T) {
	prev := toolWaitLimit
	toolWaitLimit = 120 * time.Millisecond
	t.Cleanup(func() { toolWaitLimit = prev })

	runTurn := func(t *testing.T, ctx context.Context, hub *Hub, reqID string, env *cursorpb.RequestContextEnv) (string, uint32) {
		t.Helper()
		sess, err := hub.Wait(ctx, reqID)
		if err != nil || sess == nil {
			t.Fatalf("wait %s: sess=%v err=%v", reqID, sess, err)
		}
		out := make(chan *cursorpb.AgentServerMessage, 64)
		done := make(chan error, 1)
		go func() {
			done <- sess.Run(ctx, dialer.Direct(), func(m *cursorpb.AgentServerMessage) error {
				out <- m
				return nil
			})
		}()
		var text strings.Builder
		var toolID uint32
		for {
			select {
			case m := <-out:
				if delta := m.GetInteractionUpdate().GetTextDelta(); delta != nil {
					text.WriteString(delta.GetText())
				}
				exec := m.GetExecServerMessage()
				if exec == nil {
					continue
				}
				if exec.GetRequestContextArgs() != nil {
					_, err := hub.Bidi(bidi(t, reqID, execResult(exec.GetId(), &cursorpb.ExecClientMessage{Message: &cursorpb.ExecClientMessage_RequestContextResult{RequestContextResult: &cursorpb.RequestContextResult{
						Result: &cursorpb.RequestContextResult_Success{Success: &cursorpb.RequestContextSuccess{RequestContext: &cursorpb.RequestContext{Env: env}}},
					}}})))
					if err != nil {
						t.Fatal(err)
					}
				} else {
					toolID = exec.GetId()
				}
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
				for len(out) > 0 {
					m := <-out
					if delta := m.GetInteractionUpdate().GetTextDelta(); delta != nil {
						text.WriteString(delta.GetText())
					}
				}
				hub.Done(reqID)
				return text.String(), toolID
			case <-ctx.Done():
				t.Fatal("turn timed out")
			}
		}
	}

	t.Run("same-model-and-switched-model-user-message", func(t *testing.T) {
		for _, nextModelID := range []string{"mine", "alt"} {
			t.Run(nextModelID, func(t *testing.T) {
				fm := &fakeModel{responses: []string{
					sse(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_hang","function":{"name":"Read","arguments":"{\"path\":\"/w/hang.txt\"}"}}]}}]}`),
					sse(`{"choices":[{"delta":{"content":"continued cleanly after user inspection"}}]}`),
				}}
				srv := fm.server(t)
				models := map[string]config.Model{
					"mine": {ID: "mine", DisplayName: "Mine", Type: "openai-chat", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m1"},
					"alt":  {ID: "alt", DisplayName: "Alt", Type: "openai-chat", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m2"},
				}
				root := t.TempDir()
				hub := New(func(id string) (config.Model, bool) { m, ok := models[id]; return m, ok }, NewHistory(root))
				conv := "conv-user-continue-" + nextModelID
				env := &cursorpb.RequestContextEnv{WorkspacePaths: []string{"/w"}, OsVersion: "linux"}
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()

				if _, err := hub.Bidi(bidi(t, "turn-1", runRequest("mine", conv, "first task", env))); err != nil {
					t.Fatal(err)
				}
				firstText, _ := runTurn(t, ctx, hub, "turn-1", env)
				if !strings.Contains(firstText, "Paused: an editor execution has no confirmed terminal result") {
					t.Fatalf("expected turn-1 to pause, got %q", firstText)
				}

				if _, err := hub.Bidi(bidi(t, "turn-2", runRequest(nextModelID, conv, "inspected editor, proceed", env))); err != nil {
					t.Fatal(err)
				}
				secondText, _ := runTurn(t, ctx, hub, "turn-2", env)
				if strings.Contains(secondText, "Paused:") || strings.Contains(secondText, "still unresolved") {
					t.Fatalf("user continuation stayed blocked: %q", secondText)
				}
				if !strings.Contains(secondText, "continued cleanly after user inspection") {
					t.Fatalf("unexpected reply: %q", secondText)
				}
				ids, err := hub.history.pendingExecRequests(conv)
				if err != nil || len(ids) != 0 {
					t.Fatalf("expected pending markers to be cleared, got ids=%v err=%v", ids, err)
				}
			})
		}
	})

	t.Run("user-message-recovers-late-archived-frame", func(t *testing.T) {
		fm := &fakeModel{responses: []string{
			sse(`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_late_read","function":{"name":"Read","arguments":"{\"path\":\"/w/late.txt\"}"}}]}}]}`),
			sse(`{"choices":[{"delta":{"content":"summarized recovered file"}}]}`),
		}}
		srv := fm.server(t)
		model := config.Model{ID: "mine", DisplayName: "Mine", Type: "openai-chat", BaseURL: srv.URL + "/v1", APIKey: "k", Model: "m"}
		hub := New(func(id string) (config.Model, bool) { return model, id == "mine" }, NewHistory(t.TempDir()))
		conv := "conv-user-late-archive"
		env := &cursorpb.RequestContextEnv{WorkspacePaths: []string{"/w"}, OsVersion: "linux"}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if _, err := hub.Bidi(bidi(t, "turn-1", runRequest("mine", conv, "read late.txt", env))); err != nil {
			t.Fatal(err)
		}
		_, toolID := runTurn(t, ctx, hub, "turn-1", env)

		lateFrame := execResult(toolID, &cursorpb.ExecClientMessage{
			Message: &cursorpb.ExecClientMessage_ReadResult{ReadResult: &cursorpb.ReadResult{
				Result: &cursorpb.ReadResult_Success{Success: &cursorpb.ReadSuccess{
					Path:       "/w/late.txt",
					TotalLines: 1,
					Output:     &cursorpb.ReadSuccess_Content{Content: "archived-late-payload"},
				}},
			}},
		})
		if _, err := hub.BidiWithOriginal(bidi(t, "late-delivery", lateFrame), "turn-1"); err != nil {
			t.Fatal(err)
		}

		if _, err := hub.Bidi(bidi(t, "turn-2", runRequest("mine", conv, "now explain what you read", env))); err != nil {
			t.Fatal(err)
		}
		secondText, _ := runTurn(t, ctx, hub, "turn-2", env)
		if !strings.Contains(secondText, "summarized recovered file") {
			t.Fatalf("unexpected reply: %q", secondText)
		}
		fm.mu.Lock()
		defer fm.mu.Unlock()
		if len(fm.requests) != 2 || !strings.Contains(fm.requests[1], "archived-late-payload") || !strings.Contains(fm.requests[1], "now explain what you read") {
			t.Fatalf("expected turn-2 request to include both archived payload and new user prompt, requests=%d", len(fm.requests))
		}
	})

	t.Run("shell-checkpoint-roundtrip-late-recovery-and-legacy-pause-heal", func(t *testing.T) {
		root := t.TempDir()
		history := NewHistory(root)
		conv := "conv-shell-roundtrip"
		run := &cursorpb.AgentRunRequest{ConversationId: &conv}
		s := newSession("shell-run", config.Model{ID: "mine"}, run, history)
		call := provider.ToolCall{ID: "call_shell_1", Name: "Shell", Arguments: `{"command":"printf shell-recovered"}`}
		exec, ui, pending, err := tools.Request(1, call)
		if err != nil {
			t.Fatal(err)
		}
		pending.Wait = 10 * time.Millisecond
		out, err := s.execLoop(context.Background(), func(*cursorpb.AgentServerMessage) error { return nil }, call, exec, ui, pending)
		if err != nil || out.pause == "" {
			t.Fatalf("expected shell timeout pause, out=%+v err=%v", out, err)
		}
		// Persist through real ConversationStateStructure (resultless Shell becomes AssistantMessage steps).
		msgs := provider.CloseDanglingWith([]provider.Message{
			{Role: "user", Content: "run shell"},
			{Role: "assistant", ToolCalls: []provider.ToolCall{call}},
			toolResult(out),
		}, strings.TrimSpace(out.pause))
		if err := history.Save(conv, msgs); err != nil {
			t.Fatal(err)
		}

		// Reload from disk: must recognize paused state and stay non-resumable until late frames arrive.
		reloaded := newSession("shell-run", config.Model{ID: "mine"}, run, NewHistory(root))
		if !reloaded.HasQueuedInput() || reloaded.HasResumableInput() {
			t.Fatalf("reloaded shell queued=%v resumable=%v", reloaded.HasQueuedInput(), reloaded.HasResumableInput())
		}

		for _, st := range []*cursorpb.ShellStream{
			{Event: &cursorpb.ShellStream_Start{Start: &cursorpb.ShellStreamStart{}}},
			{Event: &cursorpb.ShellStream_Stdout{Stdout: &cursorpb.ShellStreamStdout{Data: "shell-recovered"}}},
			{Event: &cursorpb.ShellStream_Exit{Exit: &cursorpb.ShellStreamExit{Code: 0}}},
		} {
			reloaded.deliver(&cursorpb.ExecClientMessage{Id: 1, Message: &cursorpb.ExecClientMessage_ShellStream{ShellStream: st}})
		}
		if !reloaded.HasResumableInput() {
			t.Fatal("late shell stream should make session resumable")
		}
		restoredMsgs := reloaded.history.Load(conv)
		recovered, pause, err := reloaded.resumeExecJobs(context.Background(), func(*cursorpb.AgentServerMessage) error { return nil }, restoredMsgs)
		if err != nil || pause != "" {
			t.Fatalf("shell resume err=%v pause=%q", err, pause)
		}
		last := recovered[len(recovered)-1]
		if last.Role != "tool" || !strings.Contains(last.Content, "shell-recovered") {
			t.Fatalf("expected trailing recovered shell tool message, got %+v", recovered)
		}
		for _, m := range recovered {
			if strings.Contains(m.Content, "Paused: an editor execution") || strings.Contains(m.Content, shellLeftRunning) {
				t.Fatalf("stale shell pause placeholder was not stripped: %+v", m)
			}
		}
	})
}

var _ = tools.ClipForModel
