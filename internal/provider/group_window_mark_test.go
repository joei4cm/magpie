package provider

import (
	"path/filepath"
	"slices"
	"testing"
)

// markHome is a sandbox with one relay whose own model ids keep the
// window mark ("x[1m]"), the mark Claude Code's ids carry and the API
// doesn't know, and one model listed without it.
func markHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	if err := Save(Provider{ID: "relay", Name: "Relay", Key: "k", Anthropic: "http://relay.invalid", BaseAPI: string(Anthropic), Unlisted: true,
		Models: []string{"anthropic.some-model[1m]", "some-model"}}); err != nil {
		t.Fatal(err)
	}
}

// A route's member naming a model the provider lists with the window
// mark in its id resolves to the model as the provider lists it: the mark
// taken off named a model the provider doesn't have, so the member read
// as no member ready while the gateway served it (#8400).
func TestResolveRouteKeepsTheModelAsWritten(t *testing.T) {
	markHome(t)
	p, m, ok := ResolveRoute("relay/anthropic.some-model[1m]")
	if !ok || p.ID != "relay" || m != "anthropic.some-model[1m]" {
		t.Errorf("ResolveRoute = %q %q %v, want relay anthropic.some-model[1m]", p.ID, m, ok)
	}
	// the model is one the user picked, not one they unticked
	if pid, ok := Unpicked("relay/anthropic.some-model[1m]"); ok {
		t.Errorf("Unpicked = %q %v, want the model picked", pid, ok)
	}
}

// Claude Code's spelling of a model carries the mark its API id doesn't
// have: the model the provider lists without the mark is the one asked
// for, as before (#8400).
// The exact-spelling lookup must not make a model available after the user
// removes it from a provider's picks.
func TestResolveRouteStillSkipsAnUnpickedMarkedModel(t *testing.T) {
	markHome(t)
	if err := Save(Provider{ID: "relay", Name: "Relay", Key: "k", Anthropic: "http://relay.invalid", BaseAPI: string(Anthropic), Unlisted: true,
		Models: []string{"some-model"}}); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := ResolveRoute("relay/anthropic.some-model[1m]"); ok {
		t.Error("ResolveRoute served a marked model the user removed from picks")
	}
	if pid, ok := Unpicked("relay/anthropic.some-model[1m]"); !ok || pid != "relay" {
		t.Errorf("Unpicked = %q %v, want relay true", pid, ok)
	}
}

func TestResolveRouteTakesTheMarkOffAListedModel(t *testing.T) {
	markHome(t)
	p, m, ok := ResolveRoute("relay/some-model[1m]")
	if !ok || p.ID != "relay" || m != "some-model" {
		t.Errorf("ResolveRoute = %q %q %v, want relay some-model", p.ID, m, ok)
	}
}

// A group of a member whose model id keeps the window mark is served, as
// the Routing page says of it: the group is in the agents' lists and the
// member reaches the provider's model as the provider lists it.
func TestGroupOfAModelWithTheWindowMarkIsServed(t *testing.T) {
	markHome(t)
	if err := SaveGroup(Group{ID: "mine", Name: "Mine", Members: []string{"relay/anthropic.some-model[1m]"}}); err != nil {
		t.Fatal(err)
	}
	if got := shownGroups("codex"); !slices.Contains(got, "mine") {
		t.Errorf("groups shown %v, want mine", got)
	}
	_, ms, ok := FallbackGroup("group/mine")
	if !ok || len(ms) != 1 || ms[0].Provider.ID != "relay" || ms[0].Model != "anthropic.some-model[1m]" {
		t.Errorf("FallbackGroup = %+v %v, want the relay's model as listed", ms, ok)
	}
}
