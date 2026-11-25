package usage

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/settings"
)

// adaex's report (#7672): a provider's modelIDs sends a model under the
// deployment's id (Volcengine Ark's ep-…) while the reply names the model's
// own version (deepseek-v4-1-flash-261017). The wire name and the version
// name never match, yet it is the model asked for, not another one swapped
// in: a row is marked swapped only when the model it is held under and the
// name that went out both read as another model.
func TestLedgerJudgesADeploymentIDSentModelByTheIDItIsHeldUnder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	// the id the provider serves the model by, as the user lists it
	if err := settings.Save(settings.Settings{ModelIDs: map[string]string{
		"volcengine/deepseek-v4.1-flash": "ep-20260101000000-abcde",
	}}); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(Path()), 0o755)
	now := time.Now()
	// the model asked for, answered under its own version
	Append(Record{Time: now, Provider: "volcengine", Host: "ark.example",
		Model: "deepseek-v4.1-flash", Served: "deepseek-v4-1-flash-261017",
		Input: 10, Output: 1, Status: 200})
	// another model answering is a swap, however it was sent
	Append(Record{Time: now.Add(time.Minute), Provider: "volcengine", Host: "ark.example",
		Model: "deepseek-v4.1-flash", Served: "deepseek-v4-1-pro",
		Input: 10, Output: 1, Status: 200})

	rows, _, _ := Ledger(All, Filter{})
	page := QueryPage(All, Filter{}, 0, 100)
	for _, got := range [][]Row{rows, page.Rows} {
		if len(got) != 2 {
			t.Fatalf("rows: %+v", got)
		}
		// newest first: the other model, then the model's own version
		if !got[0].Swapped {
			t.Errorf("another model answered, which is a swap: %+v", got[0])
		}
		if got[1].Swapped {
			t.Errorf("the model asked for, under its own version: %+v", got[1])
		}
	}
}
