// Package torrent reads torrent names and files, and finds the right episode in a pack.
package torrent

import "coconut/internal/text"

// Result is one torrent from the search page.
type Result struct {
	Hash     string
	Name     string
	Category string
	Genres   []string
	Size     int64
	Seeds    int
}

// SKTorrent's names of categories in plain Slovak and English
var categoryNames = map[string][2]string{
	"tv porad":           {"TV relácia", "TV show"},
	"serial":             {"Seriál", "Series"},
	"dokument":           {"Dokument", "Documentary"},
	"sport":              {"Šport", "Sport"},
	"filmy cz/sk dabing": {"Film s CZ/SK dabingom", "Film with CZ/SK dubbing"},
	"filmy kreslene":     {"Kreslený film", "Animated film"},
	"filmy kamera":       {"Film nahraný v kine", "Film recorded in a cinema"},
	"filmy s titulkama":  {"Film s titulkami", "Film with subtitles"},
	"filmy bez titulku":  {"Film bez titulkov", "Film without subtitles"},
	"filmy dvd":          {"Film na DVD", "DVD film"},
	"3d filmy":           {"3D film", "3D film"},
	"hd filmy":           {"HD film", "HD film"},
	"uhd filmy":          {"UHD film", "UHD film"},
	"blu-ray filmy":      {"Blu-ray film", "Blu-ray film"},
	"3d blu-ray filmy":   {"3D Blu-ray film", "3D Blu-ray film"},
}

func (r Result) About(page string) string {
	category := r.Category
	if x, ok := categoryNames[text.Fold(category)]; ok {
		category = x[0]
		if page == "en" {
			category = x[1]
		}
	}
	return r.Name + "\n" + category + ", " + text.FormatSize(r.Size)
}
