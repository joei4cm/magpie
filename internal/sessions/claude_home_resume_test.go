package sessions

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// zwenooo's report (#7694): a session listed from a Claude home other
// than the config's own (appdir.ClaudeHomes picks up ~/.claude-work, an
// account switcher's folders) had the same Resume as one of the default
// folder's — `claude --resume <id>` with no CLAUDE_CONFIG_DIR — so the
// resumed Claude Code looked for it under ~/.claude and found nothing.
// A session of the default folder's gets none, and a link to it is the
// same folder, not another one.
func TestResumeNamesTheClaudeHomeItsSessionIsIn(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	def := filepath.Join(home, ".claude")
	work := filepath.Join(home, ".claude-work")
	t.Setenv("CLAUDE_CONFIG_DIR", def)
	for _, dir := range []string{def, work} {
		if err := os.MkdirAll(filepath.Join(dir, "projects", "-w-app"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	id := "11111111-2222-3333-4444-555555555555"
	workFile := filepath.Join(work, "projects", "-w-app", id+".jsonl")
	defFile := filepath.Join(def, "projects", "-w-app", id+".jsonl")

	got := resumeCommand("", "claude", id, "/work/app", workFile)
	var want string
	if runtime.GOOS == "windows" {
		want = `Set-Location -LiteralPath '/work/app'; $env:CLAUDE_CONFIG_DIR='` + strings.ReplaceAll(work, "'", "''") + `'; claude --resume ` + id
	} else {
		want = "cd '/work/app' && CLAUDE_CONFIG_DIR='" + work + "' claude --resume " + id
	}
	if got != want {
		t.Fatalf("another home's resume\n got %q\nwant %q", got, want)
	}
	// the default folder's session: nothing
	if got := resumeCommand("", "claude", id, "/work/app", defFile); strings.Contains(got, "CLAUDE_CONFIG_DIR") {
		t.Fatalf("the default home's resume named it: %q", got)
	}
	// and its link is the same folder, not another
	if runtime.GOOS != "windows" {
		link := filepath.Join(home, "claude-link")
		if err := os.Symlink(def, link); err != nil {
			t.Skip(err)
		}
		viaLink := filepath.Join(link, "projects", "-w-app", id+".jsonl")
		if got := resumeCommand("", "claude", id, "/work/app", viaLink); strings.Contains(got, "CLAUDE_CONFIG_DIR") {
			t.Fatalf("a link to the default home read as another: %q", got)
		}
	}
	// a path that is under no Claude home's projects/ names none
	if got := resumeCommand("", "claude", id, "/work/app", filepath.Join(home, "elsewhere", id+".jsonl")); strings.Contains(got, "CLAUDE_CONFIG_DIR") {
		t.Fatalf("an out-of-home path named one: %q", got)
	}
}
