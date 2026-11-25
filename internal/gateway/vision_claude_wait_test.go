package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/testenv"
	"github.com/yetone/magpie/internal/usage"
)

// #7675 (liyihang866): a description asked of a Claude account is a turn
// handed to a Claude Code run on its input. The bridge writes no HTTP
// request, so nothing told sideDeadline the try had gone out, and only the
// whole wait (visionWaitMost) bounded it: a client whose idle timeout is
// shorter canceled and retried before the 502 could arrive. Here the run
// takes the turn and never answers: the description ends at the try's own
// limit, not at the whole wait.
func TestClaudeDescriberKeepsItsTryLimit(t *testing.T) {
	claudeMadeFirst(t, false)
	// stands in for Claude Code after claudeMadeFirst's own: it answers
	// what it is asked of a control request, and once it is told a turn
	// it is that turn's sleep, which ends with the run
	bin := t.TempDir()
	testenv.Program(t, filepath.Join(bin, "claude"), `#!/bin/sh
case "$1" in auth) exit 1;; esac
if [ "$2" = "/usage" ]; then
  echo '{"type":"result","is_error":false,"result":"Current session: 10% used"}'
  exit 0
fi
while read -r line; do
  case $line in *'"type":"control_request"'*)
    id=$(printf '%s' "$line" | sed 's/.*"request_id":"\([^"]*\)".*/\1/')
    echo '{"type":"control_response","response":{"subtype":"success","request_id":"'$id'"}}'
    continue ;;
  esac
  exec sleep 60
done
`)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	// a Claude account with a model that sees: AutoVision's first tier,
	// the describer a Claude user's images are asked of
	if err := provider.Save(provider.Provider{ID: "claude", Models: []string{"claude-haiku-5-5"}}); err != nil {
		t.Fatal(err)
	}
	yes := true
	if err := provider.SetModelImage("claude/claude-haiku-5-5", &yes); err != nil {
		t.Fatal(err)
	}
	up := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "probe", Name: "Probe", Chat: up.URL + "/v1", Key: "key", Models: []string{"text"}}); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive("probe", up.URL+"/v1", []catalog.Model{{ID: "text", ImageInput: imageInputBool(false)}}); err != nil {
		t.Fatal(err)
	}
	if m := AutoVision(); m != "claude/claude-haiku-5-5" {
		t.Fatalf("AutoVision = %q, want the Claude account's", m)
	}
	// the whole leaves a run the room to start: the try is what ends it
	visionLimits(t, 300*time.Millisecond, 10*time.Second)
	s := New()
	t.Cleanup(s.subscription.abortAll)
	code, body := postAs(t, s, "", pastedImage)
	if code != 502 || !strings.Contains(body, "no answer in 300ms") {
		t.Fatalf("Claude Code describer: %d %s, want the try's own 300ms limit", code, body)
	}
	var vision *usage.Record
	for _, r := range usage.Load(time.Time{}) {
		if r.Kind == "vision" {
			vision = &r
		}
	}
	if vision == nil {
		t.Fatal("no vision request in the usage log")
	}
	if vision.Status != 499 || !strings.Contains(vision.Error, "magpie stopped waiting") || strings.Contains(vision.Error, "agent canceled") {
		t.Fatalf("vision usage: %d %q", vision.Status, vision.Error)
	}
}

// A turn handed to a Claude Code run says a side call's request went out
// once the run's input has it, and only then does that call's own limit
// run: the bridge writes no HTTP request, whose WroteRequest is what
// starts it for a provider (#7675). Both side calls are asked of a Claude
// account first, a description by AutoVision and a search by searchRank.
// What a run is told beside a turn (a control request, its effort) starts
// nothing, nor does a context that is no side call's.
func TestTurnToldToARunStartsTheSideCallsLimit(t *testing.T) {
	for _, what := range []string{"image description", "search"} {
		t.Run(what, func(t *testing.T) {
			pr, pw, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { pr.Close(); pw.Close() })
			run := &subscriptionRun{stdin: pw}
			ctx, cancel := sideDeadline(context.Background(), what, 20*time.Millisecond, time.Hour)
			defer cancel()
			if err := run.tell([]byte(`{"type":"control_request"}`)); err != nil {
				t.Fatal(err)
			}
			select {
			case <-ctx.Done():
				t.Fatalf("ended by %v before the turn was told: a line beside the turn is no request going out", context.Cause(ctx))
			case <-time.After(60 * time.Millisecond):
			}
			if err := run.tellTurn(ctx, []byte(`{"type":"user"}`)); err != nil {
				t.Fatal(err)
			}
			select {
			case <-ctx.Done():
			case <-time.After(10 * time.Second):
				t.Fatal("the turn was told, and the side call's own limit never started")
			}
			if e, ok := sideTimeout(ctx); !ok || e.after != 20*time.Millisecond || e.what != what {
				t.Fatalf("ended by %v, want its own %s limit of 20ms", context.Cause(ctx), what)
			}
			plain, stop := context.WithCancel(context.Background())
			defer stop()
			if err := run.tellTurn(plain, []byte(`{"type":"user"}`)); err != nil || plain.Err() != nil {
				t.Fatalf("a request that is no side call's: %v, ctx %v", err, plain.Err())
			}
		})
	}
}
