package mitm

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"cursor-inner/internal/agent"
	"cursor-inner/internal/catalog"
	"cursor-inner/internal/config"
	"cursor-inner/internal/cursorpb"
	"cursor-inner/internal/protox"
)

func legacyLargeImageToolBlob(t *testing.T) ([]byte, []byte, string) {
	t.Helper()
	rawImg := bytes.Repeat([]byte{0x42, 0x99, 0xab}, 24000) // 72 KB > 65535 WS extended payload threshold
	b64 := base64.StdEncoding.EncodeToString(rawImg)
	legacy := []byte(`{"role":"tool","id":"call_img_legacy","content":[{"type":"tool-result","toolCallId":"call_img_legacy","toolName":"Read","result":"Read image file: /tmp/figure.png"},{"type":"image","image":"` + b64 + `","mimeType":"image/png"}]}`)
	sum := sha256.Sum256(legacy)
	return sum[:], legacy, b64
}

func assertRepairedToolJSON(t *testing.T, raw []byte, wantID []byte, wantB64 string) {
	t.Helper()
	sum := sha256.Sum256(raw)
	if !bytes.Equal(sum[:], wantID) {
		t.Fatalf("repaired blob sha256 %x != requested %x", sum[:], wantID)
	}
	var doc struct {
		Role    string `json:"role"`
		ID      string `json:"id"`
		Content []struct {
			Type                string `json:"type"`
			ToolCallID          string `json:"toolCallId"`
			ToolName            string `json:"toolName"`
			Result              string `json:"result"`
			ExperimentalContent []struct {
				Type     string `json:"type"`
				Text     string `json:"text"`
				Data     string `json:"data"`
				MIMEType string `json:"mimeType"`
			} `json:"experimental_content"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal repaired json: %v", err)
	}
	if doc.Role != "tool" || len(doc.Content) != 1 || doc.Content[0].Type != "tool-result" {
		t.Fatalf("unexpected repaired tool doc: role=%q len=%d", doc.Role, len(doc.Content))
	}
	if doc.Content[0].ToolCallID != "call_img_legacy" || doc.Content[0].ToolName != "Read" {
		t.Fatalf("missing required tool-result strings: %+v", doc.Content[0])
	}
	exp := doc.Content[0].ExperimentalContent
	if len(exp) != 2 || exp[0].Type != "text" || exp[1].Type != "image" || exp[1].Data != wantB64 || exp[1].MIMEType != "image/png" {
		t.Fatalf("unexpected experimental_content: len=%d", len(exp))
	}
}

func TestWebSocketOfficialSwitchAndForkRepairLegacyToolImage(t *testing.T) {
	const customID = "0011223344556677"
	oldID, legacyBytes, wantB64 := legacyLargeImageToolBlob(t)
	validUser := []byte(`{"role":"user","id":"m0","content":[{"type":"text","text":"audit draft"}]}`)
	validUserSum := sha256.Sum256(validUser)

	hist := agent.NewHistory(t.TempDir())
	if err := hist.PutBlob(oldID, legacyBytes); err != nil {
		t.Fatal(err)
	}
	if err := hist.PutBlob(validUserSum[:], validUser); err != nil {
		t.Fatal(err)
	}

	s := New(
		func() config.Proxy { return config.Proxy{} },
		func() []catalog.Entry { return []catalog.Entry{{ID: customID, DisplayName: "Custom-Max"}} },
		func(id string) (config.Model, bool) {
			if id == customID {
				return config.Model{ID: customID, DisplayName: "Custom-Max"}, true
			}
			return config.Model{}, false
		},
		hist,
	)
	s.wsTLS = &tls.Config{InsecureSkipVerify: true}

	for _, tc := range []struct {
		name   string
		convID string
		runID  string
	}{
		{name: "same_conversation_switch", convID: "conv-original", runID: "run-same-1"},
		{name: "forked_conversation_switch", convID: "conv-forked-brand-new", runID: "run-fork-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ln, err := tls.Listen("tcp", "127.0.0.1:0", testServerTLS(t))
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()

			type upstreamResult struct {
				newRootID        []byte
				unknownPreserved bool
				hydratedBlob     []byte
				clientSeq        uint64
				hasSeq           bool
				err              string
			}
			doneUp := make(chan upstreamResult, 1)

			go func() {
				conn, err := ln.Accept()
				if err != nil {
					doneUp <- upstreamResult{err: err.Error()}
					return
				}
				defer conn.Close()
				br := bufio.NewReader(conn)
				if _, err := http.ReadRequest(br); err != nil {
					doneUp <- upstreamResult{err: err.Error()}
					return
				}
				_, _ = io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
				// 1. Hello handshake
				if _, payload, _, err := readWSFrame(br); err != nil || !bytes.Equal(payload, localHello()) {
					doneUp <- upstreamResult{err: "bad client hello"}
					return
				}
				_ = writeWSFrame(conn, 0x2, localHello())

				// 2. Meta frame
				if _, _, _, err := readWSFrame(br); err != nil {
					doneUp <- upstreamResult{err: "missing meta: " + err.Error()}
					return
				}
				// 3. AgentRunRequest frame
				_, runPayload, _, err := readWSFrame(br)
				if err != nil {
					doneUp <- upstreamResult{err: "missing run_request: " + err.Error()}
					return
				}
				af := protox.ClassifyAgentPayload(runPayload)
				convState := protox.Child(protox.Child(af.Message, 1), 1)
				roots := protox.Children(convState, 1)
				if len(roots) != 2 {
					doneUp <- upstreamResult{err: "unexpected roots count"}
					return
				}
				unknownVal, hasUnknown := protox.VarintField(convState, 46)
				repairedID := roots[1]

				// 4. Ask client for GetBlobArgs(repairedID) with kvID=0 (omitted varint in proto3)
				srvMsg, _ := proto.Marshal(&cursorpb.AgentServerMessage{
					Message: &cursorpb.AgentServerMessage_KvServerMessage{
						KvServerMessage: &cursorpb.KvServerMessage{
							Id:      0,
							Message: &cursorpb.KvServerMessage_GetBlobArgs{GetBlobArgs: &cursorpb.GetBlobArgs{BlobId: repairedID}},
						},
					},
				})
				_ = writeWSFrame(conn, 0x2, protox.EncodeAgentServer(tc.runID, 0, srvMsg))

				// 5. Read KvClientMessage response (>65KB masked client frame!)
				_, kvPayload, _, err := readWSFrame(br)
				if err != nil {
					doneUp <- upstreamResult{err: "missing kv_client_message: " + err.Error()}
					return
				}
				kf := protox.ClassifyAgentPayload(kvPayload)
				var clientMsg cursorpb.AgentClientMessage
				if err := proto.Unmarshal(kf.Message, &clientMsg); err != nil {
					doneUp <- upstreamResult{err: "unmarshal kv_client_message: " + err.Error()}
					return
				}
				doneUp <- upstreamResult{
					newRootID:        repairedID,
					unknownPreserved: hasUnknown && unknownVal == 1,
					hydratedBlob:     clientMsg.GetKvClientMessage().GetGetBlobResult().GetBlobData(),
					clientSeq:        kf.Seq,
					hasSeq:           kf.HasSeq,
				}
			}()

			left, right := net.Pipe()
			defer left.Close()
			req := httptest.NewRequest(http.MethodGet, "https://"+ln.Addr().String()+"/agent/v1/run", nil)
			req.Host = ln.Addr().String()
			req.Header.Set("Upgrade", "websocket")
			req.Header.Set("Connection", "Upgrade")
			go s.bridgeWebSocket(&hijackRW{Conn: right, header: make(http.Header)}, req)

			br := bufio.NewReader(left)
			for {
				line, err := br.ReadString('\n')
				if err != nil || line == "\r\n" {
					break
				}
			}

			// Send hello
			if _, err := left.Write(maskWSFrame(localHello())); err != nil {
				t.Fatal(err)
			}
			if _, _, _, err := readWSFrame(br); err != nil {
				t.Fatal(err)
			}

			// Build AgentRunRequest for official grok-4.7, including custom model in SelectedSubagentModels
			// AND unknown protobuf field 46=1 on ConversationStateStructure!
			conv := tc.convID
			runID := tc.runID
			stateBytes, err := proto.Marshal(&cursorpb.ConversationStateStructure{
				RootPromptMessagesJson: [][]byte{validUserSum[:], oldID},
			})
			if err != nil {
				t.Fatal(err)
			}
			stateBytes = protox.AppendVarint(stateBytes, 46, 1)

			runMsg, err := proto.Marshal(&cursorpb.AgentClientMessage{
				Message: &cursorpb.AgentClientMessage_RunRequest{
					RunRequest: &cursorpb.AgentRunRequest{
						ConversationId: &conv,
						RunId:          &runID,
						RequestedModel: &cursorpb.RequestedModel{ModelId: "grok-4.7"},
						SelectedSubagentModels: []*cursorpb.RequestedModel{
							{ModelId: "grok-4.7"},
							{ModelId: customID},
						},
						Action: &cursorpb.ConversationAction{
							Action: &cursorpb.ConversationAction_UserMessageAction{
								UserMessageAction: &cursorpb.UserMessageAction{
									UserMessage: &cursorpb.UserMessage{Text: "check latest draft"},
								},
							},
						},
					},
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			// Inject raw ConversationStateStructure with unknown field 46 into AgentRunRequest field 1
			runMsg, ok := protox.RewriteChildren(runMsg, 1, func(rr []byte) ([]byte, bool) {
				return append(protox.AppendBytes(nil, 1, stateBytes), rr...), true
			})
			if !ok {
				t.Fatal("inject stateBytes failed")
			}

			metaIdent := protox.AppendString(protox.AppendString(nil, 1, tc.runID), 2, tc.runID)
			metaFrame := protox.AppendBytes(nil, 2, protox.AppendBytes(nil, 1, metaIdent))
			if _, err := left.Write(maskWSFrame(metaFrame)); err != nil {
				t.Fatal(err)
			}
			runItem := protox.AppendBytes(protox.AppendString(nil, 1, tc.runID), 3, runMsg)
			if _, err := left.Write(maskWSFrame(protox.AppendBytes(nil, 3, runItem))); err != nil {
				t.Fatal(err)
			}

			// Client receives GetBlobArgs(newID) — client does NOT have newID in local store,
			// so ControlledKvManager replies with empty GetBlobResult{} at seq=1!
			_, downPayload, _, err := readWSFrame(br)
			if err != nil {
				t.Fatalf("read GetBlobArgs from proxy: %v", err)
			}
			sf := protox.ClassifyAgentPayload(downPayload)
			if sf.Kind != "agent" {
				t.Fatalf("unexpected server frame kind %q", sf.Kind)
			}
			emptyKV, _ := proto.Marshal(&cursorpb.AgentClientMessage{
				Message: &cursorpb.AgentClientMessage_KvClientMessage{
					KvClientMessage: &cursorpb.KvClientMessage{
						Id:      0,
						Message: &cursorpb.KvClientMessage_GetBlobResult{GetBlobResult: &cursorpb.GetBlobResult{}},
					},
				},
			})
			kvItem := protox.AppendString(nil, 1, tc.runID)
			kvItem = protox.AppendVarint(kvItem, 2, 1) // client seq = 1
			kvItem = protox.AppendBytes(kvItem, 3, emptyKV)
			if _, err := left.Write(maskWSFrame(protox.AppendBytes(nil, 3, kvItem))); err != nil {
				t.Fatal(err)
			}

			select {
			case res := <-doneUp:
				if res.err != "" {
					t.Fatalf("upstream error: %s", res.err)
				}
				if bytes.Equal(res.newRootID, oldID) {
					t.Fatal("legacy root hash was not rewritten")
				}
				if !res.unknownPreserved {
					t.Fatal("unknown ConversationStateStructure field 46 was lost")
				}
				if !res.hasSeq || res.clientSeq != 1 {
					t.Fatalf("client seq not preserved: hasSeq=%v seq=%d", res.hasSeq, res.clientSeq)
				}
				assertRepairedToolJSON(t, res.hydratedBlob, res.newRootID, wantB64)
			case <-time.After(3 * time.Second):
				t.Fatal("timed out waiting for upstream result")
			}
		})
	}
}

func TestBidiRunSSEOfficialForkRepairsLegacyToolImage(t *testing.T) {
	const customID = "0011223344556677"
	oldID, legacyBytes, wantB64 := legacyLargeImageToolBlob(t)

	hist := agent.NewHistory(t.TempDir())
	if err := hist.PutBlob(oldID, legacyBytes); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var seenRunRoot []byte
	var seenKVBlob []byte

	s := New(
		func() config.Proxy { return config.Proxy{} },
		func() []catalog.Entry { return []catalog.Entry{{ID: customID}} },
		func(id string) (config.Model, bool) {
			if id == customID {
				return config.Model{ID: customID}, true
			}
			return config.Model{}, false
		},
		hist,
	)
	s.client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/aiserver.v1.BidiService/BidiAppend":
			plain, err := protox.Plain(body, r.Header.Get("Content-Encoding"))
			if err != nil {
				t.Errorf("BidiAppend Plain error: %v", err)
			}
			_, clientRaw, err := protox.DecodeBidi(plain)
			if err != nil {
				t.Errorf("DecodeBidi error: %v", err)
			}
			var cm cursorpb.AgentClientMessage
			if err := proto.Unmarshal(clientRaw, &cm); err != nil {
				t.Errorf("Unmarshal AgentClientMessage: %v", err)
			}
			mu.Lock()
			if rr := cm.GetRunRequest(); rr != nil {
				seenRunRoot = append([]byte(nil), rr.GetConversationState().GetRootPromptMessagesJson()[0]...)
			}
			if kv := cm.GetKvClientMessage(); kv != nil {
				seenKVBlob = append([]byte(nil), kv.GetGetBlobResult().GetBlobData()...)
			}
			mu.Unlock()
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/proto"}},
				Body:       io.NopCloser(bytes.NewReader(nil)),
			}, nil

		case "/agent.v1.AgentService/RunSSE":
			mu.Lock()
			askID := append([]byte(nil), seenRunRoot...)
			mu.Unlock()
			srvMsg, _ := proto.Marshal(&cursorpb.AgentServerMessage{
				Message: &cursorpb.AgentServerMessage_KvServerMessage{
					KvServerMessage: &cursorpb.KvServerMessage{
						Id:      7,
						Message: &cursorpb.KvServerMessage_GetBlobArgs{GetBlobArgs: &cursorpb.GetBlobArgs{BlobId: askID}},
					},
				},
			})
			gzFrame, _ := gzipEncode(srvMsg)
			sseBytes := append(protox.Frame(0x01, gzFrame), protox.EndStream()...)
			// Stream in tiny 11-byte chunks to exercise connectFrameSniffer chunk splitting.
			pr, pw := io.Pipe()
			go func() {
				for len(sseBytes) > 0 {
					n := 11
					if n > len(sseBytes) {
						n = len(sseBytes)
					}
					_, _ = pw.Write(sseBytes[:n])
					sseBytes = sseBytes[n:]
				}
				_ = pw.Close()
			}()
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"text/event-stream"}, "Connect-Content-Encoding": []string{"gzip"}},
				Body:       pr,
			}, nil
		default:
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
	})}

	// 1. Client sends gzipped binary BidiAppend (field 4) for forked conversation on official grok-4.7
	conv := "conv-forked-http"
	reqID := "req-fork-http-1"
	origID := "orig-fork-http-1"
	runClient, _ := proto.Marshal(&cursorpb.AgentClientMessage{
		Message: &cursorpb.AgentClientMessage_RunRequest{
			RunRequest: &cursorpb.AgentRunRequest{
				ConversationId:         &conv,
				RequestedModel:         &cursorpb.RequestedModel{ModelId: "grok-4.7"},
				SelectedSubagentModels: []*cursorpb.RequestedModel{{ModelId: customID}},
				ConversationState: &cursorpb.ConversationStateStructure{
					RootPromptMessagesJson: [][]byte{oldID},
				},
				Action: &cursorpb.ConversationAction{
					Action: &cursorpb.ConversationAction_UserMessageAction{
						UserMessageAction: &cursorpb.UserMessageAction{
							UserMessage: &cursorpb.UserMessage{Text: "audit again"},
						},
					},
				},
			},
		},
	})
	bidiRaw := protox.AppendBytes(nil, 2, protox.AppendString(nil, 1, reqID))
	bidiRaw = protox.AppendBytes(bidiRaw, 4, runClient)
	gzBidi, err := gzipEncode(bidiRaw)
	if err != nil {
		t.Fatal(err)
	}
	r1 := httptest.NewRequest(http.MethodPost, "https://api2.cursor.sh/aiserver.v1.BidiService/BidiAppend", bytes.NewReader(gzBidi))
	r1.Header.Set("Content-Encoding", "gzip")
	r1.Header.Set("X-Request-Id", reqID)
	r1.Header.Set("X-Original-Request-Id", origID)
	rec1 := httptest.NewRecorder()
	s.route(rec1, r1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("BidiAppend #1 status=%d body=%q", rec1.Code, rec1.Body.String())
	}

	// 2. Client opens RunSSE, which streams GetBlobArgs(newID)
	runSSEReq := protox.Frame(0, protox.AppendString(nil, 1, reqID))
	r2 := httptest.NewRequest(http.MethodPost, "https://api2.cursor.sh/agent.v1.AgentService/RunSSE", bytes.NewReader(runSSEReq))
	r2.Header.Set("X-Request-Id", reqID)
	r2.Header.Set("X-Original-Request-Id", origID)
	rec2 := httptest.NewRecorder()
	s.route(rec2, r2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("RunSSE status=%d", rec2.Code)
	}

	// 3. Client responds to GetBlobArgs(id=7) with empty GetBlobResult{} over gzipped BidiAppend
	kvClient, _ := proto.Marshal(&cursorpb.AgentClientMessage{
		Message: &cursorpb.AgentClientMessage_KvClientMessage{
			KvClientMessage: &cursorpb.KvClientMessage{
				Id:      7,
				Message: &cursorpb.KvClientMessage_GetBlobResult{GetBlobResult: &cursorpb.GetBlobResult{}},
			},
		},
	})
	bidiKV := protox.AppendBytes(nil, 2, protox.AppendString(nil, 1, reqID))
	bidiKV = protox.AppendBytes(bidiKV, 4, kvClient)
	gzKV, _ := gzipEncode(bidiKV)
	r3 := httptest.NewRequest(http.MethodPost, "https://api2.cursor.sh/aiserver.v1.BidiService/BidiAppend", bytes.NewReader(gzKV))
	r3.Header.Set("Content-Encoding", "gzip")
	r3.Header.Set("X-Request-Id", reqID)
	r3.Header.Set("X-Original-Request-Id", origID)
	rec3 := httptest.NewRecorder()
	s.route(rec3, r3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("BidiAppend #2 status=%d", rec3.Code)
	}

	mu.Lock()
	gotRoot := seenRunRoot
	gotBlob := seenKVBlob
	mu.Unlock()
	if bytes.Equal(gotRoot, oldID) {
		t.Fatal("BidiAppend did not rewrite legacy root hash")
	}
	assertRepairedToolJSON(t, gotBlob, gotRoot, wantB64)
}
