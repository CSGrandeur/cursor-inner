package agent

import (
	"bytes"
	"encoding/json"
	"strings"

	"cursor-inner/internal/cursorpb"
)

type cachedRepair struct {
	changed bool
	newID   [32]byte
}

// RepairRootJSON repairs legacy custom-model root_prompt_messages_json blobs so
// they match Cursor's official CoreMessage schema:
//   - role=="tool" must only contain type=="tool-result" items, with images
//     nested inside experimental_content as {"type":"image","data":...} rather
//     than sibling {"type":"image","image":...} elements (which unpack to
//     undefined toolCallId/toolName/result and crash official models).
//   - required string/object fields on text, reasoning, tool-call, and
//     tool-result parts are populated if omitted by older omitempty marshaling.
//
// Already-valid blobs (including all official Cursor blobs) return (nil, false)
// without altering a single byte.
func RepairRootJSON(raw []byte) ([]byte, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	var doc map[string]json.RawMessage
	if json.Unmarshal(raw, &doc) != nil {
		return nil, false
	}
	role := looseString(doc["role"])
	if role != "tool" && role != "assistant" && role != "user" {
		return nil, false
	}
	contentRaw := bytes.TrimSpace(doc["content"])
	if len(contentRaw) == 0 || contentRaw[0] != '[' {
		return nil, false
	}
	var items []map[string]json.RawMessage
	if json.Unmarshal(contentRaw, &items) != nil {
		return nil, false
	}
	switch role {
	case "tool":
		return repairToolRoot(doc, items)
	case "assistant", "user":
		return repairMessageParts(doc, items)
	default:
		return nil, false
	}
}

func needsRootRepair(raw []byte) bool {
	_, changed := RepairRootJSON(raw)
	return changed
}

func repairToolRoot(doc map[string]json.RawMessage, items []map[string]json.RawMessage) ([]byte, bool) {
	if len(items) == 0 {
		return nil, false
	}
	var tr map[string]json.RawMessage
	var extraImages []wireExperimentalPart
	changed := false
	for _, item := range items {
		switch looseString(item["type"]) {
		case "tool-result":
			if tr == nil {
				tr = cloneRawMap(item)
			} else {
				changed = true
			}
		case "image":
			data := stripDataURLPrefix(firstNonEmpty(looseString(item["data"]), looseString(item["image"])))
			if data != "" {
				extraImages = append(extraImages, wireExperimentalPart{
					Type:     "image",
					Data:     data,
					MIMEType: looseString(item["mimeType"]),
				})
			}
			changed = true
		default:
			changed = true
		}
	}
	if tr == nil {
		return nil, false
	}
	if !hasJSONString(tr["toolCallId"]) {
		fallback := looseString(doc["id"])
		tr["toolCallId"] = mustJSON(fallback)
		changed = true
	}
	if !hasJSONString(tr["toolName"]) {
		tr["toolName"] = mustJSON("")
		changed = true
	}
	if isMissingOrNull(tr["result"]) {
		tr["result"] = mustJSON("")
		changed = true
	}
	if len(extraImages) > 0 {
		var exp []wireExperimentalPart
		if len(tr["experimental_content"]) > 0 && string(bytes.TrimSpace(tr["experimental_content"])) != "null" {
			_ = json.Unmarshal(tr["experimental_content"], &exp)
		}
		resText := looseString(tr["result"])
		if len(exp) == 0 && resText != "" {
			exp = append(exp, wireExperimentalPart{Type: "text", Text: resText})
		}
		exp = append(exp, extraImages...)
		tr["experimental_content"] = mustJSON(exp)
		changed = true
	}
	if len(items) != 1 {
		changed = true
	}
	if !changed {
		return nil, false
	}
	outDoc := cloneRawMap(doc)
	outDoc["content"] = mustJSON([]map[string]json.RawMessage{tr})
	out, err := json.Marshal(outDoc)
	if err != nil {
		return nil, false
	}
	return out, true
}

func repairMessageParts(doc map[string]json.RawMessage, items []map[string]json.RawMessage) ([]byte, bool) {
	changed := false
	next := make([]map[string]json.RawMessage, 0, len(items))
	for _, item := range items {
		cp := cloneRawMap(item)
		switch looseString(cp["type"]) {
		case "text", "reasoning":
			if !hasJSONString(cp["text"]) {
				cp["text"] = mustJSON("")
				changed = true
			}
		case "tool-call":
			if !hasJSONString(cp["toolCallId"]) {
				cp["toolCallId"] = mustJSON("")
				changed = true
			}
			if !hasJSONString(cp["toolName"]) {
				cp["toolName"] = mustJSON("")
				changed = true
			}
			if isMissingOrNull(cp["args"]) {
				cp["args"] = json.RawMessage("{}")
				changed = true
			}
		}
		next = append(next, cp)
	}
	if !changed {
		return nil, false
	}
	outDoc := cloneRawMap(doc)
	outDoc["content"] = mustJSON(next)
	out, err := json.Marshal(outDoc)
	if err != nil {
		return nil, false
	}
	return out, true
}

func cloneRawMap(in map[string]json.RawMessage) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func hasJSONString(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var s string
	return json.Unmarshal(raw, &s) == nil
}

func isMissingOrNull(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) == 0 || string(trimmed) == "null"
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func stripDataURLPrefix(s string) string {
	if strings.HasPrefix(s, "data:") {
		if i := strings.Index(s, ";base64,"); i >= 0 {
			return s[i+len(";base64,"):]
		}
	}
	return s
}

func cardToolName(card *cursorpb.ToolCall) string {
	if card == nil {
		return ""
	}
	switch card.Tool.(type) {
	case *cursorpb.ToolCall_ShellToolCall:
		return "Shell"
	case *cursorpb.ToolCall_ReadToolCall:
		return "Read"
	case *cursorpb.ToolCall_EditToolCall:
		return "StrReplace"
	case *cursorpb.ToolCall_GrepToolCall:
		return "Grep"
	case *cursorpb.ToolCall_GlobToolCall:
		return "Glob"
	case *cursorpb.ToolCall_DeleteToolCall:
		return "Delete"
	case *cursorpb.ToolCall_McpToolCall:
		if n := card.GetMcpToolCall().GetArgs().GetName(); n != "" {
			return n
		}
		return "MCP"
	default:
		return ""
	}
}
