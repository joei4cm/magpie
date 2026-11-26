package agent

// DSH Desktop Beta (ai.deepseek.dsh.desktop.beta; the same community
// vendor's as DSH NEXT, github.com/anywhere-labs/dsh-desktop, dshdesktop.cn,
// in dsh-plugin-desktop-beta) is the beta channel of the stable DSH Desktop
// and is a shell around the same dsh — but on a home of its own, ~/.dsh-beta
// by default, so it isn't folded into the dsh row: it is one of its own,
// wired by dsh's code on that home (dshOn). Its data directory, profile
// state and choice record are NEXT's scheme by another name:
// data-directory.ts's defaultDataDirectory is ~/.dsh-beta, the choice is
// <appData>/DSH Desktop Beta/home/desktop-next-location.json, the variable
// is DSH_DESKTOP_NEXT_HOME as NEXT's, and the active profile is the home's
// desktop-next.json (dshAppProfile).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/gateway"
)

// dshbetaID is the row's id: a dsh on its own home, not dsh's and not the
// stable DSH Desktop's.
const dshbetaID = "dsh-beta"

// dshbetaProfile is the profile the app boots in the home dir: its
// desktop-next.json's active, or the desktop profile (dshAppProfile).
func dshbetaProfile(dir string) string { return dshAppProfile(dir) }

// dshbetaFile is the app's profile's patch list in its home dir. The app's
// initProfile writes each of the profile's files only where it is missing,
// as dsh's does: one magpie made before the app first opened is kept.
func dshbetaFile(dir string) string {
	return filepath.Join(dir, "profiles", dshbetaProfile(dir), "cordis.patch.yml")
}

// dshbetaUserData is the app's Electron userData folder, <config>/DSH
// Desktop Beta (dataDirectoryLocationRoot's appData name), which any first
// launch makes — the deb's and the AppImage's too, the latter no installer
// records. "" where the config folder can't be told.
func dshbetaUserData() string {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(cfg, "DSH Desktop Beta")
}

// dshbetaRan is whether the app is here for its own files to name a home:
// its build the installer records, or — on Linux, where an AppImage leaves
// no record an installer made — a folder a launch leaves (its userData or
// ~/.dsh-beta). A choice record, the variable or ~/.dsh-beta is a sign
// worth that look; with none there is nothing of the app's to find, and
// its build is never looked for without builds() (the serving round asks
// every 30 s, TestDshRoundWithoutDshBuildsNoCatalog). A record a beta that
// is gone left behind is not followed: the variable is shared with NEXT's,
// which may have set it for itself.
func dshbetaRan(row bool) bool {
	switch {
	case isDir(dshbetaUserData()):
		// a launch's own trace; on Linux it is all an AppImage leaves
		if linuxAppOS == "linux" {
			return true
		}
	case isDir(dshbetaDefault()):
		if linuxAppOS == "linux" {
			return true
		}
	case appdir.Getenv("DSH_DESKTOP_NEXT_HOME") != "":
		// the variable is a sign too, though NEXT shares it
	case row:
		// the row's own build looks for the installer in any case
	default:
		// nothing of the app's to find: no look at the installer
		return false
	}
	return (&Agent{ID: dshbetaID}).HasApp()
}

// dshbetaDefault is ~/.dsh-beta, the home the app keeps without a choice
// (defaultDataDirectory); "" where the home can't be told.
func dshbetaDefault() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".dsh-beta")
}

// dshbetaDir is the data directory the app runs dsh on where it is here:
// the chosen one in its desktop-next-location.json, else
// $DSH_DESKTOP_NEXT_HOME, else ~/.dsh-beta (readDataDirectory,
// dsh-plugin-desktop-beta/src/data-directory.ts). A choice or the
// variable is followed only when the app is here for it (dshbetaRan);
// ~/.dsh-beta, its own default, stands either way — a folder nothing
// made is not listed (Detected), and a round that finds no profiles in
// it does nothing.
func dshbetaDir(row bool) (string, bool) {
	if dshbetaRan(row) {
		if userData := dshbetaUserData(); userData != "" {
			var loc struct {
				Home string `json:"home"`
			}
			if b, err := os.ReadFile(filepath.Join(userData, "home", "desktop-next-location.json")); err == nil &&
				json.Unmarshal(b, &loc) == nil && loc.Home != "" && filepath.IsAbs(loc.Home) {
				return loc.Home, true
			}
		}
		if dir := appdir.Getenv("DSH_DESKTOP_NEXT_HOME"); dir != "" {
			return dir, true
		}
	}
	if home := dshbetaDefault(); home != "" {
		return home, true
	}
	return "", false
}

// dshbetaOwn is whether dir is a home of the beta's own to be written for:
// neither the CLI's, which dsh's own round has, nor one NEXT names — NEXT
// reads the same $DSH_DESKTOP_NEXT_HOME the beta does (data-directory.ts,
// both), so with both here they can run on one folder, and it is dsh's
// there. One home is one owner: dshApps notes it, and the round that writes
// it, as that one's.
func dshbetaOwn(dir string) bool {
	return dir != dshHome() && dir != dshNextWatched()
}

// dshbetaDataDir is dshbetaDir, "" when unknown, the app isn't here, or the
// folder is another app's, with the folder noted as DSH Desktop Beta's
// (dshApps) where it is its own: the routes written there are its models.
func dshbetaDataDir() string {
	dir, ok := dshbetaDir(false)
	if !ok || !dshbetaOwn(dir) {
		return ""
	}
	dshApps.Store(filepath.Clean(dir), dshbetaID)
	return dir
}

func dshbeta(home string) *Agent {
	dir, ok := dshbetaDir(true)
	if ok && dshbetaOwn(dir) {
		dshApps.Store(filepath.Clean(dir), dshbetaID)
	}
	// the app, installed on this machine; on Linux only the deb is looked
	// for — its AppImage leaves no installer record, and there the folders
	// its first launch makes (dshbetaRan) find it
	app := func() bool { return (&Agent{ID: dshbetaID}).HasApp() }
	if !ok {
		return &Agent{ID: dshbetaID, Name: "DSH Desktop Beta", Icon: "deepseek-color", detect: app}
	}
	fresh := func() string { return dshbetaFile(dir) }
	a := dshOn(here(home), dir, dshbetaID, fresh, func() string { return dshbetaProfile(dir) })
	a.ID, a.Name, a.Icon = dshbetaID, "DSH Desktop Beta", "deepseek-color"
	a.Aliases = []string{"dshbeta"}
	// its dsh answers as deepseek-harness's
	a.UA = []string{"deepseek-harness"}
	// no Bin: it is the app itself
	a.sign = func() bool { return app() || isDir(dir) }
	a.Notice = func() string {
		var notes []string
		if a.sign() && dshUnbooted(dshbetaFile(dir)) {
			notes = append(notes, noticeDshbetaUnopened.String())
		} else if len(dshProfiles(dir)) > 0 {
			notes = append(notes, noticeDsh1.String())
		} else if Running(`(^|/)dsh-desktop-beta( |$)`) {
			// dsh-desktop-beta is the app's Linux executable
			notes = append(notes, noticeDsh2.String())
		}
		if dshSearchesHere(dir) && !gateway.CanSearch() {
			notes = append(notes, noticeDsh3.String())
		}
		return strings.Join(notes, " ")
	}
	// what magpie made for an app never opened goes
	a.Restore = func() error { return dshTidyMade(dir, dshbetaFile(dir)) }
	return a
}

var (
	noticeDshbetaUnopened = newNotice("DSH Desktop Beta hasn't been opened yet: it starts on this the first time it opens.")
)
