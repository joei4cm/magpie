package usage

import "testing"

// adaex's report (#7672): a provider's modelIDs sends the model as the
// deployment's id (Volcengine Ark's ep-…) while the reply names the
// model's own version — the wire name and the version name never match,
// yet it is the model asked for. SwappedOnWire, what the live route's
// swap tag now asks, says it is no swap only when the model magpie holds
// it under reads as another model too.
func TestSwappedOnWire(t *testing.T) {
	for _, c := range []struct {
		sent, model, served string
		want                bool
	}{
		// the deployment id out, the model's own version back: the same
		// model (the internal id matches it), whatever the wire name
		{"ep-20260101000000-abcde", "deepseek-v4.1-flash", "deepseek-v4-1-flash-261017", false},
		{"ep-20260101000000-abcde", "deepseek-v4.1-flash", "deepseek-v4-1-flash", false},
		// another model answering is a swap however it was sent
		{"ep-20260101000000-abcde", "deepseek-v4.1-flash", "deepseek-v4-1-pro", true},
		{"ep-20260101000000-abcde", "deepseek-v4.1-flash", "glm-4-6", true},
		// no mapping: sent is the model, and it behaves as Swapped
		{"deepseek-v4.1-flash", "deepseek-v4.1-flash", "deepseek-v4-1-flash", false},
		{"deepseek-v4.1-flash", "deepseek-v4.1-flash", "deepseek-v4-1-flash-261017", false},
		{"deepseek-v4.1-flash", "deepseek-v4.1-flash", "deepseek-v4-1-pro", true},
		// a response under the deployment id itself is no swap
		{"deepseek-v4.1-flash", "deepseek-v4.1-flash", "deepseek-v4-1-flash", false},
	} {
		if got := SwappedOnWire(c.sent, c.model, c.served); got != c.want {
			t.Errorf("SwappedOnWire(%q, %q, %q) = %v, want %v", c.sent, c.model, c.served, got, c.want)
		}
	}
}
