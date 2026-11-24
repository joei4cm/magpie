package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/agent"
	"github.com/yetone/magpie/internal/provider"
)

// A route that starts the agents' catalog sync behind it answers only
// once the sync's round is over: a test's TempDir is removed the moment
// the test ends, and a round still parked then would land its
// stash.json in a folder already gone — the "directory not empty"
// cleanup race of #5243 in the gui package (#7689). The settle sits in
// afterCatalog, wrapped around the three routes that start the sync.
func TestProviderActionSettlesItsCatalogSync(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	p := provider.Provider{ID: "settle-test", Name: "Settle", Chat: "https://example.invalid/v1", Key: "primary", Keys: []provider.KeyAccount{{Key: "second"}}}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	providerRoutes(mux, nil)

	// Park every SyncCatalogSoon round: on a route that settles it,
	// ServeHTTP stays blocked until the round is let go; on the shape
	// before the fix, it returns with the round still parked.
	release, restore := agent.HoldCatalogSoon()
	defer restore()

	b, _ := json.Marshal(map[string]any{
		"id":           p.ID,
		"accountOrder": []string{provider.KeyID("second"), provider.KeyID("primary")},
	})
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/provider/arrange", strings.NewReader(string(b))))
		close(done)
	}()

	// A settled request must still be running while its round is parked;
	// give it a clear beat in which the old shape would already have
	// returned.
	select {
	case <-done:
		release()
		t.Fatalf("ServeHTTP returned with the sync round still parked")
	case <-time.After(400 * time.Millisecond):
	}

	// Let the round go: the settled request finishes now.
	release()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("ServeHTTP did not return once the round was released")
	}
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
