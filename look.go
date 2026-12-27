package main

import (
	"fmt"
	"reflect"
	"strings"
	"unicode"
)

// How a result looks in the player. The user can change every emoji, word and place on the settings page.

// Part is one detail with the text around it. A detail that is not known is left out with its text.
type Part struct {
	What   string `json:"what"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	Join   bool   `json:"join,omitempty"` // right after the previous one, only a space between
}

type Look struct {
	Name    [][]Part `json:"name"`    // lines on the left
	About   [][]Part `json:"about"`   // lines on the right
	Between string   `json:"between"` // between two details
	Ready   string   `json:"ready"`
	Wait    string   `json:"wait"`
	Refused string   `json:"refused"`
	P2P     string   `json:"p2p"`
}

var allParts = []string{"state", "icon", "service", "title", "year", "episode", "code", "flags", "langs", "res", "quality", "size", "pack", "seeds", "torrent", "text"}

const (
	mostLines = 8
	mostParts = 10
	mostText  = 40
)

type preset struct {
	ID   string `json:"id"`
	Look Look   `json:"look"`
}

func classic(page string) Look {
	seeds := "👥 Seederi: "
	if page == "en" {
		seeds = "👥 Seeders: "
	}
	return Look{
		Name: [][]Part{{{What: "state", Before: "[", After: "]"}, {What: "text", Before: "Coconut", Join: true}}, {{What: "res"}}},
		About: [][]Part{
			{{What: "title"}, {What: "year", Before: "(", After: ")", Join: true}},
			{{What: "episode", Before: "📺 "}},
			{{What: "flags", Before: "🔊 "}, {What: "quality", Before: "🎥 "}},
			{{What: "size", Before: "💿 "}, {What: "pack", Before: "(🧩 ", After: ")", Join: true}, {What: "seeds", Before: seeds}},
			{{What: "torrent", Before: "🗂️ Torrent: "}},
		},
		Between: "   |   ", Ready: "⚡", Wait: "⏳", Refused: "❌", P2P: "P2P",
	}
}

func presets(page string) []preset {
	plain := Look{
		Name: [][]Part{{{What: "state"}}, {{What: "res"}}},
		About: [][]Part{
			{{What: "title"}, {What: "year", Before: "(", After: ")", Join: true}},
			{{What: "episode"}},
			{{What: "langs"}, {What: "quality"}},
			{{What: "size"}, {What: "pack", Before: "z ", Join: true}, {What: "seeds", Before: "Seederi: "}},
			{{What: "torrent"}},
		},
		Between: " | ", Ready: "hneď", Wait: "čaká", Refused: "nejde", P2P: "P2P",
	}
	if page == "en" {
		plain.Ready, plain.Wait, plain.Refused = "ready", "waiting", "refused"
		plain.About[3][1].Before, plain.About[3][2].Before = "of ", "Seeders: "
	}
	short := Look{
		Name:    [][]Part{{{What: "icon"}, {What: "res", Join: true}}},
		About:   [][]Part{{{What: "flags"}, {What: "size"}, {What: "seeds", Before: "👥 "}}, {{What: "torrent"}}},
		Between: " • ", Ready: "⚡", Wait: "⏳", Refused: "❌", P2P: "P2P",
	}
	return []preset{{"classic", classic(page)}, {"plain", plain}, {"short", short}}
}

// without leaves out details that an older version could switch off.
func (l Look) without(show []string) Look {
	gone := map[string]string{"flags": "lang", "quality": "quality", "res": "quality", "size": "size", "pack": "size", "seeds": "seeds"}
	for _, side := range []*[][]Part{&l.Name, &l.About} {
		for i, line := range *side {
			(*side)[i] = filter(line, func(p Part) bool { return gone[p.What] == "" || contains(show, gone[p.What]) })
		}
	}
	return l
}

// clean returns nil for the usual look, so a better one in a later version reaches everybody who did not change it.
func (l *Look) clean(page string) *Look {
	if l == nil {
		return nil
	}
	text := func(s string, most int) string {
		s = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
				return -1
			}
			return r
		}, s)
		r := []rune(s)
		return string(r[:min(len(r), most)])
	}
	side := func(lines [][]Part) [][]Part {
		out := [][]Part{}
		for _, line := range lines {
			parts := []Part{}
			for _, p := range line {
				p.Before, p.After = text(p.Before, mostText), text(p.After, mostText)
				if p.What == "text" {
					p.After = ""
				}
				if contains(allParts, p.What) && (p.What != "text" || strings.TrimSpace(p.Before) != "") && len(parts) < mostParts {
					p.Join = p.Join && len(parts) > 0
					parts = append(parts, p)
				}
			}
			if len(parts) > 0 && len(out) < mostLines {
				out = append(out, parts)
			}
		}
		return out
	}
	c := Look{side(l.Name), side(l.About), text(l.Between, 12), text(l.Ready, 16), text(l.Wait, 16), text(l.Refused, 16), text(l.P2P, 16)}
	if reflect.DeepEqual(c, classic(page)) {
		return nil
	}
	return &c
}

func (o Options) look() Look {
	if o.Look == nil {
		return classic(o.Page)
	}
	return *o.Look
}

func (l Look) lines(side [][]Part, values map[string]string) []string {
	out := []string{}
	for _, line := range side {
		s, details, known := "", 0, 0
		for _, p := range line {
			v := values[p.What]
			if p.What != "text" {
				if details++; v == "" {
					continue
				}
				known++
			}
			if s != "" {
				if p.Join {
					s += " "
				} else {
					s += l.Between
				}
			}
			s += p.Before + v + p.After
		}
		if s = strings.TrimSpace(s); s != "" && (details == 0 || known > 0) { // words alone say nothing without their detail
			out = append(out, s)
		}
	}
	return out
}

var flags = map[string]string{"CZ": "🇨🇿", "SK": "🇸🇰", "EN": "🇬🇧"}

// qualities is the resolution and everything else that the name tells about the picture and sound.
func (o offer) qualities() []string {
	list := []string{}
	if q := qualityNames[o.quality]; q != "" {
		list = append(list, q)
	}
	has := properties(o.Name, o.Category)
	for _, d := range shownMarks {
		if has[d.key] {
			list = append(list, d.text)
		}
	}
	return list
}

func (o offer) values(set Options, r Request, t Title) map[string]string {
	l := set.look()
	v := map[string]string{"title": t.Names[0], "res": qualityNames[o.quality], "quality": strings.Join(o.qualities(), " • "), "torrent": o.Name, "size": formatSize(o.size)}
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
		v["episode"], v["code"] = fmt.Sprintf(episode, r.Season, r.Episode), "S"+pad(r.Season)+"E"+pad(r.Episode)
	}
	names, pictures := []string{}, []string{}
	for _, x := range langRe.FindAllString(o.Name, -1) {
		x = strings.ToUpper(x)
		names, pictures = append(names, x), append(pictures, flags[x])
	}
	v["langs"], v["flags"] = strings.Join(unique(names), " "), strings.Join(unique(pictures), " / ")
	if o.guess {
		v["size"] = "~" + v["size"]
	}
	if whole := formatSize(o.Size); o.Size > 0 && whole != formatSize(o.size) {
		v["pack"] = whole
	}
	if o.Seeds >= 0 {
		v["seeds"] = fmt.Sprint(o.Seeds)
	}
	return v
}

// written is the result as the player shows it.
func (o offer) written(set Options, r Request, t Title) (name, about string) {
	l, v := set.look(), o.values(set, r, t)
	return first(strings.Join(l.lines(l.Name, v), "\n"), "Coconut"), strings.Join(l.lines(l.About, v), "\n")
}
