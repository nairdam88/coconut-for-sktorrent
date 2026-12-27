package main

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Turns a title and an episode into as few SKTorrent searches as possible.

type finder struct {
	skt  *skt
	mu   sync.Mutex
	long map[string]string // shows with too many torrents for one page, and the name that finds them
}

func newFinder(s *skt) *finder { return &finder{skt: s, long: map[string]string{}} }

type found struct {
	items []Result
	log   []Step
	err   error
}

func exact(name string, s, e int) string { return fmt.Sprintf("%s S%sE%s", name, pad(s), pad(e)) }

var (
	typeWord = regexp.MustCompile(`(?i)TV (?:Mini )?Series`)
	tail     = regexp.MustCompile(`[\s:,-]+$`)
)

// searchNames are the names as they are typed into the search: no accents, no brackets, also without a subtitle.
func searchNames(names []string) []string {
	var out []string
	for _, n := range names {
		n = plain(strings.TrimSpace(typeWord.ReplaceAllString(bracketRe.ReplaceAllString(n, ""), "")))
		out = append(out, n)
		if a, _, ok := strings.Cut(n, ":"); ok {
			out = append(out, a)
		}
	}
	return unique(out)
}

func (f *finder) find(ctx context.Context, a Account, t Title, s, e int) found {
	var out found
	names := searchNames(t.Names)
	if len(names) == 0 {
		return out
	}
	wanted, seen, sure := titleWords(names), map[string]bool{}, map[string]bool{}
	var ep *episodeMatcher
	if t.Series {
		ep = newEpisodeMatcher(s, e)
	}
	fits := func(r Result) bool {
		return (sure[r.Hash] || titleMatches(r.Name, wanted)) && (ep == nil || ep.match(r.Name))
	}
	some := func(ok func(Result) bool) bool { return len(filter(out.items, ok)) > 0 }

	// ask runs one search and returns whether its page was full.
	asked := map[string]bool{}
	ask := func(text, number string) bool {
		if asked[text+number] || waiting(out.err) {
			return false
		}
		asked[text+number] = true
		p, err := f.skt.search(ctx, a, text, number)
		if err != nil {
			out.err = err
			out.log = append(out.log, Step{What: "search", Text: text, Error: errorCode(err)})
			return false
		}
		out.log = append(out.log, Step{What: "search", Text: text, N: len(p.items), Of: len(p.items)})
		for _, r := range p.items {
			if t.CSFDSure && text == t.CSFD {
				sure[r.Hash] = true
			}
			if !seen[r.Hash] {
				seen[r.Hash] = true
				out.items = append(out.items, r)
			}
		}
		return p.full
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
		for _, text := range unique([]string{t.CSFD, names[0]}) {
			more := ask(text, "0")
			if more && full == "" {
				full = text
			}
			if more && !t.Series { // the year finds an older film at once, the next page only maybe
				before := len(out.items)
				if t.Year > 0 && text != t.CSFD {
					ask(text+" "+itoa(t.Year), "0")
				}
				if len(out.items) == before {
					ask(text, "1")
				}
			}
			// A sure ČSFD link answered: the name would return the same torrents again.
			if t.CSFDSure && text == t.CSFD && (some(fits) || more && t.Series) {
				break
			}
		}
	}
	// Nothing about this title yet: the other names and the first three words of long ones.
	related := func(r Result) bool { return sure[r.Hash] || titleMatches(r.Name, wanted) }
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
		other = unique(other)
		for _, text := range other[:min(len(other), 4)] {
			if ask(text, "0"); some(related) {
				break
			}
		}
	}
	// The page shows the 24 newest torrents, so an older episode of a long show must be asked for exactly.
	if t.Series && some(related) && (!some(fits) || full != "") {
		name := commonName(names, out.items)
		if name != "" {
			before := len(out.items)
			ask(exact(name, s, e), "0")
			if full != "" && len(filter(out.items[before:], fits)) > 0 {
				f.remember(t.ID, name)
			}
			if !some(fits) {
				ask(name+" S"+pad(s), "0")
			}
		}
		// Packs of the whole show are often the oldest torrents, on the last page.
		for p := 1; p < maxPages && full != "" && !some(fits) && ask(full, itoa(p)); p++ {
		}
	}
	left := func(what string, ok func(Result) bool) {
		before := out.items
		out.items = filter(before, ok)
		s := Step{What: what, N: len(out.items), Of: len(before)}
		if s.N == 0 {
			s.Names = few(resultNames(before))
		}
		out.log = append(out.log, s)
	}
	left("title", related)
	if !t.Series {
		out.items, out.log = onlyFilm(out.items, out.log, names, t.Year, sure)
	}

	if t.Series && len(out.items) > 0 {
		left("episode", fits)
	}
	return out
}

var yearsRange = regexp.MustCompile(`\b(?:19|20)\d{2}\s*-\s*(?:(?:19|20)\d{2}|\d{2})\b`)

// otherFilm: a year in the name that is too far, such as Jánošík of 1963 and of 2025. A collection has more years.
func otherFilm(name string, year, far int) bool {
	if nameYear.FindString(name) == "" || yearsRange.MatchString(name) {
		return false
	}
	for _, y := range yearRe.FindAllString(name, -1) {
		if n := atoi(y); n >= year-far && n <= year+far {
			return false
		}
	}
	return true
}

var showMark = regexp.MustCompile(`(?i)\bS\d{1,2}(?:[._-]?E\d{1,3})?\b`)

// onlyFilm leaves out what only has a similar name: other films by their year, and episodes of shows. The databases differ
// by a year or two, but that much is allowed only for exactly the same name. Torrents with the film's ČSFD link stay.
func onlyFilm(items []Result, notes []Step, names []string, year int, sure map[string]bool) ([]Result, []Step) {
	wanted := map[string]bool{}
	for _, n := range names {
		wanted[letters(n)] = true
	}
	exact := func(r Result) bool {
		parts, _, _ := splitName(r.Name)
		return slices.ContainsFunc(parts, func(n string) bool { return wanted[letters(n)] })
	}
	leave := func(what string, always bool, ok func(Result) bool) {
		kept := filter(items, func(r Result) bool { return sure[r.Hash] || ok(r) })
		if len(kept) == len(items) || len(kept) == 0 && !always {
			return
		}
		gone := filter(items, func(r Result) bool { return !sure[r.Hash] && !ok(r) })
		notes = append(notes, Step{What: what, N: len(kept), Of: len(items), Names: few(resultNames(gone))})
		items = kept
	}
	// Some films are shown as a short series on SKTorrent, so episodes stay when there is nothing else.
	leave("film", false, func(r Result) bool {
		return !showMark.MatchString(r.Name) && !strings.HasPrefix(fold(r.Category), "seri")
	})
	if year > 0 {
		similar := 1
		if slices.ContainsFunc(items, func(r Result) bool { return exact(r) && !otherFilm(r.Name, year, 2) }) {
			similar = 0
		}
		leave("year", true, func(r Result) bool {
			if exact(r) {
				return !otherFilm(r.Name, year, 2)
			}
			return !otherFilm(r.Name, year, similar)
		})
	}
	return items, notes
}

func (f *finder) remember(id, name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.long) > 1000 {
		clear(f.long)
	}
	f.long[id] = name
}

func resultNames(list []Result) (out []string) {
	for _, r := range list {
		out = append(out, r.Name)
	}
	return out
}

// commonName is the name that most of the found torrents use.
func commonName(names []string, items []Result) string {
	best, most := "", 0
	for _, n := range names {
		w := words(n)
		if c := len(filter(items, func(r Result) bool { return hasWords(words(r.Name), w) })); c > most {
			best, most = n, c
		}
	}
	return best
}

const maxPages = 5

const searchTime = 25 * time.Second
