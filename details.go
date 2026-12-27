package main

import (
	"context"
	"regexp"
	"strings"
	"time"
)

// The story, genres, people and length from a torrent's own page. People write it freely,
// so only what can be recognised for sure is taken.

type details struct {
	story, country, year, csfd, length string
	genres, director, writer, cast     []string
	torrent                            Result // its name, category and size
	files                              []File
}

var (
	storyRe     = regexp.MustCompile(`(?is)<tr[^>]*itemprop="description"[^>]*>\s*<td[^>]*>(.*)`)
	scriptRe    = regexp.MustCompile(`(?is)<(script|style)\b.*?</(?:script|style)>`)
	breakRe     = regexp.MustCompile(`(?i)<br\s*/?>`)
	genreCellRe = regexp.MustCompile(`(?is)<td[^>]*>\s*(?:<[^>]+>\s*)*[ZŽ][aá]ner:\s*(?:</[^>]+>\s*)*</td>\s*<td[^>]*>(.*?)</td>`)
	csfdMarkRe  = regexp.MustCompile(`=\s*CSFD\s*(\d{1,3})\s*%`)
	linkTextRe  = regexp.MustCompile(`https?://\S+`)
	onlyLinkRe  = regexp.MustCompile(`^https?://\S+$`)
	factsRe     = regexp.MustCompile(`^(\p{Lu}[\p{L}\s,/.-]*?)[\s,(]+((?:19|20)\d\d)\b`)
	lengthRe    = regexp.MustCompile(`\b\d{1,3}(?:\s*[x×]\s*\d{1,3})?\s*min\b`)
	storyWord   = regexp.MustCompile(`(?i)^(?:Obsah|D[eě]j|Popis)\s*:\s*`)
	directorRe  = regexp.MustCompile(`(?i)^(?:Re[zž]ie|R[eé][zž]ia|R[eé][zž]is[eé]r|Director)\s*:\s*`)
	writerRe    = regexp.MustCompile(`(?i)^Sc[eé]n[aá][rř]\s*:\s*`)
	castRe      = regexp.MustCompile(`(?i)^(?:Hraj[ií]|Hraj[uú]|Herci|Obsazen[ií]|Obsadenie|[UÚ][cč]inkuj[ií]|[UÚ][cč]inkuj[uú]|Cast)\s*:\s*`)
	notStory    = regexp.MustCompile(`(?i)^(?:Jazyk|Titulky|CSFD|ČSFD|IMDB|TMDB|Kvalita|Velikost|Ve[lľ]kos[tť]|Form[aá]t|Audio|Video|Zvuk|Obraz|Kamera|Hudba|Produk\S*|P[rř]edloha|St[rř]ih|Pozn\S*)\s*:`)
	titleRe     = regexp.MustCompile(`(?is)<title>(.*?)(?:\|\s*SkTorrent\.eu\s*)?</title>`)
	categoryRe  = regexp.MustCompile(`(?is)<td[^>]*>Kateg[oó]ria:</td>\s*<td[^>]*>(.*?)</td>`)
	wholeSizeRe = regexp.MustCompile(`(?is)<td[^>]*>Velikost:</td>\s*<td[^>]*>(.*?)</td>`)
	filesRe     = regexp.MustCompile(`(?is)id="files">(.*?)</table>`)
	fileRe      = regexp.MustCompile(`(?is)<td[^>]*>([^<]+)</td>\s*<td[^>]*>([^<]+)</td>\s*(?:<tr|</tr|$)`)
	commaRe     = regexp.MustCompile(`\s*[,/]\s*`)
)

// parseDetails returns nil when it is not a page of a torrent.
func parseDetails(b []byte) *details {
	page, body := string(b), ""
	if m := storyRe.FindStringSubmatch(page); m != nil {
		body, _, _ = strings.Cut(m[1], `name="#expand"`) // technical data of the file follow
		if !strings.Contains(m[1], `name="#expand"`) {
			body, _, _ = strings.Cut(body, "</td>")
		} else if i := strings.LastIndex(body, "<"); i >= 0 {
			body = body[:i]
		}
	}
	genres := genreCellRe.FindStringSubmatch(page)
	if body == "" && genres == nil {
		return nil
	}
	d := &details{}
	d.torrent, d.files = parseTorrentPage(page)
	if genres != nil {
		for _, g := range strings.Split(htmlText(genres[1]), ",") {
			if g = strings.TrimSpace(g); g != "" && len(g) < 40 {
				d.genres = append(d.genres, g)
			}
		}
	}
	if m := csfdMarkRe.FindStringSubmatch(page); m != nil {
		d.csfd = m[1]
	}
	var story []string
	for _, line := range breakRe.Split(scriptRe.ReplaceAllString(body, ""), -1) {
		line = strings.ReplaceAll(strings.TrimSpace(spaceRe.ReplaceAllString(strings.ReplaceAll(htmlText(line), "\u00a0", " "), " ")), " - )", ")")
		if line == "" || onlyLinkRe.MatchString(line) {
			continue
		}
		people := func(re *regexp.Regexp, to *[]string) bool {
			if !re.MatchString(line) {
				return false
			}
			for _, x := range strings.Split(re.ReplaceAllString(line, ""), ",") {
				if n := len([]rune(strings.TrimSpace(x))); n > 2 && n < 60 && len(*to) < 10 {
					*to = append(*to, strings.TrimSpace(x))
				}
			}
			return true
		}
		if people(directorRe, &d.director) || people(writerRe, &d.writer) || people(castRe, &d.cast) {
			continue
		}
		short := len([]rune(line)) < 90
		if m := factsRe.FindStringSubmatch(line); m != nil && short && d.year == "" && !strings.Contains(line, ":") { // "USA 2026 140 min"
			d.country, d.year = commaRe.ReplaceAllString(strings.Trim(m[1], " ,"), ", "), m[2]
		}
		if short && d.length == "" {
			d.length = lengthRe.FindString(line)
		}
		line = strings.TrimSpace(linkTextRe.ReplaceAllString(line, "")) // "Odkaz na CSFD: http://..." is no story
		if line = storyWord.ReplaceAllString(line, ""); len([]rune(line)) >= 60 && !notStory.MatchString(line) {
			story = append(story, line)
		}
	}
	d.story = strings.Join(story, "\n\n")
	if r := []rune(d.story); len(r) > 2500 {
		d.story = string(r[:2500])
	}
	return d
}

func parseTorrentPage(page string) (r Result, files []File) {
	part := func(re *regexp.Regexp) string {
		if m := re.FindStringSubmatch(page); m != nil {
			return htmlText(m[1])
		}
		return ""
	}
	r = Result{Name: part(titleRe), Category: strings.TrimRight(part(categoryRe), " -"), Size: parseSize(part(wholeSizeRe)), Seeds: -1}
	if m := filesRe.FindStringSubmatch(page); m != nil {
		for i, f := range fileRe.FindAllStringSubmatch(m[1], 5000) {
			if size := parseSize(htmlText(f[2])); size > 0 {
				files = append(files, File{Path: htmlText(f[1]), Size: size, ID: i})
			}
		}
	}
	return r, files
}

func (s *skt) details(ctx context.Context, a Account, hash string) (*details, error) {
	return s.about.get(ctx, hash, 40*time.Second, func(ctx context.Context) (*details, time.Duration, error) {
		var d *details
		place := s.limits(a).files
		if !a.ok() { // SKTorrent counts every page of a guest, not only the searches
			place = s.limits(a).search
		}
		err := place.do(ctx, func() error {
			b, _, err := s.web.send(ctx, "GET", query(sktURL+"details.php", "id", hash), s.header(a), nil)
			d = parseDetails(b)
			return err
		})
		if d == nil {
			return nil, 10 * time.Minute, err
		}
		return d, 7 * 24 * time.Hour, err
	})
}

// describe fills the item: first from the torrent's page (in Czech or Slovak), the rest from IMDb.
// The stories people write for films are poor, so a film takes only the IMDb one.
func (m Meta) describe(d *details, imdb *Meta, page, note string) Meta {
	known := d != nil
	if d == nil {
		d = &details{}
	}
	if imdb == nil {
		imdb = &Meta{}
	}
	list := func(a, b []string) []string {
		if len(a) > 0 {
			return a
		}
		return b
	}
	m.Genres, m.Director = list(d.genres, imdb.Genres), list(d.director, imdb.Director)
	m.Writer, m.Cast = list(d.writer, imdb.Writer), list(d.cast, imdb.Cast)
	m.Runtime, m.Country = first(d.length, imdb.Runtime), first(d.country, imdb.Country)
	m.ReleaseInfo, m.IMDbRating = first(d.year, imdb.ReleaseInfo), imdb.IMDbRating
	m.Logo, m.Background = imdb.Logo, first(imdb.Background, m.Background)
	story := d.story
	if m.Type == "movie" {
		story = ""
	}
	none := "Popis sa teraz nepodarilo načítať."
	switch {
	case known && page == "en":
		none = "There is no description."
	case known:
		none = "Popis nemáme."
	case page == "en":
		none = "The description could not be loaded now."
	}
	text := []string{first(story, imdb.Description, none), note}
	if d.csfd != "" {
		text = append([]string{"ČSFD " + d.csfd + " %"}, text...)
	}
	m.Description = strings.Join(filter(text, func(s string) bool { return s != "" }), "\n\n")
	return m
}
