package cli

import (
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
)

// The provider list names Free only, so a CLI user can tell why a
// provider exposes fewer models without opening the editor.
func TestProvidersSayFreeOnly(t *testing.T) {
	groupsHome(t)
	catalog.Changed = nil
	if err := provider.Save(provider.Provider{ID: "router", Name: "Router", Key: "k", Chat: "http://127.0.0.1:1/v1", FreeOnly: true}); err != nil {
		t.Fatal(err)
	}
	if err := provider.Save(provider.Provider{ID: "a", Name: "A", Key: "ka", Models: []string{"m"}, Chat: "http://127.0.0.1:1/v1"}); err != nil {
		t.Fatal(err)
	}
	catalog.Reset()
	t.Cleanup(catalog.Reset)

	out, err := printed(t, providers)
	if err != nil {
		t.Fatal(err)
	}
	if row := lineWith(out, "router"); !strings.Contains(row, "free only") {
		t.Fatalf("provider list did not say Free only: %q", row)
	}
	if row := lineWith(out, "a"); row == "" || strings.Contains(row, "free only") {
		t.Fatalf("ordinary provider row = %q", row)
	}

	out, err = printed(t, func() error { return providerCmd([]string{"provider", "router"}) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "free only") {
		t.Fatalf("provider detail did not say Free only:\n%s", out)
	}
}
