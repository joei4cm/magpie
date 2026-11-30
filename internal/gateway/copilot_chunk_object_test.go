package gateway

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// #7115's reported wire shape, with made-up IDs and no account data.
func TestCopilotChatChunkObject(t *testing.T) {
	copilotFake(t, "fixture-token", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" {
			io.WriteString(w, copilotStudentModels)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, sse(`data: {"choices":[{"index":0,"delta":{"content":"Hi","role":"assistant"}}],"created":1795011925,"id":"msg_fixture","model":"gpt-4.1"}`, `data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"created":1795011925,"id":"msg_fixture","model":"gpt-4.1"}`, `data: [DONE]`))
	})
	code, body := postAs(t, New(), "", `{"model":"copilot/gpt-4.1","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	if code != 200 || !strings.Contains(body, `"content":"Hi"`) {
		t.Fatalf("%d %s", code, body)
	}
	if strings.Count(body, `"object":"chat.completion.chunk"`) != 2 {
		t.Fatalf("missing chunk object: %s", body)
	}
}

func TestChatObjectMixedReads(t *testing.T) {
	missing := `data: {"choices":[{"delta":{"content":"Hi","object":"nested"}}],"id":"c"}`
	present := `data: {"object":"chat.completion.chunk","choices":[]}`
	for _, input := range []string{present + "\n" + missing, missing + "\n" + present, present + "\n" + missing + "\n", missing + "\n" + present + "\n"} {
		for _, step := range []int{1, len(input)} {
			var tidy chatTidy
			var out []byte
			for i := 0; i < len(input); i += step {
				out = append(out, tidy.write([]byte(input[i:min(i+step, len(input))]))...)
			}
			out = append(out, tidy.flush()...)
			if strings.Count(string(out), `"object":"chat.completion.chunk"`) != 2 {
				t.Fatal(string(out))
			}
		}
	}
	for _, line := range []string{`data: [DONE]`, `: keepalive`, `data: {"error":{"message":"no"}}`, `data: {"choices":null}`, `data: {"choices":[],"object":null}`, `data: {"choices":[],"object":"custom"}`, `data: {"choices":[] invalid}`} {
		if got := string(tidyLine([]byte(line))); got != line {
			t.Fatalf("changed %q to %q", line, got)
		}
	}
	if got := string(tidyLine([]byte(`data: {"choices":[],"usage":{"prompt_tokens":1}}`))); !strings.Contains(got, `"object":"chat.completion.chunk"`) || !strings.Contains(got, `"prompt_tokens":1`) {
		t.Fatal(got)
	}
}

func BenchmarkChatObjectNormalStream(b *testing.B) {
	line := []byte("data: {\"id\":\"c\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"m\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hello\"}}]}\n\n")
	b.ReportAllocs()
	for b.Loop() {
		var tidy chatTidy
		tidy.write(line)
	}
}
