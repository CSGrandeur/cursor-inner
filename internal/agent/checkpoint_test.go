package agent

import (
	"strings"
	"testing"

	"cursor-inner/internal/cursorpb"
	"cursor-inner/internal/provider"

	"google.golang.org/protobuf/proto"
)

func TestReadImageSurvivesTheCheckpoint(t *testing.T) {
	png := []byte{1, 2, 3, 4}
	messages := []provider.Message{
		{Role: "user", Content: "look"},
		{Role: "assistant", ToolCalls: []provider.ToolCall{{ID: "c1", Name: "Read", Arguments: "{}"}}},
		{Role: "tool", ToolCallID: "c1", Content: "Read image file: /w/a.png", Images: []provider.Image{{MIME: "image/png", Data: png}}},
	}
	built, err := writeCheckpoint("system", "req", messages, 0, 0, 0, "", 0, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	blobs := map[string][]byte{}
	for _, blob := range built.Blobs {
		blobs[string(blob.ID)] = blob.Data
	}
	toolRaw := blobs[string(built.State.GetRootPromptMessagesJson()[3])]
	if strings.Contains(string(toolRaw), `"image":"`) {
		t.Fatalf("tool image must use experimental_content data field, not sibling image part: %s", toolRaw)
	}
	if !strings.Contains(string(toolRaw), `"experimental_content":[`) || !strings.Contains(string(toolRaw), `"data":"AQIDBA=="`) {
		t.Fatalf("unexpected tool root json: %s", toolRaw)
	}
	got, err := restoreMessages(built.State, blobs)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[2].Content != "Read image file: /w/a.png" || len(got[2].Images) != 1 || string(got[2].Images[0].Data) != string(png) || got[2].Images[0].MIME != "image/png" {
		t.Fatalf("%+v", got)
	}
}

func TestEmptyToolResultAndSignatureReasoningKeepRequiredStrings(t *testing.T) {
	messages := []provider.Message{
		{Role: "user", Content: "check"},
		{Role: "assistant", ReasoningSignature: "sig-only", ToolCalls: []provider.ToolCall{{ID: "c1", Name: "Shell", Arguments: `{"command":"true"}`}}},
		{Role: "tool", ToolCallID: "c1", Content: ""},
	}
	built, err := writeCheckpoint("", "req", messages, 0, 0, 0, "", 0, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	blobs := map[string][]byte{}
	for _, blob := range built.Blobs {
		blobs[string(blob.ID)] = blob.Data
	}
	assistantRaw := string(blobs[string(built.State.GetRootPromptMessagesJson()[1])])
	if !strings.Contains(assistantRaw, `"type":"reasoning","text":""`) {
		t.Fatalf("reasoning part omitted required text string: %s", assistantRaw)
	}
	toolRaw := string(blobs[string(built.State.GetRootPromptMessagesJson()[2])])
	if !strings.Contains(toolRaw, `"result":""`) || !strings.Contains(toolRaw, `"toolName":"Shell"`) {
		t.Fatalf("tool-result part omitted required string fields: %s", toolRaw)
	}
}

func TestLegacyToolImageRootUpgradesAndRepairsForOfficial(t *testing.T) {
	legacy := []byte(`{"role":"tool","id":"call_img1","content":[{"type":"tool-result","toolCallId":"call_img1","toolName":"Read","result":"Read image file: /tmp/page.png"},{"type":"image","image":"AQIDBA==","mimeType":"image/png"}]}`)
	legacyID := blobID(legacy)
	userRaw := []byte(`{"role":"user","id":"m0","content":[{"type":"text","text":"review"}]}`)
	userID := blobID(userRaw)
	asstRaw := []byte(`{"role":"assistant","id":"1","content":[{"type":"tool-call","toolCallId":"call_img1","toolName":"Read","args":{"path":"/tmp/page.png"}}]}`)
	asstID := blobID(asstRaw)

	prev := &cursorpb.ConversationStateStructure{
		RootPromptMessagesJson: [][]byte{userID, asstID, legacyID},
	}
	blobs := map[string][]byte{
		string(userID):   userRaw,
		string(asstID):   asstRaw,
		string(legacyID): legacy,
	}
	restored, err := restoreMessages(prev, blobs)
	if err != nil {
		t.Fatal(err)
	}
	if len(restored) != 3 || len(restored[2].Images) != 1 || string(restored[2].Images[0].Data) != string([]byte{1, 2, 3, 4}) {
		t.Fatalf("legacy image did not restore: %+v", restored)
	}
	nextMsgs := append(restored, provider.Message{Role: "assistant", Content: "done"})
	rebuilt, err := writeCheckpoint("", "req-2", nextMsgs, 0, 0, 0, "", 0, nil, prev, blobs, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(rebuilt.State.GetRootPromptMessagesJson()[2]) == string(legacyID) {
		t.Fatal("prefixRoots reused legacy sibling-image tool blob ID instead of upgrading it")
	}

	hist := NewHistory(t.TempDir())
	if err := hist.PutBlob(legacyID, legacy); err != nil {
		t.Fatal(err)
	}
	if err := hist.PutBlob(asstID, asstRaw); err != nil {
		t.Fatal(err)
	}
	hub := New(nil, hist)
	if _, changed := hub.RepairOfficialRoot(asstID); changed {
		t.Fatal("valid assistant root must not be rewritten")
	}
	newID, changed := hub.RepairOfficialRoot(legacyID)
	if !changed || len(newID) != 32 || string(newID) == string(legacyID) {
		t.Fatalf("expected repaired 32-byte ID, got changed=%v len=%d", changed, len(newID))
	}
	fixed, ok := hub.GetBlob(newID)
	if !ok {
		t.Fatal("repaired blob was not persisted to history")
	}
	if strings.Contains(string(fixed), `"image":"AQIDBA=="`) || !strings.Contains(string(fixed), `"experimental_content":[`) || !strings.Contains(string(fixed), `"data":"AQIDBA=="`) {
		t.Fatalf("repaired json invalid: %s", fixed)
	}
}

func TestCheckpointKeepsHarnessOffTheTranscript(t *testing.T) {
	msg := userTurn(&cursorpb.UserMessage{Text: "你好"}, nil)
	if !strings.Contains(msg.Content, "<timestamp>") || !strings.Contains(msg.Content, "<user_query>\n你好\n</user_query>") {
		t.Fatalf("model prompt lost the wrapper: %s", msg.Content)
	}
	messages := []provider.Message{
		msg,
		{Role: "assistant", Content: "在"},
	}
	built, err := writeCheckpoint("system", "req", messages, 0, 0, 0, "", 0, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	blobs := map[string][]byte{}
	for _, blob := range built.Blobs {
		blobs[string(blob.ID)] = blob.Data
	}
	var wrapper cursorpb.ConversationTurnStructure
	if err := proto.Unmarshal(blobs[string(built.State.GetTurns()[0])], &wrapper); err != nil {
		t.Fatal(err)
	}
	var user cursorpb.UserMessage
	if err := proto.Unmarshal(blobs[string(wrapper.GetAgentConversationTurn().GetUserMessage())], &user); err != nil {
		t.Fatal(err)
	}
	if user.GetText() != "你好" || strings.Contains(user.GetText(), "timestamp") || strings.Contains(user.GetText(), "user_query") {
		t.Fatalf("transcript text %q", user.GetText())
	}
	restored, err := restoreMessages(built.State, blobs)
	if err != nil {
		t.Fatal(err)
	}
	if len(restored) < 1 || !strings.Contains(restored[0].Content, "<user_query>") {
		t.Fatal("model history should keep the wrapper")
	}
	again, err := writeCheckpoint("system", "req", []provider.Message{{Role: "user", Content: msg.Content}, {Role: "assistant", Content: "在"}}, 0, 0, 0, "", 0, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	blobs = map[string][]byte{}
	for _, blob := range again.Blobs {
		blobs[string(blob.ID)] = blob.Data
	}
	if err := proto.Unmarshal(blobs[string(again.State.GetTurns()[0])], &wrapper); err != nil {
		t.Fatal(err)
	}
	if err := proto.Unmarshal(blobs[string(wrapper.GetAgentConversationTurn().GetUserMessage())], &user); err != nil {
		t.Fatal(err)
	}
	if user.GetText() != "你好" {
		t.Fatalf("restored wrapper leaked into the transcript: %q", user.GetText())
	}
}

func TestStringRootContentStaysAMessage(t *testing.T) {
	state := &cursorpb.ConversationStateStructure{RootPromptMessagesJson: [][]byte{[]byte("sys"), []byte("user")}}
	blobs := map[string][]byte{
		"sys":  []byte(`{"role":"system","content":"You are an AI coding assistant"}`),
		"user": []byte(`{"role":"user","content":"ping"}`),
	}
	got, err := restoreMessages(state, blobs)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Role != "user" || got[0].Content != "ping" {
		t.Fatalf("%+v", got)
	}
}

func TestTurnBlobIsACursorTurn(t *testing.T) {
	messages := []provider.Message{
		{Role: "user", Content: "第一句问了什么"},
		{Role: "assistant", Content: "记下了", Reasoning: "think", ReasoningSignature: "sig"},
		{Role: "user", Content: "第二句"},
		{Role: "assistant", Content: "后面的"},
	}
	built, err := writeCheckpoint("system", "req", messages, 0, 200, 10, "", 0, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	blobs := map[string][]byte{}
	for _, blob := range built.Blobs {
		if string(blobID(blob.Data)) != string(blob.ID) || len(blob.ID) != 32 {
			t.Fatalf("id len %d", len(blob.ID))
		}
		blobs[string(blob.ID)] = blob.Data
	}
	if len(built.State.GetTurns()) != 2 {
		t.Fatalf("turns %d", len(built.State.GetTurns()))
	}
	var wrapper cursorpb.ConversationTurnStructure
	if err := proto.Unmarshal(blobs[string(built.State.GetTurns()[0])], &wrapper); err != nil {
		t.Fatal(err)
	}
	userID := wrapper.GetAgentConversationTurn().GetUserMessage()
	var user cursorpb.UserMessage
	if err := proto.Unmarshal(blobs[string(userID)], &user); err != nil {
		t.Fatal(err)
	}
	if user.GetText() != "第一句问了什么" {
		t.Fatalf("%q", user.GetText())
	}
	got, err := restoreMessages(built.State, blobs)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || got[1].ReasoningSignature != "sig" || !strings.Contains(got[0].Content, "第一句") {
		t.Fatalf("%+v", got)
	}
	short := proto.Clone(built.State).(*cursorpb.ConversationStateStructure)
	short.RootPromptMessagesJson = short.RootPromptMessagesJson[:3]
	trimmed, err := restoreMessages(short, blobs)
	if err != nil {
		t.Fatal(err)
	}
	text := ""
	for _, message := range trimmed {
		text += message.Content
	}
	if strings.Contains(text, "第二句") || strings.Contains(text, "后面的") || !strings.Contains(text, "第一句") {
		t.Fatalf("%s", text)
	}
	if _, err := importPrefetched([]*cursorpb.PreFetchedBlob{{Id: []byte("nope"), Value: []byte("data")}}); err == nil {
		t.Fatal("expected hash mismatch")
	}
}

func TestSavedTurnIsNotMissing(t *testing.T) {
	h := NewHistory(t.TempDir())
	if err := h.Save("conv-re", []provider.Message{
		{Role: "user", Content: "keep me"},
		{Role: "assistant", Content: "ok"},
		{Role: "user", Content: "junk later"},
	}); err != nil {
		t.Fatal(err)
	}
	state := h.LoadState("conv-re")
	state.Turns = state.Turns[:1]
	state.RootPromptMessagesJson = nil
	missing := missingBlobs(state, func(id []byte) ([]byte, bool) { return h.GetBlob(id) })
	if len(missing) != 0 {
		t.Fatalf("missing %d", len(missing))
	}
}

func TestShorterTurnsDropTheLaterUser(t *testing.T) {
	messages := []provider.Message{
		{Role: "user", Content: "keep me"},
		{Role: "assistant", Content: "ok"},
		{Role: "user", Content: "junk later"},
	}
	built, err := writeCheckpoint("", "req", messages, 0, 0, 0, "", 0, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	blobs := map[string][]byte{}
	for _, blob := range built.Blobs {
		blobs[string(blob.ID)] = blob.Data
	}
	state := proto.Clone(built.State).(*cursorpb.ConversationStateStructure)
	state.RootPromptMessagesJson = state.RootPromptMessagesJson[:2]
	got, err := restoreMessages(state, blobs)
	if err != nil {
		t.Fatal(err)
	}
	text := ""
	for _, message := range got {
		text += message.Content
	}
	if strings.Contains(text, "junk later") || !strings.Contains(text, "keep me") {
		t.Fatalf("%s", text)
	}
}

func TestReadStepIsNotAShellCommand(t *testing.T) {
	messages := []provider.Message{
		{Role: "user", Content: "read the file"},
		{Role: "assistant", ToolCalls: []provider.ToolCall{{ID: "c1", Name: "Read", Arguments: `{"path":"hello.txt"}`}}},
		{Role: "tool", ToolCallID: "c1", Content: "hello inline"},
	}
	built, err := writeCheckpoint("", "req", messages, 0, 0, 0, "", 0, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	blobs := map[string][]byte{}
	for _, blob := range built.Blobs {
		blobs[string(blob.ID)] = blob.Data
	}
	var wrapper cursorpb.ConversationTurnStructure
	if err := proto.Unmarshal(blobs[string(built.State.GetTurns()[0])], &wrapper); err != nil {
		t.Fatal(err)
	}
	var sawRead bool
	for _, id := range wrapper.GetAgentConversationTurn().GetSteps() {
		var step cursorpb.ConversationStep
		if err := proto.Unmarshal(blobs[string(id)], &step); err != nil {
			t.Fatal(err)
		}
		call := step.GetToolCall()
		if call == nil {
			continue
		}
		if call.GetShellToolCall() != nil {
			t.Fatalf("tool stored as shell: %s", call.GetShellToolCall().GetArgs().GetCommand())
		}
		if call.GetReadToolCall().GetArgs().GetPath() == "hello.txt" {
			sawRead = true
		}
	}
	if !sawRead {
		t.Fatal("missing Read card")
	}
	rootText := string(blobs[string(built.State.GetRootPromptMessagesJson()[1])])
	if !strings.Contains(rootText, `"type":"tool-call"`) || strings.Contains(rootText, "ShellToolCall") {
		t.Fatalf("%s", rootText)
	}
}

func TestOfficialRootRoundTripsTheTool(t *testing.T) {
	raw := []byte(`{"role":"assistant","id":"1","content":[{"type":"tool-call","toolCallId":"c1","toolName":"Read","args":{"path":"hello.txt"}}]}`)
	id := blobID(raw)
	result := []byte(`{"role":"tool","id":"c1","content":[{"type":"tool-result","toolCallId":"c1","toolName":"Read","result":"hello inline"}]}`)
	resultID := blobID(result)
	state := &cursorpb.ConversationStateStructure{RootPromptMessagesJson: [][]byte{id, resultID}}
	blobs := map[string][]byte{string(id): raw, string(resultID): result}
	got, err := restoreMessages(state, blobs)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || len(got[0].ToolCalls) != 1 || got[0].ToolCalls[0].Name != "Read" || got[1].Content != "hello inline" {
		t.Fatalf("%+v", got)
	}
	built, err := writeCheckpoint("", "req", got, 0, 0, 0, "", 0, nil, state, blobs, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(built.State.GetRootPromptMessagesJson()[0]) != string(id) {
		t.Fatal("official root was rewritten")
	}
}

func TestSecondCheckpointKeepsThePrefix(t *testing.T) {
	first := []provider.Message{{Role: "user", Content: "one"}, {Role: "assistant", Content: "two", ReasoningSignature: "sig"}}
	second := append(append([]provider.Message{}, first...), provider.Message{Role: "user", Content: "three"})
	a, err := writeCheckpoint("system", "req", first, 0, 0, 0, "", 0, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	blobs := map[string][]byte{}
	for _, blob := range a.Blobs {
		blobs[string(blob.ID)] = blob.Data
	}
	b, err := writeCheckpoint("system", "req", second, 0, 0, 0, "", 0, nil, a.State, blobs, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.State.GetRootPromptMessagesJson()) != len(a.State.GetRootPromptMessagesJson())+1 {
		t.Fatalf("roots %d", len(b.State.GetRootPromptMessagesJson()))
	}
	for i, id := range a.State.GetRootPromptMessagesJson() {
		if string(b.State.GetRootPromptMessagesJson()[i]) != string(id) {
			t.Fatalf("root %d changed", i)
		}
	}
}

func TestChangedSystemKeepsMessageRoots(t *testing.T) {
	messages := []provider.Message{{Role: "user", Content: "one"}}
	a, err := writeCheckpoint("alpha", "req", messages, 0, 0, 0, "", 0, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	blobs := map[string][]byte{}
	for _, blob := range a.Blobs {
		blobs[string(blob.ID)] = blob.Data
	}
	b, err := writeCheckpoint("beta", "req", messages, 0, 0, 0, "", 0, nil, a.State, blobs, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(b.State.GetRootPromptMessagesJson()[0]) == string(a.State.GetRootPromptMessagesJson()[0]) {
		t.Fatal("system root stayed")
	}
	if string(b.State.GetRootPromptMessagesJson()[1]) != string(a.State.GetRootPromptMessagesJson()[1]) {
		t.Fatal("message root changed")
	}
}

func TestCompletedEditAndShellStepsIncludeResults(t *testing.T) {
	messages := []provider.Message{
		{Role: "user", Content: "edit the file"},
		{Role: "assistant", ToolCalls: []provider.ToolCall{
			{ID: "e1", Name: "StrReplace", Arguments: `{"path":"note.txt","old_string":"a","new_string":"b"}`},
			{ID: "s1", Name: "Shell", Arguments: `{"command":"echo ok"}`},
		}},
		{Role: "tool", ToolCallID: "e1", Content: "line-1\n"},
		{Role: "tool", ToolCallID: "s1", Content: "ok\n"},
	}
	built, err := writeCheckpoint("", "req", messages, 0, 0, 0, "", 0, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	blobs := map[string][]byte{}
	for _, blob := range built.Blobs {
		blobs[string(blob.ID)] = blob.Data
	}
	var wrapper cursorpb.ConversationTurnStructure
	if err := proto.Unmarshal(blobs[string(built.State.GetTurns()[0])], &wrapper); err != nil {
		t.Fatal(err)
	}
	var sawEdit, sawShell bool
	for _, id := range wrapper.GetAgentConversationTurn().GetSteps() {
		var step cursorpb.ConversationStep
		if err := proto.Unmarshal(blobs[string(id)], &step); err != nil {
			t.Fatal(err)
		}
		call := step.GetToolCall()
		if call == nil {
			continue
		}
		if edit := call.GetEditToolCall(); edit != nil {
			sawEdit = true
			if edit.GetResult().GetSuccess() == nil {
				t.Fatalf("edit step missing success result")
			}
			if edit.GetResult().GetSuccess().GetPath() != "note.txt" {
				t.Fatalf("edit path %q", edit.GetResult().GetSuccess().GetPath())
			}
			if edit.GetResult().GetSuccess().GetAfterFullFileContent() != "line-1\n" {
				t.Fatalf("edit after content not taken from the tool result")
			}
		}
		if sh := call.GetShellToolCall(); sh != nil {
			sawShell = true
			if sh.GetResult().GetSuccess() == nil {
				t.Fatalf("shell step missing success result")
			}
			if sh.GetArgs().GetCommand() != "echo ok" {
				t.Fatalf("shell command %q", sh.GetArgs().GetCommand())
			}
			if sh.GetResult().GetSuccess().GetStdout() != "ok\n" {
				t.Fatalf("shell stdout not taken from the tool result")
			}
		}
	}
	if !sawEdit || !sawShell {
		t.Fatalf("missing cards edit=%v shell=%v", sawEdit, sawShell)
	}
}

func TestResultlessLiveCardsAreBackfilled(t *testing.T) {
	editID := "e1"
	shellID := "s1"
	messages := []provider.Message{
		{Role: "user", Content: "edit then shell"},
		{Role: "assistant", ToolCalls: []provider.ToolCall{
			{ID: editID, Name: "Write", Arguments: `{"path":"note.txt","contents":"hello"}`},
			{ID: shellID, Name: "Shell", Arguments: `{"command":"cat note.txt"}`},
		}},
		{Role: "tool", ToolCallID: editID, Content: "hello", Card: &cursorpb.ToolCall{
			ToolCallId: &editID,
			Tool:       &cursorpb.ToolCall_EditToolCall{EditToolCall: &cursorpb.EditToolCall{Args: &cursorpb.EditArgs{Path: "note.txt"}}},
		}},
		{Role: "tool", ToolCallID: shellID, Content: "hello", Card: &cursorpb.ToolCall{
			ToolCallId: &shellID,
			Tool:       &cursorpb.ToolCall_ShellToolCall{ShellToolCall: &cursorpb.ShellToolCall{Args: &cursorpb.ShellArgs{Command: "cat note.txt", ToolCallId: shellID}}},
		}},
	}
	built, err := writeCheckpoint("", "req", messages, 0, 0, 0, "", 0, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if messages[2].Card.GetEditToolCall().GetResult() != nil {
		t.Fatal("backfill must not mutate the live edit card")
	}
	if messages[3].Card.GetShellToolCall().GetResult() != nil {
		t.Fatal("backfill must not mutate the live shell card")
	}
	blobs := map[string][]byte{}
	for _, blob := range built.Blobs {
		blobs[string(blob.ID)] = blob.Data
	}
	var wrapper cursorpb.ConversationTurnStructure
	if err := proto.Unmarshal(blobs[string(built.State.GetTurns()[0])], &wrapper); err != nil {
		t.Fatal(err)
	}
	var sawEdit, sawShell bool
	for _, id := range wrapper.GetAgentConversationTurn().GetSteps() {
		var step cursorpb.ConversationStep
		if err := proto.Unmarshal(blobs[string(id)], &step); err != nil {
			t.Fatal(err)
		}
		call := step.GetToolCall()
		if call == nil {
			continue
		}
		if edit := call.GetEditToolCall(); edit != nil {
			sawEdit = true
			if edit.GetResult().GetSuccess() == nil || edit.GetResult().GetSuccess().GetAfterFullFileContent() != "hello" {
				t.Fatalf("resultless edit card was not backfilled")
			}
		}
		if sh := call.GetShellToolCall(); sh != nil {
			sawShell = true
			if sh.GetResult().GetSuccess() == nil || sh.GetResult().GetSuccess().GetStdout() != "hello" {
				t.Fatalf("resultless shell card was not backfilled")
			}
		}
	}
	if !sawEdit || !sawShell {
		t.Fatalf("missing backfilled cards edit=%v shell=%v", sawEdit, sawShell)
	}
}

func TestExistingToolResultsAreNotRewritten(t *testing.T) {
	id := "e1"
	messages := []provider.Message{
		{Role: "user", Content: "edit"},
		{Role: "assistant", ToolCalls: []provider.ToolCall{{ID: id, Name: "StrReplace", Arguments: `{"path":"note.txt"}`}}},
		{Role: "tool", ToolCallID: id, Content: "ignored-later-text", Card: &cursorpb.ToolCall{
			ToolCallId: &id,
			Tool: &cursorpb.ToolCall_EditToolCall{EditToolCall: &cursorpb.EditToolCall{
				Args:   &cursorpb.EditArgs{Path: "note.txt"},
				Result: &cursorpb.EditResult{Result: &cursorpb.EditResult_Success{Success: &cursorpb.EditSuccess{Path: "note.txt", AfterFullFileContent: "kept-content"}}},
			}},
		}},
	}
	built, err := writeCheckpoint("", "req", messages, 0, 0, 0, "", 0, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	blobs := map[string][]byte{}
	for _, blob := range built.Blobs {
		blobs[string(blob.ID)] = blob.Data
	}
	var wrapper cursorpb.ConversationTurnStructure
	if err := proto.Unmarshal(blobs[string(built.State.GetTurns()[0])], &wrapper); err != nil {
		t.Fatal(err)
	}
	var step cursorpb.ConversationStep
	if err := proto.Unmarshal(blobs[string(wrapper.GetAgentConversationTurn().GetSteps()[0])], &step); err != nil {
		t.Fatal(err)
	}
	got := step.GetToolCall().GetEditToolCall().GetResult().GetSuccess().GetAfterFullFileContent()
	if got != "kept-content" {
		t.Fatalf("rewrote an existing result: %q", got)
	}
}
