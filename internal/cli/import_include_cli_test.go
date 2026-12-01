package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// A relay's import link can carry its auto-include rules (#8462). They are
// shown before Add, and the first fetch takes every match, including the
// models past the default 24. A model the relay adds later is taken too, and
// one no rule matches stays out.
func TestImportIncludeTakesModelsPastTheDefault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	var mu sync.Mutex
	var listed []map[string]any
	for i := range 26 {
		listed = append(listed, map[string]any{"id": fmt.Sprintf("gpt-%02d", i), "object": "model", "owned_by": "relay"})
	}
	listed = append(listed, map[string]any{"id": "other-1", "object": "model", "owned_by": "relay"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		ms := append([]map[string]any(nil), listed...)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": ms})
	}))
	defer srv.Close()
	q := url.Values{
		"name":    {"Imported Relay"},
		"chat":    {srv.URL + "/v1"},
		"key":     {"sk-fixture-8462"},
		"include": {"gpt-*"},
	}
	link := "magpie://import?" + q.Encode()
	// the rule is shown before Add, with the key padded into a column
	out, err := said(t, func() error { return showProviderAsking(mustImport(t, link), false) })
	if err != nil {
		t.Fatal(err)
	}
	plain := regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(out, "")
	if !regexp.MustCompile(`include\s+gpt-\*`).MatchString(plain) {
		t.Fatalf("the preview doesn't show the rule:\n%s", out)
	}
	if _, err := said(t, func() error { return importCmd([]string{"-y", link}) }); err != nil {
		t.Fatal(err)
	}
	p, err := provider.Find("imported-relay")
	if err != nil {
		t.Fatal(err)
	}
	// every match is picked, past the 24 an agent's picker shows, and the
	// model no rule matches stays out
	if len(p.Models) != 26 {
		t.Fatalf("%d picked, want 26: %v", len(p.Models), p.Models)
	}
	if got := len(p.Exposed()); got != 26 {
		t.Fatalf("%d exposed, want 26", got)
	}
	if slices.Contains(p.Models, "other-1") {
		t.Fatalf("a model no rule matches was picked: %v", p.Models)
	}
	// a model the relay lists later is taken by the rule on the next fetch
	mu.Lock()
	listed = append(listed,
		map[string]any{"id": "gpt-new", "object": "model", "owned_by": "relay"},
		map[string]any{"id": "other-new", "object": "model", "owned_by": "relay"})
	mu.Unlock()
	if _, _, err := p.Refetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	p, _ = provider.Find(p.ID)
	if !slices.Contains(p.Models, "gpt-new") {
		t.Fatalf("a later listed match wasn't taken: %v", p.Models)
	}
	if slices.Contains(p.Models, "other-new") {
		t.Fatalf("a later listed model no rule matches was taken: %v", p.Models)
	}
}

func mustImport(t *testing.T, link string) provider.Provider {
	t.Helper()
	p, err := provider.ParseImport(link)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
