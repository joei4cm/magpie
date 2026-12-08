package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// scnetSuspension is SCNet's answer to a working key's next request,
// word for word as the reporter's trace showed it (#9468): a 431, whose
// body says the noun — "Suspension", not the "suspended" creditWords
// has — and nothing else a classifier reads.
const scnetSuspension = `{"error":{"message":"Account Suspension (request_id: 3176cdb8bc4e7d0a-20261208164830868)","type":"invalid_request_error","param":null,"code":"431"},"request_id":"3176cdb8bc4e7d0a-20261208164830868"}`

// The account suspended, said in whatever wording, is the account's
// fault: another member of the group may serve the request, at whatever
// 4xx the vendor picks it (#9468). Not a blanket 431 — a proxy's own,
// for the request's headers, says nothing of an account and stays where
// it was — and "suspended", which creditWords has, stays credit's word
// with its rest; a body credit reads keeps reading as credit.
func TestSuspension431IsRetryable(t *testing.T) {
	for _, status := range []int{400, 409, 422, 431} {
		if !retryable(status, []byte(scnetSuspension)) {
			t.Errorf("%d: the suspension was not retryable", status)
		}
	}
	// the narrow case is failover alone: failure claims neither credit
	// nor quota for it, so a change here is deliberate
	if f := failure(http.StatusRequestHeaderFieldsTooLarge, []byte(scnetSuspension)); f != failOther {
		t.Errorf("failure reads the suspension as %q, want other", f)
	}
	// "suspended" is creditWords', as it was
	suspended := `{"error":{"message":"Your account has been suspended."}}`
	if f := failure(400, []byte(suspended)); f != failCredit {
		t.Errorf("failure reads suspended as %q, want credit", f)
	}
	if !retryable(400, []byte(suspended)) {
		t.Error("a suspended account was not retryable")
	}
	// a body credit reads keeps reading as credit, whatever else it says
	both := `{"error":{"message":"Account suspension. Please top up 充值."}}`
	if f := failure(400, []byte(both)); f != failCredit {
		t.Errorf("failure reads a suspension that names money as %q, want credit", f)
	}
	// a 431 that says nothing of an account is the request's alone
	for _, body := range []string{"", `{"error":{"message":"request header fields too large"}}`} {
		if retryable(http.StatusRequestHeaderFieldsTooLarge, []byte(body)) {
			t.Errorf("%q: a bare 431 became retryable", body)
		}
	}
	if retryable(400, []byte(`{"error":{"message":"messages: field required"}}`)) {
		t.Error("a plain bad request is retryable")
	}
}

// The reporter's repro (#9468): of SCNet's keys, the one the session's
// affinity picked answered 431 "Account Suspension" and the turn ended
// there, four candidates never asked. The next key is asked and
// answers; the suspended one sits out a cooldown — out of neither
// credit nor quota, which its body never said.
func TestSuspension431MovesToTheNextKey(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	restingUntil.Lock()
	restingUntil.m, restingUntil.note = map[string]time.Time{}, map[string]Rest{}
	restingUntil.Unlock()
	routed.Lock()
	routed.failures = map[string]int{}
	routed.Unlock()
	var mu sync.Mutex
	var seen []string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		mu.Lock()
		seen = append(seen, key)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if key == "k-susp" {
			w.WriteHeader(http.StatusRequestHeaderFieldsTooLarge)
			io.WriteString(w, scnetSuspension)
			return
		}
		io.WriteString(w, `{"id":"from-`+key+`","choices":[]}`)
	}))
	defer up.Close()
	p := provider.Provider{ID: "scnet", Name: "SCNet", Chat: up.URL + "/v1", Models: []string{"GLM-5.3-Flash"},
		Routing: provider.Ordered, Key: "k-susp", KeyName: "Susp", Keys: []provider.KeyAccount{{Name: "Ok", Key: "k-ok"}}}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	saved, err := provider.Find("scnet")
	if err != nil {
		t.Fatal(err)
	}
	s := New()
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/v1/chat/completions",
		strings.NewReader(`{"model":"scnet/GLM-5.3-Flash","messages":[{"role":"user","content":"hi"}]}`)))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "from-k-ok") {
		t.Fatalf("%d %s; tried %v", rec.Code, rec.Body.String(), seen)
	}
	if strings.Join(seen, ",") != "k-susp,k-ok" {
		t.Fatalf("tried %v", seen)
	}
	r, ok := RestOf(saved.RestKey(saved.KeyList()[0]))
	if !ok || r.Why != failOther || r.Status != 431 {
		t.Fatalf("the suspended key's rest: %+v %v, want a cooldown as other at 431", r, ok)
	}
}
