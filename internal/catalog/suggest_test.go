package catalog

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"coconut/internal/fakenet"
	"coconut/internal/sktorrent"
	"coconut/internal/testkit"
)

func TestQuestion(t *testing.T) {
	for text, want := range map[string]string{"the": "", "it 2": "", "the mother": "mother", "gone with the w": "gone", "x-men": "x-men", "mission: im": "mission:", "saw": "saw", "300": "300"} {
		testkit.Want(t, []string{text, question(text)}, fmt.Sprintf("[%s %s]", text, want))
	}
}

// A real search after a suggestion brings the picture, but does not lose the episodes that only the suggestion knew.
func TestKeepAddsEpisodes(t *testing.T) {
	d := newSearch(&fakenet.World{})
	show := func(hash string, n, last int) []*group {
		return []*group{{key: "k", kind: "series", names: []string{"Farma"}, hash: hash, seasons: map[int]season{n: {last: last}}}}
	}
	d.keep(show("", 1, 3), true, true)
	d.keep(show("abc", 2, 5), false, false)
	x := d.groups["series|"+show("", 1, 1)[0].id()]
	testkit.Want(t, []any{x.seasons, x.hash, x.full, x.suggested}, "[map[1:{3 false} 2:{5 false}] abc true true]")
	d.keep(show("", 2, 6), false, true)
	x = d.groups["series|"+show("", 1, 1)[0].id()]
	testkit.Want(t, []any{x.seasons, x.hash}, "[map[1:{3 false} 2:{6 false}] abc]")
}

var member = sktorrent.Account{UID: "7", Pass: "x"}

// The memory of pictures may be emptied while somebody types on and a picture is waited for.
func TestPictureForgotten(t *testing.T) {
	d := newSearch(&fakenet.World{})
	d.Quiet = time.Millisecond
	x := d.typed("me", "farma")
	address := d.pictureOf(picture{g: &group{key: "k", kind: "series", names: []string{"Farma"}}, account: member, token: "me", typed: x})
	d.typed("me", "farma s")
	time.AfterFunc(30*time.Millisecond, func() { d.mu.Lock(); defer d.mu.Unlock(); clear(d.wanted) })
	ctx, stop := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer stop()
	got, name, _ := d.Picture(ctx, strings.Split(address, "/")[2])
	testkit.Want(t, []string{got, name}, "[ Farma]")
}

// Pictures leave more than half of the searches for opening titles.
func TestPicturesLeaveSearches(t *testing.T) {
	w := &fakenet.World{}
	d := newSearch(w)
	d.skt.Limits(member).Search.Gap = 0
	for i := range 9 {
		d.searchPictures(t.Context(), member, fmt.Sprint("text ", i))
	}
	testkit.Want(t, len(w.Calls), 4) // of the 9 that an account has
}

// Who types slowly gets no real search between two letters, but one still fits before the player gives up.
func TestFinished(t *testing.T) {
	d := newSearch(&fakenet.World{})
	now := time.Now()
	wait := func(ctx context.Context, text string, gap time.Duration) time.Duration {
		return d.finished(ctx, typing{text: text, at: now, gap: gap}).Sub(now)
	}
	testkit.Want(t, wait(t.Context(), "farma", 0), "1s")
	testkit.Want(t, wait(t.Context(), "farma", 1200*time.Millisecond), "1.8s")
	testkit.Want(t, wait(t.Context(), "farma", 9*time.Second), "5s")
	testkit.Want(t, wait(t.Context(), "the", 0), "5s")
	ctx, stop := context.WithDeadline(t.Context(), now.Add(4*time.Second))
	defer stop()
	testkit.Want(t, wait(ctx, "the", 0), "2.5s")
}
