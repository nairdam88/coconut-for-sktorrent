package main

import (
	"fmt"
	"html"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Latin letters with accents and the plain letter each one stands for.
var accents = func() map[rune]rune {
	m := map[rune]rune{}
	for base, list := range map[rune]string{
		'a': "àáâãäåāăąǎ", 'c': "çćĉċč", 'd': "ď", 'e': "èéêëēĕėęě", 'g': "ĝğġģ", 'h': "ĥ",
		'i': "ìíîïĩīĭį", 'j': "ĵ", 'k': "ķ", 'l': "ĺļľ", 'n': "ñńņň", 'o': "òóôõöōŏőǒ",
		'r': "ŕŗř", 's': "śŝşšș", 't': "ţťț", 'u': "ùúûüũūŭůűųǔ", 'w': "ŵ", 'y': "ýÿŷ", 'z': "źżž",
	} {
		for _, r := range list {
			m[r] = base
			m[unicode.ToUpper(r)] = unicode.ToUpper(base)
		}
	}
	return m
}()

// plain removes accents and keeps upper and lower case.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 0x300 && r <= 0x36f:
			return -1
		case r == '–' || r == '—':
			return '-'
		case r == 0xa0:
			return ' '
		}
		if b, ok := accents[r]; ok {
			return b
		}
		return r
	}, s)
}

// fold is plain text in lower case, the form every comparison uses.
func fold(s string) string { return strings.ToLower(plain(s)) }

// words leaves only letters and digits, separated by single spaces.
func words(s string) string {
	return strings.Join(strings.FieldsFunc(fold(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ")
}

func hasWords(text, wanted string) bool {
	return wanted != "" && strings.Contains(" "+text+" ", " "+wanted+" ")
}

// token is a pattern that must stand alone: no letter or digit right before or after it.
// Go has no look-around, so the neighbours are matched too and the search steps back over them.
type token struct{ re *regexp.Regexp }

const notWord = `[^a-z0-9]`

func newToken(core string) token {
	return token{regexp.MustCompile(`(?:^|` + notWord + `)(` + core + `)(?:` + notWord + `|$)`)}
}

// newTokenEnd is for patterns with their own rule about what may follow.
func newTokenEnd(core, after string) token {
	return token{regexp.MustCompile(`(?:^|` + notWord + `)(` + core + `)` + after)}
}

// find returns the groups of the first match, without the whole match, or nil.
func (t token) find(s string) []string {
	m := t.re.FindStringSubmatch(s)
	if m == nil {
		return nil
	}
	return m[2:]
}

func (t token) all(s string) [][]string {
	var out [][]string
	for {
		loc := t.re.FindStringSubmatchIndex(s)
		if loc == nil {
			return out
		}
		groups := make([]string, 0, len(loc)/2-2)
		for i := 4; i < len(loc); i += 2 {
			if loc[i] < 0 {
				groups = append(groups, "")
			} else {
				groups = append(groups, s[loc[i]:loc[i+1]])
			}
		}
		out = append(out, groups)
		if loc[1] >= len(s) {
			return out
		}
		_, w := utf8.DecodeLastRuneInString(s[:loc[1]])
		s = s[max(loc[1]-w, loc[3]):] // the neighbour may also start the next match
	}
}

// cut replaces the first match with a space.
func (t token) cut(s string) string {
	loc := t.re.FindStringSubmatchIndex(s)
	if loc == nil {
		return s
	}
	return s[:loc[2]] + " " + s[loc[3]:]
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

var (
	tagRe   = regexp.MustCompile(`<[^>]*>`)
	spaceRe = regexp.MustCompile(`\s+`)
	sizeRe  = regexp.MustCompile(`(?i)(\d+(?:[.,]\d+)?)\s*(tb|gb|mb|kb)\b`)
)

func htmlText(s string) string {
	return strings.TrimSpace(spaceRe.ReplaceAllString(strings.ReplaceAll(html.UnescapeString(tagRe.ReplaceAllString(s, " ")), "\u00a0", " "), " "))
}

func parseSize(s string) int64 {
	m := sizeRe.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	v, _ := strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64)
	return int64(v * math.Pow(1024, map[string]float64{"kb": 1, "mb": 2, "gb": 3, "tb": 4}[strings.ToLower(m[2])]))
}

func formatSize(b int64) string {
	switch gb := float64(b) / (1 << 30); {
	case b <= 0:
		return "?"
	case gb >= 1024:
		return fmt.Sprintf("%.2f TB", gb/1024)
	case gb >= 1:
		return fmt.Sprintf("%.1f GB", gb)
	default:
		return fmt.Sprintf("%.0f MB", float64(b)/(1<<20))
	}
}

func unique(list []string) []string {
	seen, out := map[string]bool{}, []string{}
	for _, x := range list {
		if x = strings.TrimSpace(x); x != "" && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// first is the first text that is not empty.
func first(list ...string) string {
	for _, x := range list {
		if x != "" {
			return x
		}
	}
	return ""
}
