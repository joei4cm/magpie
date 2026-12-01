package gui

import (
	"os"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// The Routing page read a group whose member's model id keeps the window
// mark ("x[1m]"), the mark Claude Code's ids carry and the API doesn't
// know, as one with no member ready, while the CLI and the gateway served
// it (#8400). The member is ready, and the model is the one the provider
// lists.
func TestGroupWithAModelThatKeepsTheWindowMarkIsReady(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Anthropic: "http://relay.invalid", BaseAPI: "anthropic", Unlisted: true,
		Models: []string{"anthropic.some-model[1m]", "some-model"}}); err != nil {
		t.Fatal(err)
	}
	if err := provider.SaveGroup(provider.Group{ID: "mine", Name: "Mine",
		Members: []string{"relay/anthropic.some-model[1m]"}}); err != nil {
		t.Fatal(err)
	}

	var g groupJSON
	for _, x := range groupsState().Groups {
		if x.ID == "mine" {
			g = x
		}
	}
	if g.ID == "" {
		t.Fatal("the group is not in the Routing page's state")
	}
	if !g.Ready {
		t.Error("the group is read as no member ready, want it ready")
	}
	if len(g.Info) != 1 {
		t.Fatalf("the group lists %d members, want 1", len(g.Info))
	}
	m := g.Info[0]
	if !m.Ready || m.Model != "anthropic.some-model[1m]" || m.Provider != "relay" {
		t.Errorf("member %+v, want it ready on relay's anthropic.some-model[1m]", m)
	}
}
