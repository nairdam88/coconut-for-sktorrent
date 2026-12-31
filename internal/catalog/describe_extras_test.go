package catalog

import (
	"testing"

	"coconut/internal/sktorrent"
	"coconut/internal/testkit"
	"coconut/internal/titles"
)

// The torrent page names a few actors; a film of a list has the whole cast, with photos.
func TestDescribeKeepsTheListCast(t *testing.T) {
	list := &titles.Meta{Cast: []string{"A", "B"}, Extras: &titles.Extras{Cast: []titles.Person{{Name: "A", Photo: "p"}, {Name: "B"}}}}
	m := Describe(titles.Meta{Type: "movie"}, &sktorrent.Details{Cast: []string{"A"}}, list, "sk", "")
	testkit.Want(t, []any{m.Cast, len(m.Extras.Cast)}, "[[A B] 2]")
}
