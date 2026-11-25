package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// A model a provider serves under another id — a deployment's ep-… id, as
// the user's modelIDs give it — is asked for by that id while the reply
// names the model's own version (deepseek-v4-1-flash-261017). The wire
// name and the version name never match, yet it is the model asked for,
// not another one swapped in (#7672, adaex).
func TestRouteKeepsADeploymentIDAnsweredModelNotSwapped(t *testing.T) {
	fresh(t)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"c1","model":"deepseek-v4-1-flash-261017","choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}]}`)
	}))
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "fake", Name: "Fake", Key: "k",
		Models: []string{"deepseek-v4.1-flash"}, Chat: up.URL + "/v1"}); err != nil {
		t.Fatal(err)
	}
	// the id the provider serves the model by, as the user lists it
	s := settings.Load()
	s.ModelIDs = map[string]string{"fake/deepseek-v4.1-flash": "ep-20260101000000-abcde"}
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	g := New()
	rec := httptest.NewRecorder()
	g.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/v1/chat/completions",
		strings.NewReader(`{"model":"fake/deepseek-v4.1-flash","messages":[{"role":"user","content":"hi"}]}`)))
	if rec.Code != 200 {
		t.Fatalf("%d: %s", rec.Code, rec.Body.String())
	}
	r := lastRoute(g)
	if r.Served != "deepseek-v4-1-flash-261017" {
		t.Fatalf("served %q; want the version the reply named", r.Served)
	}
	if r.Swapped || r.Tries[0].Swapped {
		t.Fatalf("the model asked for, under its own version: %+v", r)
	}
}
