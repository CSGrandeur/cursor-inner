package mitm

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"cursor-inner/internal/cursorpb"
	"cursor-inner/internal/logx"
	"cursor-inner/internal/protox"
)

type kvSlotKey struct {
	runID string
	kvID  uint64
}

type kvSlotEntry struct {
	blobID []byte
	at     time.Time
}

type kvSlotTable struct {
	mu    sync.Mutex
	items map[kvSlotKey]kvSlotEntry
}

func (t *kvSlotTable) store(runID string, kvID uint64, blobID []byte) {
	if t == nil || runID == "" || len(blobID) == 0 {
		return
	}
	now := time.Now()
	cp := append([]byte(nil), blobID...)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.items == nil {
		t.items = map[kvSlotKey]kvSlotEntry{}
	}
	if len(t.items) > 4096 {
		for k, v := range t.items {
			if now.Sub(v.at) > 10*time.Minute {
				delete(t.items, k)
			}
		}
	}
	t.items[kvSlotKey{runID: runID, kvID: kvID}] = kvSlotEntry{blobID: cp, at: now}
}

func (t *kvSlotTable) take(runIDs []string, kvID uint64) ([]byte, bool) {
	if t == nil {
		return nil, false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, id := range runIDs {
		if id == "" {
			continue
		}
		key := kvSlotKey{runID: id, kvID: kvID}
		if entry, ok := t.items[key]; ok {
			delete(t.items, key)
			return entry.blobID, true
		}
	}
	return nil, false
}

// rewriteOfficialClientMessage upgrades legacy custom-model root blob hashes in
// outbound official AgentRunRequests and supplies repaired blob bytes when the
// official server requests those hashes via KvServerMessage.GetBlobArgs.
func (s *Server) rewriteOfficialClientMessage(clientMsg []byte, takeKV func(kvID uint64) ([]byte, bool)) ([]byte, bool) {
	if s.hub == nil || !s.hub.HasHistory() || len(clientMsg) == 0 {
		return clientMsg, false
	}
	if protox.HasChild(clientMsg, 1) {
		repaired := 0
		next, ok := protox.RewriteChildren(clientMsg, 1, func(runReq []byte) ([]byte, bool) {
			return protox.RewriteChildren(runReq, 1, func(convState []byte) ([]byte, bool) {
				return protox.RewriteChildren(convState, 1, func(rootID []byte) ([]byte, bool) {
					newID, changed := s.hub.RepairOfficialRoot(rootID)
					if !changed {
						return rootID, false
					}
					repaired++
					return newID, true
				})
			})
		})
		if ok {
			slog.Debug("已升级转发官方会话里的旧版本地根消息", logx.FileOnly, "count", repaired)
			return next, true
		}
		return clientMsg, false
	}
	if protox.HasChild(clientMsg, 3) {
		kv := protox.Child(clientMsg, 3)
		if !protox.HasChild(kv, 2) {
			return clientMsg, false
		}
		kvID, _ := protox.VarintField(kv, 1)
		getRes := protox.Child(kv, 2)
		existingData := protox.Child(getRes, 1)

		var replacement []byte
		if takeKV != nil {
			if blobID, ok := takeKV(kvID); ok {
				if s.hub.IsRepairedBlob(blobID) || len(existingData) == 0 {
					if data, ok := s.hub.GetBlob(blobID); ok {
						replacement = data
					}
				}
			}
		}
		if replacement == nil && len(existingData) > 0 {
			if fixed, ok := s.hub.RepairedBlobByOldData(existingData); ok {
				replacement = fixed
			}
		}
		if replacement == nil {
			return clientMsg, false
		}
		newRes := protox.AppendBytes(nil, 1, replacement)
		next, ok := protox.RewriteChildren(clientMsg, 3, func(kvRaw []byte) ([]byte, bool) {
			return protox.RewriteChildren(kvRaw, 2, func([]byte) ([]byte, bool) {
				return newRes, true
			})
		})
		if ok {
			return next, true
		}
	}
	return clientMsg, false
}

// noteOfficialServerMessage inspects an AgentServerMessage from the official
// server without altering its bytes; if it is a KvServerMessage.GetBlobArgs
// referencing a blob present in local history, it records (runID, kvID) -> blobID
// so the client's subsequent GetBlobResult can be hydrated if missing or repaired.
func (s *Server) noteOfficialServerMessage(serverMsg []byte, table *kvSlotTable, runIDs ...string) {
	if s.hub == nil || !s.hub.HasHistory() || table == nil || len(serverMsg) == 0 {
		return
	}
	kv := protox.Child(serverMsg, 4)
	if len(kv) == 0 {
		return
	}
	getArgs := protox.Child(kv, 2)
	if len(getArgs) == 0 {
		return
	}
	blobID := protox.Child(getArgs, 1)
	if len(blobID) != 32 || !s.hub.HasBlob(blobID) {
		return
	}
	kvID, _ := protox.VarintField(kv, 1)
	for _, id := range runIDs {
		if id != "" {
			table.store(id, kvID, blobID)
		}
	}
}

func (s *Server) hasOfficialRunInWSBuffer(buffered []byte) bool {
	r := bytes.NewReader(buffered)
	for r.Len() > 0 {
		op, payload, _, err := readWSFrame(r)
		if err != nil {
			return false
		}
		if op != 0x1 && op != 0x2 {
			continue
		}
		frame := protox.ClassifyAgentPayload(payload)
		if frame.Kind != "agent" || len(frame.Message) == 0 {
			continue
		}
		var msg cursorpb.AgentClientMessage
		if proto.Unmarshal(frame.Message, &msg) != nil || msg.GetRunRequest() == nil {
			continue
		}
		id := msg.GetRunRequest().GetRequestedModel().GetModelId()
		if id == "" {
			id = msg.GetRunRequest().GetModelDetails().GetModelId()
		}
		if i := strings.IndexByte(id, '['); i > 0 {
			id = id[:i]
		}
		if id != "" && !s.isCustomModel(id) {
			return true
		}
	}
	return false
}

func (s *Server) rewriteOfficialWSPayload(payload []byte, frame protox.AgentPayload, table *kvSlotTable, extraIDs ...string) ([]byte, bool) {
	if frame.Kind != "agent" || len(frame.Message) == 0 {
		return payload, false
	}
	ids := append([]string{frame.RequestID, frame.RunID}, extraIDs...)
	nextMsg, ok := s.rewriteOfficialClientMessage(frame.Message, func(kvID uint64) ([]byte, bool) {
		return table.take(ids, kvID)
	})
	if !ok {
		return payload, false
	}
	return protox.RewriteChildren(payload, 3, func(item []byte) ([]byte, bool) {
		return protox.RewriteChildren(item, 3, func([]byte) ([]byte, bool) {
			return nextMsg, true
		})
	})
}

func (s *Server) rewriteOfficialWSBuffer(buffered []byte, table *kvSlotTable, extraIDs ...string) []byte {
	if s.hub == nil || !s.hub.HasHistory() || len(buffered) == 0 {
		return buffered
	}
	r := bytes.NewReader(buffered)
	var out []byte
	anyChanged := false
	for r.Len() > 0 {
		op, payload, raw, err := readWSFrame(r)
		if err != nil {
			if !anyChanged {
				return buffered
			}
			rem, _ := io.ReadAll(r)
			out = append(out, raw...)
			out = append(out, rem...)
			return out
		}
		if op == 0x1 || op == 0x2 {
			frame := protox.ClassifyAgentPayload(payload)
			if nextPayload, ok := s.rewriteOfficialWSPayload(payload, frame, table, extraIDs...); ok {
				raw = wsClientFrameBytes(op, nextPayload)
				anyChanged = true
			}
		}
		out = append(out, raw...)
	}
	if !anyChanged {
		return buffered
	}
	return out
}

func (s *Server) rewriteOfficialBidi(body, plain []byte, encoding, reqHdr, origHdr string) ([]byte, bool) {
	if s.hub == nil || !s.hub.HasHistory() || len(plain) == 0 {
		return body, false
	}
	raw, framed := protox.Unary(plain)
	bidiReqID := protox.StringField(protox.Child(raw, 2), 1)
	ids := []string{bidiReqID, reqHdr, origHdr}
	takeKV := func(kvID uint64) ([]byte, bool) {
		return s.httpKV.take(ids, kvID)
	}

	var nextRaw []byte
	var changed bool
	if protox.HasChild(raw, 4) {
		nextRaw, changed = protox.RewriteChildren(raw, 4, func(clientMsg []byte) ([]byte, bool) {
			return s.rewriteOfficialClientMessage(clientMsg, takeKV)
		})
	} else if hexStr := protox.StringField(raw, 1); hexStr != "" {
		if _, clientMsg, err := protox.DecodeBidi(plain); err == nil {
			if nextClient, ok := s.rewriteOfficialClientMessage(clientMsg, takeKV); ok {
				nextHex := []byte(protox.EncodeHex(nextClient))
				nextRaw, changed = protox.RewriteChildren(raw, 1, func([]byte) ([]byte, bool) {
					return nextHex, true
				})
			}
		}
	}
	if !changed {
		return body, false
	}
	nextPlain := nextRaw
	if framed {
		nextPlain = protox.Frame(0, nextRaw)
	}
	enc := strings.ToLower(strings.TrimSpace(encoding))
	if enc == "gzip" || enc == "x-gzip" {
		if gz, err := gzipEncode(nextPlain); err == nil {
			return gz, true
		}
	}
	if connectCompressed(body) {
		if gz, err := gzipEncode(nextRaw); err == nil {
			return protox.Frame(0x01, gz), true
		}
	}
	return nextPlain, true
}

func gzipEncode(raw []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (s *Server) forwardOfficialRunSSE(w http.ResponseWriter, r *http.Request, runID string) {
	if s.hub == nil || !s.hub.HasHistory() {
		s.forward(w, r)
		return
	}
	s.countOfficial()
	if r.Body != nil {
		head, _ := io.ReadAll(io.LimitReader(r.Body, leakScanLimit))
		enc := r.Header.Get("Content-Encoding")
		s.warnCustomModel(r.URL.Path, head, enc)
		r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(head), r.Body))
	}
	resp, err := s.do(r.Context(), r, nil, false)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	noteUnauthorized(r, resp.StatusCode)
	copyHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)

	sniff := resp.StatusCode == http.StatusOK && resp.Header.Get("Content-Encoding") == ""
	var sniffer connectFrameSniffer
	reqHdr := r.Header.Get("X-Request-Id")
	origHdr := r.Header.Get("X-Original-Request-Id")
	if sniff {
		sniffer.onMessage = func(msg []byte) {
			s.noteOfficialServerMessage(msg, &s.httpKV, runID, reqHdr, origHdr)
		}
	}

	buf := make([]byte, 32*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if sniff {
				sniffer.feed(buf[:n])
			}
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			flush(w)
		}
		if rerr != nil {
			return
		}
	}
}

func applyRewrittenBody(r *http.Request, body []byte) {
	withBody(r, body)
	r.Header.Set("Content-Length", strconv.Itoa(len(body)))
}

type connectFrameSniffer struct {
	buf       []byte
	broken    bool
	skipBytes int
	onMessage func([]byte)
}

func (c *connectFrameSniffer) feed(chunk []byte) {
	if c.broken || c.onMessage == nil {
		return
	}
	for len(chunk) > 0 {
		if c.skipBytes > 0 {
			if len(chunk) <= c.skipBytes {
				c.skipBytes -= len(chunk)
				return
			}
			chunk = chunk[c.skipBytes:]
			c.skipBytes = 0
		}
		if len(c.buf) < 5 {
			need := 5 - len(c.buf)
			if len(chunk) < need {
				c.buf = append(c.buf, chunk...)
				return
			}
			c.buf = append(c.buf, chunk[:need]...)
			chunk = chunk[need:]
		}
		flags := c.buf[0]
		frameLen := int(binary.BigEndian.Uint32(c.buf[1:5]))
		if frameLen < 0 || frameLen > 64<<20 {
			c.broken = true
			c.buf = nil
			return
		}
		// GetBlobArgs frames are ~96 bytes; skip buffering large checkpoint/SetBlob frames.
		if flags&0x02 != 0 || frameLen > 4096 {
			c.buf = c.buf[:0]
			if len(chunk) < frameLen {
				c.skipBytes = frameLen - len(chunk)
				return
			}
			chunk = chunk[frameLen:]
			continue
		}
		have := len(c.buf) - 5
		need := frameLen - have
		if len(chunk) < need {
			c.buf = append(c.buf, chunk...)
			return
		}
		c.buf = append(c.buf, chunk[:need]...)
		chunk = chunk[need:]
		payload := c.buf[5 : 5+frameLen]
		if flags&0x01 != 0 {
			gr, err := gzip.NewReader(bytes.NewReader(payload))
			if err == nil {
				dec, rerr := io.ReadAll(io.LimitReader(gr, 64<<10))
				_ = gr.Close()
				if rerr == nil {
					c.onMessage(dec)
				}
			}
		} else {
			c.onMessage(payload)
		}
		c.buf = c.buf[:0]
	}
}
