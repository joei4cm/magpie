package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// dshBetaPlist is the Info.plist of DSH Desktop Beta 2.0.24-beta.2's macOS
// build, NEXT's by its own appId, name and version (its package.json's
// build.appId ai.deepseek.dsh.desktop.beta).
var dshBetaPlist = strings.NewReplacer(
	"ai.deepseek.dsh.desktop.next", "ai.deepseek.dsh.desktop.beta",
	"DSH NEXT", "DSH Desktop Beta", "2.0.24-next", "2.0.24-beta.2").Replace(dshNextPlist)

// dshBetaLocationRoot is the fixed folder the app keeps its data-directory
// choice in (dataDirectoryLocationRoot, dsh-plugin-desktop-beta/src/
// data-directory.ts): <appData>/DSH Desktop Beta/home.
func dshBetaLocationRoot(t *testing.T) string {
	t.Helper()
	cfg, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(cfg, "DSH Desktop Beta", "home")
}

// writeDshBetaChoice writes the data directory chosen in the app:
// desktop-next-location.json's home.
func writeDshBetaChoice(t *testing.T, body string) {
	t.Helper()
	root := dshBetaLocationRoot(t)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	writeT(t, filepath.Join(root, "desktop-next-location.json"), body)
}

// #7764: DSH Desktop Beta is folded into nothing of dsh's — its home is its
// own, ~/.dsh-beta by default (defaultDataDirectory, dsh-plugin-desktop-
// beta/src/data-directory.ts), and it keeps NEXT's scheme for the rest: a
// data directory chosen in the app wins, $DSH_DESKTOP_NEXT_HOME applies
// where none is chosen, and desktop-next.json names the profile it boots.
// Its row is wired by dsh's code on that home (dshbeta); the deb is looked
// for, and an AppImage, which no installer records, is found by the folders
// its first launch makes — its userData or ~/.dsh-beta.
func TestDshBetaHome(t *testing.T) {
	judgeFor(t, "darwin")
	wasOS := linuxAppOS
	linuxAppOS = "darwin"
	t.Cleanup(func() { linuxAppOS = wasOS })
	home, _, apps, _ := dshOfficialHome(t)
	installApp(t, apps, "DSH Desktop Beta.app", dshBetaPlist)
	betaDir := filepath.Join(home, ".dsh-beta")
	profile := func(d, name string) string {
		return filepath.Join(d, "profiles", name, "cordis.patch.yml")
	}
	beta := func() *Agent { return dshbeta(home) }
	gone := func() *Agent {
		a := dsh(home)
		a.Bin = "magpie-test-gone-dsh"
		return a
	}
	if a := beta(); !a.Detected() {
		t.Fatal("DSH Desktop Beta not found")
	}
	if a := beta(); a.Path != profile(betaDir, "desktop") {
		t.Fatalf("the default home: %s, want %s", a.Path, profile(betaDir, "desktop"))
	}
	// the beta is not dsh's app: the dsh row doesn't list the beta's build
	if a := gone(); a.Detected() {
		t.Fatalf("the beta taken for dsh's app: %s", a.Path)
	}
	// the variable, where there is no choice
	fromVar := filepath.Join(t.TempDir(), "beta")
	t.Setenv("DSH_DESKTOP_NEXT_HOME", fromVar)
	if a := beta(); a.Path != profile(fromVar, "desktop") {
		t.Fatalf("$DSH_DESKTOP_NEXT_HOME: %s", a.Path)
	}
	// a choice in the app wins over the variable
	picked := filepath.Join(t.TempDir(), "picked")
	writeDshBetaChoice(t, dshNextChoiceJSON(t, picked))
	t.Setenv("DSH_DESKTOP_NEXT_HOME", "")
	if a := beta(); a.Path != profile(picked, "desktop") {
		t.Fatalf("the chosen folder: %s", a.Path)
	}
	// and the serving round keeps it wired as its own home
	if got := dshbetaDataDir(); got != picked {
		t.Fatalf("the round's home %s, want %s", got, picked)
	}
	if !DshAppHome(picked) {
		t.Fatal("the beta's home not marked as an app's own (dshApps)")
	}
	// the profile its desktop-next.json names active is the one written
	dshNextState(t, picked, `{"version":1,"active":"work"}`)
	a := beta()
	if a.Path != profile(picked, "work") {
		t.Fatalf("active work: %s, want %s", a.Path, profile(picked, "work"))
	}
	if err := a.Field("model").Set("magpie/deepseek/flash"); err != nil {
		t.Fatal(err)
	}
	if b := readAll(t, profile(picked, "work")); !strings.Contains(b, "provider: "+dshRoute) {
		t.Fatalf("the active profile has no route:\n%s", b)
	}
	// what a launch left still finds the row on Linux, where an AppImage
	// leaves no installer record: its userData or ~/.dsh-beta. On a Mac the
	// build is gone with it, so the folders alone say nothing — an app
	// removed by hand is uninstalled, and the row drops out
	if err := os.RemoveAll(filepath.Join(apps, "DSH Desktop Beta.app")); err != nil {
		t.Fatal(err)
	}
	if a := beta(); a.Detected() {
		t.Fatalf("a removed app read by its userData alone: %s", a.Path)
	}
	linuxAppOS = "linux"
	if a := beta(); !a.Detected() || a.Path != profile(picked, "work") {
		t.Fatalf("an AppImage's folders on Linux: detected %v, path %s", a.Detected(), a.Path)
	}
	// gone for good — userData too, its choice record with it: ~/.dsh-beta
	// still names it
	if err := os.RemoveAll(dshbetaUserData()); err != nil {
		t.Fatal(err)
	}
	writeT(t, profile(betaDir, "desktop"), "[]\n")
	if a := beta(); !a.Detected() || a.Path != profile(betaDir, "desktop") {
		t.Fatalf("~/.dsh-beta left: detected %v, path %s", a.Detected(), a.Path)
	}
	// nothing of it left, and no build: not listed, even with the
	// variable — which a NEXT might have set for itself — naming a
	// folder; the row's home stands at the default it keeps, hidden
	if err := os.RemoveAll(betaDir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DSH_DESKTOP_NEXT_HOME", fromVar)
	if a := beta(); a.Detected() || a.Dir != betaDir {
		t.Fatalf("the variable alone read as the beta: detected %v, home %s", a.Detected(), a.Dir)
	}
}

// dshbeta's home is its own round: a dsh home of NEXT's isn't read as the
// beta's, and the beta's is marked an app's own so the dsh row's target
// skips it (DshAppHome).
func TestDshBetaKeepsItsOwnHome(t *testing.T) {
	judgeFor(t, "darwin")
	wasOS := linuxAppOS
	linuxAppOS = "darwin"
	t.Cleanup(func() { linuxAppOS = wasOS })
	home, dir, apps, _ := dshOfficialHome(t)
	installApp(t, apps, "DSH Desktop Beta.app", dshBetaPlist)
	writeT(t, filepath.Join(dir, "profiles", "desktop", "cordis.patch.yml"), "[]\n")
	betaDir := filepath.Join(home, ".dsh-beta")
	writeT(t, filepath.Join(betaDir, "profiles", "desktop", "cordis.patch.yml"), "[]\n")
	dshbeta(home) // built, its home is marked an app's own
	if DshAppHome(dir) {
		t.Fatal("dsh's own home read as an app's")
	}
	if !DshAppHome(betaDir) {
		t.Fatal("the beta's home not known as an app's own")
	}
}
