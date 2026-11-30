package gui

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/plugin"
	"github.com/yetone/magpie/internal/settings"
)

// #8282: a git plugin with an update waiting in plugin-updates.json had the
// sidebar say "3 个更新" while the Installed page had no update bar and no
// Update button: Head came only from GitHeadCached, which this process fills
// from /api/plugins/git, and an empty Head made gitBehind false. The page is
// told the commit the last look found, as the dot already is.
func TestPluginsStateShowsAGitUpdateFromTheLastLook(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	t.Setenv("MAGPIE_BUN", "")
	t.Setenv("PATH", "")
	write := func(path string, v any) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(v)
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const (
		spec = "github:example/magpie-pending"
		pkg  = "magpie-pending"
		have = "1234567"
		head = "89abcde"
	)
	dir := plugin.Dir()
	write(filepath.Join(dir, "package.json"), map[string]any{"dependencies": map[string]string{pkg: spec}})
	write(filepath.Join(dir, "node_modules", pkg, "package.json"), map[string]any{"name": pkg, "version": "0.1.0", "main": "index.js"})
	if err := os.WriteFile(filepath.Join(dir, "node_modules", pkg, ".bun-tag"), []byte("example-"+pkg+"-"+have), 0o644); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(settings.Dir(), "plugins.json"), map[string]any{"plugins": []map[string]any{{"spec": spec}}})
	write(filepath.Join(settings.Dir(), "plugin-updates.json"), map[string]any{
		"checked": "2026-11-30T03:18:11Z",
		"waiting": []map[string]any{{"spec": spec, "package": pkg, "version": have, "latest": head, "git": true}},
	})

	got := map[string]pluginEntryJSON{}
	for _, p := range pluginsState(context.Background(), nil).Plugins {
		got[p.Spec] = p
	}
	if p, ok := got[spec]; !ok || p.Commit != have || p.Head != head {
		t.Fatalf("the waiting git plugin: %+v, want commit %s and head %s", p, have, head)
	}
}
