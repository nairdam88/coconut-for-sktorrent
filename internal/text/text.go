// Package text compares and cleans texts: accents, words, sizes.
package text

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

func Contains(list []string, x string) bool {
	for _, y := range list {
		if x == y {
			return true
		}
	}
	return false
}

func Pad(n int) string { return fmt.Sprintf("%02d", n) }

func Itoa(n int) string { return strconv.Itoa(n) }

// Letters is a name without spaces and accents, for comparing.
func Letters(s string) string {
	return strings.ReplaceAll(Words(strings.ReplaceAll(s, "&", " and ")), " ", "")
}

func Last(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[len(list)-1]
}

func Filter[T any](list []T, keep func(T) bool) []T {
	var out []T
	for _, x := range list {
		if keep(x) {
			out = append(out, x)
		}
	}
	return out
}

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

// Plain removes accents and keeps upper and lower case.
func Plain(s string) string {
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

// Fold is plain text in lower case, the form every comparison uses.
func Fold(s string) string { return strings.ToLower(Plain(s)) }

// Words leaves only letters and digits, separated by single spaces.
func Words(s string) string {
	return strings.Join(strings.FieldsFunc(Fold(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ")
}

func HasWords(text, wanted string) bool {
	return wanted != "" && strings.Contains(" "+text+" ", " "+wanted+" ")
}

// Token is a pattern that must stand alone: no letter or digit right before or after it.
// Go has no look-around, so the neighbours are matched too and the search steps back over them.
type Token struct{ RE *regexp.Regexp }

const notWord = `[^a-z0-9]`

func NewToken(core string) Token {
	return Token{regexp.MustCompile(`(?:^|` + notWord + `)(` + core + `)(?:` + notWord + `|$)`)}
}

// NewTokenEnd is for patterns with their own rule about what may follow.
func NewTokenEnd(core, after string) Token {
	return Token{regexp.MustCompile(`(?:^|` + notWord + `)(` + core + `)` + after)}
}

// Find returns the groups of the first match, without the whole match, or nil.
func (t Token) Find(s string) []string {
	m := t.RE.FindStringSubmatch(s)
	if m == nil {
		return nil
	}
	return m[2:]
}

func (t Token) All(s string) [][]string {
	var out [][]string
	for {
		loc := t.RE.FindStringSubmatchIndex(s)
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

// Cut replaces the first match with a space.
func (t Token) Cut(s string) string {
	loc := t.RE.FindStringSubmatchIndex(s)
	if loc == nil {
		return s
	}
	return s[:loc[2]] + " " + s[loc[3]:]
}

func Atoi(s string) int { n, _ := strconv.Atoi(s); return n }

var (
	tagRe   = regexp.MustCompile(`<[^>]*>`)
	SpaceRe = regexp.MustCompile(`\s+`)
	sizeRe  = regexp.MustCompile(`(?i)(\d+(?:[.,]\d+)?)\s*(tb|gb|mb|kb)\b`)
)

func HTMLText(s string) string {
	return strings.TrimSpace(SpaceRe.ReplaceAllString(strings.ReplaceAll(html.UnescapeString(tagRe.ReplaceAllString(s, " ")), "\u00a0", " "), " "))
}

func ParseSize(s string) int64 {
	m := sizeRe.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	v, _ := strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64)
	return int64(v * math.Pow(1024, map[string]float64{"kb": 1, "mb": 2, "gb": 3, "tb": 4}[strings.ToLower(m[2])]))
}

func FormatSize(b int64) string {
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

func Unique(list []string) []string {
	seen, out := map[string]bool{}, []string{}
	for _, x := range list {
		if x = strings.TrimSpace(x); x != "" && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// First is the first text that is not empty.
func First(list ...string) string {
	for _, x := range list {
		if x != "" {
			return x
		}
	}
	return ""
}
