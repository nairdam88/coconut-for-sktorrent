package torrent

import (
	"fmt"
	"regexp"
	"strings"

	"coconut/internal/text"
)

// Decides from the name alone whether a torrent belongs to the title and holds the episode.

var (
	otherSeason = []*regexp.Regexp{
		regexp.MustCompile(`\b(\d+)\.\s*seri[ae]`),
		regexp.MustCompile(`\b(\d{1,2})\s+seri[ae]\b(?:\s*[^\s\d]|\s*$)`), // "1 serie", but not "Show 24 serie 3"
		regexp.MustCompile(`\bseason\s+(\d+)\b`),
		regexp.MustCompile(`\bs(\d{1,2})[._-]?e\d{1,3}\b`),
		regexp.MustCompile(`\b(\d{1,2})x\d{1,3}\b`),
		regexp.MustCompile(`\bs(\d{2})(?:[^e]|$)`),
	}
	manySeasons = []*regexp.Regexp{
		regexp.MustCompile(`\bs(\d{1,2})\s*-\s*s?(\d{1,2})\b`),
		regexp.MustCompile(`\bseasons?\s*(\d{1,2})\s*-\s*(\d{1,2})\b`),
		regexp.MustCompile(`\b(\d{1,2})\.?\s*-\s*(\d{1,2})\.?\s*seri[ae]\b`),
		regexp.MustCompile(`\bseri[ae]\s*(\d{1,2})\s*-\s*(\d{1,2})\b`),
	}
	eRange    = regexp.MustCompile(`e(\d{1,3})\s*-\s*e?(\d{1,3})\b`)
	partRange = regexp.MustCompile(`(?:dily?|parts?|cast[i]?|epizody?|eps?|ep)[._\s]*(\d{1,3})\s*-\s*(\d{1,3})\b`)
	castRange = regexp.MustCompile(`\b(\d{1,3})\.?\s*(?:-|,|\+|&|\ba\b)\s*(\d{1,3})\.?\s*cast[i]?\b`)
	// "Part 2" is an episode only without a subtitle: "South Park: The Streaming Wars, Part 2" is a film.
	onePart  = regexp.MustCompile(`^[^:]*\b(?:part|cast)[._\s]*(\d{1,3})\b`)
	packWord = regexp.MustCompile(`\b(?:pack|komplet|complete|vol|volume|1\.\s*-\s*\d{1,2}\.)(?:\W|$)`)
)

// EpisodeMatcher answers for one wanted episode; its patterns are built once per search.
type EpisodeMatcher struct {
	s, e                int
	inSeason, inSeasonX *regexp.Regexp
	spoken, wholeSeason *regexp.Regexp
}

func NewEpisodeMatcher(s, e int) *EpisodeMatcher {
	return &EpisodeMatcher{s: s, e: e,
		inSeason:    regexp.MustCompile(fmt.Sprintf(`s%02d[._-]?e(\d{1,3})\b`, s)),
		inSeasonX:   regexp.MustCompile(fmt.Sprintf(`\b0?%dx(\d{1,3})\b`, s)),
		spoken:      regexp.MustCompile(fmt.Sprintf(`\b0*%d[._\s-]*(?:epizoda|diel|cast)\b`, e)),
		wholeSeason: regexp.MustCompile(fmt.Sprintf(`\b0?%d(?:\.\s*|\s+)seri[ae]\b|\bseri[ae]\s*%d\b|\bseason\s*0?%d\b|\bs%02d\b`, s, s, s, s)),
	}
}

func inRange(m []string, n int) bool {
	if m == nil {
		return false
	}
	a, b := text.Atoi(m[1]), text.Atoi(m[2])
	return n >= min(a, b) && n <= max(a, b)
}

func (m *EpisodeMatcher) Match(name string) bool {
	t := text.Fold(name)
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
			if g := re.FindStringSubmatch(t); g != nil && text.Atoi(g[1]) != m.s {
				return false
			}
		}
	}
	er := inRange(eRange.FindStringSubmatch(t), m.e)
	for _, re := range []*regexp.Regexp{m.inSeason, m.inSeasonX} {
		if all := re.FindAllStringSubmatch(t, -1); len(all) > 0 {
			for _, g := range all {
				if text.Atoi(g[1]) == m.e {
					return true
				}
			}
			return er
		}
	}
	if g := onePart.FindStringSubmatch(t); g != nil && m.s == 1 && text.Atoi(g[1]) == m.e {
		return true
	}
	return er || m.spoken.MatchString(t) || inRange(castRange.FindStringSubmatch(t), m.e) || inRange(partRange.FindStringSubmatch(t), m.e) || m.wholeSeason.MatchString(t) || packWord.MatchString(t)
}

// TitleWords are the forms of the names that a torrent name must contain.
func TitleWords(names []string) []string {
	var out []string
	for _, n := range names {
		out = append(out, text.Words(n))
	}
	return text.Unique(out)
}

func TitleMatches(name string, wanted []string) bool {
	t := text.Words(name)
	for _, w := range wanted {
		if text.HasWords(t, w) {
			return true
		}
	}
	return false
}

// ---- What the name says about the video ----

const (
	UnknownQuality = iota
	SD
	HD720
	HD1080
	UHD4K
)

var (
	hdrWord = regexp.MustCompile(`hdr`)
	LangRe  = regexp.MustCompile(`(?i)\b(?:CZ|SK|EN)\b`)
)

// QualityOf tells the resolution from the size of the picture. Films are cut to many shapes (1920x800, 1436x1080), so either side is enough.
func QualityOf(width, height int) int {
	switch {
	case width <= 0 || height <= 0:
		return UnknownQuality
	case width >= 3000 || height >= 1700:
		return UHD4K
	case width >= 1800 || height >= 1000:
		return HD1080
	case width >= 1200 || height >= 700:
		return HD720
	}
	return SD
}

func Quality(name string) int {
	t := text.Fold(name)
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
		return UHD4K
	case has("1080p", "1080i", "fhd"):
		return HD1080
	case has("720p") || strings.Contains(hdrWord.ReplaceAllString(t, ""), "hd"):
		return HD720
	case has("480p", "576p", "dvd", "tvrip", "satrip", "dvbrip"):
		return SD
	}
	return UnknownQuality
}

var QualityNames = map[int]string{UHD4K: "4K", HD1080: "1080p", HD720: "720p", SD: "SD", UnknownQuality: ""}

// Languages in a name: "(CZ/EN)" gives cz and en. No mark usually means the original sound.
func Languages(name string) []string {
	var out []string
	for _, l := range LangRe.FindAllString(name, -1) {
		out = append(out, strings.ToLower(l))
	}
	if len(out) == 0 {
		return []string{"en"}
	}
	return text.Unique(out)
}

// LanguageScore: the highest chosen language a torrent has decides. Czech and Slovak help each other:
// below every chosen one, above the rest. "multi" prefers more languages among equals.
func LanguageScore(chosen, langs []string) float64 {
	if len(chosen) == 0 {
		return 0
	}
	has, wants, many, score := func(x string) bool { return text.Contains(langs, x) }, func(x string) bool { return text.Contains(chosen, x) }, len(langs) > 1, 0.0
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

func LanguageFits(chosen, langs []string) bool {
	for _, l := range langs {
		if text.Contains(chosen, l) {
			return true
		}
	}
	return len(chosen) == 0 || text.Contains(chosen, "multi") && len(langs) > 1
}

// EpisodeSize guesses the size of one episode or film inside a pack.
func EpisodeSize(r Result, series bool, counts map[int]int) (size int64, guess bool) {
	if !series {
		n := max(FilmsInName(r.Name), 1)
		return r.Size / int64(n), n > 1 || uncounted(r.Name)
	}
	n := EpisodesInName(r.Name)
	if n == 0 {
		s := SeasonsIn(text.Fold(r.Name))
		if s == nil {
			s = &span{1, 1}
			for k := range counts {
				s.To = max(s.To, k)
			}
		}
		for i := s.From; i <= s.To; i++ {
			if counts[i] > 0 {
				n += counts[i]
			} else {
				n += 10
			}
		}
	}
	return r.Size / int64(max(n, 1)), n > 1
}
