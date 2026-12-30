package sktorrent

import (
	"context"
	"regexp"
	"strings"
	"time"

	"coconut/internal/fetch"
	"coconut/internal/text"
	"coconut/internal/torrent"
)

// The story, genres, people and length from a torrent's own page. People write it freely,
// so only what can be recognised for sure is taken.

type Details struct {
	Story, Country, Year, CSFD, Length string
	Genres, Director, Writer, Cast     []string
	Torrent                            torrent.Result // its name, category and size
	Files                              []torrent.File
	Quality                            int // the real resolution, from the MediaInfo that people paste there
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
	widthRe     = regexp.MustCompile(`(?m)^\s*(?:Width|[SŠ][ií][rř]ka)\s*:\s*(\d[\d ]{1,7}?)\s*(?:pixel|obrazov|bod)`) // "1 920 pixels", MediaInfo can be in Slovak or Czech too
	heightRe    = regexp.MustCompile(`(?m)^\s*(?:Height|V[yý][sš]ka)\s*:\s*(\d[\d ]{1,7}?)\s*(?:pixel|obrazov|bod)`)
	commaRe     = regexp.MustCompile(`\s*[,/]\s*`)
)

// parseDetails returns nil when it is not a page of a torrent.
func parseDetails(b []byte) *Details {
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
	d := &Details{}
	d.Torrent, d.Files = parseTorrentPage(page)
	d.Quality = torrent.QualityOf(pixels(widthRe, page), pixels(heightRe, page))
	if d.Quality == torrent.UnknownQuality { // the names of the files may say it
		if f := torrent.PickFilm(d.Files, torrent.Film{}); f != nil {
			d.Quality = torrent.Quality(f.Path)
		}
	}
	if genres != nil {
		for _, g := range strings.Split(text.HTMLText(genres[1]), ",") {
			if g = strings.TrimSpace(g); g != "" && len(g) < 40 {
				d.Genres = append(d.Genres, g)
			}
		}
	}
	if m := csfdMarkRe.FindStringSubmatch(page); m != nil {
		d.CSFD = m[1]
	}
	var story []string
	for _, line := range breakRe.Split(scriptRe.ReplaceAllString(body, ""), -1) {
		line = strings.ReplaceAll(strings.TrimSpace(text.SpaceRe.ReplaceAllString(strings.ReplaceAll(text.HTMLText(line), "\u00a0", " "), " ")), " - )", ")")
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
		if people(directorRe, &d.Director) || people(writerRe, &d.Writer) || people(castRe, &d.Cast) {
			continue
		}
		short := len([]rune(line)) < 90
		if m := factsRe.FindStringSubmatch(line); m != nil && short && d.Year == "" && !strings.Contains(line, ":") { // "USA 2026 140 min"
			d.Country, d.Year = commaRe.ReplaceAllString(strings.Trim(m[1], " ,"), ", "), m[2]
		}
		if short && d.Length == "" {
			d.Length = lengthRe.FindString(line)
		}
		line = strings.TrimSpace(linkTextRe.ReplaceAllString(line, "")) // "Odkaz na CSFD: http://..." is no story
		if line = storyWord.ReplaceAllString(line, ""); len([]rune(line)) >= 60 && !notStory.MatchString(line) {
			story = append(story, line)
		}
	}
	d.Story = strings.Join(story, "\n\n")
	if r := []rune(d.Story); len(r) > 2500 {
		d.Story = string(r[:2500])
	}
	return d
}

func pixels(re *regexp.Regexp, page string) int {
	m := re.FindStringSubmatch(strings.NewReplacer("&nbsp;", " ", "\u00a0", " ").Replace(page))
	if m == nil {
		return 0
	}
	return text.Atoi(strings.ReplaceAll(m[1], " ", ""))
}

func parseTorrentPage(page string) (r torrent.Result, files []torrent.File) {
	part := func(re *regexp.Regexp) string {
		if m := re.FindStringSubmatch(page); m != nil {
			return text.HTMLText(m[1])
		}
		return ""
	}
	r = torrent.Result{Name: part(titleRe), Category: strings.TrimRight(part(categoryRe), " -"), Size: text.ParseSize(part(wholeSizeRe)), Seeds: -1}
	if m := filesRe.FindStringSubmatch(page); m != nil {
		for i, f := range fileRe.FindAllStringSubmatch(m[1], 5000) {
			if size := text.ParseSize(text.HTMLText(f[2])); size > 0 {
				files = append(files, torrent.File{Path: text.HTMLText(f[1]), Size: size, ID: i})
			}
		}
	}
	return r, files
}

func (s *Client) Details(ctx context.Context, a Account, hash string) (*Details, error) {
	return s.details(ctx, a, hash, s.Limits(a).Files)
}

// KnownDetails is a page that was read before, nil when it was not.
func (s *Client) KnownDetails(hash string) *Details {
	d, _ := s.about.Known(hash)
	return d
}

// Picture is the resolution from the page. It is only a nicety, so it gives up when it would ask too much in a minute.
// It has its own queue, so a film that somebody starts does not wait behind it.
func (s *Client) Picture(ctx context.Context, a Account, hash string) (int, error) {
	l := s.Limits(a)
	if l.Search.Free() == 0 || l.minute.Free() == 0 || !a.OK() && l.Search.Free() <= 2 { // a guest needs the places for searching
		return torrent.UnknownQuality, fetch.ErrBusy
	}
	if _, err := l.minute.Wait(ctx); err != nil {
		return torrent.UnknownQuality, err
	}
	d, err := s.details(ctx, a, hash, l.pages)
	if d == nil {
		return torrent.UnknownQuality, err
	}
	return d.Quality, err
}

func (s *Client) details(ctx context.Context, a Account, hash string, place *fetch.Limiter) (*Details, error) {
	return s.about.Get(ctx, hash, 40*time.Second, func(ctx context.Context) (*Details, time.Duration, error) {
		var d *Details
		if !a.OK() { // SKTorrent counts every page of a guest, not only the searches
			place = s.Limits(a).Search
		}
		err := place.Do(ctx, func() error {
			b, _, err := s.Web.Send(ctx, "GET", fetch.Query(URL+"details.php", "id", hash), s.header(a), nil)
			d = parseDetails(b)
			return err
		})
		if !a.OK() {
			s.ask(ctx, "", "details.php "+hash[:min(len(hash), 8)], -1, err)
		}
		if d == nil {
			return nil, 10 * time.Minute, err
		}
		return d, 7 * 24 * time.Hour, err
	})
}
