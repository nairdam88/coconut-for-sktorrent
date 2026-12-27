package main

import (
	"math"
	"regexp"
	"strings"
)

// Picks the right video file out of a torrent. Better to return nothing than the wrong episode.
// The season is read from the file name, then from the nearest folder, then from the torrent name.

type File struct {
	Path string
	Size int64
	ID   int
}

type span struct{ from, to int }

type mark struct{ season, from, to int }

const (
	seasonWord = `(?:seri[aei]|series|rad[ay]|sezon[ay]?)`
	joiner     = `[\s._]*(?:-|,|\+|&|\baz\b|\ba\b)[\s._]*`
)

var (
	videoRe   = regexp.MustCompile(`(?i)\.(?:mp4|mkv|avi|m4v|mov|m2ts|ts|wmv|mpe?g|webm|divx|flv)$`)
	extRe     = regexp.MustCompile(`\.[a-z0-9]{2,4}$`)
	specialRe = regexp.MustCompile(`^(?:specials?|specialy|bonus(?:y|es)?|extras?)$`)
	twoDigits = regexp.MustCompile(`^\d{1,2}$`)
	digitsRe  = regexp.MustCompile(`\d+`)
	sampleTok = newToken(`sample|trailer|ukazka`)

	seasonRanges = []token{
		newToken(`s(\d{1,2})[\s._]*-[\s._]*s?(\d{1,2})`),
		newToken(`(?:seasons?|` + seasonWord + `)[\s._]*(\d{1,2})\.?` + joiner + `(\d{1,2})`),
		newToken(`(\d{1,2})\.?` + joiner + `(\d{1,2})\.?[\s._]*(?:seasons?|` + seasonWord + `)`),
	}
	// The order matters: "8. serie 1. diel" is season 8, not "serie 1".
	oneSeason = []token{
		newToken(`(\d{1,2})(?:\.|st|nd|rd|th)[\s._]*(?:season|` + seasonWord + `)`),
		newToken(`(?:season|` + seasonWord + `)[\s._-]*(\d{1,2})`),
		newToken(`(\d{1,2})[\s_]*` + seasonWord),
		newToken(`s(\d{1,2})`),
	}
	markSE = newToken(`s(\d{1,2})[\s._-]*x?ep?[\s._]*(\d{1,3})((?:[\s._-]*e\d{1,3}|-\d{2,3})*)`)
	markX  = newToken(`(\d{1,2})x(\d{1,3})((?:-\d{2,3})*)`)

	clearEp = []token{
		newTokenEnd(`(\d{1,3})[\s._]*(?:epizoda|episode|diel|dil)`, `(?:[^a-z]|$)`),
		newToken(`(?:episode|epizoda|ep|e|diel|dil)[\s._-]*(\d{1,3})`),
	}
	otherEp = []*regexp.Regexp{
		regexp.MustCompile(`[\s._]-[\s._]*(\d{1,4})(?:[\s._]*-|$)`),
		regexp.MustCompile(`(?:^|[^a-z0-9])(\d{1,3})[\s._]*cast(?:[^a-z]|$)`),
		regexp.MustCompile(`(?:^|[^a-z0-9])cast[\s._-]*(\d{1,3})(?:[^a-z0-9]|$)`),
		regexp.MustCompile(`[\s._-](\d{1,4})$`),
	}
	leadingEp = regexp.MustCompile(`^[\s._\[(-]*(\d{1,4})(?:[^a-z0-9]|$)`)
	// "Show---01-06---Name" and "Show 04 (08) - Name": season and episode. The first is also how two episodes
	// in one file are written, or a part of a date.
	pairRe   = regexp.MustCompile(`(?:^|[^a-z0-9])(\d{1,2})(?:-(\d{2,3})|[\s._]*\((\d{2})\))(?:[^a-z0-9]|$)`)
	dateRe   = regexp.MustCompile(`\d{4}[-._ ]\d{1,2}[-._ ]\d{1,2}|\d{1,2}[-._ ]\d{1,2}[-._ ]\d{4}`)
	epRanges = []token{
		newToken(`e(\d{1,3})[\s._]*-[\s._]*e?(\d{1,3})`),
		newTokenEnd(`(\d{1,3})\.?[\s._]*-[\s._]*(\d{1,3})\.?[\s._]*(?:epizod[ay]?|episodes?|diel(?:y|ov)?|dil[uy]?|cast[i]?)`, `(?:[^a-z]|$)`),
	}
)

const none = -1

// findMarks returns every S08E01, S08E01-E03, 8x01 or 8x01-02.
func findMarks(t string) []mark {
	var out []mark
	add := func(g []string) {
		m := mark{atoi(g[0]), atoi(g[1]), atoi(g[1])}
		for _, d := range digitsRe.FindAllString(g[2], -1) {
			m.from, m.to = min(m.from, atoi(d)), max(m.to, atoi(d))
		}
		out = append(out, m)
	}
	for _, g := range markSE.all(t) {
		add(g)
	}
	for _, g := range markX.all(t) {
		if g[1] != "264" && g[1] != "265" { // 5.1x264
			add(g)
		}
	}
	return out
}

// seasonsIn tells which seasons a folded text talks about, or nil.
func seasonsIn(t string) *span {
	for _, re := range seasonRanges {
		if g := re.find(t); g != nil {
			a, b := atoi(g[0]), atoi(g[1])
			return &span{min(a, b), max(a, b)}
		}
	}
	if marks := findMarks(t); len(marks) > 0 {
		s := span{marks[0].season, marks[0].season}
		for _, m := range marks {
			s.from, s.to = min(s.from, m.season), max(s.to, m.season)
		}
		return &s
	}
	for _, re := range oneSeason {
		if g := re.find(t); g != nil {
			return &span{atoi(g[0]), atoi(g[0])}
		}
	}
	return nil
}

// outsideRange is true for "1. - 4. serie" when the wanted season is not among them.
func outsideRange(name string, season int) bool {
	r := seasonsIn(fold(name))
	return r != nil && r.from != r.to && (season < r.from || season > r.to)
}

func withoutSeason(t string) string {
	for _, re := range oneSeason {
		t = re.cut(t)
	}
	return strings.TrimSpace(t)
}

// number reads an episode number and refuses the ones that are really a codec or a resolution.
func number(s string) int {
	switch n := atoi(s); n {
	case 264, 265, 480, 576, 720:
		return none
	default:
		return n
	}
}

func clearEpisode(t string) int {
	for _, re := range clearEp {
		if g := re.find(t); g != nil {
			if n := number(g[0]); n != none {
				return n
			}
		}
	}
	return none
}

func otherEpisode(t string) int {
	for _, re := range otherEp {
		if g := re.FindStringSubmatch(t); g != nil {
			if n := number(g[1]); n != none {
				return n
			}
		}
	}
	return none
}

// episodesInName is how many episodes a torrent name gives, 0 when it names whole seasons.
func episodesInName(name string) int {
	t := fold(name)
	if marks := findMarks(t); len(marks) > 0 {
		n := 0
		for _, m := range marks {
			n += m.to - m.from + 1
		}
		return n
	}
	for _, re := range epRanges {
		if g := re.find(t); g != nil {
			d := atoi(g[1]) - atoi(g[0])
			return max(d, -d) + 1
		}
	}
	if clearEpisode(withoutSeason(t)) != none {
		return 1
	}
	return 0
}

type fileInfo struct {
	file               *File
	dir                string
	marks, dirMarks    []mark
	season             int
	clear, lead, other int
	pair               []int // two numbers that may be the season and the episode
	episode            int
}

func splitPath(p string) []string {
	return strings.FieldsFunc(fold(p), func(r rune) bool { return r == '/' || r == '\\' })
}

func readFile(f *File, torrent *span) *fileInfo {
	parts := splitPath(f.Path)
	name := ""
	if len(parts) > 0 {
		name = extRe.ReplaceAllString(parts[len(parts)-1], "")
		parts = parts[:len(parts)-1]
	}
	season := seasonsIn(name)
	for i := len(parts) - 1; i >= 0 && season == nil; i-- {
		switch p := strings.TrimSpace(parts[i]); {
		case specialRe.MatchString(p):
			season = &span{0, 0}
		case twoDigits.MatchString(p):
			season = &span{atoi(p), atoi(p)}
		default:
			season = seasonsIn(parts[i])
		}
	}
	if season == nil {
		season = torrent
	}
	rest := withoutSeason(name)
	x := &fileInfo{file: f, dir: strings.Join(parts, "/"), marks: findMarks(name), season: none,
		clear: clearEpisode(rest), lead: none, other: otherEpisode(rest)}
	if len(parts) > 0 {
		x.dirMarks = findMarks(parts[len(parts)-1])
	}
	// A range of seasons does not say which one this file belongs to.
	if season != nil && season.from == season.to {
		x.season = season.from
	}
	if g := leadingEp.FindStringSubmatch(rest); g != nil {
		x.lead = atoi(g[1])
	}
	if g := pairRe.FindStringSubmatch(name); g != nil && !dateRe.MatchString(name) {
		x.pair = []int{atoi(g[1]), atoi(g[2] + g[3])}
	}
	return x
}

func biggest(list []*fileInfo) *File {
	var best *File
	for _, x := range list {
		if best == nil || x.file.Size > best.Size {
			best = x.file
		}
	}
	return best
}

func filter[T any](list []T, keep func(T) bool) []T {
	var out []T
	for _, x := range list {
		if keep(x) {
			out = append(out, x)
		}
	}
	return out
}

func hasEpisode(marks []mark, s, e int, exact bool) bool {
	for _, m := range marks {
		if m.season == s && e >= m.from && e <= m.to && (!exact || m.from == m.to) {
			return true
		}
	}
	return false
}

// pickMovie returns the biggest video that is not a sample.
func pickMovie(files []File) *File {
	return biggest(videos(files, nil))
}

func videos(files []File, torrent *span) []*fileInfo {
	var all, clean []*fileInfo
	for i := range files {
		if !videoRe.MatchString(files[i].Path) {
			continue
		}
		x := readFile(&files[i], torrent)
		all = append(all, x)
		parts := splitPath(files[i].Path)
		if !sampleTok.re.MatchString(parts[len(parts)-1]) {
			clean = append(clean, x)
		}
	}
	if len(clean) > 0 {
		return clean
	}
	return all
}

// pickEpisode returns the file with the wanted episode, or nil when that is not certain.
// titles are the names of the show, names are the torrent names that may tell the season.
func pickEpisode(files []File, titles []string, s, e int, names ...string) *File {
	var torrent *span
	for _, n := range names {
		if torrent = seasonsIn(fold(n)); torrent != nil {
			break
		}
	}
	info := videos(files, torrent)
	if len(info) == 0 {
		return nil
	}
	// A single video: the torrent name was already checked, so only a clear conflict rules it out.
	if len(info) == 1 {
		x := info[0]
		if len(x.marks) > 0 && !hasEpisode(x.marks, s, e, false) || len(x.marks) == 0 && x.clear != none && x.clear != e {
			return nil
		}
		return x.file
	}
	// 1. A clear mark in the file name; the exact episode wins over a range.
	for _, exact := range []bool{true, false} {
		if hit := filter(info, func(x *fileInfo) bool { return hasEpisode(x.marks, s, e, exact) }); len(hit) > 0 {
			return ofShow(hit, info, titles)
		}
	}
	// 2. No mark: episode number, season from around it. A leading number that every file
	// in the folder shares ("24 - 05.avi") belongs to the show's name.
	rest := filter(info, func(x *fileInfo) bool { return len(x.marks) == 0 })
	for _, x := range rest {
		near := filter(rest, func(y *fileInfo) bool { return y.dir == x.dir })
		shared := len(near) > 1 && len(filter(near, func(y *fileInfo) bool { return y.lead != x.lead })) == 0
		if n := pairSeason(x, near); n != none {
			x.season, x.episode = n, x.pair[1]
			continue
		}
		switch {
		case x.clear != none:
			x.episode = x.clear
		case !shared && x.lead != none:
			x.episode = x.lead
		default:
			x.episode = x.other
		}
	}
	if hit := filter(rest, func(x *fileInfo) bool { return x.season == s && x.episode == e }); len(hit) > 0 {
		return ofShow(hit, info, titles)
	}
	// 3. Every episode in its own folder: "Show.S08E01.720p/abc.mkv".
	if hit := filter(rest, func(x *fileInfo) bool { return x.episode == none && hasEpisode(x.dirMarks, s, e, true) }); len(hit) > 0 {
		return ofShow(hit, info, titles)
	}
	// Numbers that go on through the whole show: "03. serie/072.avi", "04. serie/073.avi".
	if f := numberedThrough(rest, s, e); f != nil {
		return f
	}
	// 4. "801" is S08E01, but only when the numbers do not simply count up.
	if s > 0 && e < 100 {
		maybe := filter(rest, func(x *fileInfo) bool { return (x.season == none || x.season == s) && x.episode != none })
		joined := len(maybe) > 0 && len(filter(maybe, func(x *fileInfo) bool { return x.episode < 100 || x.episode%100 == 0 })) == 0
		if hit := filter(maybe, func(x *fileInfo) bool { return joined && x.episode == s*100+e }); len(hit) > 0 {
			return ofShow(hit, info, titles)
		}
	}
	// 5. Season unknown: safe only for the first season and a single match.
	if s == 1 {
		if hit := filter(rest, func(x *fileInfo) bool { return x.season == none && x.episode == e }); len(hit) == 1 {
			return hit[0].file
		}
	}
	return nil
}

// numberedThrough finds the episode by its place in the season. It is certain only when the season begins
// right after the last number of the season before and no number is missing or used twice.
func numberedThrough(list []*fileInfo, s, e int) *File {
	byNumber, last := map[int]*fileInfo{}, none
	from, to := math.MaxInt, none
	for _, x := range list {
		switch {
		case x.lead == none:
		case x.season == s-1:
			last = max(last, x.lead)
		case x.season == s:
			if byNumber[x.lead] != nil {
				return nil
			}
			byNumber[x.lead] = x
			from, to = min(from, x.lead), max(to, x.lead)
		}
	}
	if s < 2 || last < 1 || from != last+1 || len(byNumber) != to-from+1 || e < 1 || from+e-1 > to {
		return nil
	}
	return byNumber[from+e-1].file
}

// pairSeason is the season when the two numbers in the name are the season and the episode, or none. In a folder
// of one season every pair begins with it. Without one, several files must share the first number and differ
// in the second; files with two episodes each never do.
func pairSeason(x *fileInfo, near []*fileInfo) int {
	if x.pair == nil {
		return none
	}
	pairs := filter(near, func(y *fileInfo) bool { return y.pair != nil })
	same := filter(pairs, func(y *fileInfo) bool { return y.pair[0] == x.pair[0] })
	if x.season != none {
		if x.pair[0] == x.season && len(pairs) > 1 && len(same) == len(pairs) {
			return x.season
		}
		return none
	}
	different := map[int]bool{}
	for _, y := range same {
		different[y.pair[1]] = true
	}
	if len(same) >= 3 && len(different) == len(same) {
		return x.pair[0]
	}
	return none
}

var notShow = regexp.MustCompile(`^(?:\d+|s\d+|season|series?|seri[aei]|rad[ay]|sezon[ay]?)$`)

// ofShow chooses when a torrent holds more shows, such as Stargate SG-1 with Atlantis: files that name the
// wanted show, then those from the part with the most files, then the biggest one.
func ofShow(hits, all []*fileInfo, titles []string) *File {
	if len(hits) > 1 {
		if named := filter(hits, func(x *fileInfo) bool {
			path := words(x.file.Path)
			return len(filter(titles, func(t string) bool { return hasWords(path, words(t)) })) > 0
		}); len(named) > 0 {
			hits = named
		}
	}
	if len(hits) > 1 {
		root := strings.Split(all[0].dir, "/")
		for _, x := range all {
			n, dir := 0, strings.Split(x.dir, "/")
			for n < min(len(root), len(dir)) && root[n] == dir[n] {
				n++
			}
			root = root[:n]
		}
		part := func(x *fileInfo) string {
			dir := strings.Split(x.dir, "/")
			if len(dir) == len(root) {
				return ""
			}
			return strings.Join(filter(strings.Fields(words(dir[len(root)])), func(w string) bool { return !notShow.MatchString(w) }), " ")
		}
		count, most := map[string]int{}, 0
		for _, x := range all {
			count[part(x)]++
		}
		for _, x := range hits {
			most = max(most, count[part(x)])
		}
		hits = filter(hits, func(x *fileInfo) bool { return count[part(x)] == most })
	}
	return biggest(hits)
}
