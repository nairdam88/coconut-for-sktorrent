package fetch

import (
	"context"
	"testing"
	"time"

	"coconut/internal/testkit"
)

func TestLimitLooksForTheMost(t *testing.T) {
	l := &Limiter{Max: 5, Top: 7, Window: 50 * time.Millisecond, Pause: &Pause{}}
	full := func() { // a window used to the end, and one more
		time.Sleep(60 * time.Millisecond)
		for range l.Most() {
			l.Do(context.Background(), func() error { return nil })
		}
	}
	l.Do(context.Background(), func() error { return nil })
	testkit.Want(t, l.Most(), 5) // not used up: nothing is known
	full()
	testkit.Want(t, l.Most(), 6)
	full()
	full()
	testkit.Want(t, l.Most(), 7) // never above Top

	time.Sleep(60 * time.Millisecond)
	for range 6 {
		l.Do(context.Background(), func() error { return nil })
	}
	l.shrink() // the seventh is refused
	testkit.Want(t, l.Most(), 4)
	full()
	testkit.Want(t, l.Most(), 5)
	full()
	full()
	testkit.Want(t, l.Most(), 5) // the refused number is not tried again soon
}
