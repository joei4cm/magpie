package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// dshNextLocationRoot is the fixed folder DSH NEXT keeps its data-directory
// choice in, outside every data directory (dataDirectoryLocationRoot,
// dsh-desktop-next/src/data-directory.ts): <appData>/DSH NEXT/home.
func dshNextLocationRoot(t *testing.T) string {
	t.Helper()
	cfg, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(cfg, "DSH NEXT", "home")
}

// dshNextChoice writes the data directory chosen in the app:
// desktop-next-location.json's home. A body that isn't a choice is written
// as it is, for the cases that read as none.
func writeDshNextChoice(t *testing.T, body string) {
	t.Helper()
	root := dshNextLocationRoot(t)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	writeT(t, filepath.Join(root, "desktop-next-location.json"), body)
}

// dshNextState writes the home's desktop-next.json, which names the profile
// the app boots.
func dshNextState(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeT(t, filepath.Join(dir, "desktop-next.json"), body)
}

// dshNextChoiceJSON is a desktop-next-location.json naming home as the
// directory chosen in the app.
func dshNextChoiceJSON(t *testing.T, home string) string {
	t.Helper()
	b, err := json.Marshal(home)
	if err != nil {
		t.Fatal(err)
	}
	return `{"home":` + string(b) + `,"source":"desktop"}`
}

// tresgrosplan on X (#7764): a data directory chosen inside DSH NEXT, or
// named by $DSH_DESKTOP_NEXT_HOME, is where that app runs dsh, so it is the
// home magpie reads and keeps wired — the row's patch list, and the serving
// round's (dshHome). readDataDirectory (dsh-desktop-next/src/
// data-directory.ts) takes the choice, then the variable, then ~/.dsh, which
// the CLI and DeepSeek Harness Desktop read. With DSH NEXT not installed,
// neither the choice nor the variable moves their home.
func TestDshNextDataDirectory(t *testing.T) {
	judgeFor(t, "darwin")
	home, dir, apps, _ := dshOfficialHome(t)
	installApp(t, apps, "DSH NEXT.app", dshNextPlist)
	gone := func() *Agent {
		a := dsh(home)
		a.Bin = "magpie-test-gone-dsh"
		return a
	}
	profile := func(d string) string { return filepath.Join(d, "profiles", "desktop", "cordis.patch.yml") }
	wired := func(a *Agent) bool {
		b, err := os.ReadFile(a.Path)
		return err == nil && strings.Contains(string(b), "provider: "+dshRoute) &&
			strings.Contains(string(b), "apiKeyEnv: "+dshKeyRef)
	}
	if a := gone(); !a.Detected() {
		t.Fatal("DSH NEXT not found")
	}
	// no choice and no variable: ~/.dsh, as the CLI's — the one home the CLI
	// and NEXT share, so NEXT's watch names none of its own
	if a := gone(); a.Path != profile(dir) {
		t.Fatalf("the default home: %s, want %s", a.Path, profile(dir))
	}
	if home, ok := dshNextDir(); ok || dshNextWatched() != "" || dshHome() != dir {
		t.Fatalf("the shared home: next %s %v, watched %q, round home %s", home, ok, dshNextWatched(), dshHome())
	}
	// the variable, where there is no choice: the row and its own serving
	// round follow it, beside the CLI's home
	fromVar := filepath.Join(t.TempDir(), "next")
	t.Setenv("DSH_DESKTOP_NEXT_HOME", fromVar)
	if a := gone(); a.Path != profile(fromVar) {
		t.Fatalf("$DSH_DESKTOP_NEXT_HOME: %s", a.Path)
	}
	if home, ok := dshNextDir(); !ok || home != fromVar || dshNextWatched() != fromVar {
		t.Fatalf("$DSH_DESKTOP_NEXT_HOME: next %s %v, watched %q", home, ok, dshNextWatched())
	}
	// a choice in the app wins over the variable, and stands where the
	// variable is gone
	picked := filepath.Join(t.TempDir(), "models")
	writeDshNextChoice(t, dshNextChoiceJSON(t, picked))
	t.Setenv("DSH_DESKTOP_NEXT_HOME", "")
	a := gone()
	if a.Path != profile(picked) || dshNextWatched() != picked {
		t.Fatalf("the chosen folder: %s, watched %s", a.Path, dshNextWatched())
	}
	if err := a.Field("model").Set("magpie/deepseek/flash"); err != nil {
		t.Fatal(err)
	}
	if !wired(a) {
		t.Fatalf("the chosen folder's profile has no route:\n%s", readAll(t, a.Path))
	}
	// a record that is not a choice: a relative home, no home at all, or
	// bytes that aren't JSON — the fallback stands, never the record
	for _, body := range []string{`{"home":"models"}`, `{"home":""}`, `{}`, `null`, `{not json`} {
		writeDshNextChoice(t, body)
		if a := gone(); a.Path != profile(dir) {
			t.Fatalf("%s read as the home: %s", body, a.Path)
		}
	}
	// DSH NEXT gone, its build removed: a choice or a variable it left
	// behind moves no other app's home, and the CLI's $DSH_HOME stands —
	// except on Linux, where the userData an AppImage leaves is the only
	// trace of it at all, so what was left still answers for it.
	if err := os.RemoveAll(filepath.Join(apps, "DSH NEXT.app")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dshNextUserData()); err != nil {
		t.Fatal(err)
	}
	writeDshNextChoice(t, dshNextChoiceJSON(t, picked))
	t.Setenv("DSH_DESKTOP_NEXT_HOME", fromVar)
	own := filepath.Join(t.TempDir(), "cli")
	t.Setenv("DSH_HOME", own)
	if home, ok := dshNextDir(); ok && linuxAppOS != "linux" {
		t.Fatalf("a NEXT that is gone still read as running here: %s", home)
	}
	if linuxAppOS == "linux" {
		if a := gone(); a.Dir != picked {
			t.Fatalf("an AppImage's leftover record on Linux: home %s", a.Dir)
		}
	} else if a := gone(); dshHome() != own || a.Path != filepath.Join(own, "profiles", "web", "cordis.patch.yml") {
		t.Fatalf("without DSH NEXT: home %s, path %s", dshHome(), a.Path)
	}
}

// The profile DSH NEXT boots is its own: desktop-next.json's active
// (NextProfiles.active, dsh-desktop-next/src/profiles.ts), desktop where it
// names none. magpie writes the profile the app starts on, so a user who
// works in another one gets the routes there; a name the app wouldn't take
// is no choice of theirs.
func TestDshNextActiveProfile(t *testing.T) {
	judgeFor(t, "darwin")
	home, defaultDir, apps, _ := dshOfficialHome(t)
	installApp(t, apps, "DSH NEXT.app", dshNextPlist)
	mkdirT(t, dshNextUserData())
	t.Setenv("DSH_HOME", filepath.Join(t.TempDir(), "cli"))
	dshNextState(t, defaultDir, `{"version":1,"active":"work"}`)
	if a := dsh(home); a.Path != filepath.Join(defaultDir, "profiles", "work", "cordis.patch.yml") {
		t.Fatalf("default NEXT home: %s", a.Path)
	}
	picked := filepath.Join(t.TempDir(), "next")
	writeDshNextChoice(t, dshNextChoiceJSON(t, picked))
	gone := func() *Agent {
		a := dsh(home)
		a.Bin = "magpie-test-gone-dsh"
		return a
	}
	profile := func(name string) string {
		return filepath.Join(picked, "profiles", name, "cordis.patch.yml")
	}
	// no state yet: the desktop profile, as DeepSeek Harness Desktop's
	if a := gone(); a.Path != profile("desktop") {
		t.Fatalf("no state: %s, want %s", a.Path, profile("desktop"))
	}
	// another profile active: the routes are written there, where the app
	// reads them
	dshNextState(t, picked, `{"version":1,"active":"work"}`)
	a := gone()
	if a.Path != profile("work") {
		t.Fatalf("active work: %s, want %s", a.Path, profile("work"))
	}
	if err := a.Field("model").Set("magpie/deepseek/flash"); err != nil {
		t.Fatal(err)
	}
	if b := readAll(t, profile("work")); !strings.Contains(b, "provider: "+dshRoute) {
		t.Fatalf("the active profile has no route:\n%s", b)
	}
	if _, err := os.Stat(profile("desktop")); !os.IsNotExist(err) {
		t.Fatalf("the profile the app doesn't boot was written: %v", err)
	}
	// a name the app wouldn't take, or bytes that aren't its state, is the
	// desktop profile. Each is a home of its own with no profile yet: once
	// one exists, the row names that profile's patch list (dshOn), not the
	// one magpie would make.
	for _, body := range []string{`{"version":1,"active":"con"}`, `{"version":1,"active":""}`, `{"version":1,"active":"a b"}`, `{"version":1,"active":"` + strings.Repeat("x", 65) + `"}`, `{"active":"work"`, `null`} {
		fresh := filepath.Join(t.TempDir(), "next")
		writeDshNextChoice(t, dshNextChoiceJSON(t, fresh))
		dshNextState(t, fresh, body)
		if a := gone(); a.Path != filepath.Join(fresh, "profiles", "desktop", "cordis.patch.yml") {
			t.Fatalf("%s read as the profile: %s", body, a.Path)
		}
	}
	// With DSH NEXT gone — build and userData both removed — the state it
	// left behind is only read where the home still is: a CLI's $DSH_HOME
	// is its own, and a home of NEXT's with no active left is the desktop
	// profile's
	if err := os.RemoveAll(filepath.Join(apps, "DSH NEXT.app")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dshNextUserData()); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(t.TempDir(), "cli")
	t.Setenv("DSH_HOME", own)
	if a := gone(); a.Path != filepath.Join(own, "profiles", "web", "cordis.patch.yml") {
		t.Fatalf("without DSH NEXT: %s, want the web profile", a.Path)
	}
	// and one NEXT left behind that does still name it is followed no
	// longer
	dshNextState(t, own, `{"version":1,"active":"work"}`)
	if a := gone(); a.Path != filepath.Join(own, "profiles", "web", "cordis.patch.yml") {
		t.Fatalf("a leftover desktop-next.json moved the CLI's home: %s", a.Path)
	}
}

// readAll is p's bytes, for a message that says what was there.
func readAll(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		return err.Error()
	}
	return string(b)
}

// The profile a desktop app boots is its own. desktop-next.json is NEXT's
// file (NextProfiles, dsh-desktop-next/src/profiles.ts) and no other app on
// the home writes it: DeepSeek Harness Desktop boots profiles/desktop
// (resolveDesktopPaths) and the community's stable DSH Desktop keeps its
// selection in its own state.json (profile-manager.ts), so one a NEXT left
// in the home it shares with either moves neither of their rows.
func TestDshDesktopProfileIsItsOwnWithoutNext(t *testing.T) {
	judgeFor(t, "darwin")
	home, dir, apps, _ := dshOfficialHome(t)
	installApp(t, apps, "DeepSeek Harness.app", dshOfficialPlist)
	desktop := func() string { return filepath.Join(dir, "profiles", "desktop", "cordis.patch.yml") }
	work := func() string { return filepath.Join(dir, "profiles", "work", "cordis.patch.yml") }
	// a NEXT that ran on the home it shares with the app left its selection
	// there, and is gone now: build and userData both
	dshNextState(t, dir, `{"version":1,"active":"work"}`)
	a := dsh(home)
	if !a.Detected() {
		t.Fatal("DeepSeek Harness Desktop not found")
	}
	if a.Path != desktop() {
		t.Fatalf("a NEXT's leftover selection: %s, want %s", a.Path, desktop())
	}
	if err := a.Field("model").Set("magpie/deepseek/flash"); err != nil {
		t.Fatal(err)
	}
	if b := readAll(t, desktop()); !strings.Contains(b, "provider: "+dshRoute) {
		t.Fatalf("the desktop profile has no route:\n%s", b)
	}
	if _, err := os.Stat(work()); !os.IsNotExist(err) {
		t.Fatalf("the profile no app here boots was written: %v", err)
	}
	// with NEXT the app here, its own selection is the one read and written
	installApp(t, apps, "DSH NEXT.app", dshNextPlist)
	mkdirT(t, dshNextUserData())
	if err := os.RemoveAll(filepath.Join(dir, "profiles", "desktop")); err != nil {
		t.Fatal(err)
	}
	a = dsh(home)
	if err := a.Field("model").Set("magpie/deepseek/flash"); err != nil {
		t.Fatal(err)
	}
	if b := readAll(t, work()); !strings.Contains(b, "provider: "+dshRoute) {
		t.Fatalf("the active profile has no route:\n%s", b)
	}
	if _, err := os.Stat(desktop()); !os.IsNotExist(err) {
		t.Fatalf("the profile the app doesn't boot was written: %v", err)
	}
}

// NEXT and DSH Desktop Beta read the same $DSH_DESKTOP_NEXT_HOME
// (data-directory.ts, both of them), so with both here they can run on one
// folder. One home is one round and one owner: the round that writes there
// is dsh's, and the folder is not noted as the beta's, so the models
// written into it are the dsh row's.
func TestDshBetaSharesNextsVariableOneRound(t *testing.T) {
	judgeFor(t, "darwin")
	wasOS := linuxAppOS
	linuxAppOS = "darwin"
	t.Cleanup(func() { linuxAppOS = wasOS })
	home, _, apps, _ := dshOfficialHome(t)
	installApp(t, apps, "DSH NEXT.app", dshNextPlist)
	installApp(t, apps, "DSH Desktop Beta.app", dshBetaPlist)
	shared := filepath.Join(t.TempDir(), "shared")
	t.Setenv("DSH_DESKTOP_NEXT_HOME", shared)
	if got := dshNextWatched(); got != shared {
		t.Fatalf("NEXT's round: %s, want %s", got, shared)
	}
	if got := dshbetaDataDir(); got != "" {
		t.Fatalf("the beta took the home it shares with NEXT for its own: %s", got)
	}
	rounds := 0
	for _, r := range dshHomesRounds() {
		if r.home == nil || r.home() != shared {
			continue
		}
		rounds++
		if r.list != "dsh" {
			t.Fatalf("the shared home's round writes %s's models", r.list)
		}
	}
	if rounds != 1 {
		t.Fatalf("%d rounds on the home NEXT and the beta share", rounds)
	}
	// the beta's row still follows it there: its patch list is the home's
	if a := dshbeta(home); a.Dir != shared {
		t.Fatalf("the beta's row: %s, want %s", a.Dir, shared)
	}
}
