package catalog

import (
	"fmt"
	"html"
	"strings"
)

// Card is a picture with the name of a title, for when no other is known.
func Card(name string, year int) []byte {
	const most, height = 13, 44 // letters in a line, and its height
	var lines []string
	for _, w := range strings.Fields(name) {
		if n := len(lines); n > 0 && len([]rune(lines[n-1]))+1+len([]rune(w)) <= most {
			lines[n-1] += " " + w
		} else {
			lines = append(lines, w)
		}
	}
	if len(lines) > 7 {
		lines = append(lines[:7], "…")
	}
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 300 450" width="300" height="450"><rect width="300" height="450" fill="#1f2430"/><rect width="300" height="10" fill="#7fdbca"/><g fill="#fff" font-family="sans-serif" font-size="34" font-weight="700" text-anchor="middle">`)
	for i, l := range lines {
		size := ""
		if n := len([]rune(l)); n > most { // one long word
			size = fmt.Sprintf(` font-size="%d"`, max(34*most/n, 12))
		}
		fmt.Fprintf(&b, `<text x="150" y="%d"%s>%s</text>`, 225-(len(lines)-1)*height/2+i*height, size, html.EscapeString(l))
	}
	b.WriteString(`</g>`)
	if year > 0 {
		fmt.Fprintf(&b, `<text x="150" y="420" fill="#aab" font-family="sans-serif" font-size="26" text-anchor="middle">%d</text>`, year)
	}
	b.WriteString(`</svg>`)
	return []byte(b.String())
}
