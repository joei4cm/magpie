package coderun

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/testenv"
)

// The test binary is its own helper, as the gateway's TestMain makes it
// one: Run starts it again from os.Executable() as run-code-helper.
func TestMain(m *testing.M) {
	if Helping() {
		os.Exit(Main())
	}
	testenv.Main(m)
}

// noTool is the gateway's side of a script that calls no tool.
func noTool(context.Context, string, json.RawMessage) (any, error) {
	return nil, errors.New("no tool is called")
}

// The helper's own heap watcher ends a script the interpreter didn't stop
// first: a builtin's allocation is past the interpreter's reach, and the
// helper's heap grown past Limits.Heap is what ends it. Since b782ce987
// the interpreter's memory limit is Limits.Heap too, so every memory case
// is stopped inside the interpreter and no test reached the watcher. This
// one holds the interpreter back (Limits.Mem above Heap) and keeps 128 MB
// past a 16 MB cap, which only the watcher can end; with the watcher
// broken the script finishes and returns, and the result says nothing of
// memory (#8125).
func TestHeapWatcherEndsAScriptTheInterpreterDidNotStop(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	lim := Limits{Calls: 1, AtOnce: 1, Max: 40000, Heap: 16 << 20, Mem: 1 << 40, Wait: time.Minute}
	// the plumbing first: a script of the helper's own runs and returns
	if text, isErr := resultText(Run(context.Background(), exe, Script{Code: `return 40 + 2`}, lim, noTool)); isErr || text != "42" {
		t.Fatalf("a plain script gave %q (isError %v)", text, isErr)
	}
	res := Run(context.Background(), exe, Script{Code: `const a = []; for (let i = 0; i < 128; i++) a.push("x".repeat(1 << 20)); return "kept " + a.length`}, lim, noTool)
	if text, isErr := resultText(res); !isErr || !strings.Contains(text, "The code was stopped: it used more than 16 MB of memory") {
		t.Fatalf("a script past its heap gave %q (isError %v)", text, isErr)
	}
}

// resultText is res, a run_code result, as its text and its error flag.
func resultText(res any) (string, bool) {
	m, _ := res.(map[string]any)
	isErr, _ := m["isError"].(bool)
	var b strings.Builder
	if content, ok := m["content"].([]any); ok {
		for _, c := range content {
			if p, ok := c.(map[string]any); ok {
				if s, ok := p["text"].(string); ok {
					b.WriteString(s)
				}
			}
		}
	}
	return b.String(), isErr
}
