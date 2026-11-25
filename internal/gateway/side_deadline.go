package gateway

import (
	"context"
	"errors"
	"net/http/httptrace"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/usage"
)

// sideTimedOut is why a request magpie asks of itself (an image's
// description, a search) ended when its own time limit did: not the agent
// leaving, which the usage log said it was ("the agent canceled the
// request", #2318).
type sideTimedOut struct {
	what  string
	after time.Duration
}

func (e sideTimedOut) Error() string {
	return "no answer in " + e.after.String()
}

// sideDeadline bounds a request magpie asks of itself through the gateway
// (s.serve). The vendor has d from when the request last went out to it —
// each try's own d, a try after a failure starting it again — and the whole
// of it, with the waits before a try (a lane's slot, room in the minute, a
// provider resting or paused between tries), most. A 2-minute limit on the
// whole left a reasoning model describing a dense screenshot only what the
// queue and the pauses hadn't spent, and the image's turn failed (#2318).
// The context's cause is a sideTimedOut once either limit ends it.
//
// The limit of a try starts when its request goes out, which an HTTP
// write says to the context's client trace. A request that goes out some
// other way, a Claude Code run told its turn on its input, is said so by
// its sender (sideWrote).
func sideDeadline(ctx context.Context, what string, d, most time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(ctx)
	whole := time.AfterFunc(most, func() { cancel(sideTimedOut{what, most}) })
	var mu sync.Mutex
	var try *time.Timer
	wentOut := func() {
		mu.Lock()
		defer mu.Unlock()
		if try != nil {
			try.Stop()
		}
		try = time.AfterFunc(d, func() { cancel(sideTimedOut{what, d}) })
	}
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{WroteRequest: func(httptrace.WroteRequestInfo) { wentOut() }})
	ctx = context.WithValue(ctx, sideWentOut{}, wentOut)
	return ctx, func() {
		whole.Stop()
		mu.Lock()
		if try != nil {
			try.Stop()
		}
		mu.Unlock()
		cancel(context.Canceled)
	}
}

// sideWentOut holds sideDeadline's own WroteRequest in the context of a
// side call, for a request that goes out by no HTTP write.
type sideWentOut struct{}

// sideWrote says the side call's request went out to its vendor: the try's
// own limit starts here, as it does for a request an http.Transport wrote.
// For a turn handed to a Claude Code run (subscriptionRun.tellTurn), which
// writes no HTTP request: before, only the whole wait bounded a description
// or a search asked of a Claude account (#7675). Only sideDeadline is told:
// the usage record's and the Routing row's split of a request magpie's
// client didn't write stays as it was (sentBy). Nothing, for a context
// that is no side call's.
func sideWrote(ctx context.Context) {
	if wentOut, ok := ctx.Value(sideWentOut{}).(func()); ok {
		wentOut()
	}
}

// sideTimeout is the limit that ended ctx, if one of sideDeadline's did.
func sideTimeout(ctx context.Context) (sideTimedOut, bool) {
	var t sideTimedOut
	ok := errors.As(context.Cause(ctx), &t)
	return t, ok
}

// canceled is what the usage log says of a request whose context ended
// before it was answered: the agent canceled it, or magpie's own limit for
// a request it asked of itself ran out — still no fault of the vendor's,
// told apart (#2318). The first is no failure either, as the usage log and
// the pages count it (usage.CanceledBy); the second is.
func canceled(ctx context.Context) (int, string) {
	if t, ok := sideTimeout(ctx); ok {
		return usage.StatusCanceled, "magpie stopped waiting: its " + t.what + " had " + t.Error()
	}
	return usage.StatusCanceled, usage.AgentCanceled
}
