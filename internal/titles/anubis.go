package titles

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"coconut/internal/fetch"
)

// ČSFD puts a robot check (Anubis) before its pages: the visitor computes a proof of work, or waits a few seconds,
// and gets a cookie that lasts for days. Coconut passes it as a browser does. The steps follow
// node-csfd-api by bartholomej (MIT licence). A refusal is something else, then ČSFD is left alone.

const (
	anubisPass   = "/.within.website/x/cmd/anubis/api/pass-challenge"
	anubisAuth   = "techaro.lol-anubis-auth"
	anubisVerify = "techaro.lol-anubis-cookie-verification"
	hardest      = 5 // hex zeros; more would keep a small server busy for too long
)

var (
	challengeRe = regexp.MustCompile(`(?s)<script id="anubis_challenge" type="application/json">(.*?)</script>`)
	refreshRe   = regexp.MustCompile(`(?i)^\s*(\d+)\s*;\s*url=(.+)$`)
	metaRe      = regexp.MustCompile(`(?i)<meta[^>]+http-equiv=["']?refresh["']?[^>]*content=["'](\d+[^"'>]*)`)
)

var errCheck = errors.New("ČSFD: the robot check could not be passed")

// csfdPage asks ČSFD for a page and passes the robot check when there is one.
func (t *Finder) csfdPage(ctx context.Context, address string) ([]byte, *http.Response, error) {
	cookie := t.csfdCookie()
	b, res, err := t.csfdSend(ctx, address, cookie)
	if res == nil || !challengeRe.Match(b) {
		return b, res, err
	}
	t.passing.Lock() // one check at a time, the others use its cookie
	defer t.passing.Unlock()
	if now := t.csfdCookie(); now != cookie {
		return t.csfdSend(ctx, address, now)
	}
	cookie, err = t.pass(ctx, address, b, res)
	if err != nil {
		return b, res, err
	}
	t.mu.Lock()
	t.cookie = cookie
	t.mu.Unlock()
	return t.csfdSend(ctx, address, cookie)
}

func (t *Finder) csfdCookie() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.cookie
}

func (t *Finder) csfdSend(ctx context.Context, address, cookie string) ([]byte, *http.Response, error) {
	if _, err := t.csfdPace.Wait(ctx); err != nil {
		return nil, nil, err
	}
	header := map[string]string{"Accept-Language": "sk,cs;q=0.9,en;q=0.7", "Accept": "text/html"}
	if cookie != "" {
		header["Cookie"] = cookie
	}
	return t.Web.Send(ctx, "GET", address, header, nil)
}

// pass solves the check on a page and returns the cookie that ČSFD gives for it.
func (t *Finder) pass(ctx context.Context, address string, page []byte, res *http.Response) (string, error) {
	var in struct {
		Challenge struct{ ID, RandomData string }
		Rules     struct {
			Algorithm  string
			Difficulty int
		}
	}
	at, err := url.Parse(address)
	if m := challengeRe.FindSubmatch(page); err != nil || m == nil || json.Unmarshal(m[1], &in) != nil {
		return "", errCheck
	}
	started := time.Now()
	q := url.Values{"id": {in.Challenge.ID}, "redir": {address}}
	to := at.ResolveReference(&url.URL{Path: anubisPass})
	switch in.Rules.Algorithm {
	case "fast", "slow":
		hash, nonce, ok := proofOfWork(ctx, in.Challenge.RandomData, in.Rules.Difficulty)
		if !ok {
			return "", errCheck
		}
		q.Set("response", hash)
		q.Set("nonce", strconv.Itoa(nonce))
		q.Set("elapsedTime", strconv.FormatInt(time.Since(started).Milliseconds(), 10))
		to.RawQuery = q.Encode()
	case "metarefresh": // no work, only patience
		delay := 2 * time.Second
		q.Set("challenge", in.Challenge.RandomData)
		to.RawQuery = q.Encode()
		directive := res.Header.Get("Refresh")
		if m := metaRe.FindSubmatch(page); directive == "" && m != nil {
			directive = html.UnescapeString(string(m[1]))
		}
		if m := refreshRe.FindStringSubmatch(directive); m != nil {
			n, _ := strconv.Atoi(m[1])
			u, err := at.Parse(strings.TrimSpace(m[2]))
			if err != nil || u.Host != at.Host {
				return "", errCheck
			}
			delay, to = time.Duration(n)*time.Second, u
		}
		if d, ok := ctx.Deadline(); ok && time.Until(d) < delay {
			return "", errCheck
		}
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return "", errCheck
		}
	default:
		return "", errCheck
	}
	header := map[string]string{}
	if c := cookieOf(res, anubisVerify); c != "" {
		header["Cookie"] = c
	}
	_, got, err := t.Web.Send(context.WithValue(ctx, fetch.NoRedirect{}, true), "GET", to.String(), header, nil)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errCheck, err)
	}
	if c := cookieOf(got, anubisAuth); c != "" {
		return c, nil
	}
	return "", errCheck
}

// cookieOf is "name=value" of a cookie that the answer sets; the name may have an ending after "-".
func cookieOf(res *http.Response, name string) string {
	for _, c := range res.Cookies() {
		if c.Value != "" && (c.Name == name || strings.HasPrefix(c.Name, name+"-")) {
			return c.Name + "=" + c.Value
		}
	}
	return ""
}

// proofOfWork finds a number whose SHA-256 after the data starts with so many hex zeros.
func proofOfWork(ctx context.Context, data string, zeros int) (string, int, bool) {
	if zeros < 0 || zeros > hardest {
		return "", 0, false
	}
	want := strings.Repeat("0", zeros)
	b := []byte(data)
	for nonce := 0; ; nonce++ {
		if nonce%4096 == 0 && ctx.Err() != nil {
			return "", 0, false
		}
		sum := sha256.Sum256(strconv.AppendInt(b, int64(nonce), 10))
		if hash := hex.EncodeToString(sum[:]); strings.HasPrefix(hash, want) {
			return hash, nonce, true
		}
	}
}
