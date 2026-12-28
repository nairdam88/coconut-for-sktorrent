package server

import (
	"context"
	"slices"
	"time"

	"coconut/internal/settings"
	"coconut/internal/text"
	"coconut/internal/titles"
	"coconut/internal/torrent"
)

// Somebody can open a whole pack ("Matrix 1-3") from the search or a list. Then no film is known, so each film
// of the pack is a result of its own. The names come from the torrent's page, at most one is asked for;
// it is mostly here already, because the player shows the story from it.

const choiceWait = 4 * time.Second

// wholePack tells whether a pack of films may have been opened, not one film. Only our own entries can be that.
// "The Twilight Saga: New Moon" gets here too; a torrent with one film has nothing to choose from, so it stays.
func wholePack(r titles.Request, items []torrent.Result) bool {
	if r.Series {
		return false
	}
	if r.Only != nil {
		return torrent.IsFilmPack(r.Only.Name)
	}
	if slices.ContainsFunc(r.Names, torrent.IsFilmPack) {
		return true
	}
	// "Dědictví ... / Dědictví ... (1992/2014)": only the years of the torrents tell it. Every torrent of this entry must be such,
	// "Matrix / The Matrix (1999-2003)" is in the same entry as the single film.
	packs := 0
	for _, x := range items {
		if names, _, _ := torrent.SplitName(x.Name); len(r.Names) == 0 || !slices.Equal(text.Unique([]string{names[0], text.Last(names)}), r.Names) {
			continue
		}
		if !torrent.IsFilmPack(x.Name) {
			return false
		}
		packs++
	}
	return packs > 0
}

// eachFilm puts the films in the place of their pack, when a whole pack was opened. A pack whose files are not known stays as it is.
func (a *app) eachFilm(ctx context.Context, set settings.Settings, list []offer) []offer {
	ctx, cancel := context.WithTimeout(ctx, choiceWait)
	defer cancel()
	out, asked := []offer{}, false
	for _, o := range list {
		var films []torrent.Choice
		if torrent.IsFilmPack(o.Name) {
			films = torrent.FilmChoices(a.filesOf(ctx, set, o.Hash, &asked))
		}
		for _, f := range films {
			one := o
			one.film, one.size, one.guess = f, f.File.Size, false
			if q := torrent.Quality(f.File.Path); q != torrent.UnknownQuality {
				one.quality = q
			}
			out = append(out, one)
		}
		if len(films) == 0 {
			out = append(out, o)
		}
	}
	return out
}

func (a *app) filesOf(ctx context.Context, set settings.Settings, hash string, asked *bool) []torrent.File {
	if set.Service == "p2p" { // the player needs the number of the file, only the .torrent file has it
		if *asked || !set.Account.OK() {
			return nil
		}
		*asked = true
		if t, err := a.skt.Torrent(ctx, set.Account, hash); err == nil {
			return t.Files
		}
		return nil
	}
	d := a.skt.KnownDetails(hash)
	if d == nil && !*asked && (set.Account.OK() || a.skt.Limits(set.Account).Search.Free() > 1) { // the last place of a guest is for searching
		*asked = true
		d, _ = a.skt.Details(ctx, set.Account, hash)
	}
	if d == nil {
		return nil
	}
	return d.Files
}
