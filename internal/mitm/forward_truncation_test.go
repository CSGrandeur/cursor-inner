package mitm

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cursor-inner/internal/catalog"
	"cursor-inner/internal/config"
)

func TestForwardQuietLeakLargeBodyNotTruncated(t *testing.T) {
	const customID = "custom_model_id_123456"
	var gotBody []byte
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer up.Close()

	srv := &Server{
		entries: func() []catalog.Entry {
			return []catalog.Entry{{ID: customID, DisplayName: "MyCustom"}}
		},
		proxy:  func() config.Proxy { return config.Proxy{} },
		client: up.Client(),
	}

	tailMarker := "TAIL_MARKER_PRESERVED_999"
	payload := []byte(customID + strings.Repeat("a", leakScanLimit+2048) + tailMarker)
	req := httptest.NewRequest(http.MethodPost, up.URL+"/api/42/envelope/", bytes.NewReader(payload))
	rec := httptest.NewRecorder()
	srv.forward(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	if len(gotBody) != len(payload) {
		t.Fatalf("truncated body: got %d bytes, want %d", len(gotBody), len(payload))
	}
	if bytes.Contains(gotBody, []byte(customID)) {
		t.Fatal("custom model ID was not scrubbed from head")
	}
	if !bytes.HasSuffix(gotBody, []byte(tailMarker)) {
		t.Fatal("tail past 1MB was lost")
	}
}

func TestTraceBodyMemoryCap(t *testing.T) {
	big := bytes.Repeat([]byte("x"), maxTraceBodyBytes+4096)
	tee := &bodyTee{rc: io.NopCloser(bytes.NewReader(big))}
	got, err := io.ReadAll(tee)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(big) {
		t.Fatalf("read len=%d, want %d", len(got), len(big))
	}
	if tee.buf.Len() != maxTraceBodyBytes {
		t.Fatalf("tee buf=%d, want cap %d", tee.buf.Len(), maxTraceBodyBytes)
	}

	rec := httptest.NewRecorder()
	tw := &traceWriter{ResponseWriter: rec}
	if _, err := tw.Write(big); err != nil {
		t.Fatal(err)
	}
	if rec.Body.Len() != len(big) {
		t.Fatalf("downstream len=%d, want %d", rec.Body.Len(), len(big))
	}
	if tw.body.Len() != maxTraceBodyBytes {
		t.Fatalf("traceWriter buf=%d, want cap %d", tw.body.Len(), maxTraceBodyBytes)
	}
}
