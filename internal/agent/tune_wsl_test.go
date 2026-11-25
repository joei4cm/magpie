package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/edit"
)

// The Usage page's card writes the Claude Code that is here. On a Windows
// with none installed but one running in a distro, Apply writes that
// distro's settings — not a settings.json under the Windows home that no
// Claude Code reads — the card's row says magpie set it, and Undo takes it
// back there, the user's own settings kept (#7686).
func TestTuneClaudeHereIsTheWSLDistroWithoutOneInstalled(t *testing.T) {
	home := tuneSandbox(t)
	root := t.TempDir()
	distro := filepath.Join(root, "home", "me", ".claude")
	if err := os.MkdirAll(distro, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(distro, "settings.json"), []byte(`{"theme":"dark"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	fakeWSL(t, "Ubuntu\r\n", "Ubuntu\r\n", map[string]string{
		"Ubuntu": "home:/home/me\ndir:.claude\n",
	}, map[string]string{"Ubuntu": root})
	if ds := wslDistros(); len(ds) != 1 || ds[0].Name != "Ubuntu" {
		t.Fatalf("distros %+v", ds)
	}
	windows := filepath.Join(home, ".claude", "settings.json")
	if err := TuneApply(home, "claude", TuneCache, "", "1h"); err != nil {
		t.Fatal(err)
	}
	if v, ok := edit.GetJSON(filepath.Join(distro, "settings.json"), "promptCacheTtl"); !ok || v != "1h" {
		t.Fatalf("distro settings hold promptCacheTtl %q %v; want 1h", v, ok)
	}
	if _, err := os.Stat(windows); !os.IsNotExist(err) {
		t.Fatalf("the Windows settings were made too: %v", err)
	}
	kept := TuneKept(home, "claude")
	if len(kept) != 1 || kept[0].Knob != TuneCache || !kept[0].Setting.Ours || kept[0].Setting.Value != "1h" {
		t.Fatalf("kept %+v: want the cache 1h as magpie's", kept)
	}
	if err := TuneUndo(home, "claude", TuneCache, ""); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(strings.Fields(tuneFile(t, filepath.Join(distro, "settings.json"))), "")
	if got != `{"theme":"dark"}` {
		t.Fatalf("distro settings after undo: %s", got)
	}
	if kept := TuneKept(home, "claude"); len(kept) != 0 {
		t.Fatalf("kept after undo %+v", kept)
	}
}

// With a Claude Code on this machine as well, the card keeps writing this
// machine's, as it always did: the distro's settings are left alone.
func TestTuneClaudeHereStaysThisMachinesWithOneInstalled(t *testing.T) {
	home := tuneSandbox(t)
	path := filepath.Join(home, ".claude", "settings.json")
	tuneWrite(t, path, `{"theme":"dark"}`)
	root := t.TempDir()
	distro := filepath.Join(root, "home", "me", ".claude")
	if err := os.MkdirAll(distro, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(distro, "settings.json"), []byte(`{"theme":"dark"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	fakeWSL(t, "Ubuntu\r\n", "Ubuntu\r\n", map[string]string{
		"Ubuntu": "home:/home/me\ndir:.claude\n",
	}, map[string]string{"Ubuntu": root})
	if ds := wslDistros(); len(ds) != 1 || ds[0].Name != "Ubuntu" {
		t.Fatalf("distros %+v", ds)
	}
	if err := TuneApply(home, "claude", TuneCache, "", "1h"); err != nil {
		t.Fatal(err)
	}
	if v, ok := edit.GetJSON(path, "promptCacheTtl"); !ok || v != "1h" {
		t.Fatalf("this machine's settings hold promptCacheTtl %q %v; want 1h", v, ok)
	}
	if v, ok := edit.GetJSON(filepath.Join(distro, "settings.json"), "promptCacheTtl"); ok {
		t.Fatalf("the distro's settings were written too: %q", v)
	}
}
