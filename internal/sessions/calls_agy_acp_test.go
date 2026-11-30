package sessions

import (
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// #8355: Android Studio's Agent panel runs agy as an ACP server
// (agy_acp_server.par, started with no arguments at all), and that
// server keeps its conversations in agy's default app-data dir,
// ~/.gemini/antigravity-acp, not in agy's own folder. Their calls go to
// Google, not through magpie, so they are counted from those files: the
// ones Android Studio made were on no usage page at all. The folder is
// laid out as agy's own, so the same transcript is read from it
// (testdata/agy-acp is what agy 1.5.10 wrote in a sandbox against a fake
// Gemini endpoint).
func TestAgyCallsInTheACPDefaultDir(t *testing.T) {
	claude, _ := setup(t)
	home := filepath.Join(filepath.Dir(claude), "home")
	copyTree(t, "testdata/agy-acp", filepath.Join(home, ".gemini", "antigravity-acp"))

	var got []Call
	for _, call := range Calls(time.Time{}) {
		if call.Agent == "agy" {
			got = append(got, call)
		}
	}
	if len(got) != 1 {
		t.Fatalf("want the one model step of the ACP server's conversation, got %d calls: %+v", len(got), got)
	}
	at, _ := time.Parse(time.RFC3339, "2026-11-19T01:06:24Z")
	want := Tokens{Input: 1034, CacheRead: 200, Output: 56}
	if g := got[0]; !g.Time.Equal(at) || g.Session != "f8dd5efd-4ce8-499e-8359-ac13b3b2dd03" || g.Tokens != want {
		t.Errorf("call %v %s %+v, want %v f8dd5efd-… %+v", g.Time, g.Session, g.Tokens, at, want)
	}
	// the consent lists agy for these files alone
	if !slices.Contains(Found(), "agy") {
		t.Errorf("Found() = %v, want agy for the ACP server's conversations", Found())
	}
}
