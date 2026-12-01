package agent

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"cursor-inner/internal/config"
	"cursor-inner/internal/cursorpb"
	"cursor-inner/internal/dialer"
	"cursor-inner/internal/provider"
	"cursor-inner/internal/tools"
)

// errBreak 表示用户用一条新的用户消息打断正在执行的工具。当前工具中止，同一轮用新消息继续。
// InjectContextAction 里的用户消息是 steer：当前工具做完，消息并进下一次模型调用。
var errBreak = errors.New("user message interrupted the tool")

type steer struct {
	kind        string
	text        string
	user        *cursorpb.UserMessage
	ctx         *cursorpb.RequestContext
	injectionID string
}

func (s *Session) deliverAction(action *cursorpb.ConversationAction) {
	if action == nil {
		return
	}
	if action.GetCancelAction() != nil {
		slog.Debug("对话动作", "request", s.RequestID, "kind", "cancel")
		s.Stop()
		return
	}
	var item steer
	switch {
	case action.GetUserMessageAction() != nil:
		message := action.GetUserMessageAction()
		ctx := message.GetRequestContext()
		var items []steer
		for _, pre := range message.GetPrependUserMessages() {
			if strings.TrimSpace(pre.GetText()) == "" {
				continue
			}
			items = append(items, steer{kind: "break", user: pre, ctx: ctx})
		}
		if user := message.GetUserMessage(); user != nil && (strings.TrimSpace(user.GetText()) != "" || len(items) == 0) {
			items = append(items, steer{kind: "break", user: user, ctx: ctx})
		}
		if len(items) == 0 {
			return
		}
		slog.Debug("对话动作", "request", s.RequestID, "kind", "break", "n", len(items))
		s.enqueue(items...)
		return
	case action.GetInjectContextAction() != nil:
		inject := action.GetInjectContextAction()
		if inject.GetExpectedRunId() != "" && inject.GetExpectedRunId() != s.RequestID {
			slog.Debug("对话动作", "request", s.RequestID, "kind", "inject-reject", "expected", inject.GetExpectedRunId())
			s.emit(injectionRejected(inject.GetInjectionId(), "expected run mismatch"))
			return
		}
		if user := inject.GetUserContext().GetUserMessage(); user.GetText() != "" {
			item = steer{kind: "steer", user: user, injectionID: inject.GetInjectionId()}
			break
		}
		text := actionText(action)
		if text == "" {
			return
		}
		item = steer{kind: "insert", text: text, injectionID: inject.GetInjectionId()}
	case action.GetSummarizeAction() != nil:
		item = steer{kind: "summarize"}
	default:
		text := actionText(action)
		if text == "" {
			return
		}
		item = steer{kind: "insert", text: text}
	}
	slog.Debug("对话动作", "request", s.RequestID, "kind", item.kind)
	s.enqueue(item)
}

func (s *Session) enqueue(items ...steer) {
	if len(items) == 0 {
		return
	}
	for _, item := range items {
		if item.injectionID != "" {
			s.emit(injectionQueued(item.injectionID))
		}
	}
	s.queueMu.Lock()
	s.queued = append(s.queued, items...)
	s.queueMu.Unlock()
	select {
	case s.steer <- struct{}{}:
	default:
	}
}

// pullQueued 把已经到达的消息按到达顺序收下。返回值表示其中有新的用户消息，当前工具应中止。
func (s *Session) pullQueued() bool {
	for {
		select {
		case <-s.steer:
		default:
			goto held
		}
	}
held:
	s.queueMu.Lock()
	items := s.queued
	s.queued = nil
	s.queueMu.Unlock()
	broke := false
	for _, item := range items {
		s.hold(item)
		if item.kind == "break" {
			broke = true
		}
	}
	return broke
}

func actionText(action *cursorpb.ConversationAction) string {
	if inject := action.GetInjectContextAction(); inject != nil {
		if user := inject.GetUserContext(); user.GetUserMessage().GetText() != "" {
			return user.GetUserMessage().GetText()
		}
		if sys := inject.GetSystemContext(); sys.GetContent() != "" {
			return sys.GetContent()
		}
	}
	if tasks := action.GetBackgroundTaskCompletionAction(); tasks != nil {
		return completionText(tasks.GetCompletions(), true)
	}
	if subs := action.GetSubscriptionNotificationAction(); subs != nil {
		var lines []string
		for _, n := range subs.GetNotifications() {
			if text := strings.TrimSpace(n.GetText()); text != "" {
				lines = append(lines, text)
			}
		}
		return strings.Join(lines, "\n")
	}
	return ""
}

func (s *Session) hold(item steer) {
	switch item.kind {
	case "insert":
		s.inserts = append(s.inserts, item.text)
	case "steer", "break":
		s.pending = append(s.pending, item)
	case "summarize":
		s.wantSummary = true
	}
}

func (s *Session) drainSteer(send Emit, messages []provider.Message) ([]provider.Message, bool, error) {
	s.pullQueued()
	steered := false
	for _, text := range s.inserts {
		messages = append(messages, provider.Message{Role: "user", Content: text})
		if err := send(appended(text)); err != nil {
			return messages, steered, err
		}
	}
	s.inserts = nil
	for _, item := range s.pending {
		steered = true
		ctx := item.ctx
		if ctx == nil {
			ctx = s.reqCtx
		}
		messages = append(messages, userTurn(item.user, ctx))
		if err := send(appendedUser(item.user)); err != nil {
			return messages, steered, err
		}
		if item.injectionID != "" {
			if err := send(injectionDelivered(item.injectionID)); err != nil {
				return messages, steered, err
			}
		}
	}
	s.pending = nil
	return messages, steered, nil
}

func (s *Session) emit(msg *cursorpb.AgentServerMessage) {
	s.notifyMu.Lock()
	notify := s.notify
	s.notifyMu.Unlock()
	if notify != nil && msg != nil {
		_ = notify(msg)
	}
}

func injectionQueued(id string) *cursorpb.AgentServerMessage {
	return interaction(&cursorpb.InteractionUpdate{Message: &cursorpb.InteractionUpdate_ContextInjectionState{ContextInjectionState: &cursorpb.ContextInjectionStateUpdate{
		InjectionId: id,
		State: &cursorpb.ContextInjectionState{State: &cursorpb.ContextInjectionState_Queued{
			Queued: &cursorpb.ContextInjectionQueued{},
		}},
	}}})
}

func injectionRejected(id, reason string) *cursorpb.AgentServerMessage {
	return interaction(&cursorpb.InteractionUpdate{Message: &cursorpb.InteractionUpdate_ContextInjectionState{ContextInjectionState: &cursorpb.ContextInjectionStateUpdate{
		InjectionId: id,
		State: &cursorpb.ContextInjectionState{State: &cursorpb.ContextInjectionState_Rejected{
			Rejected: &cursorpb.ContextInjectionRejected{Reason: reason},
		}},
	}}})
}

func appended(text string) *cursorpb.AgentServerMessage {
	return appendedUser(&cursorpb.UserMessage{Text: text})
}

func appendedUser(user *cursorpb.UserMessage) *cursorpb.AgentServerMessage {
	if user == nil {
		user = &cursorpb.UserMessage{}
	}
	return interaction(&cursorpb.InteractionUpdate{Message: &cursorpb.InteractionUpdate_UserMessageAppended{UserMessageAppended: &cursorpb.UserMessageAppendedUpdate{
		UserMessage: transcriptUserMessage(user),
	}}})
}

func injectionDelivered(id string) *cursorpb.AgentServerMessage {
	return interaction(&cursorpb.InteractionUpdate{Message: &cursorpb.InteractionUpdate_ContextInjectionState{ContextInjectionState: &cursorpb.ContextInjectionStateUpdate{
		InjectionId: id,
		State: &cursorpb.ContextInjectionState{State: &cursorpb.ContextInjectionState_Delivered{
			Delivered: &cursorpb.ContextInjectionDelivered{DeliveredAtMs: time.Now().UnixMilli()},
		}},
	}}})
}

const compactSummaryInstruction = `Summarize the conversation for future model turns.
Use exactly these sections with the headings below (plain text, no markdown fences):
## Goal
## Done
## Files
## Decisions
## Next
Keep each section short. List edited file paths under Files. Reply with the summary only.`

func (s *Session) summarize(ctx context.Context, send Emit, model config.Model, dial dialer.Func, messages []provider.Message) ([]provider.Message, error) {
	if err := send(interaction(&cursorpb.InteractionUpdate{Message: &cursorpb.InteractionUpdate_SummaryStarted{SummaryStarted: &cursorpb.SummaryStartedUpdate{}}})); err != nil {
		return messages, err
	}
	prompt := append(append([]provider.Message{}, messages...), provider.Message{Role: "user", Content: compactSummaryInstruction})
	_, reply, err := chatOrCompact(ctx, model, dial, "You are compacting conversation history for future model turns. Follow the section headings. Do not address the user.", prompt, nil, func(text string) error {
		return send(interaction(&cursorpb.InteractionUpdate{Message: &cursorpb.InteractionUpdate_Summary{Summary: &cursorpb.SummaryUpdate{Summary: text}}}))
	}, nil)
	if err != nil {
		if !provider.IsEmpty(err) {
			return messages, err
		}
		slog.Warn("摘要请求返回空回复，保留原对话历史", "conversation", s.RequestID, "messages", len(messages))
		return s.finishEmptySummary(send, messages)
	}
	text := strings.TrimSpace(reply.Content)
	if text == "" {
		// 模型返回空摘要（拒答、只给思考、内容被剥离）时，不能把历史换成“空摘要 + 尾部两条”：
		// 早期上下文会全部丢失，检查点里也会留下一个空的 summary。保留原历史，
		// 真的超出上下文窗口时由 chatOrCompact 的 forceCompact 兜底。
		slog.Warn("摘要只有空白，保留原对话历史", "conversation", s.RequestID, "messages", len(messages))
		return s.finishEmptySummary(send, messages)
	}
	s.summaryText = text
	s.promptTokens = reply.PromptTokens
	s.completionTokens = reply.CompletionTokens
	s.cacheTokens = reply.CacheTokens
	paths := uniquePaths(append(s.editedPaths, extractSummaryFiles(text)...))
	s.editedPaths = paths
	out := append([]provider.Message{{Role: "user", Content: "<summary>\n" + text + "\n</summary>"}}, recentTail(messages, 2)...)
	if len(paths) > 0 {
		out = append(out, provider.Message{Role: "user", Content: "After compaction, re-read these edited files before changing them again: " + strings.Join(paths, ", ")})
	}
	if err := send(interaction(&cursorpb.InteractionUpdate{Message: &cursorpb.InteractionUpdate_SummaryCompleted{SummaryCompleted: &cursorpb.SummaryCompletedUpdate{HookMessage: &text}}})); err != nil {
		return out, err
	}
	return out, nil
}

// finishEmptySummary 在没有可用摘要时结束这次压缩：历史原样保留，界面上的压缩状态也要收尾，
// 否则客户端会一直停在“正在压缩”。
func (s *Session) finishEmptySummary(send Emit, messages []provider.Message) ([]provider.Message, error) {
	empty := ""
	return messages, send(interaction(&cursorpb.InteractionUpdate{Message: &cursorpb.InteractionUpdate_SummaryCompleted{SummaryCompleted: &cursorpb.SummaryCompletedUpdate{HookMessage: &empty}}}))
}

func extractSummaryFiles(summary string) []string {
	var out []string
	inFiles := false
	for _, line := range strings.Split(summary, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "## ") {
			inFiles = strings.EqualFold(strings.TrimSpace(strings.TrimPrefix(trim, "## ")), "Files")
			continue
		}
		if !inFiles || trim == "" || strings.HasPrefix(trim, "## ") {
			continue
		}
		trim = strings.TrimLeft(trim, "-*• \t")
		if trim != "" {
			out = append(out, trim)
		}
	}
	return out
}

func uniquePaths(paths []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func (s *Session) checkpoint(send Emit, conversation, system string, messages []provider.Message, summary string, mode cursorpb.AgentMode) error {
	if conversation == "" {
		return nil
	}
	if summary != "" {
		s.summaries++
	}
	window := s.Model.ContextWindow
	var prevBlobs map[string][]byte
	if s.history != nil && s.baseState != nil {
		prevBlobs = s.history.StateBlobs(s.baseState)
	}
	catalog := s.catalogFor(mode)
	mcpNames := mcpNameSet(s.mcp)
	for _, tool := range catalog {
		if _, ok := tools.MatchMCP(provider.ToolCall{Name: tool.Name}, s.mcp); ok {
			if mcpNames == nil {
				mcpNames = map[string]struct{}{}
			}
			mcpNames[tool.Name] = struct{}{}
		}
	}
	built, err := writeCheckpoint(system, s.RequestID, messages, mode, window, estimateTokens(messages), summary, s.summaries, s.seenBlobs, s.baseState, prevBlobs, catalog, mcpNames)
	if err != nil {
		return err
	}
	if s.seenBlobs == nil {
		s.seenBlobs = map[string]struct{}{}
	}
	for _, blob := range built.Blobs {
		if err := s.history.PutBlob(blob.ID, blob.Data); err != nil {
			return err
		}
		s.seenBlobs[string(blob.ID)] = struct{}{}
		s.nextID++
		if err := send(&cursorpb.AgentServerMessage{Message: &cursorpb.AgentServerMessage_KvServerMessage{KvServerMessage: &cursorpb.KvServerMessage{
			Id:      s.nextID,
			Message: &cursorpb.KvServerMessage_SetBlobArgs{SetBlobArgs: &cursorpb.SetBlobArgs{BlobId: blob.ID, BlobData: blob.Data}},
		}}}); err != nil {
			return err
		}
	}
	if err := s.history.SaveState(conversation, built.State); err != nil {
		return err
	}
	if err := send(&cursorpb.AgentServerMessage{Message: &cursorpb.AgentServerMessage_ConversationCheckpointUpdate{ConversationCheckpointUpdate: built.State}}); err != nil {
		return err
	}
	s.markExecApplied(messages)
	s.baseState = built.State
	return nil
}
