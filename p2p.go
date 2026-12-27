package main

import (
	"context"
	"time"
)

// P2P: Stremio downloads the torrent by itself. It must know which file of a pack to play, and only the
// .torrent file tells that. SKTorrent gives it to people who are logged in, one in 2 seconds.

const (
	filesTime = 9 * time.Second
	filesMore = 15 // read after the answer, so the list is complete when the title is opened again
)

func (a *app) p2pStreams(ctx context.Context, set Settings, r Request, t Title, list []offer) ([]Stream, []Step) {
	pack := func(o offer) bool { return r.Series && episodesInName(o.Name) != 1 }
	wanted := []int{} // packs first, without their file they cannot be shown
	for _, packs := range []bool{true, false} {
		for i, o := range list {
			if pack(o) == packs && (packs || set.Trackers) {
				wanted = append(wanted, i)
			}
		}
	}
	files, late := make([]*Torrent, len(list)), []string{}
	if set.Account.ok() {
		short, cancel := context.WithTimeout(ctx, filesTime)
		defer cancel()
		for _, i := range wanted {
			f, err := a.skt.torrent(short, set.Account, list[i].Hash)
			switch {
			case err == nil:
				files[i] = f
			case err != errNotTorrent:
				late = append(late, list[i].Hash)
			}
		}
	}
	if len(late) > 0 {
		go func() {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
			defer cancel()
			for _, hash := range late[:min(len(late), filesMore)] {
				if _, err := a.skt.torrent(ctx, set.Account, hash); waiting(err) {
					return // SKTorrent wants a break
				}
			}
		}()
	}
	out, unread, without := []Stream{}, []string{}, []string{}
	for i, o := range list {
		var at *int
		f := files[i]
		if f != nil {
			c := set.click(r, o.Hash, o.Name)
			c.titles = t.Names
			file := c.pick(f.Files, f.Name)
			if file == nil {
				without = append(without, o.Name)
				continue
			}
			at, o.size, o.guess = &file.ID, file.Size, false
		} else if pack(o) { // it could play another episode
			unread = append(unread, o.Name)
			continue
		}
		s := o.stream("", "", set.Options, r, t)
		s.URL, s.InfoHash, s.FileIdx = "", o.Hash, at
		delete(s.BehaviorHints, "notWebReady")
		if f != nil && set.Trackers {
			for _, x := range f.Trackers {
				if !set.Anonymous || withoutCode(x) {
					s.Sources = append(s.Sources, "tracker:"+x)
				}
			}
			if s.Sources != nil {
				s.Sources = append(s.Sources, "dht:"+o.Hash)
			}
		}
		out = append(out, s)
	}
	var steps []Step
	n := len(list) - len(unread)
	if len(unread) > 0 {
		step := Step{What: "files", N: n, Of: len(list), Names: few(unread), Error: "later"}
		if !set.Account.ok() {
			step.Error = "login"
		}
		steps = append(steps, step)
	}
	if len(without) > 0 {
		steps = append(steps, Step{What: "inside", N: len(out), Of: n, Names: few(without)})
	}
	return out, steps
}
