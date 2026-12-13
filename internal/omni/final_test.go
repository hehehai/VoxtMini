package omni

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
)

// Include the loopback upload and the event stream, but not model inference.
func BenchmarkFinalLoopback(b *testing.B) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n, err := io.Copy(io.Discard, r.Body); err != nil || n != r.ContentLength {
			b.Errorf("upload: %d of %d bytes, %v", n, r.ContentLength, err)
		}
		io.WriteString(w, "data: {\"type\":\"transcript.text.done\",\"text\":\"ok\"}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	addr := srv.Listener.Addr().(*net.TCPAddr)
	l := &lease{p: &process{ep: endpoint{host: addr.IP.String(), port: addr.Port, model: "fake"}}}
	req := finalRequest{pcm: asr.Silence(30 * time.Second), language: "en", maxTokens: 800}
	b.ReportAllocs()
	for b.Loop() {
		if got, err := transcribe(b.Context(), l, req, time.Minute); err != nil || got.text != "ok" {
			b.Fatalf("transcribe: %+v, %v", got, err)
		}
	}
}
