package protox

// AgentPayload 是 /agent/v1/run 一条二进制帧里的内容。对话本身仍是 AgentClientMessage。
type AgentPayload struct {
	Kind      string
	RequestID string
	RunID     string // run_start 里的 run_id；客户端确认时要和 request_id 一起原样回写
	Seq       uint64
	HasSeq    bool
	Message   []byte
}

// ClassifyAgentPayload 认出握手、元数据和一条客户端消息。认不出就当普通帧，调用方原样转发。
func ClassifyAgentPayload(p []byte) AgentPayload {
	fields, err := Fields(p)
	if err != nil || len(fields) == 0 {
		return AgentPayload{Kind: "other"}
	}
	if len(fields) == 1 && fields[0].Num == 1 && fields[0].Wire == 2 && len(fields[0].Raw) <= 8 {
		return AgentPayload{Kind: "hello"}
	}
	switch fields[0].Num {
	case 2:
		ident := Child(Child(p, 2), 1)
		return AgentPayload{Kind: "meta", RequestID: StringField(ident, 2), RunID: StringField(ident, 1)}
	case 3:
		item := Child(p, 3)
		out := AgentPayload{Kind: "agent", RequestID: StringField(item, 1), Message: Child(item, 3)}
		for _, f := range mustFields(item) {
			if f.Num == 2 && f.Wire == 0 {
				out.Seq = f.Val
				out.HasSeq = true
			}
		}
		return out
	default:
		return AgentPayload{Kind: "other"}
	}
}

func mustFields(b []byte) []Field {
	fields, err := Fields(b)
	if err != nil {
		return nil
	}
	return fields
}

// EncodeAgentServer 把一条服务端消息包进 Agents 窗口使用的序号帧。
func EncodeAgentServer(requestID string, seq uint64, msg []byte) []byte {
	item := AppendString(nil, 1, requestID)
	item = AppendVarint(item, 2, seq)
	item = AppendBytes(item, 3, msg)
	return AppendBytes(nil, 3, item)
}

// EncodeAgentRunAccepted 回写 run_start 里的 run_id 和 request_id。两边都必须是客户端原来的值。
func EncodeAgentRunAccepted(runID, requestID string) []byte {
	if requestID == "" {
		requestID = runID
	}
	ident := AppendString(nil, 1, runID)
	ident = AppendString(ident, 2, requestID)
	return AppendBytes(nil, 2, AppendBytes(nil, 1, ident))
}

// EncodeAgentMetaAck 回写客户端带来的请求编号。服务端确认里这两处是同一个值。
func EncodeAgentMetaAck(requestID string) []byte {
	return EncodeAgentRunAccepted(requestID, requestID)
}

// EncodeAgentRunEndError 编码 AgentWebSocketServerFrame.run_end（field 4），携带原生
// AgentWebSocketConnectError（含 aiserver.v1.ErrorDetails），让客户端弹出原生错误卡片。
func EncodeAgentRunEndError(runID, requestID string, connectCode uint64, rawMessage string, errorDetails []byte) []byte {
	if requestID == "" {
		requestID = runID
	}
	if connectCode == 0 {
		connectCode = ConnectCodeFailedPrecondition
	}
	ident := AppendString(nil, 1, runID)
	ident = AppendString(ident, 2, requestID)

	var wsErr []byte
	wsErr = AppendVarint(wsErr, 1, connectCode)
	wsErr = AppendString(wsErr, 2, rawMessage)
	if len(errorDetails) > 0 {
		var detail []byte
		detail = AppendString(detail, 1, ErrorDetailsType)
		detail = AppendBytes(detail, 2, errorDetails)
		wsErr = AppendBytes(wsErr, 4, detail)
	}

	var runEnd []byte
	runEnd = AppendBytes(runEnd, 1, ident)
	runEnd = AppendBytes(runEnd, 3, wsErr)
	return AppendBytes(nil, 4, runEnd)
}
