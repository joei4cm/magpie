package gateway

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// #7444 (laolaola278-dev): a gateway key held to some models may use only
// those. A video request that names no model was made with the model
// magpie picks, and the key's hold was not asked about it: the request
// went on with a model the key was never given. It is made with a model
// the key may use now: the picked one while it may, else one of the video
// models it may, and refused when it may use none.
func TestVideoWithoutAModelIsHeldToTheKey(t *testing.T) {
	fresh(t)
	up := newOpenAIVideos(t)
	saveFetched(t, provider.Provider{ID: "studio", Name: "Studio", Chat: up.URL + "/v1", Key: "sk-studio"})
	saveFetched(t, provider.Provider{ID: "reel", Name: "Reel", Chat: up.URL + "/v1", Key: "sk-reel"})
	st := settings.Load()
	st.VideoGen = "reel/vid-1" // the model a request that names none picks
	if err := settings.Save(st); err != nil {
		t.Fatal(err)
	}
	keys, secrets := newCaller(t, "Studio", "Reel", "Other", "Free")
	for i, models := range [][]string{{"studio/*"}, {"reel/*"}, {"other/*"}} {
		if _, err := access.Update("models-key", access.Change{Key: keys[i].ID, Models: models}); err != nil {
			t.Fatal(err)
		}
	}
	h := New().Handler()
	post := func(secret, body string) (int, string) {
		t.Helper()
		code, _, raw := asKey(t, h, secret, "POST", "/v1/videos", body)
		return code, string(raw)
	}
	asked := func(since int, key string) bool {
		for _, line := range up.log()[since:] {
			if strings.Contains(line, "POST /v1/videos "+key) {
				return true
			}
		}
		return false
	}

	t.Run("a key of the studio is made with a model of the studio", func(t *testing.T) {
		before := len(up.log())
		code, raw := post(secrets[0], `{"prompt":"a cat on a fence"}`)
		if code != 200 {
			t.Fatalf("a video the key may use was refused: %d %s", code, raw)
		}
		if !asked(before, "sk-studio") {
			t.Fatalf("the video was not made with the studio: %v", up.log()[before:])
		}
		if asked(before, "sk-reel") {
			t.Fatalf("the video was made with the model the key may not use: %v", up.log()[before:])
		}
	})

	t.Run("a key of the reel is made with the picked model", func(t *testing.T) {
		before := len(up.log())
		code, raw := post(secrets[1], `{"prompt":"a cat on a fence"}`)
		if code != 200 {
			t.Fatalf("a video the key may use was refused: %d %s", code, raw)
		}
		if !asked(before, "sk-reel") {
			t.Fatalf("the video was not made with the reel: %v", up.log()[before:])
		}
	})

	t.Run("a key of no model here is refused", func(t *testing.T) {
		before := len(up.log())
		code, raw := post(secrets[2], `{"prompt":"a cat on a fence"}`)
		if code != 403 {
			t.Fatalf("a video the key may not use went as %d: %s", code, raw)
		}
		if !strings.Contains(raw, "may not use reel/vid-1") {
			t.Fatalf("the 403 does not name the model: %s", raw)
		}
		if asked(before, "sk-reel") || asked(before, "sk-studio") {
			t.Fatalf("a video was made for a key that may not use one: %v", up.log()[before:])
		}
	})

	t.Run("a key held to no model is made with the picked model", func(t *testing.T) {
		before := len(up.log())
		code, raw := post(secrets[3], `{"prompt":"a cat on a fence"}`)
		if code != 200 {
			t.Fatalf("a video of a key held to no model was refused: %d %s", code, raw)
		}
		if !asked(before, "sk-reel") {
			t.Fatalf("the video was not made with the picked model: %v", up.log()[before:])
		}
	})

	t.Run("a named model the key may not use is refused", func(t *testing.T) {
		before := len(up.log())
		code, raw := post(secrets[0], `{"model":"reel/vid-1","prompt":"a cat on a fence"}`)
		if code != 403 || !strings.Contains(raw, "may not use reel/vid-1") {
			t.Fatalf("a named model the key may not use went as %d: %s", code, raw)
		}
		if asked(before, "sk-reel") {
			t.Fatalf("the video was made with the model the key may not use: %v", up.log()[before:])
		}
	})
}

// #7444's sibling: an image request that names no model is held to the
// key as a video's is: it is drawn with a model the key may use, and
// refused when it may use none.
func TestImageWithoutAModelIsHeldToTheKey(t *testing.T) {
	fresh(t)
	e := &easel{}
	up := httptest.NewServer(e)
	t.Cleanup(up.Close)
	for _, p := range []provider.Provider{
		{ID: "art", Name: "Art", Chat: up.URL + "/v1", Key: "key", Models: []string{"gpt-image-1"}},
		{ID: "deco", Name: "Deco", Chat: up.URL + "/v1", Key: "key", Models: []string{"gpt-image-2"}},
	} {
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	st := settings.Load()
	st.ImageGen = "deco/gpt-image-2" // the model a request that names none picks
	if err := settings.Save(st); err != nil {
		t.Fatal(err)
	}
	keys, secrets := newCaller(t, "Art", "Other")
	for i, models := range [][]string{{"art/*"}, {"other/*"}} {
		if _, err := access.Update("models-key", access.Change{Key: keys[i].ID, Models: models}); err != nil {
			t.Fatal(err)
		}
	}
	s := New()
	post := func(secret string) (int, imagesAnswer, string) {
		t.Helper()
		r := httptest.NewRequest("POST", "/v1/images/generations", strings.NewReader(`{"prompt":"a magpie"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+secret)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		var a imagesAnswer
		json.Unmarshal(w.Body.Bytes(), &a)
		return w.Code, a, w.Body.String()
	}

	t.Run("a key of the art is drawn with a model of the art", func(t *testing.T) {
		before := len(e.got("/v1/images/generations"))
		code, answer, raw := post(secrets[0])
		if code != 200 {
			t.Fatalf("an image the key may use was refused: %d %s", code, raw)
		}
		if answer.Model != "art/gpt-image-1" {
			t.Fatalf("the image was drawn with %q, not a model of the art", answer.Model)
		}
		if len(e.got("/v1/images/generations")) != before+1 {
			t.Fatalf("the image was drawn more than once: %v", e.got("/v1/images/generations"))
		}
	})

	t.Run("a key of no model here is refused", func(t *testing.T) {
		before := len(e.got("/v1/images/generations"))
		code, _, raw := post(secrets[1])
		if code != 403 {
			t.Fatalf("an image the key may not use went as %d: %s", code, raw)
		}
		if !strings.Contains(raw, "may not use deco/gpt-image-2") {
			t.Fatalf("the 403 does not name the model: %s", raw)
		}
		if len(e.got("/v1/images/generations")) != before {
			t.Fatalf("an image was drawn for a key that may not use one: %v", e.got("/v1/images/generations"))
		}
	})
}
