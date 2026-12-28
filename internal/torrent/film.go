package torrent

import (
	"regexp"
	"strings"

	"coconut/internal/text"
)

// Picks a film out of a torrent. A pack such as "Matrix 1-3" holds more of them, and the biggest is often another one.

// Film is what is known about the wanted film.
type Film struct {
	Titles []string
	Year   int
}

var (
	filmPack  = regexp.MustCompile(`\b(?:komplet\w*|kolekc[ei]\w*|kolekci[ae]|collection|trilog\w*|\w*(?:quadrilog|kvadrilog|tetralog|pentalog|hexalog)\w*|antholog\w*|antolog\w*|saga|box ?set|pack|\d{1,2} (?:film(?:u|y|ov|s)?|movies?)|(?:19|20)\d\d (?:19|20)\d\d)\b`)
	partsRe   = regexp.MustCompile(`(?:^|[^\d.])(?:[1-9]|1\d)\.?\s*[-,+&]\s*(?:[2-9]|1\d)(?:[^\d.]|\.?\s|$)|\bi{1,3}\s*[-,+&]\s*(?:i{2,3}|iv|vi{0,3}|ix)\b`)
	channels  = regexp.MustCompile(`\b[1-9][._ ][01]\b`)
	extraWord = regexp.MustCompile(`\b(?:bonus\w*|trailer|sample|ukazka|upoutavka|making of|extras?)\b`)
	discPart  = regexp.MustCompile(`\b(?:cd|dvd|dis[ck]|part|cast) ?\d\b`)
	// What follows a title when the title is over.
	afterTitle = regexp.MustCompile(`^(?:\d+\w*|cz|sk|en|eng|cze|cs|hu|pl|de|dab\w*|tit\w*|sub\w*|hd\w*|uhd|fhd|web\w*|blu\w*|bd\w*|br\w*|dvd\w*|tv\w*|remux|xvid|divx|hevc|avc|av1|x26[45]|h26[45]|aac|e?ac3|dts|ddp?|atmos|remaster\w*|extended|unrated|uncut|director\w*|prodlouzena|rezirovana|imax|multi|dual|cely|film)$`)
)

var romans = map[string]string{"ii": "2", "iii": "3", "iv": "4", "vi": "6", "vii": "7", "viii": "8", "ix": "9"}

// filmWords are the words of a name, with II written as 2. "I", "V" and "X" stay, they are words too.
func filmWords(s string) []string {
	w := strings.Fields(text.Words(s))
	for i := range w {
		if n := romans[w[i]]; n != "" {
			w[i] = n
		}
	}
	return w
}

func isPart(w string) bool { n := text.Atoi(w); return len(w) <= 2 && n >= 1 && n <= 20 }

// titlesOf are the names of the film as words, whole, and what stands after a colon or a dash
// ("Pán prstenů: Dvě věže" is in a file as "Pan Prstenu 2 Dve Veze").
func (f Film) titlesOf() [][]string {
	var out [][]string
	seen := map[string]bool{}
	add := func(s string, least int) {
		w := filmWords(s)
		if len(w) > 1 && w[0] == "the" {
			w = w[1:]
		}
		if k := strings.Join(w, " "); len(k) >= least && !seen[k] {
			seen[k] = true
			out = append(out, w)
		}
	}
	for _, t := range f.Titles {
		t = BracketRe.ReplaceAllString(t, " ")
		add(t, 1)
		if _, after, ok := strings.Cut(t, ":"); ok {
			add(after, 5)
			for _, p := range strings.Split(text.Plain(after), " - ") {
				add(p, 5)
			}
		}
	}
	return out
}

const (
	other   = -1 // certainly another film
	unnamed = 0
	begins  = 1 // the title, then more words: "Matrix Revolutions" for Matrix
	named   = 2
)

// titleIn tells how surely a name says the film, and by how many words.
func titleIn(words []string, titles [][]string) (sure, length int) {
	var plain []string // without the number of the part: "Matrix 2 Reloaded"
	for _, w := range words {
		if !isPart(w) {
			plain = append(plain, w)
		}
	}
	wrong := 0 // the words of a title with another part's number after it
	for n, list := range [][]string{words, plain} {
		for _, t := range titles {
			for i := 0; i+len(t) <= len(list); i++ {
				if strings.Join(list[i:i+len(t)], " ") != strings.Join(t, " ") {
					continue
				}
				next, after := "", list[i+len(t):]
				for len(after) > 0 && after[0] == "the" { // "Matrix,The - Matrix"
					after = after[1:]
				}
				if len(after) > 0 {
					next = after[0]
				}
				if n == 0 && isPart(next) && next != "1" {
					wrong = max(wrong, len(t))
					continue
				}
				if n == 1 && len(t) == 1 { // one word is not enough when a number was left out
					continue
				}
				is := begins
				if next == "" || afterTitle.MatchString(next) {
					is = named
				}
				if is > sure || is == sure && len(t) > length {
					sure, length = is, len(t)
				}
			}
		}
	}
	// "Kmotr 2" is not Kmotr. Only a longer name than the one before the number says otherwise.
	if wrong > 0 && length <= wrong {
		return other, 0
	}
	return sure, length
}

// IsFilmPack tells from the name of a torrent whether it holds more films.
func IsFilmPack(name string) bool {
	return filmPack.MatchString(text.Words(name)) || partsRe.MatchString(channels.ReplaceAllString(text.Fold(name), " "))
}

var (
	filmRange = regexp.MustCompile(`(?:^|[^\d.])([1-9]|1\d)\.?\s*-\s*([2-9]|1\d)(?:[^\d.]|\.?\s|$)`)
	filmList  = regexp.MustCompile(`(?:^|[^\d.,])1(?:\s*[,+&]\s*\d{1,2})+(?:[^\d.]|$)`)
	filmCount = regexp.MustCompile(`\b(\d{1,2}) (?:film(?:u|y|ov|s)?|movies?)\b`)
	manyWords = []struct {
		word string
		n    int
	}{{"trilog", 3}, {"quadrilog", 4}, {"kvadrilog", 4}, {"tetralog", 4}, {"pentalog", 5}, {"hexalog", 6}}
)

// FilmsInName is how many films a torrent name gives, 0 when it does not say.
func FilmsInName(name string) int {
	t := channels.ReplaceAllString(text.Fold(name), " ")
	if g := filmRange.FindStringSubmatch(t); g != nil && text.Atoi(g[2]) > text.Atoi(g[1]) {
		return text.Atoi(g[2]) - text.Atoi(g[1]) + 1
	}
	if l := filmList.FindString(t); l != "" {
		return len(digitsRe.FindAllString(l, -1))
	}
	if g := filmCount.FindStringSubmatch(text.Words(t)); g != nil && text.Atoi(g[1]) > 1 {
		return text.Atoi(g[1])
	}
	for _, m := range manyWords {
		if strings.Contains(t, m.word) {
			return m.n
		}
	}
	return 0
}

// OneFilm keeps the names of a film. Somebody can also open a whole pack ("Matrix 1-3") from the search or a list,
// then no single film is wanted.
func OneFilm(names []string) []string {
	return text.Filter(names, func(n string) bool { return FilmsInName(n) == 0 })
}

// PickFilm returns the wanted film, or nil when the torrent holds more films and it is not certain which one it is.
// names are the names of the torrent. In a torrent with one film it is the biggest video, as always.
func PickFilm(files []File, film Film, names ...string) *File {
	all := Videos(files, nil)
	most := biggest(all)
	film.Titles = OneFilm(film.Titles)
	if most == nil || len(film.Titles) == 0 {
		return most
	}
	list := text.Filter(all, func(x *fileInfo) bool {
		return x.File.Size*5 >= most.Size && !extraWord.MatchString(text.Words(fileName(x)))
	})
	if len(list) == 0 {
		return most
	}
	big := text.Filter(list, func(x *fileInfo) bool { return x.File.Size*2 >= most.Size })
	discs := text.Filter(big, func(x *fileInfo) bool {
		p := strings.ToLower(x.File.Path)
		return discPart.MatchString(text.Words(fileName(x))) || strings.HasSuffix(p, ".m2ts") || strings.HasSuffix(p, ".ts")
	})
	pack := len(big) >= 3 && len(discs) < len(big) || len(text.Filter(names, IsFilmPack)) > 0
	titles := film.titlesOf()
	// The file's name decides; the folder only when the files say nothing.
	for _, from := range []func(*fileInfo) string{fileName, folder} {
		if got, ok := chooseFilm(list, from, titles, film.Year, pack); ok {
			return got
		}
	}
	if pack && len(list) > 1 {
		return nil
	}
	return most
}

func fileName(x *fileInfo) string {
	p := strings.FieldsFunc(x.File.Path, func(r rune) bool { return r == '/' || r == '\\' })
	return extRe.ReplaceAllString(strings.ToLower(p[len(p)-1]), "")
}

func folder(x *fileInfo) string { return x.dir[strings.LastIndex(x.dir, "/")+1:] }

// chooseFilm is ok when the names tell something: which file it is, or that none of them is the film (nil).
func chooseFilm(list []*fileInfo, from func(*fileInfo) string, titles [][]string, year int, pack bool) (*File, bool) {
	type match struct {
		x            *fileInfo
		sure, length int
		exact, dated bool
	}
	var fit []match
	against := 0
	for _, x := range list {
		name := channels.ReplaceAllString(from(x), " ")
		m := match{x: x}
		near := false
		for _, y := range YearRe.FindAllString(strings.ReplaceAll(name, "_", " "), -1) {
			d := text.Atoi(y) - year
			m.dated = true
			m.exact, near = m.exact || d == 0, near || d >= -1 && d <= 1
		}
		m.sure, m.length = titleIn(filmWords(name), titles)
		if m.sure == other || year > 0 && m.dated && !near && m.sure < named || year > 0 && m.dated && !near && pack {
			against++
			continue
		}
		fit = append(fit, m)
	}
	if against == len(list) {
		return nil, pack
	}
	keep := func(ok func(match) bool) {
		if k := text.Filter(fit, ok); len(k) > 0 {
			fit = k
		}
	}
	best := func(value func(match) int) {
		top := 0
		for _, m := range fit {
			top = max(top, value(m))
		}
		keep(func(m match) bool { return value(m) == top })
	}
	best(func(m match) int { return m.sure })
	if fit[0].sure == unnamed {
		// Only the year is left. A single file with it is the film.
		k := text.Filter(fit, func(m match) bool { return m.exact })
		if year > 0 && len(k) == 1 && len(list) > 1 {
			return k[0].x.File, true
		}
		return nil, false
	}
	if year > 0 {
		keep(func(m match) bool { return m.exact })
	}
	best(func(m match) int { return m.length })
	if pack && len(fit) > 1 && fit[0].sure == begins && !fit[0].exact {
		return nil, true // "Matrix Reloaded" and "Matrix Revolutions", but no plain Matrix
	}
	var same []*fileInfo
	for _, m := range fit {
		same = append(same, m.x)
	}
	return biggest(same), true
}
