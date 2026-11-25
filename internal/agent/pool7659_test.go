package agent

import (
	"os"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// lilongsky's report (#7659): a pool whose field carries an auto/<model>
// line before the model picked last was sent to Apply as one value, which
// publicValue took for one ref — the group's id ran to the end of the
// field, and what followed it resolved as another model. The picked
// alias was then what the pool was checked as, and the two lines before
// it were lost (or the set refused).
func TestKimiSubagentPoolKeepsEveryLineAfterAnAutoRoute(t *testing.T) {
	home, path := kimiSubagentHome(t, kimiOwnConfig)
	// two providers serve gemini-4-argon and gpt-6.2-astra, so magpie
	// finds both auto/ groups; the reporter's OpenAI direct pick is the
	// third line
	for _, pid := range []string{"alpha", "beta"} {
		if err := provider.Save(provider.Provider{ID: pid, Name: pid, Key: "k",
			Chat: "https://x.test/v1", Models: []string{"gemini-4-argon", "gpt-6.2-astra"}}); err != nil {
			t.Fatal(err)
		}
	}
	// the providers' own ids of the direct pick, listed under openai
	if err := provider.Save(provider.Provider{ID: "openai", Name: "OpenAI", Key: "k",
		Chat: "https://api.test/v1", Models: []string{"gpt-6.2-astra"}}); err != nil {
		t.Fatal(err)
	}
	// and the group the default names
	if err := provider.Save(provider.Provider{ID: "deepseek-group", Name: "DeepSeek", Key: "k",
		Chat: "https://g.test/v1", Models: []string{"deepseek-v4-1-flash"}}); err != nil {
		t.Fatal(err)
	}
	a := kimi(home)
	pool := a.Field("subagent_pool")
	if pool == nil {
		t.Fatal("no pool field")
	}
	if err := a.Apply("model", "magpie/think/deep"); err != nil {
		t.Fatal(err)
	}
	// connecting already wrote each offered model its table, as the
	// reporter's install had them
	// the reporter's body, three aliases one a line
	want := "magpie/deepseek-group/deepseek-v4-1-flash\nmagpie/auto/gemini-4-argon\nmagpie/openai/gpt-6.2-astra"
	if err := a.Apply("subagent_pool", want); err != nil {
		t.Fatalf("the reporter's body refused: %v", err)
	}
	if got := pool.Get(); got != want {
		t.Fatalf("pool saved %q, want %q", got, want)
	}
	s := kimiSubagentsValid(t, path)
	m, _ := s["models"].(map[string]any)
	if len(m) != 3 {
		t.Fatalf("the pool holds %v, want all three entries", m)
	}
	for _, k := range strings.Split(want, "\n") {
		if _, ok := m[k]; !ok {
			t.Fatalf("pool entry %q missing: %v", k, m)
		}
	}
	// and the lines keep their order in the file, as Kimi reads them
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "magpie/auto/gemini-4-argon") ||
		!strings.Contains(string(b), "magpie/openai/gpt-6.2-astra") {
		t.Fatalf("written:\n%s", b)
	}
	// a pool by a found group's old id, one line, is still renamed as a
	// plain field's is — Apply on it
	if err := a.Apply("subagent_pool", "magpie/group/auto-gpt-6-2-astra"); err != nil {
		t.Fatal(err)
	}
	if got := pool.Get(); got != "magpie/auto/gpt-6.2-astra" {
		t.Fatalf("the old id was left %q, want magpie/auto/gpt-6.2-astra", got)
	}
}
