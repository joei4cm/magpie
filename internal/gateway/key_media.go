package gateway

// A request that names no model is made with the model magpie picks (the
// Settings' pick, else the Automatic one). A gateway key held to some
// models (#882) may use only the models it was given, so the model such a
// key's request is made with is one it may use: the picked model while it
// may use it, else one of the kind's models it may use (#7444). A request
// that names none is held to the key as one that names a model is.

// keyMediaModel is the model a request that names none is made with, for a
// key held to some models: picked (the one magpie would pick) while the key
// may use it, else one of offered (the kind's models of every provider),
// in their order. ok is false when the key may use none of them, and the
// request is refused then.
func keyMediaModel(picked string, offered func() []string, mayUse func(ref string) bool) (string, bool) {
	if mayUse(picked) {
		return picked, true
	}
	for _, ref := range offered() {
		if mayUse(ref) {
			return ref, true
		}
	}
	return "", false
}
