package agent

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/tidwall/jsonc"
	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/edit"
	"github.com/yetone/magpie/internal/filememo"
)

// cliUpdateConfig reads settings in the same environment as the installed CLI.
// For a WSL agent the paths and variables come from its running distro.
type cliUpdateConfig struct {
	home string
	env  func(string) string
	wsl  distro
}

func hostCLIUpdateConfig() cliUpdateConfig {
	home, _ := os.UserHomeDir()
	return cliUpdateConfig{home: home, env: appdir.Getenv}
}

func (c cliUpdateConfig) join(parts ...string) string {
	if c.wsl.Name != "" {
		return path.Join(parts...)
	}
	return filepath.Join(parts...)
}

func (c cliUpdateConfig) open(p string) (string, error) {
	if c.wsl.Name == "" {
		return p, nil
	}
	if c.wsl.Root == "" {
		return "", fs.ErrInvalid
	}
	return c.wsl.open(c.wsl.where(p))
}

func (c cliUpdateConfig) dir(env, fallback string) string {
	dir := c.env(env)
	if c.wsl.Name != "" && !path.IsAbs(dir) {
		return fallback
	}
	if dir == "" {
		return fallback
	}
	return dir
}

func (c cliUpdateConfig) grokHome() string {
	return c.dir("GROK_HOME", c.join(c.home, ".grok"))
}

// Grok Build checks [cli].auto_update at launch, with a default of true
// (xai-grok-update's check_update_background). The pager can disable it
// separately with GROK_DISABLE_AUTOUPDATER.
func grokAutoUpdate(via, _, _ string, c cliUpdateConfig) bool {
	if via != "self" || c.home == "" {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(c.env("GROK_DISABLE_AUTOUPDATER"))) {
	case "", "0", "false", "off", "no":
	default:
		return false
	}
	for _, name := range []string{"config.toml", "managed_config.toml"} {
		file, err := c.open(c.join(c.grokHome(), name))
		if err != nil {
			return false
		}
		auto, err := filememo.ReadNow("grok CLI auto-update", file, func(b []byte) (*bool, error) {
			var cfg struct {
				CLI struct {
					AutoUpdate *bool `toml:"auto_update"`
				} `toml:"cli"`
			}
			err := toml.Unmarshal(edit.TrimBOM(b), &cfg)
			return cfg.CLI.AutoUpdate, err
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false
		}
		if auto != nil {
			return *auto
		}
	}
	return true
}

func openCodeFlag(value string) bool {
	return value == "1" || strings.EqualFold(value, "true")
}

// OpenCode 1's cli/upgrade.ts reads its global config. Starting at 1.3 it
// only installs patches automatically, and starting at 1.19 it only notifies.
// OpenCode 2's services/updater.ts reads update (or the old autoupdate) from
// the global config directory. With no policy set it only notifies.
func openCodeAutoUpdate(via, version, latest string, c cliUpdateConfig) bool {
	if c.home == "" || openCodeFlag(c.env("OPENCODE_DISABLE_AUTOUPDATE")) {
		return false
	}
	major, _, _ := strings.Cut(version, ".")
	var auto bool
	base := c.dir("XDG_CONFIG_HOME", c.join(c.home, ".config"))
	dir := c.join(base, "opencode")
	switch major {
	case "1":
		if !Newer("1.19.0", version) || openCodeFlag(c.env("OPENCODE_ALWAYS_NOTIFY_UPDATE")) {
			return false
		}
		if !Newer("1.3.0", version) {
			line := func(v string) string {
				major, rest, _ := strings.Cut(v, ".")
				minor, _, _ := strings.Cut(rest, ".")
				return major + "." + minor
			}
			if line(version) != line(latest) {
				return false
			}
		}
		auto = true
	case "2":
		if via == "brew" && Newer("2.0.10", version) {
			return false // older OpenCode 2 updaters cannot update a Homebrew install
		}
		dir = c.dir("OPENCODE_CONFIG_DIR", dir)
	default:
		return false
	}
	for _, name := range []string{"config.json", "opencode.json", "opencode.jsonc"} {
		file, err := c.open(c.join(dir, name))
		if err != nil {
			return false
		}
		policy, err := openCodeUpdatePolicy(file, major == "2")
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			// A failed read cannot establish which updater is active.
			return false
		}
		if policy != "" {
			auto = policy == "auto"
		}
	}
	return auto
}

func openCodeUpdatePolicy(file string, v2 bool) (string, error) {
	kind := "OpenCode 1 CLI auto-update"
	if v2 {
		kind = "OpenCode 2 CLI auto-update"
	}
	return filememo.ReadNow(kind, file, func(b []byte) (string, error) {
		var cfg map[string]json.RawMessage
		if err := json.Unmarshal(jsonc.ToJSON(edit.TrimBOM(b)), &cfg); err != nil {
			if v2 { // OpenCode 2 ignores a file it cannot parse.
				return "", nil
			}
			return "", err
		}
		if raw, ok := cfg["update"]; v2 && ok {
			var mode string
			if json.Unmarshal(raw, &mode) == nil && (mode == "auto" || mode == "notify" || mode == "disable") {
				return mode, nil
			}
			return "", nil
		}
		switch string(cfg["autoupdate"]) {
		case "true":
			return "auto", nil
		case "false":
			return "disable", nil
		}
		var mode string
		if json.Unmarshal(cfg["autoupdate"], &mode) == nil && mode == "notify" {
			return mode, nil
		}
		return "", nil
	})
}
