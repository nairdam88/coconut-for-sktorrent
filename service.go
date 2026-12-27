package main

import (
	"context"
	"errors"
	"time"
)

// A service downloads torrents and plays them as normal videos.
type service interface {
	name() string
	checkKey(ctx context.Context, key string) error // nil also when the service cannot be reached
	// cached tells which torrents play at once.
	cached(ctx context.Context, key string, hashes []string) (map[string]bool, error)
	// play returns the link of the video, or the name of an info video while the torrent is not ready.
	play(ctx context.Context, c click) (string, error)
	// prepare adds the torrent for later; false when it was there already.
	prepare(ctx context.Context, c click) (bool, error)
	// state is what a live video shows: the torrent, or whether it still waits in the queue.
	state(ctx context.Context, key, hash string) (t *tbTorrent, queued bool, err error)
}

var allServices = []string{"torbox", "realdebrid", "p2p"}

var (
	errKey     = errors.New("the service does not accept this key")
	errNoFile  = errors.New("this torrent does not hold the wanted episode")
	errRefused = errors.New("the service refuses this torrent")
)

// service returns the chosen service and its key; nil for P2P, where Stremio downloads by itself.
func (a *app) service(set Settings) (service, string) {
	switch set.Service {
	case "p2p":
		return nil, ""
	case "realdebrid":
		return a.realdebrid, set.RealDebrid
	}
	return a.torbox, set.TorBox
}

type click struct {
	hash    string
	name    string // the torrent name helps to tell the season
	series  bool
	s, e    int
	account Account
	key     string
	titles  []string // names of the show, for torrents that hold more shows
	private bool     // keep the user's own tracker in the file
}

func (c click) pick(files []File, names ...string) *File {
	if c.series {
		return pickEpisode(files, c.titles, c.s, c.e, append([]string{c.name}, names...)...)
	}
	return pickMovie(files)
}

// file is the .torrent for a service, without the user's code unless they want it there. nil when there is none.
func (s *skt) file(ctx context.Context, c click) []byte {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	t, err := s.torrent(ctx, c.account, c.hash)
	if err != nil {
		return nil
	}
	if c.private {
		return t.raw
	}
	return t.anonymous()
}
