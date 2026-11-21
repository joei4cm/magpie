package pii

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/yetone/magpie/internal/pii/guard"
	"github.com/yetone/magpie/internal/redact"
)

// A request nobody else is waiting for reads several of its chunks at
// once, after the first: one chunk at a time left the model's cores idle
// while a chunk's spans were decoded, so a long history ran out the
// default's wait before it was read (#7427). The first chunk is alone,
// so a request that has just taken the turn gives way at once, and every
// chunk is still read and cached.
func TestSeveralChunksAtOnceWhenNobodyWaits(t *testing.T) {
	var sizes []int // classify is called from find's own goroutine
	b := &backend{turn: make(chan struct{}, 1), waiting: new(atomic.Int32), cache: newLRU(10000), disk: new(diskState),
		path:     func() string { return filepath.Join(t.TempDir(), "found.bin") },
		heldBack: func() error { return nil },
		chunk:    guardChunk,
		batch:    4,
		classify: func(texts []string) ([][]redact.Found, error) {
			sizes = append(sizes, len(texts))
			return make([][]redact.Found, len(texts)), nil
		}}
	t.Cleanup(func() {
		b.disk.mu.Lock()
		if b.disk.timer != nil && b.disk.timer.Stop() {
			b.disk.saves.Done()
		}
		b.disk.timer = nil
		b.disk.mu.Unlock()
		b.disk.saves.Wait()
	})
	var texts []string
	for i := 0; i < 40; i++ {
		texts = append(texts, fmt.Sprintf("line %d of a long conversation about Alice and her phone number", i)+strings.Repeat(" and more of it", 30))
	}
	ctx := context.Background()
	if _, err := b.find(ctx, texts); err != nil {
		t.Fatal(err)
	}
	if len(sizes) < 2 {
		t.Fatalf("one call took every chunk: %v", sizes)
	}
	if sizes[0] != 1 {
		t.Fatalf("the first chunk was not alone: %v", sizes)
	}
	batched := false
	for _, n := range sizes[1:] {
		batched = batched || n > 1
	}
	if !batched {
		t.Fatalf("a chunk at a time: %v", sizes)
	}
	// every chunk is in the cache: a second find reads nothing
	sizes = nil
	if _, err := b.find(ctx, texts); err != nil {
		t.Fatal(err)
	}
	if len(sizes) != 0 {
		t.Fatalf("read again, %d chunks of it: %v", len(sizes), sizes)
	}
}

// The texts one guardClassifyTurn call is given are read beside each
// other: they are independent passes with nothing shared between them,
// and a chunk at a time left the cores idle (#7427). Every text must be
// in the model at once for this to return, so one at a time never
// finishes it.
func TestGuardReadsTheTextsOfOneCallAtOnce(t *testing.T) {
	guardSandbox(t)
	fakeGuardFiles(t)
	const n = 4
	if guardBackend.batch < 2 {
		t.Fatalf("the guard reads a chunk at a time (batch %d)", guardBackend.batch)
	}
	var entered atomic.Int32
	all := make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(all) }) }
	guardLoad = func(string) (spanFinder, error) {
		return barrierFinder{entered: &entered, all: all, release: release, at: n}, nil
	}
	texts := make([]string, n)
	for i := range texts {
		texts[i] = fmt.Sprintf("text %d", i)
	}
	var got [][]redact.Found
	var err error
	done := make(chan struct{})
	go func() {
		defer close(done)
		got, err = guardClassifyTurn(texts)
	}()
	// a stuck call is let go before the test's cleanups run, so nothing
	// it started outlives them
	defer func() {
		release()
		<-done
	}()
	waitFor(t, "every text of the call read at once", func() bool { return entered.Load() == n })
	release()
	<-done
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != n {
		t.Fatalf("%d answers for %d texts", len(got), n)
	}
}

// barrierFinder counts the texts in the model at once and lets them all
// go when they are: one at a time never fills the bar.
type barrierFinder struct {
	entered *atomic.Int32
	all     chan struct{}
	release func()
	at      int32
}

func (f barrierFinder) Find(text string) []guard.Span {
	if f.entered.Add(1) == f.at {
		f.release()
	}
	<-f.all
	return nil
}
