package gui

import (
	"os"
	"slices"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
)

// A routing group whose member is a video model the provider's chat picks
// leave out is ready on the Routing page, as the media MCP's generate_video
// already serves it (#8422). The member is marked ready with the provider's
// video model, and the group is not offered as an image model.
func TestGroupWithAVideoModelIsReady(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"chat-1"}}); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive("relay", "http://127.0.0.1:1/v1", []catalog.Model{{ID: "chat-1"}, {ID: "vid-1", Films: true}}); err != nil {
		t.Fatal(err)
	}
	if err := provider.SaveGroup(provider.Group{ID: "videos", Name: "Videos", Members: []string{"relay/vid-1"}}); err != nil {
		t.Fatal(err)
	}

	st := groupsState()
	i := slices.IndexFunc(st.Groups, func(g groupJSON) bool { return g.ID == "videos" })
	if i < 0 {
		t.Fatalf("group not in Routing state: %+v", st.Groups)
	}
	g := st.Groups[i]
	if !g.Ready {
		t.Fatalf("video-only group read as no member ready: %+v", g)
	}
	if len(g.Info) != 1 {
		t.Fatalf("group lists %d members, want 1", len(g.Info))
	}
	m := g.Info[0]
	if !m.Ready || m.Provider != "relay" || m.Model != "vid-1" {
		t.Fatalf("member shown as missing: %+v", m)
	}
	if slices.ContainsFunc(st.Drawers, func(m modelRef) bool { return m.ID == "relay/vid-1" }) {
		t.Fatalf("a video model offered as an image model: %+v", st.Drawers)
	}
	if slices.ContainsFunc(settingsState().ImageGenModels, func(m modelRef) bool { return m.ID == "group/videos" }) {
		t.Fatal("a video-only group offered as an image model")
	}
	// the editor offers the video model to pick, and says which it is
	j := slices.IndexFunc(st.Videomakers, func(m modelRef) bool { return m.ID == "relay/vid-1" })
	if j < 0 {
		t.Fatalf("the video model is not offered in the editor: %+v", st.Videomakers)
	}
	v := st.Videomakers[j]
	if v.Provider != "relay" || v.PName != "Relay" || v.Name == "" {
		t.Fatalf("the video model is offered without its provider: %+v", v)
	}
}

// A video model the user unticked in its provider's editor is left out of
// the editor's list, as an image model unticked is, but a group naming it
// still reads ready: the model makes its video all the same (#8422).
func TestGroupWithAnUntickedVideoModelIsReady(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"chat-1"}, HiddenVideomakers: []string{"vid-1"}}); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive("relay", "http://127.0.0.1:1/v1", []catalog.Model{{ID: "chat-1"}, {ID: "vid-1", Films: true}}); err != nil {
		t.Fatal(err)
	}

	st := groupsState()
	if slices.ContainsFunc(st.Videomakers, func(m modelRef) bool { return m.ID == "relay/vid-1" }) {
		t.Fatalf("an unticked video model offered in the editor: %+v", st.Videomakers)
	}

	if err := provider.SaveGroup(provider.Group{ID: "videos", Name: "Videos", Members: []string{"relay/vid-1"}}); err != nil {
		t.Fatal(err)
	}
	st = groupsState()
	i := slices.IndexFunc(st.Groups, func(g groupJSON) bool { return g.ID == "videos" })
	if i < 0 {
		t.Fatalf("group not in Routing state: %+v", st.Groups)
	}
	if !st.Groups[i].Ready {
		t.Fatalf("a group of an unticked video model read as no member ready: %+v", st.Groups[i])
	}
	// a group naming it keeps it in the editor's list, so its card reads it
	if !slices.ContainsFunc(st.Videomakers, func(m modelRef) bool { return m.ID == "relay/vid-1" }) {
		t.Fatalf("a video model a group names is not offered in the editor: %+v", st.Videomakers)
	}
}
