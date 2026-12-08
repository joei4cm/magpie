package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// asks is one request the fake Google was handed: its path, and the
// model its body named when it had one.
type asks struct {
	path  string
	model string
}

// vertexTestFake points Vertex AI, Google's token endpoint and IAM
// Credentials at a server that answers as Google's does at the two paths
// magpie may ask: a generateContent for bare at publishers/google, and
// Google's OpenAI-compatible chat completions for a partner model (its
// publisher/model id in the body). A chat completions for anything else
// — a body model whose part before the slash is no publisher, as
// `google-vertex/gemini-4-neon` is — gets the 404 for a publisher model
// that isn't there, the answer #9252 reports. Every request's path and
// model is recorded.
func vertexTestFake(t *testing.T, bare string) func() []asks {
	t.Helper()
	var mu sync.Mutex
	var asked []asks
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := asks{path: r.URL.Path}
		if b, err := io.ReadAll(r.Body); err == nil {
			var m struct {
				Model string `json:"model"`
			}
			if json.Unmarshal(b, &m) == nil {
				a.model = m.Model
			}
		}
		mu.Lock()
		asked = append(asked, a)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/token":
			io.WriteString(w, `{"access_token":"ya29.vertex-test","expires_in":3599,"scope":"https://www.googleapis.com/auth/cloud-platform","token_type":"Bearer"}`)
		case r.URL.Path == "/v1/projects/my-project/locations/global/publishers/google/models/"+bare+":generateContent":
			io.WriteString(w, `{"candidates":[{"content":{"role":"model","parts":[{"text":"Hi"}]},"finishReason":"MAX_TOKENS"}],"modelVersion":"`+bare+`"}`)
		case r.URL.Path == "/v1/projects/my-project/locations/global/endpoints/openapi/chat/completions" && strings.Contains(a.model, "-maas"):
			io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"Hi"}}]}`)
		default:
			http.Error(w, `{"error":{"code":404,"message":"Publisher model `+strings.TrimPrefix(r.URL.Path, "/v1")+` was not found or your project does not have access to it."}}`, http.StatusNotFound)
		}
	}))
	t.Cleanup(VertexForTest(srv.URL, srv.URL+"/token", srv.URL+"/iam"))
	return func() []asks {
		mu.Lock()
		defer mu.Unlock()
		return append([]asks(nil), asked...)
	}
}

// vertexTestProvider is Google Vertex AI as `magpie provider add
// google-vertex project=my-project …` keeps it, signed with gcloud's own
// credentials file, under the preset's own id (google-vertex).
func vertexTestProvider(t *testing.T) *Provider {
	t.Helper()
	vertexHome(t)
	// as `gcloud auth application-default login` writes it
	creds := filepath.Join(t.TempDir(), "application_default_credentials.json")
	if err := os.WriteFile(creds, []byte(`{"type":"authorized_user","client_id":"test.apps.googleusercontent.com","client_secret":"test-secret","refresh_token":"test-refresh-token"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Save(Provider{ID: VertexPreset, Preset: VertexPreset, Vertex: &Vertex{Project: "my-project", Credentials: creds}}); err != nil {
		t.Fatal(err)
	}
	p, err := Find(VertexPreset)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A model named as magpie's own lists it (`google-vertex/gemini-4-neon`,
// what every picker shows and what the reporter of #9252 gave `magpie
// provider test`) is asked for by the part of its name after the
// provider, as a real request is: on Vertex AI the part before the slash
// would be read as a publisher, and Google answered every such test 404
// for publishers/google-vertex/models/….
func TestProviderTestModelsVertexOwnPrefix(t *testing.T) {
	asked := vertexTestFake(t, "gemini-4-neon")
	p := vertexTestProvider(t)
	rs := p.TestModels(context.Background(), []string{"google-vertex/gemini-4-neon"})
	if len(rs) != 1 {
		t.Fatalf("%+v", rs)
	}
	r := rs[0]
	if !r.OK {
		t.Fatalf("google-vertex/gemini-4-neon: %+v", r)
	}
	if r.Protocol != Gemini {
		t.Errorf("protocol %q, want gemini", r.Protocol)
	}
	for _, a := range asked() {
		if strings.Contains(a.path, "google-vertex/gemini-4-neon") || strings.Contains(a.path, "publishers/google-vertex/") ||
			strings.Contains(a.model, "google-vertex/gemini-4-neon") {
			t.Errorf("asked %s with model %q: the provider's own id went upstream", a.path, a.model)
		}
	}
	if len(asked()) < 2 {
		t.Fatalf("asked %d requests, want the token and the model", len(asked()))
	}
}

// A partner model keeps its publisher id (deepseek-ai, on Google's
// OpenAI-compatible chat completions), the bare id asks as it did, and
// a prefix that isn't the provider's is no magpie id of its own.
func TestProviderTestModelsVertexPartnerAndBareKeepTheirNames(t *testing.T) {
	asked := vertexTestFake(t, "gemini-4-neon")
	p := vertexTestProvider(t)
	ctx := context.Background()
	for _, model := range []string{"deepseek-ai/deepseek-v4.1-flash-maas", "gemini-4-neon"} {
		rs := p.TestModels(ctx, []string{model})
		if len(rs) != 1 || !rs[0].OK {
			t.Errorf("%s: %+v", model, rs)
		}
	}
	var partner, gem bool
	for _, a := range asked() {
		switch {
		case strings.Contains(a.model, "deepseek-ai/deepseek-v4.1-flash-maas"):
			partner = true
			if !strings.HasSuffix(a.path, "/endpoints/openapi/chat/completions") {
				t.Errorf("the partner model was asked at %s", a.path)
			}
		case strings.HasSuffix(a.path, "publishers/google/models/gemini-4-neon:generateContent"):
			gem = true
		case a.path != "/token":
			t.Errorf("asked %s with model %q", a.path, a.model)
		}
	}
	if !partner || !gem {
		t.Fatalf("partner asked: %v, gemini asked: %v", partner, gem)
	}
}
