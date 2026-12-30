// Package search finds the torrents of a title on SKTorrent.
package search

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"coconut/internal/fetch"
	"coconut/internal/journal"
	"coconut/internal/sktorrent"
	"coconut/internal/text"
	"coconut/internal/titles"
	"coconut/internal/torrent"
)

// Turns a title and an episode into as few SKTorrent searches as possible.

type Finder struct {
	skt  *sktorrent.Client
	mu   sync.Mutex
	long map[string]string // shows with too many torrents for one page, and the name that finds them
}

func New(s *sktorrent.Client) *Finder { return &Finder{skt: s, long: map[string]string{}} }

type found struct {
	Items []torrent.Result
	Log   []journal.Step
	Err   error
}

func exact(name string, s, e int) string {
	return fmt.Sprintf("%s S%sE%s", name, text.Pad(s), text.Pad(e))
}

var (
	typeWord = regexp.MustCompile(`(?i)TV (?:Mini )?Series`)
	tail     = regexp.MustCompile(`[\s:,-]+$`)
)

const suggestTime = 3 * time.Second // the player waits

// searchNames are the names as they are typed into the search: no accents, no brackets, also without a subtitle.
func searchNames(names []string) []string {
	var out []string
	for _, n := range names {
		n = text.Plain(strings.TrimSpace(typeWord.ReplaceAllString(torrent.BracketRe.ReplaceAllString(n, ""), "")))
		out = append(out, n)
		if a, _, ok := strings.Cut(n, ":"); ok {
			out = append(out, a)
		}
	}
	return text.Unique(out)
}

func (f *Finder) Find(ctx context.Context, a sktorrent.Account, t titles.Title, s, e int) found {
	ctx = sktorrent.For(ctx, "play")
	var out found
	names := searchNames(t.Names)
	if len(names) == 0 {
		return out
	}
	wanted, seen, sure := torrent.TitleWords(names), map[string]bool{}, map[string]bool{}
	var ep *torrent.EpisodeMatcher
	if t.Series {
		ep = torrent.NewEpisodeMatcher(s, e)
	}
	fits := func(r torrent.Result) bool {
		return (sure[r.Hash] || torrent.TitleMatches(r.Name, wanted)) && (ep == nil || ep.Match(r.Name))
	}
	some := func(ok func(torrent.Result) bool) bool { return len(text.Filter(out.Items, ok)) > 0 }

	// ask runs one search and returns whether its page was full.
	asked := map[string]bool{}
	ask := func(what, number string) bool {
		if asked[what+number] || fetch.Waiting(out.Err) {
			return false
		}
		asked[what+number] = true
		p, err := f.skt.Search(ctx, a, what, number)
		if err != nil {
			out.Err = err
			out.Log = append(out.Log, journal.Step{What: "search", Text: what, Error: journal.ErrorCode(err)})
			return false
		}
		out.Log = append(out.Log, journal.Step{What: "search", Text: what, N: len(p.Items), Of: len(p.Items)})
		for _, r := range p.Items {
			if t.CSFDSure && what == t.CSFD {
				sure[r.Hash] = true
			}
			if !seen[r.Hash] {
				seen[r.Hash] = true
				out.Items = append(out.Items, r)
			}
		}
		return p.Full
	}

	// A show known to be long: one exact search instead of two or three.
	f.mu.Lock()
	long := f.long[t.ID]
	f.mu.Unlock()
	if t.Series && long != "" {
		ask(exact(long, s, e), "0")
	}
	full := ""
	if long == "" || !some(fits) {
		for _, what := range text.Unique([]string{t.CSFD, names[0]}) {
			more := ask(what, "0")
			if more && full == "" {
				full = what
			}
			if more && !t.Series { // the year finds an older film at once, the next page only maybe
				before := len(out.Items)
				if t.Year > 0 && what != t.CSFD {
					ask(what+" "+text.Itoa(t.Year), "0")
				}
				if len(out.Items) == before {
					ask(what, "1")
				}
			}
			// A sure ČSFD link answered: the name would return the same torrents again.
			if t.CSFDSure && what == t.CSFD && (some(fits) || more && t.Series) {
				break
			}
		}
	}
	// Nothing about this title yet: the other names and the first three words of long ones.
	related := func(r torrent.Result) bool { return sure[r.Hash] || torrent.TitleMatches(r.Name, wanted) }
	if !some(related) {
		var other []string
		for i, n := range names {
			if i > 0 {
				other = append(other, n)
			}
			if p := strings.Fields(n); len(p) > 3 {
				other = append(other, tail.ReplaceAllString(strings.Join(p[:3], " "), ""))
			}
		}
		other = text.Unique(other)
		for _, what := range other[:min(len(other), 4)] {
			if ask(what, "0"); some(related) {
				break
			}
		}
	}
	// The page shows the 24 newest torrents, so an older episode of a long show must be asked for exactly.
	if t.Series && some(related) && (!some(fits) || full != "") {
		name := commonName(names, out.Items)
		if name != "" {
			before := len(out.Items)
			ask(exact(name, s, e), "0")
			if full != "" && len(text.Filter(out.Items[before:], fits)) > 0 {
				f.remember(t.ID, name)
			}
			if !some(fits) {
				ask(name+" S"+text.Pad(s), "0")
			}
		}
		// Packs of the whole show are often the oldest torrents, on the last page.
		for p := 1; p < maxPages && full != "" && !some(fits) && ask(full, text.Itoa(p)); p++ {
		}
	}
	// Other titles can have the first name, so torrents "about" the show are no proof. When the episode is still
	// missing, the other names are tried too. The suggestions cost no search and are asked first.
	if t.Series && !some(fits) {
		tried := 0
		for _, what := range names[1:] {
			if tried == 2 || some(fits) || fetch.Waiting(out.Err) {
				break
			}
			if asked[what+"0"] {
				continue
			}
			step := journal.Step{What: "othername", Text: what, Of: 1}
			if f.named(ctx, what) {
				step.N = 1
			}
			out.Log = append(out.Log, step)
			if step.N == 0 {
				continue
			}
			tried++
			if ask(what, "0") && !some(fits) {
				ask(exact(what, s, e), "0")
			}
		}
	}
	left := func(what string, ok func(torrent.Result) bool) {
		before := out.Items
		out.Items = text.Filter(before, ok)
		s := journal.Step{What: what, N: len(out.Items), Of: len(before)}
		if s.N < s.Of {
			s.Names = resultNames(text.Filter(before, func(r torrent.Result) bool { return !ok(r) }))
		}
		out.Log = append(out.Log, s)
	}
	if len(out.Items) > 0 {
		out.Log = append(out.Log, journal.Step{What: "all", N: len(out.Items), Of: len(out.Items), Names: resultNames(out.Items)})
	}
	left("title", related)
	if !t.Series {
		out.Items, out.Log = onlyFilm(out.Items, out.Log, names, t.Year, sure)
	}

	if t.Series && len(out.Items) > 0 {
		left("episode", fits)
	}
	return out
}

var yearsRange = regexp.MustCompile(`\b(?:19|20)\d{2}\s*-\s*(?:(?:19|20)\d{2}|\d{2})\b`)

// otherFilm: a year in the name that is too far, such as Jánošík of 1963 and of 2025. A collection has more years.
func otherFilm(name string, year, far int) bool {
	if torrent.NameYear.FindString(name) == "" || yearsRange.MatchString(name) {
		return false
	}
	for _, y := range torrent.YearRe.FindAllString(name, -1) {
		if n := text.Atoi(y); n >= year-far && n <= year+far {
			return false
		}
	}
	return true
}

var showMark = regexp.MustCompile(`(?i)\bS\d{1,2}(?:[._-]?E\d{1,3})?\b`)

// onlyFilm leaves out what only has a similar name: other films by their year, and episodes of shows. The databases differ
// by a year or two, but that much is allowed only for exactly the same name. Torrents with the film's ČSFD link stay.
func onlyFilm(items []torrent.Result, notes []journal.Step, names []string, year int, sure map[string]bool) ([]torrent.Result, []journal.Step) {
	wanted := map[string]bool{}
	for _, n := range names {
		wanted[text.Letters(n)] = true
	}
	exact := func(r torrent.Result) bool {
		parts, _, _ := torrent.SplitName(r.Name)
		return slices.ContainsFunc(parts, func(n string) bool { return wanted[text.Letters(n)] })
	}
	leave := func(what string, always bool, ok func(torrent.Result) bool) {
		kept := text.Filter(items, func(r torrent.Result) bool { return sure[r.Hash] || ok(r) })
		if len(kept) == len(items) || len(kept) == 0 && !always {
			return
		}
		gone := text.Filter(items, func(r torrent.Result) bool { return !sure[r.Hash] && !ok(r) })
		notes = append(notes, journal.Step{What: what, N: len(kept), Of: len(items), Names: resultNames(gone)})
		items = kept
	}
	// Some films are shown as a short series on SKTorrent, so episodes stay when there is nothing else.
	leave("film", false, func(r torrent.Result) bool {
		return !showMark.MatchString(r.Name) && !strings.HasPrefix(text.Fold(r.Category), "seri")
	})
	if year > 0 {
		similar := 1
		if slices.ContainsFunc(items, func(r torrent.Result) bool { return exact(r) && !otherFilm(r.Name, year, 2) }) {
			similar = 0
		}
		leave("year", true, func(r torrent.Result) bool {
			if exact(r) {
				return !otherFilm(r.Name, year, 2)
			}
			return !otherFilm(r.Name, year, similar)
		})
	}
	return items, notes
}

// named is false only when SKTorrent's suggestions know nothing with this text. One question is not enough:
// "Saw" has none without the word "csfd", and some torrents have no "csfd" in their name. In doubt it is true.
func (f *Finder) named(ctx context.Context, what string) bool {
	ctx, cancel := context.WithTimeout(ctx, suggestTime)
	defer cancel()
	for _, words := range []string{what, what + " csfd"} {
		if names, err := f.skt.Suggest(ctx, words, func() bool { return true }); err != nil || len(names) > 0 {
			return true
		}
	}
	return false
}

func (f *Finder) remember(id, name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.long) > 1000 {
		clear(f.long)
	}
	f.long[id] = name
}

func resultNames(list []torrent.Result) (out []string) {
	for _, r := range list {
		out = append(out, r.Name)
	}
	return out
}

// commonName is the name that most of the found torrents use.
func commonName(names []string, items []torrent.Result) string {
	best, most := "", 0
	for _, n := range names {
		w := text.Words(n)
		if c := len(text.Filter(items, func(r torrent.Result) bool { return text.HasWords(text.Words(r.Name), w) })); c > most {
			best, most = n, c
		}
	}
	return best
}

const maxPages = 5

const SearchTime = 25 * time.Second
