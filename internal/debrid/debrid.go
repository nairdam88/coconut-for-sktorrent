// Package debrid plays torrents through TorBox and Real-Debrid.
package debrid

import (
	"context"
	"errors"
	"time"

	"coconut/internal/sktorrent"
	"coconut/internal/torrent"
)

// A service downloads torrents and plays them as normal videos.
type Service interface {
	Name() string
	CheckKey(ctx context.Context, key string) error // nil also when the service cannot be reached
	// cached tells which torrents play at once.
	Cached(ctx context.Context, key string, hashes []string) (map[string]bool, error)
	// play returns the link of the video, or the name of an info video while the torrent is not ready.
	Play(ctx context.Context, c Click) (string, error)
	// prepare adds the torrent for later; false when it was there already.
	Prepare(ctx context.Context, c Click) (bool, error)
	// state is what a live video shows: the torrent, or whether it still waits in the queue.
	State(ctx context.Context, key, hash string) (t *Torrent, queued bool, err error)
}

var (
	ErrNoFile  = errors.New("this torrent does not hold the wanted film or episode")
	ErrRefused = errors.New("the service refuses this torrent")
)

type Click struct {
	Hash            string
	Name            string // the torrent name helps to tell the season
	Series          bool
	Season, Episode int
	Account         sktorrent.Account
	Key             string
	Titles          []string // names of the show or film, for torrents that hold more of them
	Year            int      // of the film
	File            string   // exactly this file, chosen from a pack
	Private         bool     // keep the user's own tracker in the file
}

func (c Click) Pick(files []torrent.File, names ...string) *torrent.File {
	if c.File != "" {
		return torrent.FindFile(files, c.File)
	}
	if c.Series {
		return torrent.PickEpisode(files, c.Titles, c.Season, c.Episode, append([]string{c.Name}, names...)...)
	}
	return torrent.PickFilm(files, torrent.Film{Titles: c.Titles, Year: c.Year}, append([]string{c.Name}, names...)...)
}

// torrentFile is the .torrent for a service, without the user's code unless they want it there. nil when there is none.
func torrentFile(ctx context.Context, s *sktorrent.Client, c Click) []byte {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	t, err := s.Torrent(ctx, c.Account, c.Hash)
	if err != nil {
		return nil
	}
	if c.Private {
		return t.Raw
	}
	return t.Anonymous()
}
