package agent

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"cursor-inner/internal/cursorpb"
	"cursor-inner/internal/provider"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

// blobID 是 blob 内容的 SHA-256，32 字节。Cursor 和 cursor-byok 都按这个校验。
func blobID(data []byte) []byte {
	sum := sha256.Sum256(data)
	return sum[:]
}

type storedBlob struct {
	ID   []byte
	Data []byte
}

type checkpointBuild struct {
	State *cursorpb.ConversationStateStructure
	Blobs []storedBlob
}

type wireExperimentalPart struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	Data     string `json:"data,omitempty"`
	Image    string `json:"image,omitempty"`
	MIMEType string `json:"mimeType,omitempty"`
}

func (p wireExperimentalPart) MarshalJSON() ([]byte, error) {
	switch p.Type {
	case "text":
		return json.Marshal(struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}{Type: "text", Text: p.Text})
	case "image":
		data := p.Data
		if data == "" {
			data = p.Image
		}
		return json.Marshal(struct {
			Type     string `json:"type"`
			Data     string `json:"data"`
			MIMEType string `json:"mimeType,omitempty"`
		}{Type: "image", Data: data, MIMEType: p.MIMEType})
	default:
		type plain wireExperimentalPart
		return json.Marshal(plain(p))
	}
}

type wirePart struct {
	Type                string                 `json:"type"`
	Text                string                 `json:"text,omitempty"`
	Signature           string                 `json:"signature,omitempty"`
	SignedBy            string                 `json:"signedBy,omitempty"`
	ToolCallID          string                 `json:"toolCallId,omitempty"`
	ToolName            string                 `json:"toolName,omitempty"`
	Args                json.RawMessage        `json:"args,omitempty"`
	Result              string                 `json:"result,omitempty"`
	ExperimentalContent []wireExperimentalPart `json:"experimental_content,omitempty"`
	IsError             bool                   `json:"isError,omitempty"`
	Image               string                 `json:"image,omitempty"`
	Data                string                 `json:"data,omitempty"`
	MIMEType            string                 `json:"mimeType,omitempty"`
}

func (p wirePart) MarshalJSON() ([]byte, error) {
	switch p.Type {
	case "text":
		return json.Marshal(struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}{Type: "text", Text: p.Text})
	case "reasoning":
		return json.Marshal(struct {
			Type      string `json:"type"`
			Text      string `json:"text"`
			Signature string `json:"signature,omitempty"`
			SignedBy  string `json:"signedBy,omitempty"`
		}{Type: "reasoning", Text: p.Text, Signature: p.Signature, SignedBy: p.SignedBy})
	case "tool-call":
		args := p.Args
		if len(args) == 0 {
			args = json.RawMessage("{}")
		}
		return json.Marshal(struct {
			Type       string          `json:"type"`
			ToolCallID string          `json:"toolCallId"`
			ToolName   string          `json:"toolName"`
			Args       json.RawMessage `json:"args"`
			Signature  string          `json:"signature,omitempty"`
			SignedBy   string          `json:"signedBy,omitempty"`
		}{Type: "tool-call", ToolCallID: p.ToolCallID, ToolName: p.ToolName, Args: args, Signature: p.Signature, SignedBy: p.SignedBy})
	case "tool-result":
		return json.Marshal(struct {
			Type                string                 `json:"type"`
			ToolCallID          string                 `json:"toolCallId"`
			ToolName            string                 `json:"toolName"`
			Result              string                 `json:"result"`
			ExperimentalContent []wireExperimentalPart `json:"experimental_content,omitempty"`
			IsError             bool                   `json:"isError,omitempty"`
		}{
			Type:                "tool-result",
			ToolCallID:          p.ToolCallID,
			ToolName:            p.ToolName,
			Result:              p.Result,
			ExperimentalContent: p.ExperimentalContent,
			IsError:             p.IsError,
		})
	case "image":
		return json.Marshal(struct {
			Type     string `json:"type"`
			Image    string `json:"image"`
			MIMEType string `json:"mimeType,omitempty"`
		}{Type: "image", Image: p.Image, MIMEType: p.MIMEType})
	default:
		type plain wirePart
		return json.Marshal(plain(p))
	}
}

type wireDoc struct {
	Role    string     `json:"role"`
	Content []wirePart `json:"content"`
	ID      string     `json:"id"`
}

func writeCheckpoint(system, requestID string, messages []provider.Message, mode cursorpb.AgentMode, window, used int, summary string, summaries uint32, known map[string]struct{}, prev *cursorpb.ConversationStateStructure, prevBlobs map[string][]byte, tools []provider.Tool, mcpNames map[string]struct{}) (checkpointBuild, error) {
	if known == nil {
		known = map[string]struct{}{}
	}
	var blobs []storedBlob
	put := func(data []byte) ([]byte, error) {
		id := blobID(data)
		key := string(id)
		if _, ok := known[key]; !ok {
			blobs = append(blobs, storedBlob{ID: append([]byte(nil), id...), Data: append([]byte(nil), data...)})
			known[key] = struct{}{}
		}
		return id, nil
	}
	roots, err := encodeRoots(system, messages, prev, prevBlobs, put)
	if err != nil {
		return checkpointBuild{}, err
	}
	var turns [][]byte
	prevTurns := decodePrevTurns(prev, prevBlobs)
	matched := 0
	for _, turn := range splitTurns(messages) {
		encoded, err := encodeTurnSteps(turn)
		if err != nil {
			return checkpointBuild{}, err
		}
		if id, ok := reusableTurn(prevTurns, &matched, turn, encoded); ok {
			turns = append(turns, id)
			continue
		}
		id, err := putTurn(put, turn, requestID, encoded)
		if err != nil {
			return checkpointBuild{}, err
		}
		turns = append(turns, id)
	}
	if window <= 0 {
		window = 128000
	}
	if used < 0 {
		used = 0
	}
	state := &cursorpb.ConversationStateStructure{
		RootPromptMessagesJson: roots,
		Turns:                  turns,
		Mode:                   &mode,
		TokenDetails: &cursorpb.ConversationTokenDetails{
			UsedTokens: uint32(min(used, int(^uint32(0)))),
			MaxTokens:  uint32(min(window, int(^uint32(0)))),
			Breakdown: tokenBreakdown(
				uint32(min(used, int(^uint32(0)))),
				uint32(min(window, int(^uint32(0)))),
				prevBreakdown(prev),
				system,
				tools,
				mcpNames,
				messages,
			),
		},
	}
	if summary != "" {
		raw, err := proto.Marshal(&cursorpb.ConversationSummary{Summary: summary})
		if err != nil {
			return checkpointBuild{}, err
		}
		state.Summary = raw
		state.SelfSummaryCount = summaries
	} else if prev != nil && len(prev.GetSummary()) > 0 {
		// 这一轮没有新摘要：沿用上一份检查点里的摘要和计数。新的一轮（或重启后续聊）是新会话，
		// summaryText 为空，不沿用就会把已压缩对话的摘要从 Cursor 的会话状态里抹掉。
		state.Summary = append([]byte(nil), prev.GetSummary()...)
		state.SelfSummaryCount = max(summaries, prev.GetSelfSummaryCount())
	}
	return checkpointBuild{State: state, Blobs: blobs}, nil
}

func encodeRoots(system string, messages []provider.Message, prev *cursorpb.ConversationStateStructure, prevBlobs map[string][]byte, put func([]byte) ([]byte, error)) ([][]byte, error) {
	names := toolNames(messages)
	var roots [][]byte
	matched := prefixRoots(system, messages, prev, prevBlobs)
	if system != "" {
		if matched.systemID != nil {
			roots = append(roots, matched.systemID)
		} else {
			raw, err := json.Marshal(wireDoc{Role: "system", ID: "system", Content: []wirePart{{Type: "text", Text: system}}})
			if err != nil {
				return nil, err
			}
			id, err := put(raw)
			if err != nil {
				return nil, err
			}
			roots = append(roots, id)
		}
	}
	roots = append(roots, matched.ids...)
	for i, message := range messages[matched.count:] {
		raw, err := json.Marshal(wireMessage(message, matched.count+i, names))
		if err != nil {
			return nil, err
		}
		id, err := put(raw)
		if err != nil {
			return nil, err
		}
		roots = append(roots, id)
	}
	return roots, nil
}

type matchedRoots struct {
	systemID []byte
	ids      [][]byte
	count    int
}

func prefixRoots(system string, messages []provider.Message, prev *cursorpb.ConversationStateStructure, blobs map[string][]byte) matchedRoots {
	var out matchedRoots
	if prev == nil {
		return out
	}
	ids := prev.GetRootPromptMessagesJson()
	i := 0
	if len(ids) > 0 {
		msg, kind, err := decodeRoot(blobs[string(ids[0])])
		if err == nil && kind == rootSystem {
			if system != "" && msg.Content == system {
				out.systemID = append([]byte(nil), ids[0]...)
			}
			i = 1
		}
	}
	for n := 0; i+n < len(ids) && n < len(messages); n++ {
		raw := blobs[string(ids[i+n])]
		if needsRootRepair(raw) {
			break
		}
		msg, kind, err := decodeRoot(raw)
		if err != nil || kind != rootMessage || !sameMessage(msg, messages[n]) {
			break
		}
		out.ids = append(out.ids, append([]byte(nil), ids[i+n]...))
		out.count++
	}
	return out
}

func wireMessage(message provider.Message, index int, names map[string]string) wireDoc {
	doc := wireDoc{Role: message.Role, ID: fmt.Sprintf("m%d", index)}
	switch message.Role {
	case "assistant":
		doc.ID = "1"
		if message.Reasoning != "" || message.ReasoningSignature != "" {
			doc.Content = append(doc.Content, wirePart{Type: "reasoning", Text: message.Reasoning, Signature: message.ReasoningSignature, SignedBy: message.ReasoningBy})
		}
		if message.Content != "" {
			doc.Content = append(doc.Content, wirePart{Type: "text", Text: message.Content})
		}
		for _, call := range message.ToolCalls {
			signedBy := ""
			if call.ThoughtSignature != "" && message.Reasoning == "" && message.ReasoningSignature == "" {
				signedBy = message.ReasoningBy
			}
			doc.Content = append(doc.Content, wirePart{
				Type:       "tool-call",
				ToolCallID: call.ID,
				ToolName:   call.Name,
				Args:       rawArgs(call.Arguments),
				Signature:  call.ThoughtSignature,
				SignedBy:   signedBy,
			})
		}
	case "tool":
		name := names[message.ToolCallID]
		if name == "" {
			name = cardToolName(message.Card)
		}
		doc.ID = message.ToolCallID
		var exp []wireExperimentalPart
		if len(message.Images) > 0 {
			if message.Content != "" {
				exp = append(exp, wireExperimentalPart{Type: "text", Text: message.Content})
			}
			for _, image := range message.Images {
				exp = append(exp, wireExperimentalPart{
					Type:     "image",
					Data:     base64.StdEncoding.EncodeToString(image.Data),
					MIMEType: image.MIME,
				})
			}
		}
		doc.Content = []wirePart{{
			Type:                "tool-result",
			ToolCallID:          message.ToolCallID,
			ToolName:            name,
			Result:              message.Content,
			ExperimentalContent: exp,
			IsError:             message.IsError,
		}}
	default:
		if message.Content != "" {
			doc.Content = append(doc.Content, wirePart{Type: "text", Text: message.Content})
		}
		for _, image := range message.Images {
			doc.Content = append(doc.Content, wirePart{Type: "image", Image: base64.StdEncoding.EncodeToString(image.Data), MIMEType: image.MIME})
		}
	}
	if doc.Content == nil {
		doc.Content = []wirePart{}
	}
	return doc
}

func rawArgs(arguments string) json.RawMessage {
	if strings.TrimSpace(arguments) == "" {
		return json.RawMessage("{}")
	}
	var buf bytes.Buffer
	if json.Compact(&buf, []byte(arguments)) == nil {
		return append(json.RawMessage(nil), buf.Bytes()...)
	}
	raw, _ := json.Marshal(arguments)
	return raw
}

func toolNames(messages []provider.Message) map[string]string {
	names := map[string]string{}
	for _, message := range messages {
		for _, call := range message.ToolCalls {
			if call.ID != "" {
				names[call.ID] = call.Name
			}
		}
	}
	return names
}

func putTurn(put func([]byte) ([]byte, error), turn []provider.Message, requestID string, encoded [][]byte) ([]byte, error) {
	user := &cursorpb.UserMessage{Text: visibleUserText(turn[0])}
	if reminder := reminderBodyFromContent(turn[0].Content); reminder != "" {
		user.SubagentSystemReminder = &reminder
	}
	userRaw, err := proto.Marshal(user)
	if err != nil {
		return nil, err
	}
	userID, err := put(userRaw)
	if err != nil {
		return nil, err
	}
	var steps [][]byte
	for _, raw := range encoded {
		id, err := put(raw)
		if err != nil {
			return nil, err
		}
		steps = append(steps, id)
	}
	wrapper := &cursorpb.ConversationTurnStructure{Turn: &cursorpb.ConversationTurnStructure_AgentConversationTurn{AgentConversationTurn: &cursorpb.AgentConversationTurnStructure{
		UserMessage: userID,
		Steps:       steps,
		RequestId:   &requestID,
	}}}
	raw, err := proto.Marshal(wrapper)
	if err != nil {
		return nil, err
	}
	return put(raw)
}

func encodeTurnSteps(turn []provider.Message) ([][]byte, error) {
	names := toolNames(turn)
	calls := map[string]provider.ToolCall{}
	for _, message := range turn {
		for _, call := range message.ToolCalls {
			calls[call.ID] = call
		}
	}
	var out [][]byte
	for _, message := range turn[1:] {
		switch message.Role {
		case "assistant":
			if message.Reasoning != "" {
				raw, err := proto.Marshal(&cursorpb.ConversationStep{Message: &cursorpb.ConversationStep_ThinkingMessage{ThinkingMessage: &cursorpb.ThinkingMessage{Text: message.Reasoning}}})
				if err != nil {
					return nil, err
				}
				out = append(out, raw)
			}
			if message.Content != "" {
				raw, err := proto.Marshal(&cursorpb.ConversationStep{Message: &cursorpb.ConversationStep_AssistantMessage{AssistantMessage: &cursorpb.AssistantMessage{Text: message.Content}}})
				if err != nil {
					return nil, err
				}
				out = append(out, raw)
			}
		case "tool":
			call := calls[message.ToolCallID]
			if call.ID == "" {
				call.ID = message.ToolCallID
				call.Name = names[message.ToolCallID]
			}
			card := message.Card
			if message.IsError && card != nil && ((card.GetShellToolCall() != nil && card.GetShellToolCall().GetResult() == nil) || (card.GetTaskToolCall() != nil && card.GetTaskToolCall().GetResult() == nil)) {
				// A bridge wait timeout has no shell exit/background acknowledgement.
				// Preserve the diagnostic, not a resultless card rendered as Ran.
				raw, err := proto.Marshal(&cursorpb.ConversationStep{Message: &cursorpb.ConversationStep_AssistantMessage{AssistantMessage: &cursorpb.AssistantMessage{Text: message.Content}}})
				if err != nil {
					return nil, err
				}
				out = append(out, raw)
				continue
			}
			if card == nil {
				synthesized, err := synthesizeCard(call, message.Content, message.IsError)
				if err != nil {
					// 合成不出内置卡（MCP、子代理等）不能把结果丢掉：客户端按 steps 渲染，
					// 丢一条就少一段上一轮的内容。MCP 卡带名字和结果，其余退成文本步骤。
					if mcp := mcpCard(call, message.Content, message.IsError); mcp != nil {
						card = mcp
					} else {
						raw, err := proto.Marshal(&cursorpb.ConversationStep{Message: &cursorpb.ConversationStep_AssistantMessage{AssistantMessage: &cursorpb.AssistantMessage{Text: toolFallbackText(call, message.Content)}}})
						if err != nil {
							return nil, err
						}
						out = append(out, raw)
						continue
					}
				} else {
					card = synthesized
				}
			} else {
				// 执行卡可能只写下了 args（Shell 未挂上 result 的结束事件、或历史从 root 还原后只剩骨架）。
				// 官方服务端按 ConversationStep 解析已完成的工具，缺 result 会 INTERNAL。
				// 只补缺失的 result，不改写已有结果，也不删历史或伪造未完成的工具。
				card = proto.Clone(card).(*cursorpb.ToolCall)
			}
			ensureCardResult(card, call, message.Content, message.IsError)
			raw, err := proto.Marshal(&cursorpb.ConversationStep{Message: &cursorpb.ConversationStep_ToolCall{ToolCall: card}})
			if err != nil {
				return nil, err
			}
			out = append(out, raw)
		}
	}
	return out, nil
}

func synthesizeCard(call provider.ToolCall, result string, isErr bool) (*cursorpb.ToolCall, error) {
	if call.Name == "" {
		return nil, fmt.Errorf("checkpoint: tool result %s has no name", call.ID)
	}
	id := call.ID
	card := &cursorpb.ToolCall{ToolCallId: &id}
	switch strings.ToLower(strings.ReplaceAll(call.Name, "_", "")) {
	case "read":
		path := argString(call.Arguments, "path", "file_path", "filePath")
		read := &cursorpb.ReadToolCall{Args: &cursorpb.ReadToolArgs{Path: path}}
		if isErr {
			read.Result = &cursorpb.ReadToolResult{Result: &cursorpb.ReadToolResult_Error{Error: &cursorpb.ReadToolError{ErrorMessage: result}}}
		} else {
			read.Result = &cursorpb.ReadToolResult{Result: &cursorpb.ReadToolResult_Success{Success: &cursorpb.ReadToolSuccess{Path: path, Output: &cursorpb.ReadToolSuccess_Content{Content: result}}}}
		}
		card.Tool = &cursorpb.ToolCall_ReadToolCall{ReadToolCall: read}
	case "grep":
		pattern := argString(call.Arguments, "pattern")
		card.Tool = &cursorpb.ToolCall_GrepToolCall{GrepToolCall: &cursorpb.GrepToolCall{Args: &cursorpb.GrepArgs{Pattern: pattern, ToolCallId: call.ID}}}
	case "glob":
		pattern := argString(call.Arguments, "glob_pattern", "pattern")
		card.Tool = &cursorpb.ToolCall_GlobToolCall{GlobToolCall: &cursorpb.GlobToolCall{Args: &cursorpb.GlobToolArgs{GlobPattern: pattern}}}
	case "delete":
		path := argString(call.Arguments, "path", "file_path", "filePath")
		card.Tool = &cursorpb.ToolCall_DeleteToolCall{DeleteToolCall: &cursorpb.DeleteToolCall{Args: &cursorpb.DeleteArgs{Path: path, ToolCallId: call.ID}}}
	case "strreplace", "write", "editnotebook":
		path := argString(call.Arguments, "path", "file_path", "filePath", "target_notebook")
		card.Tool = &cursorpb.ToolCall_EditToolCall{EditToolCall: &cursorpb.EditToolCall{Args: &cursorpb.EditArgs{Path: path}}}
	case "shell", "bash":
		command := argString(call.Arguments, "command")
		card.Tool = &cursorpb.ToolCall_ShellToolCall{ShellToolCall: &cursorpb.ShellToolCall{Args: &cursorpb.ShellArgs{Command: command, ToolCallId: call.ID}}}
	default:
		return nil, fmt.Errorf("checkpoint: tool %s is not a shell command and has no card", call.Name)
	}
	ensureCardResult(card, call, result, isErr)
	return card, nil
}

// ensureCardResult 给已完成的工具步骤补上官方 ConversationStep 需要的 result oneof。
// 只在 result 缺失时写入，内容来自这条工具结果消息已有的文本和参数，不伪造未执行的工具。
func ensureCardResult(card *cursorpb.ToolCall, call provider.ToolCall, result string, isErr bool) {
	if card == nil {
		return
	}
	if card.ToolCallId == nil && call.ID != "" {
		id := call.ID
		card.ToolCallId = &id
	}
	switch t := card.Tool.(type) {
	case *cursorpb.ToolCall_ReadToolCall:
		if t.ReadToolCall == nil {
			t.ReadToolCall = &cursorpb.ReadToolCall{}
		}
		if t.ReadToolCall.Args == nil {
			t.ReadToolCall.Args = &cursorpb.ReadToolArgs{Path: argString(call.Arguments, "path", "file_path", "filePath")}
		}
		if t.ReadToolCall.GetResult() == nil {
			path := t.ReadToolCall.GetArgs().GetPath()
			if isErr {
				t.ReadToolCall.Result = &cursorpb.ReadToolResult{Result: &cursorpb.ReadToolResult_Error{Error: &cursorpb.ReadToolError{ErrorMessage: result}}}
			} else {
				t.ReadToolCall.Result = &cursorpb.ReadToolResult{Result: &cursorpb.ReadToolResult_Success{Success: &cursorpb.ReadToolSuccess{Path: path, Output: &cursorpb.ReadToolSuccess_Content{Content: result}}}}
			}
		}
	case *cursorpb.ToolCall_EditToolCall:
		if t.EditToolCall == nil {
			t.EditToolCall = &cursorpb.EditToolCall{}
		}
		if t.EditToolCall.Args == nil {
			path := argString(call.Arguments, "path", "file_path", "filePath", "target_notebook")
			t.EditToolCall.Args = &cursorpb.EditArgs{Path: path}
		}
		if t.EditToolCall.GetResult() == nil {
			path := t.EditToolCall.GetArgs().GetPath()
			if isErr {
				t.EditToolCall.Result = &cursorpb.EditResult{Result: &cursorpb.EditResult_Error{Error: &cursorpb.EditError{Path: path, Error: result}}}
			} else {
				t.EditToolCall.Result = &cursorpb.EditResult{Result: &cursorpb.EditResult_Success{Success: &cursorpb.EditSuccess{
					Path:                 path,
					AfterFullFileContent: result,
					Message:              strPtr(resultSummary(result)),
				}}}
			}
		}
	case *cursorpb.ToolCall_ShellToolCall:
		if t.ShellToolCall == nil {
			t.ShellToolCall = &cursorpb.ShellToolCall{}
		}
		if t.ShellToolCall.Args == nil {
			t.ShellToolCall.Args = &cursorpb.ShellArgs{Command: argString(call.Arguments, "command"), ToolCallId: call.ID}
		}
		if t.ShellToolCall.GetResult() == nil || t.ShellToolCall.GetResult().GetResult() == nil {
			command := t.ShellToolCall.GetArgs().GetCommand()
			cwd := t.ShellToolCall.GetArgs().GetWorkingDirectory()
			if isErr {
				t.ShellToolCall.Result = &cursorpb.ShellResult{Result: &cursorpb.ShellResult_Failure{Failure: &cursorpb.ShellFailure{
					Command:          command,
					WorkingDirectory: cwd,
					Stdout:           result,
				}}}
			} else {
				t.ShellToolCall.Result = &cursorpb.ShellResult{Result: &cursorpb.ShellResult_Success{Success: &cursorpb.ShellSuccess{
					Command:          command,
					WorkingDirectory: cwd,
					Stdout:           result,
				}}}
			}
		}
	case *cursorpb.ToolCall_GrepToolCall:
		if t.GrepToolCall == nil {
			t.GrepToolCall = &cursorpb.GrepToolCall{}
		}
		if t.GrepToolCall.Args == nil {
			t.GrepToolCall.Args = &cursorpb.GrepArgs{Pattern: argString(call.Arguments, "pattern"), ToolCallId: call.ID}
		}
		if t.GrepToolCall.GetResult() == nil || t.GrepToolCall.GetResult().GetResult() == nil {
			if isErr {
				t.GrepToolCall.Result = &cursorpb.GrepResult{Result: &cursorpb.GrepResult_Error{Error: &cursorpb.GrepError{Error: result}}}
			} else {
				t.GrepToolCall.Result = &cursorpb.GrepResult{Result: &cursorpb.GrepResult_Success{Success: &cursorpb.GrepSuccess{
					Pattern:    t.GrepToolCall.GetArgs().GetPattern(),
					Path:       t.GrepToolCall.GetArgs().GetPath(),
					OutputMode: t.GrepToolCall.GetArgs().GetOutputMode(),
				}}}
			}
		}
	case *cursorpb.ToolCall_GlobToolCall:
		if t.GlobToolCall == nil {
			t.GlobToolCall = &cursorpb.GlobToolCall{}
		}
		if t.GlobToolCall.Args == nil {
			t.GlobToolCall.Args = &cursorpb.GlobToolArgs{GlobPattern: argString(call.Arguments, "glob_pattern", "pattern")}
		}
		if t.GlobToolCall.GetResult() == nil || t.GlobToolCall.GetResult().GetResult() == nil {
			if isErr {
				t.GlobToolCall.Result = &cursorpb.GlobToolResult{Result: &cursorpb.GlobToolResult_Error{Error: &cursorpb.GlobToolError{Error: result}}}
			} else {
				files := splitNonEmptyLines(result)
				t.GlobToolCall.Result = &cursorpb.GlobToolResult{Result: &cursorpb.GlobToolResult_Success{Success: &cursorpb.GlobToolSuccess{
					Pattern:    t.GlobToolCall.GetArgs().GetGlobPattern(),
					Path:       t.GlobToolCall.GetArgs().GetTargetDirectory(),
					Files:      files,
					TotalFiles: int32(len(files)),
				}}}
			}
		}
	case *cursorpb.ToolCall_DeleteToolCall:
		if t.DeleteToolCall == nil {
			t.DeleteToolCall = &cursorpb.DeleteToolCall{}
		}
		if t.DeleteToolCall.Args == nil {
			path := argString(call.Arguments, "path", "file_path", "filePath")
			t.DeleteToolCall.Args = &cursorpb.DeleteArgs{Path: path, ToolCallId: call.ID}
		}
		if t.DeleteToolCall.GetResult() == nil || t.DeleteToolCall.GetResult().GetResult() == nil {
			path := t.DeleteToolCall.GetArgs().GetPath()
			if isErr {
				t.DeleteToolCall.Result = &cursorpb.DeleteResult{Result: &cursorpb.DeleteResult_Error{Error: &cursorpb.DeleteError{Path: path, Error: result}}}
			} else {
				t.DeleteToolCall.Result = &cursorpb.DeleteResult{Result: &cursorpb.DeleteResult_Success{Success: &cursorpb.DeleteSuccess{Path: path, DeletedFile: path}}}
			}
		}
	}
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func resultSummary(s string) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= 200 {
		return s
	}
	return string(runes[:200])
}

func splitNonEmptyLines(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// mcpCard 给 MCP 工具结果合成客户端能渲染的卡；名字不像 MCP 工具时返回 nil。
func mcpCard(call provider.ToolCall, result string, isErr bool) *cursorpb.ToolCall {
	server, tool, ok := splitMcpName(call.Name)
	if !ok {
		return nil
	}
	args := map[string]*structpb.Value{}
	var fields map[string]any
	if json.Unmarshal([]byte(call.Arguments), &fields) == nil {
		for k, v := range fields {
			if sv, err := structpb.NewValue(v); err == nil {
				args[k] = sv
			}
		}
	}
	id := call.ID
	card := &cursorpb.ToolCall{ToolCallId: &id}
	mcp := &cursorpb.McpToolCall{
		Args: &cursorpb.McpArgs{
			Name:               server + "-" + tool,
			Args:               args,
			ToolCallId:         call.ID,
			ProviderIdentifier: server,
			ToolName:           tool,
			ServerIdentifier:   server,
		},
	}
	if isErr {
		mcp.Result = &cursorpb.McpToolResult{Result: &cursorpb.McpToolResult_Error{Error: &cursorpb.McpToolError{Error: result}}}
	} else {
		mcp.Result = &cursorpb.McpToolResult{Result: &cursorpb.McpToolResult_Success{Success: &cursorpb.McpSuccess{
			Content: []*cursorpb.McpToolResultContentItem{{Content: &cursorpb.McpToolResultContentItem_Text{Text: &cursorpb.McpTextContent{Text: result}}}},
		}}}
	}
	card.Tool = &cursorpb.ToolCall_McpToolCall{McpToolCall: mcp}
	return card
}

// splitMcpName 认 mcp__server__tool 和 plugin-server-tool 两种 MCP 命名；内置工具名返回 false。
func splitMcpName(name string) (server, tool string, ok bool) {
	if strings.HasPrefix(name, "mcp__") {
		rest := strings.TrimPrefix(name, "mcp__")
		if i := strings.Index(rest, "__"); i > 0 && i+2 < len(rest) {
			return rest[:i], rest[i+2:], true
		}
		return "", "", false
	}
	if strings.HasPrefix(name, "plugin-") {
		rest := strings.TrimPrefix(name, "plugin-")
		if i := strings.LastIndex(rest, "-"); i > 0 && i+1 < len(rest) {
			return rest[:i], rest[i+1:], true
		}
	}
	return "", "", false
}

func toolFallbackText(call provider.ToolCall, result string) string {
	name := call.Name
	if name == "" {
		name = "tool"
	}
	return "[" + name + "]\n" + result
}

func argString(raw string, keys ...string) string {
	var fields map[string]any
	if json.Unmarshal([]byte(raw), &fields) != nil {
		return ""
	}
	for _, key := range keys {
		if text, ok := fields[key].(string); ok {
			return text
		}
	}
	return ""
}

// prevTurn 是上一份检查点里解出的轮，供按用户边界复用。
// steps 存每步的原始字节：复用必须内容完全一致，只比步数会把新内容配给旧轮，
// 客户端重绘时整轮新输出消失（2026-11-12 用户报告「上一轮输出很多不见了」）。
type prevTurn struct {
	id    []byte
	user  string
	steps [][]byte
}

func decodePrevTurns(prev *cursorpb.ConversationStateStructure, blobs map[string][]byte) []prevTurn {
	if prev == nil {
		return nil
	}
	var out []prevTurn
	for _, tid := range prev.GetTurns() {
		raw, ok := blobs[string(tid)]
		if !ok {
			continue
		}
		var wrapper cursorpb.ConversationTurnStructure
		if proto.Unmarshal(raw, &wrapper) != nil || wrapper.GetAgentConversationTurn() == nil {
			continue
		}
		at := wrapper.GetAgentConversationTurn()
		userRaw, ok := blobs[string(at.GetUserMessage())]
		if !ok {
			continue
		}
		var user cursorpb.UserMessage
		if proto.Unmarshal(userRaw, &user) != nil {
			continue
		}
		var steps [][]byte
		complete := true
		for _, sid := range at.GetSteps() {
			raw, ok := blobs[string(sid)]
			if !ok {
				complete = false
				break
			}
			steps = append(steps, raw)
		}
		if !complete {
			continue
		}
		out = append(out, prevTurn{id: tid, user: user.GetText(), steps: steps})
	}
	return out
}

// reusableTurn 按用户消息边界复用旧轮，而不是按数组下标。历史被压缩、重排或去重后
// 下标会错位：旧实现把空轮配给有内容的轮，客户端渲染时整轮内容消失（2026-11-12 用户报告）。
// 从上次匹配位置向后找第一条同用户、且每步字节完全一致的轮；找不到才重建。
// 只比步数不够：同用户文本（如重复的「继续」）步数相同但内容不同时，复用旧轮会丢新输出。
func reusableTurn(prev []prevTurn, matched *int, turn []provider.Message, encoded [][]byte) ([]byte, bool) {
	if len(turn) == 0 || len(prev) == 0 {
		return nil, false
	}
	want := visibleUserText(turn[0])
	for j := *matched; j < len(prev); j++ {
		if prev[j].user != want || !sameSteps(prev[j].steps, encoded) {
			continue
		}
		*matched = j + 1
		return append([]byte(nil), prev[j].id...), true
	}
	return nil, false
}

func sameSteps(a, b [][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !bytes.Equal(a[i], b[i]) {
			return false
		}
	}
	return true
}

func splitTurns(messages []provider.Message) [][]provider.Message {
	var turns [][]provider.Message
	var cur []provider.Message
	for _, message := range messages {
		if message.Role == "user" && len(cur) > 0 {
			turns = append(turns, cur)
			cur = nil
		}
		if message.Role == "user" || len(cur) > 0 {
			cur = append(cur, message)
		}
	}
	if len(cur) > 0 && cur[0].Role == "user" {
		turns = append(turns, cur)
	}
	return turns
}

func importPrefetched(blobs []*cursorpb.PreFetchedBlob) (map[string][]byte, error) {
	out := map[string][]byte{}
	for _, blob := range blobs {
		if blob == nil {
			continue
		}
		id := blobID(blob.GetValue())
		if string(id) != string(blob.GetId()) {
			return nil, fmt.Errorf("prefetched blob hash mismatch")
		}
		out[string(id)] = append([]byte(nil), blob.GetValue()...)
	}
	return out, nil
}

const (
	rootSystem = iota
	rootMessage
)

func restoreMessages(state *cursorpb.ConversationStateStructure, blobs map[string][]byte) ([]provider.Message, error) {
	if state == nil {
		return nil, nil
	}
	var out []provider.Message
	for _, id := range state.GetRootPromptMessagesJson() {
		raw, ok := blobs[string(id)]
		if !ok {
			return nil, fmt.Errorf("checkpoint: missing root blob")
		}
		message, kind, err := decodeRoot(raw)
		if err != nil {
			return nil, err
		}
		if kind == rootSystem {
			continue
		}
		out = append(out, message)
	}
	return out, nil
}

func decodeRoot(raw []byte) (provider.Message, int, error) {
	if len(raw) == 0 {
		return provider.Message{}, 0, fmt.Errorf("checkpoint: empty root")
	}
	var doc struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
		ID      string          `json:"id"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || doc.Role == "" {
		return provider.Message{}, 0, fmt.Errorf("checkpoint: root is not a Cursor message")
	}
	var parts []wirePart
	if len(doc.Content) > 0 && doc.Content[0] == '"' {
		var text string
		if err := json.Unmarshal(doc.Content, &text); err != nil {
			return provider.Message{}, 0, fmt.Errorf("checkpoint: root content is not a Cursor content array")
		}
		if text != "" {
			parts = []wirePart{{Type: "text", Text: text}}
		}
	} else if len(doc.Content) > 0 && string(doc.Content) != "null" {
		var err error
		if parts, err = decodeParts(doc.Content); err != nil {
			return provider.Message{}, 0, err
		}
	}
	if doc.Role == "system" {
		return provider.Message{Role: "system", Content: partText(parts)}, rootSystem, nil
	}
	message := provider.Message{Role: doc.Role}
	switch doc.Role {
	case "assistant":
		var text strings.Builder
		for _, part := range parts {
			switch part.Type {
			case "text":
				text.WriteString(part.Text)
			case "reasoning":
				message.Reasoning += part.Text
				if part.Signature != "" {
					message.ReasoningSignature = part.Signature
				}
				if part.SignedBy != "" {
					message.ReasoningBy = part.SignedBy
				}
			case "tool-call":
				if part.SignedBy != "" && message.ReasoningBy == "" {
					message.ReasoningBy = part.SignedBy
				}
				message.ToolCalls = append(message.ToolCalls, provider.ToolCall{
					ID:               part.ToolCallID,
					Name:             part.ToolName,
					Arguments:        argsText(part.Args),
					ThoughtSignature: part.Signature,
				})
			}
		}
		message.Content = text.String()
	case "tool":
		if len(parts) == 0 || parts[0].Type != "tool-result" {
			return provider.Message{}, 0, fmt.Errorf("checkpoint: tool root has no tool-result")
		}
		message.ToolCallID = parts[0].ToolCallID
		message.Content = parts[0].Result
		message.IsError = parts[0].IsError
		for _, exp := range parts[0].ExperimentalContent {
			if exp.Type != "image" {
				continue
			}
			encoded := stripDataURLPrefix(firstNonEmpty(exp.Data, exp.Image))
			data, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				return provider.Message{}, 0, fmt.Errorf("checkpoint: image is not base64")
			}
			message.Images = append(message.Images, provider.Image{MIME: exp.MIMEType, Data: data})
		}
		if len(message.Images) == 0 {
			for _, part := range parts[1:] {
				if part.Type != "image" {
					continue
				}
				encoded := stripDataURLPrefix(firstNonEmpty(part.Image, part.Data))
				data, err := base64.StdEncoding.DecodeString(encoded)
				if err != nil {
					return provider.Message{}, 0, fmt.Errorf("checkpoint: image is not base64")
				}
				message.Images = append(message.Images, provider.Image{MIME: part.MIMEType, Data: data})
			}
		}
	default:
		var text strings.Builder
		for _, part := range parts {
			switch part.Type {
			case "text":
				text.WriteString(part.Text)
			case "image":
				encoded := stripDataURLPrefix(firstNonEmpty(part.Image, part.Data))
				data, err := base64.StdEncoding.DecodeString(encoded)
				if err != nil {
					return provider.Message{}, 0, fmt.Errorf("checkpoint: image is not base64")
				}
				message.Images = append(message.Images, provider.Image{MIME: part.MIMEType, Data: data})
			}
		}
		message.Content = text.String()
		// Root prompt JSON keeps model-facing Content (may include <system_reminder>).
		// Shown is what putTurn writes back into UserMessage.text for the transcript UI.
		message.Shown = visibleUserText(provider.Message{Role: "user", Content: message.Content})
	}
	return message, rootMessage, nil
}

// decodeParts 宽松地读 Cursor 的 content 数组。官方轮次写进检查点的部件字段类型不总和本机写的一样：
// tool-result 的 result 可能是对象或数组，text 可能缺省，还会带本机不认识的字段。严格解析时整条 root 失败，
// 官方轮次之后切到自定义模型就整轮报“root content is not a Cursor content array”。
// 这里逐个部件解析，字段类型不对时转成文本保留，只有 content 根本不是数组才算错。
func decodeParts(raw json.RawMessage) ([]wirePart, error) {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("checkpoint: root content is not a Cursor content array")
	}
	parts := make([]wirePart, 0, len(items))
	for _, item := range items {
		var part wirePart
		if err := json.Unmarshal(item, &part); err == nil {
			parts = append(parts, part)
			continue
		}
		var loose map[string]json.RawMessage
		if err := json.Unmarshal(item, &loose); err != nil {
			continue // 不是对象的部件（例如裸字符串）没法归类，跳过，不让整轮失败
		}
		part = wirePart{
			Type:       looseString(loose["type"]),
			Text:       looseString(loose["text"]),
			Signature:  looseString(loose["signature"]),
			SignedBy:   looseString(loose["signedBy"]),
			ToolCallID: looseString(loose["toolCallId"]),
			ToolName:   looseString(loose["toolName"]),
			Args:       loose["args"],
			Result:     looseString(loose["result"]),
			Image:      looseString(loose["image"]),
			Data:       looseString(loose["data"]),
			MIMEType:   looseString(loose["mimeType"]),
		}
		if len(loose["experimental_content"]) > 0 {
			_ = json.Unmarshal(loose["experimental_content"], &part.ExperimentalContent)
		}
		var isErr bool
		if json.Unmarshal(loose["isError"], &isErr) == nil {
			part.IsError = isErr
		}
		parts = append(parts, part)
	}
	return parts, nil
}

// looseString 把任意 JSON 值转成文本：字符串取原文，null 或缺省为空，其余保留 JSON 原样。
func looseString(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}

func partText(parts []wirePart) string {
	var text strings.Builder
	for _, part := range parts {
		if part.Type == "text" {
			text.WriteString(part.Text)
		}
	}
	return text.String()
}

func argsText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	return string(raw)
}

func sameMessage(a, b provider.Message) bool {
	if a.Role != b.Role || a.Content != b.Content || a.Reasoning != b.Reasoning || a.ReasoningSignature != b.ReasoningSignature || a.ReasoningBy != b.ReasoningBy || a.ToolCallID != b.ToolCallID || a.IsError != b.IsError || len(a.ToolCalls) != len(b.ToolCalls) || len(a.Images) != len(b.Images) {
		return false
	}
	for i := range a.ToolCalls {
		if a.ToolCalls[i].ID != b.ToolCalls[i].ID || a.ToolCalls[i].Name != b.ToolCalls[i].Name || a.ToolCalls[i].Arguments != b.ToolCalls[i].Arguments || a.ToolCalls[i].ThoughtSignature != b.ToolCalls[i].ThoughtSignature {
			return false
		}
	}
	for i := range a.Images {
		if a.Images[i].MIME != b.Images[i].MIME || !bytes.Equal(a.Images[i].Data, b.Images[i].Data) {
			return false
		}
	}
	return true
}
