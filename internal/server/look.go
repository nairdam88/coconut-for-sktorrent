package server

import (
	"fmt"
	"strings"

	"coconut/internal/settings"
	"coconut/internal/text"
	"coconut/internal/titles"
	"coconut/internal/torrent"
)

var flags = map[string]string{"CZ": "🇨🇿", "SK": "🇸🇰", "EN": "🇬🇧"}

// qualities is the resolution and everything else that the name tells about the picture and sound.
func (o offer) qualities() []string {
	list := []string{}
	if q := torrent.QualityNames[o.quality]; q != "" {
		list = append(list, q)
	}
	has := torrent.Properties(o.Name, o.Category)
	for _, d := range shownMarks {
		if has[d.key] {
			list = append(list, d.text)
		}
	}
	return list
}

func (o offer) values(set settings.Options, r titles.Request, t titles.Title) map[string]string {
	l := set.Chosen()
	v := map[string]string{"title": t.Names[0], "res": torrent.QualityNames[o.quality], "quality": strings.Join(o.qualities(), " • "), "torrent": o.Name, "size": text.FormatSize(o.size)}
	switch {
	case set.Service == "p2p":
		v["icon"], v["service"] = l.P2P, "P2P"
	case o.ready:
		v["icon"] = l.Ready
	case o.refused:
		v["icon"] = l.Refused
	default:
		v["icon"] = l.Wait
	}
	v["state"] = v["icon"]
	if set.Service != "p2p" {
		v["service"] = "TB"
		if set.Service == "realdebrid" {
			v["service"] = "RD"
		}
		v["state"] = strings.TrimSpace(v["service"] + " " + v["icon"])
	}
	if t.Year > 0 {
		v["year"] = fmt.Sprint(t.Year)
	}
	if r.Series {
		episode := "Séria %d • Epizóda %d"
		if set.Page == "en" {
			episode = "Season %d • Episode %d"
		}
		v["episode"], v["code"] = fmt.Sprintf(episode, r.Season, r.Episode), "S"+text.Pad(r.Season)+"E"+text.Pad(r.Episode)
	}
	if o.film.Film != "" { // one film from an opened pack
		v["title"], v["torrent"] = o.film.Film, torrent.FileName(o.film.File.Path)
		if delete(v, "year"); o.film.Year > 0 {
			v["year"] = fmt.Sprint(o.film.Year)
		}
	}
	names, pictures := []string{}, []string{}
	for _, x := range torrent.LangRe.FindAllString(o.Name, -1) {
		x = strings.ToUpper(x)
		names, pictures = append(names, x), append(pictures, flags[x])
	}
	v["langs"], v["flags"] = strings.Join(text.Unique(names), " "), strings.Join(text.Unique(pictures), " / ")
	if o.guess && o.size == o.Size && !r.Series { // a pack of nobody knows how many films
		v["size"], v["pack"] = "", v["size"]
	} else if o.guess {
		v["size"] = "~" + v["size"]
	}
	if whole := text.FormatSize(o.Size); o.Size > 0 && whole != text.FormatSize(o.size) {
		v["pack"] = whole
	}
	if o.Seeds >= 0 {
		v["seeds"] = fmt.Sprint(o.Seeds)
	}
	return v
}

// written is the result as the player shows it.
func (o offer) written(set settings.Options, r titles.Request, t titles.Title) (name, about string) {
	l, v := set.Chosen(), o.values(set, r, t)
	return text.First(strings.Join(l.Lines(l.Name, v), "\n"), "Coconut"), strings.Join(l.Lines(l.About, v), "\n")
}
