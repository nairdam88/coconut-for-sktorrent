package titles

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"coconut/internal/fetch"
	"coconut/internal/testkit"
)

// guarded is ČSFD behind its robot check.
type guarded struct {
	calls  []string
	refuse bool // the right answer gets no cookie
}

func (g *guarded) RoundTrip(r *http.Request) (*http.Response, error) {
	res := httptest.NewRecorder()
	g.calls = append(g.calls, r.URL.Path)
	switch c := r.Header.Get("Cookie"); {
	case r.URL.Path == anubisPass:
		q := r.URL.Query()
		sum := sha256.Sum256([]byte("abc" + q.Get("nonce")))
		if hash := hex.EncodeToString(sum[:]); !g.refuse && hash == q.Get("response") && strings.HasPrefix(hash, "000") && c == anubisVerify+"=v" && q.Get("id") == "7" {
			http.SetCookie(res, &http.Cookie{Name: anubisAuth, Value: "yes"})
			res.Header().Set("Location", q.Get("redir"))
			res.WriteHeader(302)
		} else {
			res.WriteHeader(403)
		}
	case c == anubisAuth+"=yes":
		fmt.Fprint(res, "the page")
	default:
		http.SetCookie(res, &http.Cookie{Name: anubisVerify, Value: "v"})
		fmt.Fprint(res, `<title>Making sure you're not a bot!</title><script id="anubis_challenge" type="application/json">{"rules":{"algorithm":"fast","difficulty":3},"challenge":{"id":"7","randomData":"abc"}}</script>`)
	}
	return res.Result(), nil
}

func TestRobotCheck(t *testing.T) {
	g := &guarded{}
	f := New(fetch.New(g))
	f.csfdPace.Gap = 0
	for range 2 {
		b, _, err := f.csfdPage(context.Background(), "https://www.csfd.cz/hledat/?q=x")
		testkit.Want(t, []any{string(b), err}, []any{"the page", nil})
	}
	testkit.Want(t, strconv.Itoa(len(g.calls)), "4") // page, pass, page; the cookie serves the next one

	g = &guarded{refuse: true}
	f = New(fetch.New(g))
	f.csfdPace.Gap = 0
	_, _, err := f.csfdPage(context.Background(), "https://www.csfd.cz/hledat/?q=x")
	testkit.Want(t, err != nil, true)
	if _, _, ok := proofOfWork(context.Background(), "abc", hardest+1); ok {
		t.Error("too hard a check was solved")
	}
}
