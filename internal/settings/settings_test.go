package settings

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"coconut/internal/testkit"
)

// Every list can be switched on: the settings page knows it in both languages.
func TestPageKnowsLists(t *testing.T) {
	page, _ := os.ReadFile("../../web/settings.js")
	for _, c := range catalogs {
		testkit.Want(t, []any{c.ID, strings.Contains(string(page), c.ID+`: ["`+c.sk+`", "`), strings.Contains(string(page), c.ID+`: ["`+c.en+`", "`)}, "["+c.ID+" true true]")
	}
}

func TestHowOldListsMayBe(t *testing.T) {
	for sent, kept := range map[int]int{0: 24, 6: 6, 12: 12, 24: 24, 1: 24} {
		testkit.Want(t, Options{CatalogHours: sent}.Clean().CatalogHours, kept)
	}
}

// Settings saved by an earlier version keep what was switched off.
func TestEarlierSettings(t *testing.T) {
	o := Options{Show: []string{"size"}, SkipDead: true}.Clean()
	about := fmt.Sprint(o.Look.About)
	testkit.Want(t, []any{strings.Contains(about, "size"), strings.Contains(about, "seeds"), o.MinSeeds, o.Show}, "[true false 1 []]")
}

func TestLookIsCleaned(t *testing.T) {
	for page, word := range map[string]string{"sk": "Seederi: ", "en": "Seeders: "} {
		usual := classic(page)
		testkit.Want(t, usual.clean(page) == nil, true) // nobody is kept on an old look
		for _, p := range Presets(page)[:2] {
			b, _ := json.Marshal(p.Look)
			testkit.Want(t, strings.Contains(string(b), word), true)
		}
	}
	long := []Part{}
	for range 30 {
		long = append(long, Part{What: "size", Before: strings.Repeat("🥥", 90)})
	}
	bad := Look{Name: [][]Part{{{What: "nonsense"}}, {{What: "text", Before: " "}}, {{What: "state", Before: "a\nb\x00", Join: true}}}, Ready: "👨‍👩‍👧"}
	for range 30 {
		bad.About = append(bad.About, long)
	}
	c := bad.clean("sk")
	testkit.Want(t, c.Name, "[[{state ab  false}]]")
	testkit.Want(t, []any{len(c.About), len(c.About[0]), len([]rune(c.About[0][0].Before)), c.Ready}, "[8 10 40 👨‍👩‍👧]") // joined emoji stay whole
	for _, page := range []string{"sk", "en"} {
		for _, p := range Presets(page) { // the page finds out by comparing which one is on
			a, _ := json.Marshal(p.Look)
			b, _ := json.Marshal(Options{Page: page, Look: p.Look.clean(page)}.Chosen())
			testkit.Want(t, string(a), string(b))
		}
	}
}
