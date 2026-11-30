package sessions

import (
	"path/filepath"
	"testing"
	"time"
)

// #8355's sibling: an agy ACP server run in a WSL distro keeps its
// conversations in the distro's ~/.gemini/antigravity-acp (the app-data
// dir it uses by default), and magpie on Windows didn't read them: the
// calls an IDE's agent made there were on no usage page. They count with
// the distro and are not listed as sessions (as this computer's aren't).
func TestWSLAgyCallsInTheACPDefaultDir(t *testing.T) {
	home, _ := wslDistro(t)
	copyTree(t, "testdata/agy-acp", filepath.Join(home, ".gemini", "antigravity-acp"))

	got := agyCalls(t)
	if len(got) != 1 {
		t.Fatalf("want the one model step of the ACP server's conversation in the distro, got %d: %+v", len(got), got)
	}
	at, _ := time.Parse(time.RFC3339, "2026-11-19T01:06:24Z")
	want := Tokens{Input: 1034, CacheRead: 200, Output: 56}
	if g := got[0]; !g.Time.Equal(at) || g.Session != "f8dd5efd-4ce8-499e-8359-ac13b3b2dd03" || g.Tokens != want {
		t.Errorf("call %v %s %+v, want %v f8dd5efd-… %+v", g.Time, g.Session, g.Tokens, at, want)
	}
	if n := count(List(0), "agy"); n != 0 {
		t.Errorf("the ACP server's conversation listed as %d sessions, want none", n)
	}
}
