package main

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func TestLimiterWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, start := newLimits(4).search, time.Now()
		var at []time.Duration
		for range 5 {
			want(t, l.do(t.Context(), func() error { at = append(at, time.Since(start)); return nil }), nil)
		}
		want(t, at, "[0s 500ms 1s 1.5s 1m5s]")
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		defer cancel()
		want(t, l.do(ctx, func() error { return nil }), errBusy)
	})
}

func TestLimiterPauseAfter429(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lim, start, calls := newLimits(4), time.Now(), 0
		limited := func() error { calls++; return rateError{"60"} }
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		want(t, lim.search.do(ctx, limited), rateError{"60"}) // the true reason, though the next try would not fit
		cancel()
		want(t, calls, 1)
		// Files go to the same server, so they wait too.
		want(t, lim.files.do(t.Context(), func() error { return nil }), nil)
		want(t, time.Since(start), "1m0s")
	})
}

func TestLimiterWaitDoubles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l, start := newLimits(4).search, time.Now()
		want(t, l.do(t.Context(), func() error { return rateError{"60"} }) != nil, true) // 0 s and 60 s
		want(t, l.do(t.Context(), func() error { return nil }), nil)
		want(t, time.Since(start), "3m0s")
	})
}
