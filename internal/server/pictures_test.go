package server

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"coconut/internal/fakenet"
	"coconut/internal/settings"
	"coconut/internal/sktorrent"
	"coconut/internal/testkit"
	"coconut/internal/torrent"
)

const mediaInfo = "Video<br />\r\nWidth : 1 436 pixels<br />\r\nHeight : 1 080 pixels<br />"

func farm(names ...string) []torrent.Result {
	out := make([]torrent.Result, len(names))
	for i, n := range names {
		out[i] = torrent.Result{Hash: testkit.Hash(string("abcdef0123"[i])), Name: n, Seeds: 50 - i}
	}
	return out
}

func TestResolutionFromThePage(t *testing.T) {
	x := start(t, &fakenet.World{About: fakenet.DetailsPage(mediaInfo), Torrents: farm("Farma S18E01 (SK)", "Farma S18E01 (SK)[720p]", "Farma S18E01 CAM")})
	token := x.profile(func(s *settings.Settings) { s.Exclude = []string{"CAM"}; s.Res = []string{"1080p"} })
	for range 2 {
		list := x.streams(token, "tt1:18:1")
		testkit.Want(t, len(list), 1) // the filter by resolution knows it too
		testkit.Want(t, strings.Contains(list[0].Name+list[0].Title, "1080p"), true)
	}
	testkit.Want(t, x.called("details"), 1) // not for a known resolution, not for a hidden torrent, and only once
}

func TestResolutionOnlyForAFew(t *testing.T) {
	w := &fakenet.World{About: "<html>no torrent</html>", Torrents: farm("Farma S18E01 a", "Farma S18E01 b", "Farma S18E01 c")}
	x := start(t, w)
	guest := x.profile(func(s *settings.Settings) { s.Account = sktorrent.Account{} })
	testkit.Want(t, len(x.streams(guest, "tt1:18:1")), 3)
	testkit.Want(t, x.called("details") <= 1, true) // a guest has few requests, they stay for searching
	x = start(t, &fakenet.World{About: "<html>no torrent</html>", Torrents: farm("Farma S18E01")})
	token := x.profile(nil)
	for range 2 {
		testkit.Want(t, len(x.streams(token, "tt1:18:1")), 1)
	}
	testkit.Want(t, x.called("details"), 1) // a page that does not say it is not asked again
}

func TestPlayingGoesBeforeResolutions(t *testing.T) {
	x := start(t, &fakenet.World{About: fakenet.DetailsPage(mediaInfo), Torrents: farm("Farma S18E01 a", "Farma S18E01 b", "Farma S18E01 c")})
	token := x.profile(nil)
	set, _ := x.app.store.Get(token)
	files := x.app.skt.Limits(set.Account).Files
	files.Gap = 300 * time.Millisecond
	old := picturesWait
	defer func() { picturesWait = old }()
	picturesWait = 50 * time.Millisecond
	x.streams(token, "tt1:18:1") // one page is read, two more wait
	if wait := time.Until(files.Turn()); wait > files.Gap {
		t.Errorf("a film would wait %v, more than one place", wait)
	}
	for range 200 {
		if x.called("details") == 3 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the other pages were never read")
}

func TestSlowPageDoesNotHoldTheList(t *testing.T) {
	old := picturesWait
	defer func() { picturesWait = old }()
	picturesWait = 30 * time.Millisecond
	w := &fakenet.World{About: fakenet.DetailsPage(mediaInfo), Torrents: farm("Farma S18E01")}
	slow := make(chan struct{})
	x := startOn(t, w, fakenet.Trip(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "details.php") {
			<-slow
		}
		return w.RoundTrip(r)
	}))
	token := x.profile(nil)
	list := x.streams(token, "tt1:18:1")
	testkit.Want(t, []any{len(list), strings.Contains(list[0].Name+list[0].Title, "1080p")}, "[1 false]")
	close(slow)
	for range 100 { // it goes on in the background
		if _, known := x.app.pictures.get(testkit.Hash("a")); known {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	list = x.streams(token, "tt1:18:1")
	testkit.Want(t, strings.Contains(list[0].Name+list[0].Title, "1080p"), true)
}
