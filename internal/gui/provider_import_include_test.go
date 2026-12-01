package gui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// An import link's auto-include rules survive Add and Replace, and its first
// fetch takes every match, including those past the default 24 (#8462). A
// normal editor save still keeps the rules it doesn't show.
func TestProviderImportSaveTakesAutoInclude(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("APPDATA", filepath.Join(h, "AppData"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(h, ".data"))
	var mu sync.Mutex
	var listed []map[string]any
	for i := range 27 {
		listed = append(listed, map[string]any{"id": fmt.Sprintf("model-%02d", i), "object": "model", "owned_by": "relay"})
	}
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
	t.Cleanup(srv.Close)
	mux := http.NewServeMux()
	providerRoutes(mux, nil)
	post := func(path, body string) {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", path, strings.NewReader(body)))
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
	}
	find := func() *provider.Provider {
		t.Helper()
		p, err := provider.Find("relay")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	post("/api/provider/save", `{"id":"relay","name":"Relay","chat":"`+srv.URL+`/v1","key":"sk-a","autoInclude":["*"],"fromLink":true}`)
	if p := find(); !slices.Equal(p.AutoInclude, []string{"*"}) || len(p.Models) != 27 || len(p.Exposed()) != 27 {
		t.Fatalf("after import: rules %v, %d picked, %d exposed", p.AutoInclude, len(p.Models), len(p.Exposed()))
	}

	// The editor doesn't show these rules; its ordinary save keeps them.
	post("/api/provider/save", `{"id":"relay","from":"relay","name":"Relay 2","chat":"`+srv.URL+`/v1","key":"","models":["model-00","model-01","model-02"]}`)
	if p := find(); !slices.Equal(p.AutoInclude, []string{"*"}) || len(p.Models) != 3 {
		t.Fatalf("after editor save: rules %v, %d picked", p.AutoInclude, len(p.Models))
	}

	// Replace carries the link's rules even when the key is unchanged, and
	// asks the list once so a newly listed match is taken immediately.
	mu.Lock()
	listed = append(listed, map[string]any{"id": "gpt-new", "object": "model", "owned_by": "relay"})
	mu.Unlock()
	post("/api/provider/save", `{"id":"relay","from":"relay","name":"Relay 2","chat":"`+srv.URL+`/v1","key":"","autoInclude":["gpt-*"],"fromLink":true}`)
	if p := find(); !slices.Equal(p.AutoInclude, []string{"gpt-*"}) || !slices.Contains(p.Models, "gpt-new") {
		t.Fatalf("after replace: rules %v, picked %v", p.AutoInclude, p.Models)
	}

	mu.Lock()
	listed = append(listed, map[string]any{"id": "gpt-later", "object": "model", "owned_by": "relay"})
	mu.Unlock()
	post("/api/provider/models", `{"id":"relay","typed":true}`)
	if p := find(); !slices.Contains(p.Models, "gpt-later") {
		t.Fatalf("a later listed match wasn't taken: %v", p.Models)
	}
}

// A preset's editor is built from the preset, so an import's rules have to
// be copied onto it before the first save.
func TestProviderImportSavePresetKeepsAutoInclude(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	mux := http.NewServeMux()
	providerRoutes(mux, nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/provider/save", strings.NewReader(
		`{"preset":"deepseek","key":"sk-a","autoInclude":["*"],"listOff":true,"fromLink":true}`)))
	if w.Code != 200 {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	p, err := provider.Find("deepseek")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.AutoInclude, []string{"*"}) {
		t.Fatalf("preset rules %v", p.AutoInclude)
	}
}
