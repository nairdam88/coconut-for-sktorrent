package sktorrent

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"coconut/internal/fakenet"
	"coconut/internal/fetch"
	"coconut/internal/testkit"
	"coconut/internal/torrent"
)

// SKTorrent counts every page that a guest opens, so all of them together stay within the limit.
func TestGuestPagesCount(t *testing.T) {
	x := New(fetch.New(&fakenet.World{About: fakenet.PageOf("Film (2026)", "film.mp4")}))
	guest, mine := Account{}, Account{"7", "hash", "me"}
	x.Limits(guest).Search.Gap = 0
	for i := range 3 {
		x.Details(t.Context(), guest, testkit.Hash(fmt.Sprint(i)))
	}
	testkit.Want(t, x.Limits(guest).Search.Free(), 1)
	x.Details(t.Context(), mine, testkit.Hash("a"))
	testkit.Want(t, x.Limits(mine).Search.Free(), 9)
}

func TestLimiterWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, start := newLimits(4).Search, time.Now()
		var at []time.Duration
		for range 5 {
			testkit.Want(t, l.Do(t.Context(), func() error { at = append(at, time.Since(start)); return nil }), nil)
		}
		testkit.Want(t, at, "[0s 500ms 1s 1.5s 1m5s]")
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		defer cancel()
		testkit.Want(t, l.Do(ctx, func() error { return nil }), fetch.ErrBusy)
	})
}

func TestLimiterPauseAfter429(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lim, start, calls := newLimits(4), time.Now(), 0
		limited := func() error { calls++; return fetch.RateError{After: "60"} }
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		testkit.Want(t, lim.Search.Do(ctx, limited), fetch.RateError{After: "60"}) // the true reason, though the next try would not fit
		cancel()
		testkit.Want(t, calls, 1)
		// Files go to the same server, so they wait too.
		testkit.Want(t, lim.Files.Do(t.Context(), func() error { return nil }), nil)
		testkit.Want(t, time.Since(start), "1m0s")
	})
}

func TestLimiterWaitDoubles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, start := newLimits(4).Search, time.Now()
		testkit.Want(t, l.Do(t.Context(), func() error { return fetch.RateError{After: "60"} }) != nil, true) // 0 s and 60 s
		testkit.Want(t, l.Do(t.Context(), func() error { return nil }), nil)
		testkit.Want(t, time.Since(start), "3m0s")
	})
}

// What the debug page knows without a request: a refusal stays until a search works again.
func TestKnownAfterPause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &fakenet.World{Limited: true, Torrents: []torrent.Result{{Hash: testkit.Hash("1"), Name: "Farma", Seeds: 3}}}
		s := New(fetch.New(w))
		known := func() string {
			h := s.Limits(Account{}).Known()
			return fmt.Sprint(h.State, " ", h.Until > time.Now().UnixMilli(), " ", h.Since > 0)
		}
		search := func(text string) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			s.Search(ctx, Account{}, text, "0")
			synctest.Wait()
		}
		testkit.Want(t, known(), "unknown false false")
		search("Farma")
		testkit.Want(t, known(), "limited true true")
		w.Lock()
		w.Limited = false
		w.Unlock()
		time.Sleep(20 * time.Minute) // the pause is over, but nobody asked yet
		testkit.Want(t, known(), "limited false true")
		search("Farma x")
		testkit.Want(t, known(), "ok false false")
	})
}
