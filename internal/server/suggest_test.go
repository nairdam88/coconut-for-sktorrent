package server

import (
	"context"
	"fmt"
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

func searchWorld() *fakenet.World {
	list := []torrent.Result{}
	add := func(category string, names ...string) {
		for _, n := range names {
			list = append(list, torrent.Result{Hash: fmt.Sprintf("%040x", len(list)+1), Name: n, Category: category, Seeds: 5})
		}
	}
	add("HD Filmy", "Dědictví aneb Kurvahošigutntág (1992)(CZ)[1080p] = CSFD 81%", "Dědictví aneb Kurva se neříká (2014)(CZ) = CSFD 31%", "Skutecna Matka / Killer Mom (2017)(CZ)[720p]", "Rock & Roll (2017)(CZ) = CSFD 55%", "Saw: Hra o přežití / Saw (2004)(CZ) = CSFD 83%")
	add("Seriál", "Party Shore Slovensko S01E11 (SK)[1080p] = CSFD 22%", "Dedictvi / Arvingerne S03E01 (CZ) = CSFD 80%")
	add("xXx", "Party Matka XXX 1080p", "Teenie Party Matka 2 (2019)[WEBRip][.MP4]", "Erotic Party (2019) = CSFD 20%")
	add("Hudba", "VA - Disco Party (2021) FLAC", "Party Tour S01E01 [mp3] = CSFD 80%")
	return &fakenet.World{Torrents: list, About: fakenet.DetailsPage(fakenet.Story)}
}

func (t tester) row(token, kind, text string) []any {
	t.Helper()
	return t.json("/u/" + token + "/catalog/" + kind + "/skt_search/search=" + strings.ReplaceAll(text, " ", "%20") + ".json")["metas"].([]any)
}

// plays is true when the first result is this torrent, and not a card that tells about the limit.
func (t tester) plays(address, name string) bool {
	t.Helper()
	list := each(t.json(address)["streams"], "title")
	return len(list) > 0 && strings.Contains(fmt.Sprint(list[0]), name)
}

// letters types a text as a remote does, and gives what the last letter brings.
func (t tester) letters(token, kind, word string) []any {
	t.Helper()
	for i := 2; i < len(word); i++ {
		t.row(token, kind, word[:i])
	}
	return t.row(token, kind, word)
}

func searching(t *testing.T, w *fakenet.World, login bool) (tester, string) {
	x := start(t, w)
	x.app.discover.Typing, x.app.discover.Quiet = time.Millisecond, 5*time.Millisecond
	return x, x.profile(func(s *settings.Settings) {
		if s.SearchRow = true; !login {
			s.Account = sktorrent.Account{}
		}
	})
}

func TestTypingAsksOnlyForSuggestions(t *testing.T) {
	x, token := searching(t, searchWorld(), false)
	testkit.Want(t, each(x.letters(token, "movie", "ded"), "name"), "[Dědictví aneb Kurvahošigutntág (1992) Dědictví aneb Kurva se neříká (2014)]") // from the third letter
	testkit.Want(t, each(x.letters(token, "movie", "kurvahosigutntag"), "name"), "[Dědictví aneb Kurvahošigutntág (1992)]")
	testkit.Want(t, each(x.letters(token, "movie", "kurva dedi"), "name"), "[Dědictví aneb Kurvahošigutntág (1992) Dědictví aneb Kurva se neříká (2014)]") // in any order
	testkit.Want(t, each(x.letters(token, "movie", "rock & r"), "name"), "[Rock & Roll (2017)]")
	testkit.Want(t, each(x.letters(token, "movie", "saw"), "name"), "[Saw: Hra o přežití (2004)]")
	testkit.Want(t, each(x.letters(token, "series", "dedictvi"), "name"), "[Dedictvi]")
	testkit.Want(t, []int{x.called("search "), x.called("suggest ")}, "[0 4]") // "ded", "kur", "roc" and "saw" brought everything
}

func TestSuggestionsShowOnlyVideos(t *testing.T) {
	x, token := searching(t, searchWorld(), true)
	testkit.Want(t, each(x.letters(token, "series", "party"), "name"), "[Party Shore Slovensko]")
	testkit.Want(t, each(x.letters(token, "movie", "party"), "name"), "[]")
	testkit.Want(t, x.called("search "), 0)
	testkit.Want(t, each(x.letters(token, "movie", "skutecna"), "name"), "[Skutecna Matka (2017)]") // has no ČSFD in its name, so one real search found it
	testkit.Want(t, x.called("search "), 1)
}

// "with" is not looked for, so "wit" finds nothing. That must not decide about the whole word.
func TestHalfOfASmallWord(t *testing.T) {
	w := searchWorld()
	list := w.Torrents
	w.Torrents = nil
	for i := range 30 {
		w.Torrents = append(w.Torrents, torrent.Result{Hash: fmt.Sprintf("%040x", 500+i), Name: fmt.Sprintf("Gone Girl (2014)(CZ)[%d] = CSFD 80%%", i)})
	}
	w.Torrents = append(append(w.Torrents, torrent.Result{Hash: testkit.Hash("9"), Name: "Jih proti severu / Gone With the Wind (1939)(CZ) = CSFD 83%"}), list...)
	x, token := searching(t, w, true)
	testkit.Want(t, each(x.letters(token, "movie", "gone with the win"), "name"), "[Jih proti severu (1939)]")
	testkit.Want(t, []int{x.called("suggest gone wit csfd"), x.called("suggest gone win csfd"), x.called("search gone with the win")}, "[1 1 0]")
}

func TestSuggestionsStopWorking(t *testing.T) {
	w := searchWorld()
	w.NoNames = true
	x, token := searching(t, w, true)
	testkit.Want(t, each(x.letters(token, "movie", "kurvahosigutntag"), "name"), "[Dědictví aneb Kurvahošigutntág (1992)]")
	testkit.Want(t, x.called("suggest "), 1) // not asked again for a while
}

// A letter that comes before the answer to the last one does not throw that answer away.
func TestFastLettersKeepAnswers(t *testing.T) {
	w := searchWorld()
	w.Slow = func(path string) time.Duration {
		if strings.HasSuffix(path, "/search.php") {
			return 400 * time.Millisecond
		}
		return 0
	}
	x, token := searching(t, w, true)
	x.row(token, "movie", "ku")
	for _, now := range []string{"kurv", "kurva"} {
		ctx, stop := context.WithTimeout(t.Context(), 200*time.Millisecond)
		req, _ := http.NewRequestWithContext(ctx, "GET", x.url+"/u/"+token+"/catalog/movie/skt_search/search="+now+".json", nil)
		http.DefaultClient.Do(req)
		stop()
	}
	time.Sleep(700 * time.Millisecond)
	testkit.Want(t, len(x.row(token, "movie", "kurvahos")), 1)
	testkit.Want(t, []int{x.called("search "), x.called("suggest kurvahos")}, "[0 0]")
}

func TestSpokenTextIsSearchedAtOnce(t *testing.T) {
	x, token := searching(t, searchWorld(), true)
	testkit.Want(t, each(x.row(token, "movie", "kurvahosigutntag"), "poster"), fmt.Sprintf("[https://cdn.sktorrent.eu/obrazky/%040x.jpg]", 1))
	testkit.Want(t, x.called("search kurvahosigutntag"), 1)
}

func TestPictures(t *testing.T) {
	w := searchWorld()
	w.Cine = `{"id":"tt5","name":"Saw","releaseInfo":"2004","poster":"https://pictures/saw.jpg"}`
	x, token := searching(t, w, true)
	poster := func(text string) string {
		return x.letters(token, "movie", text)[0].(map[string]any)["poster"].(string)
	}
	first := poster("saw")
	testkit.Want(t, strings.HasPrefix(first, x.url+"/picture/") && !strings.Contains(first, token), true)
	testkit.Want(t, x.open(first), "302 https://pictures/saw.jpg")
	testkit.Want(t, poster("saw") == first, true) // the same address, so it does not blink
	testkit.Want(t, x.called("search "), 0)
	testkit.Want(t, x.open(poster("kurvahosigutntag")), fmt.Sprintf("302 https://cdn.sktorrent.eu/obrazky/%040x.jpg", 1))
	testkit.Want(t, x.called("search "), 1)
	testkit.Want(t, x.open(x.url+"/picture/nothing/0"), "404 ")

	x, token = searching(t, searchWorld(), false) // a guest has too few searches for pictures
	before := x.called("search ")
	first = poster("kurvahosigutntag")
	testkit.Want(t, x.open(first), "200 ")
	testkit.Want(t, x.called("search ")-before, 0)
	testkit.Want(t, poster("kurvahosigutntag") != first, true) // a card may get better the next time
}

// A long show is opened with two searches, and none of them is lost: playing needs both.
func TestSuggestedShowOpens(t *testing.T) {
	w := &fakenet.World{About: fakenet.DetailsPage(fakenet.Story)}
	for s := 6; s > 0; s-- {
		for e := 12; e > 0; e-- {
			w.Torrents = append(w.Torrents, torrent.Result{Hash: fmt.Sprintf("%040x", s*100+e), Name: fmt.Sprintf("Farma S%02dE%02d (SK) = CSFD 16%%", s, e), Category: "Seriál", Seeds: 5})
		}
	}
	x, token := searching(t, w, false)
	id := each(x.letters(token, "series", "farma"), "id")[0].(string)
	open := func() any { return x.json("/u/" + token + "/meta/series/" + id + ".json")["meta"] }
	all := "map[1:12 2:12 3:12 4:12 5:12 6:12]"
	for range 100 { // the seasons in the middle come later
		if fmt.Sprint(counts(open())) == all {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	testkit.Want(t, counts(open()), all)
	testkit.Want(t, x.plays("/u/"+token+"/stream/series/"+id+":2:7.json", "Farma S02E07"), true)
	testkit.Want(t, x.called("search "), 2)
}

// A guest has 4 places in a minute, and opening a page takes one too. Two titles must fit, with playing.
func TestGuestOpensTwoTitles(t *testing.T) {
	w := searchWorld()
	for e := 40; e > 0; e-- {
		w.Torrents = append(w.Torrents, torrent.Result{Hash: fmt.Sprintf("%040x", 1000+e), Name: fmt.Sprintf("Farma S18E%02d (SK) = CSFD 16%%", e), Category: "Seriál", Seeds: 5})
	}
	x, token := searching(t, w, false)
	play := func(kind, word, episode, name string) bool {
		id := each(x.letters(token, kind, word), "id")[0].(string)
		x.json("/u/" + token + "/meta/" + kind + "/" + id + ".json")
		return x.plays("/u/"+token+"/stream/"+kind+"/"+id+episode+".json", name)
	}
	testkit.Want(t, play("movie", "kurvahos", "", "Dědictví aneb Kurvahošigutntág (1992)"), true)
	testkit.Want(t, play("series", "farma", ":18:3", "Farma S18E03"), true)
}
