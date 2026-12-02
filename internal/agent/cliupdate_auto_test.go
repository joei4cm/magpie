package agent

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func checkUpdateOffer(t *testing.T, a *Agent, latest string, auto bool) {
	t.Helper()
	c, ok := a.CLI()
	if !ok || c.Latest != latest || c.Update == auto {
		t.Fatalf("CLI = %+v, %v, want latest %s and update offer %v", c, ok, latest, !auto)
	}
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var visible struct{ Auto bool }
	if err := json.Unmarshal(data, &visible); err != nil || visible.Auto != auto {
		t.Fatalf("CLI JSON = %s, want auto %v", data, auto)
	}
}

func TestGrokCLIUpdateOfferFollowsAutoUpdate(t *testing.T) {
	reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/stable" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintln(w, "1.0.50")
	}))
	old := grokReleases
	grokReleases = []string{reg.URL + "/"}
	t.Cleanup(func() { grokReleases = old; reg.Close(); latests = memo{} })
	latests = memo{}
	for _, c := range []struct {
		name, config, disable string
		auto                  bool
	}{
		{name: "default", auto: true},
		{name: "enabled", config: "[cli]\nauto_update = true\n", auto: true},
		{name: "disabled", config: "[cli]\nauto_update = false\n"},
		{name: "env disables", disable: " YES "},
		{name: "env false", disable: " off ", auto: true},
		{name: "invalid config", config: "[cli]\nauto_update = \"false\"\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			t.Setenv("PATH", t.TempDir())
			config := filepath.Join(home, "grok-settings")
			t.Setenv("GROK_HOME", config)
			t.Setenv("GROK_DISABLE_AUTOUPDATER", c.disable)
			file(t, filepath.Join(home, ".grok", "bin", exe("grok")), "stub")
			file(t, filepath.Join(home, ".grok", "config.toml"), "[cli]\nauto_update = false\n")
			if c.config != "" {
				file(t, filepath.Join(config, "config.toml"), c.config)
			}
			fakeCLIAutoVersion(t, "grok 1.0.46")
			checkUpdateOffer(t, grok(home), "1.0.50", c.auto)
		})
	}
}

func TestOpenCodeCLIUpdateOfferFollowsAutoUpdate(t *testing.T) {
	for _, c := range []struct {
		name, version, latest, config, jsonc, disable, notify string
		auto                                                  bool
	}{
		{name: "one before patch-only updates", version: "1.2.27", latest: "1.3.0", auto: true},
		{name: "one patch", version: "1.18.18", latest: "1.18.19", auto: true},
		{name: "one minor", version: "1.18.19", latest: "1.19.5"},
		{name: "one notification only release", version: "1.19.4", latest: "1.19.5", config: `{"autoupdate":true}`},
		{name: "one notify", version: "1.18.18", latest: "1.18.19", config: `{"autoupdate":"notify"}`},
		{name: "one off", version: "1.18.18", latest: "1.18.19", config: `{"autoupdate":false}`},
		{name: "one always notify flag", version: "1.18.18", latest: "1.18.19", notify: "1"},
		{name: "two default notify", version: "2.2.4", latest: "2.2.5"},
		{name: "two legacy setting", version: "2.2.4", latest: "2.2.5", config: `{"autoupdate":true}`, auto: true},
		{name: "two new setting", version: "2.2.4", latest: "2.2.5", config: `{"autoupdate":false,"update":"auto"}`, auto: true},
		{name: "two later JSONC wins", version: "2.2.4", latest: "2.2.5", config: `{"update":"auto"}`, jsonc: "{ // prefer a notice\n \"update\": \"notify\",\n}"},
		{name: "two disabled by env", version: "2.2.4", latest: "2.2.5", config: `{"update":"auto"}`, disable: "TRUE"},
	} {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			config := filepath.Join(home, "xdg", "opencode")
			t.Setenv("XDG_CONFIG_HOME", filepath.Dir(config))
			t.Setenv("OPENCODE_CONFIG_DIR", "")
			if strings.HasPrefix(c.version, "2.") {
				file(t, filepath.Join(config, "opencode.jsonc"), `{"update":"disable"}`)
				config = filepath.Join(home, "oc-custom")
				t.Setenv("OPENCODE_CONFIG_DIR", config)
			}
			t.Setenv("OPENCODE_DISABLE_AUTOUPDATE", c.disable)
			t.Setenv("OPENCODE_ALWAYS_NOTIFY_UPDATE", c.notify)
			if c.config != "" {
				file(t, filepath.Join(config, "opencode.json"), c.config)
			}
			if c.jsonc != "" {
				file(t, filepath.Join(config, "opencode.jsonc"), c.jsonc)
			}
			reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				pkg := cliSpecs["opencode"].line(c.version)
				if r.URL.Path != "/"+pkg+"/latest" {
					http.NotFound(w, r)
					return
				}
				fmt.Fprintf(w, `{"name":%q,"version":%q}`, pkg, c.latest)
			}))
			t.Cleanup(reg.Close)
			useRegistry(t, reg.URL)
			bin := file(t, filepath.Join(home, ".opencode", "bin", exe("opencode")), "stub")
			t.Setenv("PATH", filepath.Dir(bin))
			fakeCLIAutoVersion(t, "opencode "+c.version)
			checkUpdateOffer(t, &Agent{ID: "opencode", Name: "OpenCode", Bin: "opencode"}, c.latest, c.auto)
		})
	}
}

func fakeCLIAutoVersion(t *testing.T, version string) {
	t.Helper()
	old := runVersion
	runVersion = func(string) string { return version }
	versions, latests = memo{}, memo{}
	t.Cleanup(func() { runVersion = old; versions, latests = memo{}, memo{} })
}

func TestWSLCLIUpdateOfferUsesDistroConfig(t *testing.T) {
	opencodeRegistry(t)
	t.Setenv("OPENCODE_DISABLE_AUTOUPDATE", "1") // Windows' setting doesn't apply there
	root := t.TempDir()
	const bin = "/home/me/.opencode/bin/opencode"
	fakeWSL(t, "Ubuntu\n", "Ubuntu\n", map[string]string{
		"Ubuntu": "home:/home/me\ndir:.config/opencode\nbin:opencode " + bin + "\n",
	}, map[string]string{"Ubuntu": root})
	probe := wslRun
	version := "2.2.4"
	config := filepath.Join(root, "home", "me", "oc-settings", "opencode.json")
	file(t, config, `{"update":"auto"}`)
	file(t, filepath.Join(root, "home", "me", ".config", "opencode", "opencode.json"), `{"update":"disable"}`)
	wslRun = func(d time.Duration, args ...string) ([]byte, error) {
		if len(args) > 5 && args[0] == "-d" && args[1] == "Ubuntu" && args[5] == wslCLIScript {
			env := ""
			if args[4] == "-lc" {
				env = "env:OPENCODE_CONFIG_DIR=/home/me/oc-settings\n"
			}
			return []byte("bin:" + bin + "\nreal:" + bin + "\ncode:0\nver:" + version + "\n" + env), nil
		}
		return probe(d, args...)
	}
	wslProbes = memo{}
	t.Cleanup(func() { wslRun = probe; wslProbes = memo{} })
	a := &Agent{ID: "opencode@wsl:Ubuntu", Name: "OpenCode", WSL: "Ubuntu"}
	checkUpdateOffer(t, a, "2.2.5", true)
	file(t, config, `{"update":"notify"}`)
	checkUpdateOffer(t, a, "2.2.5", false)
	version = "1.19.4"
	wslProbes.forget("Ubuntu\x00opencode")
	checkUpdateOffer(t, a, "1.19.5", false)
	probeWithVersion := wslRun
	wslRun = func(d time.Duration, args ...string) ([]byte, error) {
		if len(args) > 7 && args[1] == "Ubuntu" && strings.Contains(args[5], "NONINTERACTIVE=1") {
			if args[4] != "-lc" || strings.Join(args[7:], " ") != "/usr/bin "+bin+" upgrade 1.19.5" {
				return nil, fmt.Errorf("wrong OpenCode 1 update: %q", args)
			}
			version = "1.19.5"
			return nil, nil
		}
		return probeWithVersion(d, args...)
	}
	if c, err := a.UpdateCLI(); err != nil || c.Version != "1.19.5" || c.Update {
		t.Fatalf("after distro update: %+v, %v", c, err)
	}
}

func TestWSLGrokCLIUpdateOfferUsesDistroConfig(t *testing.T) {
	reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/alpha" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintln(w, "1.0.51-alpha.2")
	}))
	old := grokReleases
	grokReleases = []string{reg.URL + "/"}
	t.Cleanup(func() { grokReleases = old; reg.Close(); latests = memo{} })
	latests = memo{}
	t.Setenv("GROK_DISABLE_AUTOUPDATER", "1")
	root := t.TempDir()
	const bin = "/home/me/.grok/bin/grok"
	fakeWSL(t, "Ubuntu\n", "Ubuntu\n", map[string]string{
		"Ubuntu": "home:/home/me\ndir:.grok\n",
	}, map[string]string{"Ubuntu": root})
	probe := wslRun
	config := filepath.Join(root, "home", "me", ".grok", "config.toml")
	file(t, config, "[cli]\nchannel = \"alpha\"\n")
	disabled := ""
	wslRun = func(d time.Duration, args ...string) ([]byte, error) {
		if len(args) > 5 && args[0] == "-d" && args[1] == "Ubuntu" && args[5] == wslCLIScript {
			env := ""
			if args[4] == "-lc" {
				env = "env:GROK_DISABLE_AUTOUPDATER=" + disabled + "\n"
			}
			return []byte("bin:" + bin + "\nreal:" + bin + "\ncode:0\nver:grok 1.0.46\n" + env), nil
		}
		return probe(d, args...)
	}
	wslProbes = memo{}
	t.Cleanup(func() { wslRun = probe; wslProbes = memo{} })
	a := &Agent{ID: "grok@wsl:Ubuntu", Name: "Grok Build", WSL: "Ubuntu"}
	checkUpdateOffer(t, a, "1.0.51-alpha.2", true)
	file(t, config, "[cli]\nchannel = \"alpha\"\nauto_update = false\n")
	checkUpdateOffer(t, a, "1.0.51-alpha.2", false)
	file(t, config, "[cli]\nchannel = \"alpha\"\nauto_update = true\n")
	disabled = "yes"
	wslProbes.forget("Ubuntu\x00grok")
	checkUpdateOffer(t, a, "1.0.51-alpha.2", false)
}
