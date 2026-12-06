package gateway

import (
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// modelscopeNoProvider400 is ModelScope's answer to a model id none of its
// instances serves, as the reporter of #2887's usage.jsonl has it: the
// request itself is fine, and a member that serves the model may answer it.
const modelscopeNoProvider400 = `{"error":{"message":"Model id : deepseek-ai/DeepSeek-V4.1-Flash , has no provider supported"}}`

// A member whose vendor serves the model nowhere hands the request to the
// group's next one, and the model rests on that key alone, as any unserved
// model's does — so the client's own retry, landing on the group again, is
// no longer sent to the dead seat first (#2887: 28 requests in a row hit
// the first member and the later ones were never asked).
func TestGroupFailsOverAModelWithNoProvider(t *testing.T) {
	fresh(t)
	a := &scripted{replies: []reply{{400, "", modelscopeNoProvider400}}}
	b := &scripted{replies: []reply{{200, "", chatOK}}}
	scriptedOn(t, "ms", provider.Chat, a)
	scriptedOn(t, "b", provider.Chat, b)
	if err := provider.SaveGroup(provider.Group{Name: "G", Members: []string{"ms/m", "b/m"}, Routing: provider.Ordered}); err != nil {
		t.Fatal(err)
	}
	s := New()
	code, body := postAs(t, s, "", `{"model":"group/g","messages":[{"role":"user","content":"hi"}]}`)
	if code != 200 || !strings.Contains(body, "hello") || a.n != 1 || b.n != 1 {
		t.Fatalf("%d %s (ms %d, b %d)", code, body, a.n, b.n)
	}
	r := s.trace.routes[len(s.trace.routes)-1]
	if len(r.Tries) != 2 || r.Tries[0].Status != 400 || r.Tries[0].Fail != failOther {
		t.Fatalf("tries %+v", r.Tries)
	}
	if rest := r.Tries[0].Rest; rest == nil || rest.Key != "ms/m" {
		t.Fatalf("the model alone was to rest: %+v", r.Tries[0].Rest)
	}

	// the rested seat is passed over: the next group request, as the
	// client's retry is, is answered by the second member alone
	code, body = postAs(t, s, "", `{"model":"group/g","messages":[{"role":"user","content":"hi"}]}`)
	if code != 200 || !strings.Contains(body, "hello") || a.n != 1 || b.n != 2 {
		t.Fatalf("next: %d %s (ms %d, b %d)", code, body, a.n, b.n)
	}

	for _, x := range []struct {
		status int
		body   string
		want   bool
	}{
		{400, modelscopeNoProvider400, true},
		// as magpie tells it on, with the provider's name before, and
		// ModelScope's own invalid_request_error type around it
		{400, `ModelScope: ` + modelscopeNoProvider400, true},
		{400, `{"error":{"message":"Model id : deepseek-ai/DeepSeek-V4.1-Flash , has no provider supported","type":"invalid_request_error"}}`, true},
		// Azure OpenAI's error for a deployment its resource has none of
		// (DeploymentNotFound, "The API deployment for this resource does
		// not exist"): a 404 fails over by its status already, a relay's
		// 400 says the words
		{400, `{"error":{"code":"DeploymentNotFound","message":"The API deployment for this resource does not exist. If you created the deployment recently, please wait a few minutes and try again."}}`, true},
		{400, `{"error":{"message":"Deployment not found for ModelName: gpt-4o"}}`, true},
		// model_not_found fails over as it did
		{400, `{"error":{"message":"The model gpt-x does not exist","code":"model_not_found"}}`, true},
		// a request at fault stays the agent's: no member is asked after
		{400, `{"error":{"message":"Invalid parameter: messages.3.content"}}`, false},
		{400, `{"error":{"message":"messages: field required"}}`, false},
	} {
		if got := retryable(x.status, []byte(x.body)); got != x.want {
			t.Errorf("retryable(%d, %s) = %v", x.status, x.body, got)
		}
		if got := shapeRefused(x.status, []byte(x.body)); got {
			t.Errorf("shapeRefused(%d, %s) = %v; an unserved model rests, it is not a shape", x.status, x.body, got)
		}
	}
	if !modelRefused(400, []byte(modelscopeNoProvider400)) {
		t.Errorf("modelRefused false: the model wouldn't rest alone on its key")
	}
}

// xjUnknownModel400 is the 400 a relay answers when the channel a request
// landed on doesn't know the model, on and off for hours while the relay's
// other channels serve it: its code is invalid_model, its words Chinese
// ("the upstream doesn't know this model").
const xjUnknownModel400 = `{"error":{"message":"上游不认识这个模型","type":"invalid_request_error","code":"invalid_model","param":null}}`

// A member whose relay says it doesn't know the model hands the request to
// the group's next one. Neither invalid_model (an underscore, not "invalid
// model") nor 不认识 was read as the model's, so the group ended at its
// first member and every agent turn on it failed while the relay's bad
// channel was in rotation.
func TestGroupFailsOverAModelTheRelayDoesNotKnow(t *testing.T) {
	fresh(t)
	a := &scripted{replies: []reply{{400, "", xjUnknownModel400}}}
	b := &scripted{replies: []reply{{200, "", chatOK}}}
	scriptedOn(t, "xj", provider.Chat, a)
	scriptedOn(t, "b", provider.Chat, b)
	if err := provider.SaveGroup(provider.Group{Name: "G", Members: []string{"xj/m", "b/m"}, Routing: provider.Ordered}); err != nil {
		t.Fatal(err)
	}
	s := New()
	code, body := postAs(t, s, "", `{"model":"group/g","messages":[{"role":"user","content":"hi"}]}`)
	if code != 200 || !strings.Contains(body, "hello") || a.n != 1 || b.n != 1 {
		t.Fatalf("%d %s (xj %d, b %d)", code, body, a.n, b.n)
	}
	// the model rests on the relay's key alone, never the key itself: the
	// relay serves its other models as before
	r := s.trace.routes[len(s.trace.routes)-1]
	if rest := r.Tries[0].Rest; rest == nil || rest.Key != "xj/m" {
		t.Fatalf("the model alone was to rest: %+v", r.Tries[0].Rest)
	}

	for _, x := range []struct {
		body string
		want bool
	}{
		{xjUnknownModel400, true},
		{`{"error":{"message":"bad request","code":"invalid_model"}}`, true},
		{`{"error":{"message":"上游不认识这个模型"}}`, true},
		{`{"error":{"message":"无法识别的模型：claude-x"}}`, true},
		{`{"error":{"message":"模型无法识别"}}`, true},
		// a request at fault stays the agent's
		{`{"error":{"message":"无法识别的参数：messages.3.content"}}`, false},
	} {
		if got := retryable(400, []byte(x.body)); got != x.want {
			t.Errorf("retryable(400, %s) = %v", x.body, got)
		}
	}
	if !modelRefused(400, []byte(xjUnknownModel400)) {
		t.Errorf("modelRefused false: the model wouldn't rest alone on its key")
	}
}

// agyUnserved400 is the agy bridge's answer for a model another of the
// user's signed-in agy accounts lists and this one doesn't, as the
// reporter of #9129 received it: a 400 the request isn't at fault for,
// whose words name the account, not the request.
const agyUnserved400 = `{"code":null,"message":"Antigravity (local agy CLI): agy bridge: model gemini-4-neon is unavailable to this agy account; another signed-in agy account lists it (HTTP 400, invalid_request_error)","param":null,"type":"invalid_request_error"}`

// A member whose agy account doesn't serve the model hands the request to
// the group's next one, and the model rests on that account alone: the
// same account answers again for its other models, and the next route for
// this model starts at the member that serves it (#9129: the turn ended
// at the account, `handed_on=false`, and it was picked first again on
// every route for nine minutes while another account of the same pool
// answered).
func TestGroupFailsOverAModelAnotherAgyAccountLists(t *testing.T) {
	fresh(t)
	a := &scripted{replies: []reply{{400, "", agyUnserved400}}}
	b := &scripted{replies: []reply{{200, "", chatOK}}}
	scriptedOn(t, "agyx", provider.Chat, a)
	scriptedOn(t, "b", provider.Chat, b)
	if err := provider.SaveGroup(provider.Group{Name: "G", Members: []string{"agyx/m", "b/m"}, Routing: provider.Ordered}); err != nil {
		t.Fatal(err)
	}
	s := New()
	code, body := postAs(t, s, "", `{"model":"group/g","messages":[{"role":"user","content":"hi"}]}`)
	if code != 200 || !strings.Contains(body, "hello") || a.n != 1 || b.n != 1 {
		t.Fatalf("%d %s (agyx %d, b %d)", code, body, a.n, b.n)
	}
	r := s.trace.routes[len(s.trace.routes)-1]
	if len(r.Tries) != 2 || r.Tries[0].Status != 400 || r.Tries[0].Fail != failOther {
		t.Fatalf("tries %+v", r.Tries)
	}
	if rest := r.Tries[0].Rest; rest == nil || rest.Key != "agyx/m" {
		t.Fatalf("the model alone was to rest: %+v", r.Tries[0].Rest)
	}

	// the rested seat is passed over: the next group request, as the
	// reporter's next route was, is answered by the member that serves
	// the model, and the account without it is not asked first again
	code, body = postAs(t, s, "", `{"model":"group/g","messages":[{"role":"user","content":"hi"}]}`)
	if code != 200 || !strings.Contains(body, "hello") || a.n != 1 || b.n != 2 {
		t.Fatalf("next: %d %s (agyx %d, b %d)", code, body, a.n, b.n)
	}

	for _, x := range []struct {
		body string
		want bool
	}{
		{agyUnserved400, true},
		// as the plugin says it without magpie's envelope around it
		{`Antigravity (local agy CLI): agy bridge: model gemini-4-neon is unavailable to this agy account; another signed-in agy account lists it (HTTP 400, invalid_request_error)`, true},
		{`{"error":{"message":"agy bridge: model gemini-4-neon is unavailable to this agy account"}}`, true},
		// the rule is scoped to the bridge's wording: another vendor's
		// "unavailable" is not read as a model this account lacks
		{`{"error":{"message":"model gpt-x is unavailable right now, please try again later"}}`, false},
		// a request at fault stays the agent's
		{`{"error":{"message":"Invalid parameter: messages.3.content"}}`, false},
	} {
		if got := retryable(400, []byte(x.body)); got != x.want {
			t.Errorf("retryable(400, %s) = %v", x.body, got)
		}
		if x.want && shapeRefused(400, []byte(x.body)) {
			t.Errorf("shapeRefused(400, %s) = true; an unserved model rests, it is not a shape", x.body)
		}
	}
	if !modelRefused(400, []byte(agyUnserved400)) {
		t.Errorf("modelRefused false: the model wouldn't rest alone on its account")
	}
}
