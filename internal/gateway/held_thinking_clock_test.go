package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A Gemini stream held for its reasoning (holdThinking) is let through
// once the hold runs out, though the vendor writes nothing after its
// thought: the limit was read only on the next write, and a model that
// thought and then went quiet was held until the agent hung up (a
// Gemini stream gets no keepalive comment meanwhile).
func TestHeldThinkingLetGoOnTheClock(t *testing.T) {
	w := watchEvery
	watchEvery = 5 * time.Millisecond
	t.Cleanup(func() { watchEvery = w })
	rec := httptest.NewRecorder()
	h := newHoldWriter(rec, true)
	h.streams = true
	h.Header().Set("Content-Type", "text/event-stream")
	h.WriteHeader(http.StatusOK)
	h.Write([]byte(`data: {"candidates":[{"content":{"role":"model","parts":[{"text":"hm","thought":true}]}}]}` + "\n\n"))
	h.mu.Lock()
	if h.passing || !h.thinking {
		h.mu.Unlock()
		t.Fatalf("a fresh thought: passing %v thinking %v", h.passing, h.thinking)
	}
	h.since = time.Now().Add(-holdThinking - time.Second)
	h.mu.Unlock()
	end := h.watch()
	let := false
	for i := 0; i < 200 && !let; i++ {
		time.Sleep(5 * time.Millisecond)
		h.mu.Lock()
		let = h.passing
		h.mu.Unlock()
	}
	end()
	if !let || !strings.Contains(rec.Body.String(), `"hm"`) {
		t.Fatalf("held past holdThinking with the vendor quiet: passing %v body %q", let, rec.Body.String())
	}
}
