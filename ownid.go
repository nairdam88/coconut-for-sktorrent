package main

import (
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strings"
)

// Sport, documentaries and small local shows are often in no database. They get our own ids,
// which hold everything needed, so they work after a restart too:
//   cot:<hash>.<data>       one torrent
//   con:<data>[:s:e]        a film or show known only by its name

var (
	torrentIDRe = regexp.MustCompile(`^(cot:([a-f0-9]{40})\.([\w-]+))(?::(\d{1,3}):(\d{1,4}))?$`)
	nameIDRe    = regexp.MustCompile(`^(con:([\w-]+))(?::(\d{1,3}):(\d{1,4}))?$`)
)

func pack(v ...any) string {
	b, _ := json.Marshal(v)
	return base64.RawURLEncoding.EncodeToString(b)
}

func unpack(s string, v ...any) bool {
	b, err := base64.RawURLEncoding.DecodeString(s)
	return err == nil && json.Unmarshal(b, &v) == nil
}

func torrentID(r Result) string { return "cot:" + r.Hash + "." + pack(r.Name, r.Category, r.Size) }

func nameID(names []string, year int) string { return "con:" + pack(names, year) }

// parseOwnID reads both kinds of our ids.
func parseOwnID(id string) (Request, bool) {
	if len(id) > 2000 {
		return Request{}, false
	}
	if m := torrentIDRe.FindStringSubmatch(id); m != nil {
		x := Result{Hash: m[2], Seeds: -1}
		if !unpack(m[3], &x.Name, &x.Category, &x.Size) || x.Name == "" {
			return Request{}, false
		}
		return Request{ID: m[1], Only: &x, Series: m[4] != "", Season: atoi(m[4]), Episode: atoi(m[5])}, true
	}
	m := nameIDRe.FindStringSubmatch(id)
	if m == nil {
		return Request{}, false
	}
	r := Request{ID: m[1], Series: m[3] != "", Season: atoi(m[3]), Episode: atoi(m[4])}
	var names []string
	if !unpack(m[2], &names, &r.Year) {
		return Request{}, false
	}
	r.Names = unique(names)
	r.Names = r.Names[:min(len(r.Names), 2)]
	return r, len(r.Names) > 0 && letters(r.Names[0]) != ""
}

// letters is a name without spaces and accents, for comparing.
func letters(s string) string {
	return strings.ReplaceAll(words(strings.ReplaceAll(s, "&", " and ")), " ", "")
}

var (
	nameEnd    = regexp.MustCompile(`(?i)\s*(?:\[|\((?:(?:19|20)\d\d|S\d|\d{3,4}p|(?:CZ|SK|EN|HU|PL|DE|FR|JP|JAP)\b)|=\s*CSFD|\bS\d{1,2}(?:[._-]?E\d|\b)|\bE\d{1,3}\b|\b\d{1,2}\.?\s*-\s*\d{1,2}\.?\s*s[eé]ri|\b\d{1,2}\.\s*(?:s[eé]ri|[rř]ada)|\b\d{1,2}x\d{2}\b|\bs[eé]ri[ae]\s*\d|\b(?:kolekce|kolekcia|komplet)\b).*$`)
	nameYear   = regexp.MustCompile(`\b((?:19|20)\d\d)\b[^(]*\)`)
	oneEpisode = regexp.MustCompile(`(?i)\bS\d{1,2}[._-]?E\d{1,3}\b(\s*-\s*E?\d)?`)
	slashRe    = regexp.MustCompile(`\s+/\s+`)
	labels     = regexp.MustCompile(`(?i)\s*=\s*CSFD.*$|\s*\[[^\]]*\]|\((?:(?:CZ|SK|EN|HU|PL|DE)[/, ]*)+\)`)
)

// splitName reads "Jak na věc / How To (2026)(CZ)[1080p] = CSFD 61%": the names, the year, and whether it is one episode.
func splitName(name string) (names []string, year int, episode bool) {
	for _, n := range slashRe.Split(nameEnd.ReplaceAllString(name, ""), -1) {
		names = append(names, spaceRe.ReplaceAllString(n, " "))
	}
	if m := nameYear.FindStringSubmatch(name); m != nil {
		year = atoi(m[1])
	}
	m := oneEpisode.FindStringSubmatch(name)
	return unique(names), year, m != nil && m[1] == ""
}

func last(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[len(list)-1]
}

func withoutLabels(name string) string {
	return first(strings.TrimSpace(spaceRe.ReplaceAllString(labels.ReplaceAllString(name, ""), " ")), name)
}

func poster(hash string) string { return "https://cdn.sktorrent.eu/obrazky/" + hash + ".jpg" }
