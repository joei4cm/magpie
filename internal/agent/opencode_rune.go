package agent

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Tests can exercise macOS discovery without changing the host OS.
var runeOS, runeArch = runtime.GOOS, runtime.GOARCH

// runeOpenCodeCLI finds the staged CLI of OpenCode Rune on macOS. The app
// stages a version and architecture per directory and may keep the running
// server's older version as well. A normal installation found on PATH wins.
func runeOpenCodeCLI(home, arch string) string {
	if arch == "amd64" {
		arch = "x64" // Electron's process.arch
	}
	if arch != "arm64" && arch != "x64" {
		return ""
	}
	root := filepath.Join(home, "Library", "Application Support", "rune-opencode", "cli")
	entries, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	var best, version string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		v, ok := strings.CutSuffix(entry.Name(), "-"+arch)
		if !ok {
			continue
		}
		// Newer compares prerelease components numerically when separated by
		// dots; Rune uses dev-1375 as well as ordinary semver prereleases.
		base, pre, hasPre := strings.Cut(v, "-")
		if hasPre {
			v = base + "-" + strings.ReplaceAll(pre, "-", ".")
		}
		if parseVersion(v) != v {
			continue
		}
		bin := filepath.Join(root, entry.Name(), "opencode-cli")
		info, err := os.Stat(bin)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
			continue
		}
		if best == "" || Newer(v, version) {
			best, version = bin, v
		}
	}
	return best
}
