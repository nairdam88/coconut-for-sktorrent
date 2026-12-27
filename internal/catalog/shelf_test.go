package catalog

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"coconut/internal/fakenet"
	"coconut/internal/fetch"
	"coconut/internal/settings"
	"coconut/internal/sktorrent"
	"coconut/internal/testkit"
	"coconut/internal/titles"
	"coconut/internal/torrent"
)

func TestSuitable(t *testing.T) {
	r := func(name string, genres ...string) torrent.Result { return torrent.Result{Name: name, Genres: genres} }
	testkit.Want(t, suitable(r("South Park 29. série"), true), false)
	testkit.Want(t, suitable(r("Niečo", "Horor"), true), false)
	testkit.Want(t, suitable(r("Zootropolis 2", "krimi"), true), true)
	testkit.Want(t, suitable(r("Niečo", "Horor"), false), true)
	testkit.Want(t, suitable(r("Niečo", "Erotický"), false), false)
}

func newLists(w *fakenet.World) *Shelf {
	web := fetch.New(w)
	titles := titles.New(web)
	titles.Wiki.Pace.Gap, titles.Wiki.Retry = 0, time.Millisecond
	return NewShelf(sktorrent.New(web), titles)
}

// An old list is loaded again when somebody opens it, and that opening already shows the new one.
func TestOldListIsRenewed(t *testing.T) {
	w := &fakenet.World{Torrents: []torrent.Result{{Hash: testkit.Hash("1"), Name: "Prvý film (2026)(CZ)[1080p]", Category: "Filmy"}}}
	x := newLists(w)
	open := func(hours time.Duration) any {
		c := settings.CatalogByID("skt_docs")
		metas, _ := x.List(t.Context(), sktorrent.Account{}, c, 0, hours*time.Hour)
		return len(metas)
	}
	testkit.Want(t, open(6), 1)
	w.Lock()
	w.Torrents = append(w.Torrents, torrent.Result{Hash: testkit.Hash("2"), Name: "Druhý film (2026)(CZ)[1080p]", Category: "Filmy"})
	w.Unlock()
	testkit.Want(t, open(6), 1) // still new enough
	x.mu.Lock()
	old := x.pages["skt_docs0"]
	old.loaded = time.Now().Add(-7 * time.Hour)
	x.skt = sktorrent.New(fetch.New(w)) // hours later the page itself is forgotten too
	x.mu.Unlock()
	testkit.Want(t, []any{open(24), open(12), open(6)}, "[1 1 2]")
}

func TestListInEnglish(t *testing.T) {
	r := torrent.Result{Hash: testkit.Hash("1"), Name: "Relácia (2025)(CZ)", Category: "TV Pořad", Size: 2 << 30}
	list := []titles.Meta{DirectMeta(r, "movie", "sk"), {Name: "Known", Description: "Story"}}
	english := InLanguage(list, "en")
	testkit.Want(t, []any{english[0].Description == r.About("en"), english[1].Description, list[0].Description == r.About("sk")}, "[true Story true]") // the shared list stays
}

// The first page can be only episodes of one show. The next page fills the list.
func TestShortListIsFilled(t *testing.T) {
	w := &fakenet.World{}
	for i := range 24 {
		w.Torrents = append(w.Torrents, torrent.Result{Hash: fmt.Sprintf("%040x", i+1), Name: fmt.Sprintf("Prvá šou S01E%02d (CZ)[1080p]", i+1), Category: "Seriál"})
	}
	for i := range 22 {
		w.Torrents = append(w.Torrents, torrent.Result{Hash: fmt.Sprintf("%040x", i+100), Name: fmt.Sprintf("Druhá šou %c S01E01 (CZ)[1080p]", 'a'+i), Category: "Seriál"})
	}
	x := newLists(w)
	open := func(skip int) (int, bool) {
		metas, done := x.List(t.Context(), sktorrent.Account{UID: "7", Pass: "hash", Name: "me"}, settings.CatalogByID("skt_series_trending"), skip, 24*time.Hour)
		return len(metas), done
	}
	n, done := open(0)
	testkit.Want(t, []any{n, done}, "[1 false]") // not kept by the player, more is coming
	for i := 0; i < 50 && !done; i++ {
		time.Sleep(50 * time.Millisecond)
		n, done = open(0)
	}
	testkit.Want(t, []any{n, done}, "[23 true]")
}

// Filling a short list does not hold up a list that somebody opens.
func TestFillingLeavesPlace(t *testing.T) {
	w := &fakenet.World{Torrents: []torrent.Result{{Hash: testkit.Hash("1"), Name: "Prvý film (2026)(CZ)[1080p]", Category: "Dokument"}}}
	x := newLists(w)
	for _, id := range []string{"skt_docs", "skt_docs_trending"} {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		metas, _ := x.List(ctx, sktorrent.Account{}, settings.CatalogByID(id), 0, 24*time.Hour)
		testkit.Want(t, len(metas), 1)
		cancel()
		time.Sleep(700 * time.Millisecond) // time for the filling to take what it can
	}
}

// After a restart the saved list is there, also when SKTorrent refuses to give a newer one.
func TestListsStayAfterRestart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "lists.json")
	open := func(x *Shelf) string {
		metas, done := x.List(t.Context(), sktorrent.Account{}, settings.CatalogByID("skt_docs"), 0, 24*time.Hour)
		if len(metas) == 0 {
			return fmt.Sprint(done)
		}
		return fmt.Sprint(len(metas), " ", metas[0].Name, " / ", InLanguage(metas, "en")[0].Description)
	}
	x := newLists(&fakenet.World{Torrents: []torrent.Result{{Hash: testkit.Hash("1"), Name: "Prvý film (2026)(CZ)[1080p]", Category: "Dokument"}}})
	x.Read(file)
	first := open(x)
	testkit.Want(t, strings.HasPrefix(first, "1 Prvý film (2026) / Prvý film (2026)(CZ)[1080p]\nDocumentary, "), true)

	w := &fakenet.World{Limited: true}
	x = newLists(w)
	x.Read(file)
	testkit.Want(t, open(x), first)
	w.Lock()
	testkit.Want(t, slices.Contains(w.Calls, "list 17 #0"), false) // still new enough, nothing is asked
	w.Unlock()
	x.mu.Lock()
	x.pages["skt_docs0"].loaded = time.Now().Add(-90 * time.Hour)
	x.mu.Unlock()
	testkit.Want(t, open(x), first) // too old, but there is no newer one
	os.WriteFile(file, []byte("{broken"), 0o600)
	x = newLists(w)
	x.Read(file)
	testkit.Want(t, len(x.pages), 0)
}
