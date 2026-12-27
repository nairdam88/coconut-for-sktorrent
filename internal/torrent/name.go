package torrent

import (
	"regexp"
	"strings"

	"coconut/internal/text"
)

var (
	nameEnd    = regexp.MustCompile(`(?i)\s*(?:\[|\((?:(?:19|20)\d\d|S\d|\d{3,4}p|(?:CZ|SK|EN|HU|PL|DE|FR|JP|JAP)\b)|=\s*CSFD|\bS\d{1,2}(?:[._-]?E\d|\b)|\bE\d{1,3}\b|\b\d{1,2}\.?\s*-\s*\d{1,2}\.?\s*s[eé]ri|\b\d{1,2}\.\s*(?:s[eé]ri|[rř]ada)|\b\d{1,2}x\d{2}\b|\bs[eé]ri[ae]\s*\d|\b(?:kolekce|kolekcia|komplet)\b).*$`)
	NameYear   = regexp.MustCompile(`\b((?:19|20)\d\d)\b[^(]*\)`)
	oneEpisode = regexp.MustCompile(`(?i)\bS\d{1,2}[._-]?E\d{1,3}\b(\s*-\s*E?\d)?`)
	slashRe    = regexp.MustCompile(`\s+/\s+`)
	labels     = regexp.MustCompile(`(?i)\s*=\s*CSFD.*$|\s*\[[^\]]*\]|\((?:(?:CZ|SK|EN|HU|PL|DE)[/, ]*)+\)`)
)

// SplitName reads "Jak na věc / How To (2026)(CZ)[1080p] = CSFD 61%": the names, the year, and whether it is one episode.
func SplitName(name string) (names []string, year int, episode bool) {
	for _, n := range slashRe.Split(nameEnd.ReplaceAllString(name, ""), -1) {
		names = append(names, text.SpaceRe.ReplaceAllString(n, " "))
	}
	if m := NameYear.FindStringSubmatch(name); m != nil {
		year = text.Atoi(m[1])
	}
	m := oneEpisode.FindStringSubmatch(name)
	return text.Unique(names), year, m != nil && m[1] == ""
}

func WithoutLabels(name string) string {
	return text.First(strings.TrimSpace(text.SpaceRe.ReplaceAllString(labels.ReplaceAllString(name, ""), " ")), name)
}

// BracketRe and YearRe find "(2026)" and 2026 in a name.
var BracketRe = regexp.MustCompile(`\(.*?\)`)
var YearRe = regexp.MustCompile(`\b(?:19|20)\d{2}\b`)
