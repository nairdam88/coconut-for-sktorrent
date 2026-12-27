package server

import (
	"net/http"
	"strings"
	"sync/atomic"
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

func TestTwoPagesAtOnceAndFewInAMinute(t *testing.T) {
	w := &fakenet.World{About: fakenet.DetailsPage(mediaInfo), Torrents: farm("Farma S18E01 a", "Farma S18E01 b", "Farma S18E01 c", "Farma S18E01 d", "Farma S18E01 e", "Farma S18E01 f", "Farma S18E01 g", "Farma S18E01 h")}
	both := make(chan struct{}, 2)
	var pages atomic.Int32
	x := startOn(t, w, fakenet.Trip(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "details.php") && pages.Add(1) <= 2 { // each of the first two waits for the other
			both <- struct{}{}
			for len(both) < 2 {
				time.Sleep(time.Millisecond)
			}
		}
		return w.RoundTrip(r)
	}))
	token := x.profile(nil)
	set, _ := x.app.store.Get(token)
	begin := time.Now()
	list := x.streams(token, "tt1:18:1")
	got := 0
	for _, s := range list {
		if strings.Contains(s.Name+s.Title, "1080p") {
			got++
		}
	}
	testkit.Want(t, []any{len(list), got >= 2, time.Since(begin) < picturesWait}, "[8 true true]")
	testkit.Want(t, time.Until(x.app.skt.Limits(set.Account).Files.Turn()) <= 0, true) // a film can start at once
	for range 4 {
		time.Sleep(50 * time.Millisecond)
		x.streams(token, "tt1:18:1")
	}
	testkit.Want(t, pages.Load(), 6) // the rest only after a minute
}

func TestNoPagesAfterARefusal(t *testing.T) {
	w := &fakenet.World{About: fakenet.DetailsPage(mediaInfo), Torrents: farm("Farma S18E01 a", "Farma S18E01 b", "Farma S18E01 c", "Farma S18E01 d", "Farma S18E01 e")}
	var pages atomic.Int32
	x := startOn(t, w, fakenet.Trip(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "details.php") {
			pages.Add(1)
			return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {"60"}}, Body: http.NoBody, Request: r}, nil
		}
		return w.RoundTrip(r)
	}))
	testkit.Want(t, len(x.streams(x.profile(nil), "tt1:18:1")), 5) // the list is there anyway
	time.Sleep(100 * time.Millisecond)
	testkit.Want(t, pages.Load() <= 2, true)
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
