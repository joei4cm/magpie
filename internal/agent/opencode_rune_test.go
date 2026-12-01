package agent

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/yetone/magpie/internal/proc"
)

func TestOpenCodeRuneCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix executable permissions")
	}
	home, _ := cindyDetectHome(t)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("OPENCODE_CONFIG_DIR", "")
	oldOS, oldArch := runeOS, runeArch
	runeOS, runeArch = "darwin", "arm64"
	t.Cleanup(func() { runeOS, runeArch = oldOS, oldArch; proc.Forget() })
	root := filepath.Join(home, "Library", "Application Support", "rune-opencode", "cli")
	makeCLI := func(stage string, mode os.FileMode) string {
		t.Helper()
		p := filepath.Join(root, stage, "opencode-cli")
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("#!/bin/sh\nprintf 'opencode v0.0.0-dev-1375\\n'\n"), mode); err != nil {
			t.Fatal(err)
		}
		return p
	}
	makeCLI("0.0.0-dev-99-arm64", 0755)
	want := makeCLI("0.0.0-dev-1375-arm64", 0755)
	makeCLI("0.0.0-dev-9999-x64", 0755)
	makeCLI("0.0.0-dev-9999-arm64", 0644)
	proc.Forget()
	a := opencode(home, filepath.Join(home, ".config"))
	if !a.Detected() {
		t.Fatal("Rune CLI did not make OpenCode detected")
	}
	if held, known := a.cliHeld(); !held || !known {
		t.Fatalf("Rune CLI not held: %v, %v", held, known)
	}
	if got := a.BinPath(); got != want {
		t.Fatalf("BinPath = %q, want %q", got, want)
	}
	if got, _ := a.cliBin(); got != want {
		t.Fatalf("cliBin = %q, want %q", got, want)
	}

	pathBin := filepath.Join(t.TempDir(), "opencode")
	if err := os.WriteFile(pathBin, []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(pathBin))
	proc.Forget()
	if got := a.BinPath(); got != pathBin {
		t.Fatalf("PATH CLI = %q, want %q", got, pathBin)
	}
}
