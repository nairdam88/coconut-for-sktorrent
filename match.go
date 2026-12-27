package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Decides from the name alone whether a torrent belongs to the title and holds the episode.

var (
	otherSeason = []*regexp.Regexp{
		regexp.MustCompile(`\b(\d+)\.\s*serie`),
		regexp.MustCompile(`\bseason\s+(\d+)\b`),
		regexp.MustCompile(`\bs(\d{1,2})[._-]?e\d{1,3}\b`),
		regexp.MustCompile(`\b(\d{1,2})x\d{1,3}\b`),
		regexp.MustCompile(`\bs(\d{2})(?:[^e]|$)`),
	}
	manySeasons = []*regexp.Regexp{
		regexp.MustCompile(`\bs(\d{1,2})\s*-\s*s?(\d{1,2})\b`),
		regexp.MustCompile(`\bseasons?\s*(\d{1,2})\s*-\s*(\d{1,2})\b`),
		regexp.MustCompile(`\b(\d{1,2})\.?\s*-\s*(\d{1,2})\.?\s*serie\b`),
		regexp.MustCompile(`\bseri[ae]\s*(\d{1,2})\s*-\s*(\d{1,2})\b`),
	}
	eRange    = regexp.MustCompile(`e(\d{1,3})\s*-\s*e?(\d{1,3})\b`)
	partRange = regexp.MustCompile(`(?:dily?|parts?|epizody?|eps?|ep)[._\s]*(\d{1,3})\s*-\s*(\d{1,3})\b`)
	packWord  = regexp.MustCompile(`\b(?:pack|komplet|complete|vol|volume|part|cast|1\.\s*-\s*\d{1,2}\.)(?:\W|$)`)
)

// episodeMatcher answers for one wanted episode; its patterns are built once per search.
type episodeMatcher struct {
	s, e                int
	inSeason, inSeasonX *regexp.Regexp
	spoken, wholeSeason *regexp.Regexp
}

func newEpisodeMatcher(s, e int) *episodeMatcher {
	return &episodeMatcher{s: s, e: e,
		inSeason:    regexp.MustCompile(fmt.Sprintf(`s%02d[._-]?e(\d{1,3})\b`, s)),
		inSeasonX:   regexp.MustCompile(fmt.Sprintf(`\b0?%dx(\d{1,3})\b`, s)),
		spoken:      regexp.MustCompile(fmt.Sprintf(`\b0*%d[._\s-]*(?:epizoda|diel|cast)\b`, e)),
		wholeSeason: regexp.MustCompile(fmt.Sprintf(`\b%d\.\s*serie\b|\bseri[ae]\s*%d\b|\bseason\s*0?%d\b|\bs%02d\b`, s, s, s, s)),
	}
}

func inRange(m []string, n int) bool {
	if m == nil {
		return false
	}
	a, b := atoi(m[1]), atoi(m[2])
	return n >= min(a, b) && n <= max(a, b)
}

func (m *episodeMatcher) match(name string) bool {
	t := fold(name)
	if outsideRange(name, m.s) {
		return false
	}
	many := false
	for _, re := range manySeasons {
		if g := re.FindStringSubmatch(t); g != nil {
			if inRange(g, m.s) {
				return true
			}
			many = true
		}
	}
	if !many {
		for _, re := range otherSeason {
			if g := re.FindStringSubmatch(t); g != nil && atoi(g[1]) != m.s {
				return false
			}
		}
	}
	er := inRange(eRange.FindStringSubmatch(t), m.e)
	for _, re := range []*regexp.Regexp{m.inSeason, m.inSeasonX} {
		if all := re.FindAllStringSubmatch(t, -1); len(all) > 0 {
			for _, g := range all {
				if atoi(g[1]) == m.e {
					return true
				}
			}
			return er
		}
	}
	return er || m.spoken.MatchString(t) || inRange(partRange.FindStringSubmatch(t), m.e) || m.wholeSeason.MatchString(t) || packWord.MatchString(t)
}

// titleWords are the forms of the names that a torrent name must contain.
func titleWords(names []string) []string {
	var out []string
	for _, n := range names {
		out = append(out, words(n))
	}
	return unique(out)
}

func titleMatches(name string, wanted []string) bool {
	t := words(name)
	for _, w := range wanted {
		if hasWords(t, w) {
			return true
		}
	}
	return false
}

// ---- What the name says about the video ----

const (
	unknownQuality = iota
	sd
	hd720
	hd1080
	uhd4k
)

var (
	hdrWord = regexp.MustCompile(`hdr`)
	langRe  = regexp.MustCompile(`(?i)\b(?:CZ|SK|EN)\b`)
)

func quality(name string) int {
	t := fold(name)
	has := func(list ...string) bool {
		for _, x := range list {
			if strings.Contains(t, x) {
				return true
			}
		}
		return false
	}
	switch {
	case has("2160p", "4k", "uhd"):
		return uhd4k
	case has("1080p", "1080i", "fhd"):
		return hd1080
	case has("720p") || strings.Contains(hdrWord.ReplaceAllString(t, ""), "hd"):
		return hd720
	case has("480p", "576p", "dvd", "tvrip", "satrip", "dvbrip"):
		return sd
	}
	return unknownQuality
}

var qualityNames = map[int]string{uhd4k: "4K", hd1080: "1080p", hd720: "720p", sd: "SD", unknownQuality: ""}

// languages in a name: "(CZ/EN)" gives cz and en. No mark usually means the original sound.
func languages(name string) []string {
	var out []string
	for _, l := range langRe.FindAllString(name, -1) {
		out = append(out, strings.ToLower(l))
	}
	if len(out) == 0 {
		return []string{"en"}
	}
	return unique(out)
}

func contains(list []string, x string) bool {
	for _, y := range list {
		if x == y {
			return true
		}
	}
	return false
}

// languageScore: the highest chosen language a torrent has decides. Czech and Slovak help each other:
// below every chosen one, above the rest. "multi" prefers more languages among equals.
func languageScore(chosen, langs []string) float64 {
	if len(chosen) == 0 {
		return 0
	}
	has, wants, many, score := func(x string) bool { return contains(langs, x) }, func(x string) bool { return contains(chosen, x) }, len(langs) > 1, 0.0
	if wants("sk") && has("cz") || wants("cz") && has("sk") {
		score = 1
	}
	for i, l := range chosen {
		if l == "multi" && many || l != "multi" && has(l) {
			score = max(score, float64(len(chosen)-i+1))
		}
	}
	if wants("multi") && many {
		score += .5
	}
	return score
}

func languageFits(chosen, langs []string) bool {
	for _, l := range langs {
		if contains(chosen, l) {
			return true
		}
	}
	return len(chosen) == 0 || contains(chosen, "multi") && len(langs) > 1
}

// episodeSize guesses the size of one episode inside a pack.
func episodeSize(r Result, series bool, counts map[int]int) (size int64, guess bool) {
	if !series {
		return r.Size, false
	}
	n := episodesInName(r.Name)
	if n == 0 {
		s := seasonsIn(fold(r.Name))
		if s == nil {
			s = &span{1, 1}
			for k := range counts {
				s.to = max(s.to, k)
			}
		}
		for i := s.from; i <= s.to; i++ {
			if counts[i] > 0 {
				n += counts[i]
			} else {
				n += 10
			}
		}
	}
	return r.Size / int64(max(n, 1)), n > 1
}

func pad(n int) string { return fmt.Sprintf("%02d", n) }

func itoa(n int) string { return strconv.Itoa(n) }
