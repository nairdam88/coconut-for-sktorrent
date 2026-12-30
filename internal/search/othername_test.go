package search

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"coconut/internal/fakenet"
	"coconut/internal/fetch"
	"coconut/internal/sktorrent"
	"coconut/internal/testkit"
	"coconut/internal/titles"
	"coconut/internal/torrent"
)

// Other torrents have the first name too, the episode is only under another one.
func TestEpisodeUnderAnotherName(t *testing.T) {
	gap := sktorrent.SuggestGap
	sktorrent.SuggestGap = time.Millisecond
	defer func() { sktorrent.SuggestGap = gap }()

	var others []string // what the debug page is told about the other names
	show := titles.Title{ID: "tt1", Series: true, Names: []string{"Promise", "Sľub", "Gelofte"}}
	find := func(torrents ...string) (found []string, asked []string) {
		w := &fakenet.World{}
		for i, name := range torrents {
			w.Torrents = append(w.Torrents, torrent.Result{Hash: testkit.Hash(string(rune('1' + i))), Name: name, Seeds: 5})
		}
		s := sktorrent.New(fetch.New(w))
		s.Asked = func(_, what string, _ int, _ error) { asked = append(asked, what) }
		got := New(s).Find(context.Background(), sktorrent.Account{UID: "1", Pass: "x"}, show, 1, 1)
		for _, r := range got.Items {
			found = append(found, r.Name)
		}
		others = nil
		for _, step := range got.Log {
			if step.What == "othername" {
				others = append(others, fmt.Sprint(step.Text, " ", step.N))
			}
		}
		return found, asked
	}

	found, _ := find("Promise Land (2023)(DK)", "Slub S01E01 (SK)[1080p]")
	testkit.Want(t, found, "[Slub S01E01 (SK)[1080p]]")
	testkit.Want(t, others, "[Slub 1]")

	// Nothing is called like the other names: the suggestions say so, and no search is spent on them.
	found, asked := find("Promise Land (2023)(DK)")
	testkit.Want(t, len(found), 0)
	testkit.Want(t, others, "[Slub 0 Gelofte 0]")
	testkit.Want(t, slices.ContainsFunc(asked, func(x string) bool { return strings.HasPrefix(x, "Slub") || strings.HasPrefix(x, "Gelofte") }), false)

	// Found under the first name: the others are not tried.
	found, asked = find("Promise S01E01 (SK)", "Slub S01E01 (SK)")
	testkit.Want(t, found, "[Promise S01E01 (SK)]")
	testkit.Want(t, slices.Contains(asked, "Slub"), false)
}
