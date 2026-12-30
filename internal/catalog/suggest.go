package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"coconut/internal/sktorrent"
	"coconut/internal/text"
	"coconut/internal/titles"
	"coconut/internal/torrent"
)

// Nuvio on a TV asks after every letter, and with a remote a letter takes a second or more. A real search for each
// would use up the minute before the word is written. So while somebody types, the titles come from SKTorrent's own
// suggestions, which do not count in the limit. A real search is made only when they know nothing.

// typing is what one link typed last.
type typing struct {
	text    string
	at      time.Time
	gap     time.Duration // since the text before
	letters bool          // it grows letter by letter; a spoken or pasted text comes at once
}

const (
	typingTime = 15 * time.Second        // a longer pause and it is a new search
	searchTime = 1500 * time.Millisecond // a search must still fit before the player gives up
)

func (d *Discover) typed(token, now string) typing {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.latest) > 1000 {
		clear(d.latest)
	}
	x := d.latest[token]
	if x.text == now { // the other kind asks for the same text
		return x
	}
	gap := time.Since(x.at)
	on := x.text != "" && gap < typingTime && (strings.HasPrefix(now, x.text) || strings.HasPrefix(x.text, now))
	d.latest[token] = typing{now, time.Now(), gap, on}
	return d.latest[token]
}

func (d *Discover) still(token, now string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.latest[token].text == now
}

// finished is when a text counts as written to the end. That depends on how fast this person types.
func (d *Discover) finished(ctx context.Context, x typing) time.Time {
	most := d.Quiet * 5
	wait := min(max(x.gap*3/2, d.Quiet), most)
	if question(x.text) == "" { // "the" is mostly only a beginning
		wait = most
	}
	until := x.at.Add(wait)
	if end, ok := ctx.Deadline(); ok && end.Add(-searchTime).Before(until) {
		return end.Add(-searchTime)
	}
	return until
}

// quiet waits until then and tells if nobody typed on.
func (d *Discover) quiet(ctx context.Context, token string, x typing) bool {
	select {
	case <-time.After(time.Until(d.finished(ctx, x))):
		return ctx.Err() == nil && d.still(token, x.text)
	case <-ctx.Done():
		return false
	}
}

type suggested struct {
	words, names []string
	at           time.Time
}

// SKTorrent leaves these words out of a question (the usual list of its database). A half of one, as "wit" for "with",
// finds nothing, so such an answer must not be used for the whole word.
const unsought = " about are com for from how the this und was what when where who will with www "

// question is what is left of a text to ask with, "" when it has only short words or "the".
func question(now string) string {
	return strings.Join(text.Filter(strings.Fields(now), func(w string) bool {
		w = strings.ReplaceAll(text.Words(w), " ", "")
		return len([]rune(w)) >= sktorrent.SuggestLetters && !strings.Contains(unsought, " "+w+" ")
	}), " ")
}

func begins(words []string, with string) bool {
	return slices.ContainsFunc(words, func(w string) bool { return strings.HasPrefix(w, with) })
}

// names are what SKTorrent suggests for the text: only films and shows, because they have their ČSFD rating in the
// name, and music, games, books and 18+ have not. all is false when there may be more.
func (d *Discover) names(ctx context.Context, now string) (names []string, all bool) {
	what := question(now)
	if what == "" {
		return nil, false
	}
	asked, words := strings.Fields(text.Words(what)), strings.Fields(text.Words(now))
	fitting := func(list []string) []string {
		return text.Filter(list, func(name string) bool {
			in := strings.Fields(text.Words(name))
			return !slices.ContainsFunc(words, func(w string) bool { return !begins(in, w) })
		})
	}
	d.mu.Lock()
	for _, x := range d.suggested { // fewer letters may have brought everything, then nobody is asked
		if time.Since(x.at) < freshTime && !slices.ContainsFunc(x.words, func(w string) bool { return !begins(asked, w) }) {
			d.mu.Unlock()
			return fitting(x.names), true
		}
	}
	d.mu.Unlock()
	answer := make(chan []string, 1)
	go func() { // the next letter ends this question of the player, but the answer is still good for it
		found, err := d.skt.Suggest(context.WithoutCancel(ctx), what+" csfd", func() bool { return ctx.Err() == nil })
		if err == nil && len(found) < sktorrent.SuggestMost {
			d.mu.Lock()
			d.suggested = append(d.suggested, suggested{asked, found, time.Now()})
			d.suggested = d.suggested[max(0, len(d.suggested)-100):]
			d.mu.Unlock()
		}
		answer <- found
	}()
	select {
	case found := <-answer:
		return fitting(found), len(found) < sktorrent.SuggestMost
	case <-ctx.Done():
		return nil, false
	}
}

var sound = regexp.MustCompile(`\bflac\b|\bmp3\b|\bkbps\b|\baudiokniha|\bmluvene slovo`)

func suggestedGroups(names []string) []*group {
	var list []torrent.Result
	for _, n := range names {
		if !sound.MatchString(text.Fold(n)) {
			list = append(list, torrent.Result{Name: n})
		}
	}
	return groups(list)
}

// ---- Pictures ----

// A suggestion does not say which torrent it is, so its picture is not known. The player gets our address, and when it
// really shows the title, the picture is looked for: in the film database, then one search finds those of the whole row.
type picture struct {
	g       *group
	account sktorrent.Account
	token   string
	typed   typing
	tries   int    // so many times only a card was given; the address changes then, so that the player asks again
	address string // found
}

const (
	PicturePath  = "/picture/" // the server puts its own address before it
	picturesKeep = 1000
	forTitles    = 5 // so many searches stay free for opening titles
)

func (d *Discover) pictureOf(p picture) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	sum := sha256.Sum256([]byte(d.secret + p.g.key + "|" + p.account.Key()))
	id := hex.EncodeToString(sum[:12])
	old := d.wanted[id]
	if hash := d.hashes[p.g.key]; hash != "" && old.address == "" {
		return titles.Poster(hash)
	}
	if len(d.wanted) > picturesKeep {
		clear(d.wanted)
	}
	p.tries, p.address = old.tries, old.address
	d.wanted[id] = p
	return fmt.Sprint(PicturePath, id, "/", p.tries)
}

// remember keeps which torrent has the picture of a title.
func (d *Discover) remember(list []torrent.Result) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.hashes) > picturesKeep {
		clear(d.hashes)
	}
	for _, g := range groups(list) {
		if d.hashes[g.key] == "" {
			d.hashes[g.key] = g.hash
		}
	}
}

// searchPictures makes one search for a whole row, when enough of them are free.
func (d *Discover) searchPictures(ctx context.Context, a sktorrent.Account, what string) {
	ctx = sktorrent.For(ctx, "picture")
	d.rows.Get(ctx, a.Key()+"|"+what, 10*time.Second, func(ctx context.Context) (bool, time.Duration, error) {
		if d.skt.Limits(a).Search.Free() <= forTitles {
			return false, 0, nil
		}
		p, err := d.skt.Search(ctx, a, what, "0")
		d.remember(p.Items)
		return true, freshTime, err
	})
}

// Picture finds the address of a picture. Without one, name is what can be written on a card.
func (d *Discover) Picture(ctx context.Context, id string) (address, name string, year int) {
	newest := func() (p picture, ok bool) { d.mu.Lock(); defer d.mu.Unlock(); p, ok = d.wanted[id]; return p, ok }
	p, ok := newest()
	if !ok {
		return "", "", 0
	}
	known := func() string {
		d.mu.Lock()
		defer d.mu.Unlock()
		if hash := d.hashes[p.g.key]; hash != "" && p.address == "" {
			return titles.Poster(hash)
		}
		return p.address
	}
	if address = known(); address == "" && p.g.kind == "movie" {
		address = d.titles.PosterOf(ctx, p.g.names, p.g.year)
	}
	for address == "" && p.account.OK() && ctx.Err() == nil { // guests have too few searches for this
		if d.quiet(ctx, p.token, p.typed) {
			d.searchPictures(ctx, p.account, p.typed.text)
			address = known()
			break
		}
		select { // the longer text may show this title too
		case <-ctx.Done():
		case <-time.After(100 * time.Millisecond):
		}
		if x, ok := newest(); ok {
			p = x
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if x, ok := d.wanted[id]; ok {
		if x.address = address; address == "" {
			x.tries++
		}
		d.wanted[id] = x
	}
	return address, p.g.names[0], p.g.year
}
