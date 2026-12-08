package gateway

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

const modelScopeEmptyError = `{"error":null,"request_id":"<redacted>"}`

func TestEmptyErrorRetryable(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   bool
	}{
		{400, modelScopeEmptyError, true}, {422, modelScopeEmptyError, true},
		{400, "", true}, {422, " \n ", true},
		{400, `{"request_id":"123"}`, true}, {400, `{"error":null}`, true},
		{400, `{"error":null,"message":"Invalid parameter: messages.3.content"}`, false},
		{400, `Invalid parameter: messages.3.content`, false},
		{400, `{"error":{"message":"Invalid parameter: messages"}}`, false},
		{400, `{"error":{}}`, false}, {400, `{"error":null,"details":{"message":"bad"}}`, false},
		{400, `{"error":null`, false}, {400, `null`, false},
		{400, `{"error":{"message":"Unknown parameter: 'reasoning.summary'."}}`, true},
		{418, modelScopeEmptyError, false},
	} {
		if got := retryable(tc.status, []byte(tc.body)); got != tc.want {
			t.Errorf("retryable(%d, %q) = %v, want %v", tc.status, tc.body, got, tc.want)
		}
	}
}

func TestCodexGroupEmptyErrorFailover(t *testing.T) {
	fresh(t)
	a := &scripted{replies: []reply{{400, "", modelScopeEmptyError}}}
	b := &scripted{replies: []reply{{200, "text/event-stream", chatStreamOK}}}
	scriptedOn(t, "ms", provider.Chat, a)
	scriptedOn(t, "b", provider.Chat, b)
	if err := provider.SaveGroup(provider.Group{Name: "G", Members: []string{"ms/m", "b/m"}, Routing: provider.Ordered}); err != nil {
		t.Fatal(err)
	}
	s := New()
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/backend-api/codex/responses", strings.NewReader(`{"model":"group/g","stream":true,"input":"hi"}`)))
	if w.Code != 200 || a.n != 1 || b.n != 1 || !strings.Contains(w.Body.String(), "from b") {
		t.Fatalf("%d %s (ms %d, b %d)", w.Code, w.Body.String(), a.n, b.n)
	}
	r := s.trace.routes[len(s.trace.routes)-1]
	if len(r.Tries) != 2 || r.Tries[0].Rest != nil {
		t.Fatalf("tries %+v", r.Tries)
	}
}

func TestGroupEmptyErrorFailover(t *testing.T) {
	for _, tc := range []struct {
		name, body              string
		status, wantCode, wantB int
	}{
		{"reported", modelScopeEmptyError, 400, 200, 1},
		{"empty", "", 400, 200, 1},
		{"unprocessable", modelScopeEmptyError, 422, 200, 1},
		{"prose", `{"error":null,"message":"Invalid parameter: messages.3.content"}`, 400, 400, 0},
		{"shape", `{"error":{"message":"Unknown parameter: 'reasoning.summary'."}}`, 400, 200, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fresh(t)
			a := &scripted{replies: []reply{{tc.status, "", tc.body}}}
			b := &scripted{replies: []reply{{200, "", chatOK}}}
			scriptedOn(t, "ms", provider.Chat, a)
			scriptedOn(t, "b", provider.Chat, b)
			if err := provider.SaveGroup(provider.Group{Name: "G", Members: []string{"ms/m", "b/m"}, Routing: provider.Ordered}); err != nil {
				t.Fatal(err)
			}
			s := New()
			code, body := postAs(t, s, "", `{"model":"group/g","messages":[{"role":"user","content":"hi"}]}`)
			if code != tc.wantCode || a.n != 1 || b.n != tc.wantB || (tc.wantB == 1 && !strings.Contains(body, "hello")) {
				t.Fatalf("%d %s (ms %d, b %d)", code, body, a.n, b.n)
			}
			r := s.trace.routes[len(s.trace.routes)-1]
			if len(r.Tries) != 1+tc.wantB || r.Tries[0].Rest != nil {
				t.Fatalf("tries %+v", r.Tries)
			}
		})
	}
}
