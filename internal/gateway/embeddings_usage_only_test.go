package gateway

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
)

// usageOnlyShelf is the library vendor saved with Select none (#1818), its
// fetched list holding a chat model, an embedding model and a reranker.
func usageOnlyShelf(t *testing.T) (*Server, *library) {
	t.Helper()
	fresh(t)
	l := &library{}
	up := httptest.NewServer(l)
	t.Cleanup(up.Close)
	p := provider.Provider{ID: "lib", Name: "Lib", Chat: up.URL + "/v1", Key: "key", NoModels: true}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive("lib", p.Chat, []catalog.Model{{ID: "chat-model"},
		{ID: "embed-1", Serves: catalog.ServesEmbedding}, {ID: "rerank-1", Serves: catalog.ServesRerank}}); err != nil {
		t.Fatal(err)
	}
	return New(), l
}

// Select none picks among a provider's chat models, which its embedding
// and rerank models are never among: asked by the "provider/model" id
// /v1/models?kind=embedding,rerank lists them by, they are served. By the
// bare id they stay none of the provider's, so it joins no auto group and
// no chat goes to it.
func TestUsageOnlyServesRetrievalByItsFullID(t *testing.T) {
	s, l := usageOnlyShelf(t)
	listed := ""
	for _, o := range append(retrievalObjects(httptest.NewRequest("GET", "/v1/models", nil), catalog.ServesEmbedding),
		retrievalObjects(httptest.NewRequest("GET", "/v1/models", nil), catalog.ServesRerank)...) {
		listed += o["id"].(string) + " "
	}
	if !strings.Contains(listed, "lib/embed-1") || !strings.Contains(listed, "lib/rerank-1") {
		t.Fatalf("the list lacks the models it is asked by: %q", listed)
	}
	if code, raw := postRetrieval(t, s, "/v1/embeddings", `{"model":"lib/embed-1","input":"hi"}`); code != 200 || !strings.Contains(raw, `"embedding":[0.1,-0.2]`) {
		t.Fatalf("embeddings by full id: %d %s", code, raw)
	}
	if sent := l.got("/v1/embeddings"); len(sent) != 1 || !strings.Contains(sent[0], `"model":"embed-1"`) {
		t.Fatalf("vendor was sent %v", sent)
	}
	if code, raw := postRetrieval(t, s, "/v1/rerank", `{"model":"lib/rerank-1","query":"magpie","documents":["a crow","a magpie"]}`); code != 200 || !strings.Contains(raw, `"relevance_score":0.9`) {
		t.Fatalf("rerank by full id: %d %s", code, raw)
	}
	if code, raw := postRetrieval(t, s, "/v1/embeddings", `{"model":"embed-1","input":"hi"}`); code != 404 {
		t.Fatalf("bare id: %d %s", code, raw)
	}
	if _, ms, ok := provider.KindGroup(catalog.ServesEmbedding, "embed-1", servesKind(catalog.ServesEmbedding)); ok {
		t.Fatalf("auto group has %v", ms)
	}
	if _, _, ok := provider.Resolve("lib/chat-model"); ok {
		t.Fatal("a chat model of Select none resolves")
	}
	if n := len(l.got("/v1/embeddings")); n != 1 {
		t.Fatalf("vendor asked %d times, want 1", n)
	}
}

// A model of a provider with Select none named by its full id on another
// API than its own stays refused: the full id serves only what the
// provider's list says it is.
func TestUsageOnlyFullIDOnlyOnItsOwnAPI(t *testing.T) {
	usageOnlyShelf(t)
	for _, c := range []struct{ id, kind string }{
		{"lib/chat-model", catalog.ServesEmbedding},
		{"lib/rerank-1", catalog.ServesEmbedding},
		{"lib/embed-1", catalog.ServesRerank},
		{"lib/embed-1", kindDecision},
	} {
		if p, m, ok := resolveRetrievalModel(c.id, c.kind); ok {
			t.Errorf("%s on %s resolved to %s/%s", c.id, c.kind, p.ID, m)
		}
	}
}

// A preset's own embedding model (Volcengine Agent Plan's) is held by
// Select none alike by its bare id: it went to the provider before, while
// its full id was refused.
func TestUsageOnlyPresetEmbeddingByBareID(t *testing.T) {
	fresh(t)
	p, err := provider.FromPreset("volcengine")
	if err != nil {
		t.Fatal(err)
	}
	pr := provider.Preset("volcengine")
	p.ID = "ark-agent"
	p.Chat, p.Responses, p.Anthropic = pr.Regions[1].Chat, pr.Regions[1].Responses, pr.Regions[1].Anthropic
	p.Key, p.Models, p.NoModels = "key", nil, true
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	embed := p.PlanEmbeddings()
	if len(embed) == 0 {
		t.Fatal("Agent Plan has no preset embedding model")
	}
	if got, model, ok := resolveRetrievalModel(embed[0].ID, catalog.ServesEmbedding); ok {
		t.Fatalf("bare id resolved to %s/%s", got.ID, model)
	}
	if got, model, ok := resolveRetrievalModel(p.ID+"/"+embed[0].ID, catalog.ServesEmbedding); !ok || got.ID != p.ID || model != embed[0].ID {
		t.Fatalf("full id resolved to %q/%q, %v", got.ID, model, ok)
	}
}
