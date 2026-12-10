package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/filememo"
	"github.com/yetone/magpie/internal/gateway"
)

// desktopResealRig is a wired Claude Desktop running on a profile written
// before it started.
func desktopResealRig(t *testing.T) (*Agent, desktopPaths, *time.Time) {
	t.Helper()
	home := restartSandbox(t)
	root := filepath.Join(home, "Desktop")
	p := desktopPathsOf(filepath.Join(root, "Claude"), filepath.Join(root, "Claude-3p"))
	wasSets := desktopSetsHere
	desktopSetsHere = func() []desktopPaths { return []desktopPaths{p} }
	t.Cleanup(func() { desktopSetsHere = wasSets })
	a := claudeDesktop(home)
	if err := a.Field("provider").Set("magpie"); err != nil {
		t.Fatal(err)
	}
	restartOnWindows = true
	started := time.Now().Add(-time.Hour)
	winProcs = func(name string) []winProc {
		if !strings.EqualFold(name, "claude.exe") {
			return nil
		}
		return []winProc{{pid: 10, parent: 4, image: `C:\Users\test\AppData\Local\AnthropicClaude\claude.exe`, start: started}}
	}
	return a, p, &started
}

type desktopResealProfile struct {
	InferenceGatewayAPIKey string `json:"inferenceGatewayApiKey"`
	Other                  string `json:"other"`
	Provider               string `json:"inferenceProvider"`
	BaseURL                string `json:"inferenceGatewayBaseUrl"`
}

func desktopResealWrite(t *testing.T, path, key string) {
	t.Helper()
	b, err := json.Marshal(desktopResealProfile{InferenceGatewayAPIKey: key, Other: "kept", Provider: "gateway", BaseURL: gateway.URL()})
	if err != nil {
		t.Fatal(err)
	}
	desktopWrite(t, path, string(b))
	filememo.DropKind("bytes")
}

func desktopResealAgeFiles(t *testing.T, a *Agent) {
	t.Helper()
	files, _ := a.appReads()
	old := time.Now().Add(-time.Minute)
	for _, path := range files {
		if err := os.Chtimes(path, old, old); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

// Claude Desktop seals the same gateway key afresh at each start. The
// ciphertext changes, what Desktop reads does not, so AppBehind must not
// keep asking for a restart (#4848).
func TestClaudeDesktopResealedKeyIsNoChange(t *testing.T) {
	a, p, started := desktopResealRig(t)
	was := desktopOpenForRestart
	desktopOpenForRestart = func(k, v string) (string, bool) {
		switch v {
		case desktopSealed + "first ciphertext", desktopSealed + "second ciphertext":
			return "magpie-claude-desktop", true
		}
		return desktopOpen(k, v)
	}
	t.Cleanup(func() { desktopOpenForRestart = was })
	desktopResealWrite(t, p.prof, desktopSealed+"first ciphertext")
	desktopResealAgeFiles(t, a)
	first := a.AppBehind()
	if first == nil {
		t.Fatal("no Restart for Desktop started before the profile was written")
	}
	// Desktop quit and opened again, then sealed the same key differently.
	desktopResealWrite(t, p.prof, desktopSealed+"second ciphertext")
	*started = time.Now().Add(-10 * time.Second)
	if got := a.AppBehind(); got != nil {
		t.Fatalf("Desktop's resealed key still asks for a restart: %+v", got)
	}
}

// A different plaintext key is still a real change, even when both
// ciphertexts open through the same stand-in for a machine's DPAPI.
func TestAppBehindDifferentClaudeDesktopKeyIsChange(t *testing.T) {
	a, p, started := desktopResealRig(t)
	was := desktopOpenForRestart
	desktopOpenForRestart = func(k, v string) (string, bool) {
		switch strings.TrimSpace(v) {
		case desktopSealed + "first ciphertext":
			return "magpie-claude-desktop", true
		case desktopSealed + "second ciphertext":
			return "another-key", true
		}
		return desktopOpen(k, v)
	}
	t.Cleanup(func() { desktopOpenForRestart = was })
	desktopResealWrite(t, p.prof, desktopSealed+"first ciphertext")
	desktopResealAgeFiles(t, a)
	if a.AppBehind() == nil {
		t.Fatal("no Restart for Desktop started before the profile was written")
	}
	desktopResealWrite(t, p.prof, desktopSealed+"second ciphertext")
	*started = time.Now().Add(-10 * time.Second)
	if got := a.AppBehind(); got == nil {
		t.Fatal("a different gateway key did not ask Desktop to restart")
	}
}

// A ciphertext magpie cannot open is unknown. Its fixed placeholder must
// hide only the key, not another setting changed beside it (#4848).
func TestAppBehindUndecryptableClaudeDesktopKey(t *testing.T) {
	a, p, started := desktopResealRig(t)
	desktopResealWrite(t, p.prof, desktopForeignSeal)
	desktopResealAgeFiles(t, a)
	if a.AppBehind() == nil {
		t.Fatal("no Restart for Desktop started before the profile was written")
	}
	desktopResealWrite(t, p.prof, desktopSealed+"another unreadable ciphertext")
	*started = time.Now().Add(-10 * time.Second)
	if got := a.AppBehind(); got != nil {
		t.Fatalf("unreadable ciphertexts were hashed as different keys: %+v", got)
	}
	prof, err := os.ReadFile(p.prof)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(prof, &cfg); err != nil {
		t.Fatal(err)
	}
	cfg["other"] = "changed"
	b, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	desktopWrite(t, p.prof, string(b))
	filememo.DropKind("bytes")
	*started = time.Now().Add(-10 * time.Second)
	if got := a.AppBehind(); got == nil {
		t.Fatal("the placeholder hid a real profile change")
	}
}

// An imported profile for magpie's gateway is hashed by the same rule as
// magpie's own profile.
func TestClaudeDesktopResealKeepsImportedProfile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the bundle paths are built with filepath, so a Windows run spells them with \\ (#4115)")
	}
	home := restartSandbox(t)
	root := filepath.Join(home, "Desktop")
	p := desktopPathsOf(filepath.Join(root, "Claude"), filepath.Join(root, "Claude-3p"))
	wasSets := desktopSetsHere
	desktopSetsHere = func() []desktopPaths { return []desktopPaths{p} }
	t.Cleanup(func() { desktopSetsHere = wasSets })
	a := claudeDesktop(home)
	if err := a.Field("provider").Set("magpie"); err != nil {
		t.Fatal(err)
	}
	imported := filepath.Join(p.library, "imported.json")
	desktopResealWrite(t, imported, desktopSealed+"first ciphertext")
	desktopWrite(t, p.meta, `{"appliedId":"imported"}`)
	filememo.DropKind("bytes")
	if got := desktopAppliedGateway(p); got != imported {
		t.Fatalf("imported gateway profile not selected: %q", got)
	}
	desktopResealAgeFiles(t, a)
	apps := filepath.Join(home, "Applications")
	bundle := macApp(t, apps, "Claude.app", claudeDesktopApp.id, "Claude")
	restartOnMac = true
	appFolders = func() []string { return []string{apps} }
	exe := bundle + "/Contents/MacOS/Claude"
	started := time.Now().Add(-time.Hour)
	running = func(pat string) []runningProc {
		p := runningProc{time.Since(started), exe}
		if regexp.MustCompile(pat).MatchString(p.cmd) {
			return []runningProc{p}
		}
		return nil
	}
	if a.AppBehind() == nil {
		t.Fatal("no Restart for Desktop started before the imported profile was written")
	}
	desktopResealWrite(t, imported, desktopSealed+"second ciphertext")
	started = time.Now().Add(-10 * time.Second)
	if got := a.AppBehind(); got != nil {
		t.Fatalf("the imported profile's resealed key asks for a restart: %+v", got)
	}
}
