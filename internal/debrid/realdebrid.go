package debrid

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"regexp"
	"strings"
	"time"

	"coconut/internal/fetch"
	"coconut/internal/sktorrent"
	"coconut/internal/text"
	"coconut/internal/torrent"
)

const rdURL = "https://api.real-debrid.com/rest/1.0/"

type RealDebrid struct {
	web  *fetch.Client
	skt  *sktorrent.Client
	Poll time.Duration
}

func NewRealDebrid(w *fetch.Client, s *sktorrent.Client) *RealDebrid {
	return &RealDebrid{web: w, skt: s, Poll: time.Second}
}

type rdTorrent struct {
	ID       string
	Filename string
	Hash     string
	Bytes    float64
	Progress float64 // 0 to 100
	Status   string
	Added    string
	Speed    float64
	Seeders  float64
	Links    []string // one for every selected file, in the same order
	Files    []struct {
		ID       int
		Path     string
		Bytes    int64
		Selected int
	}
}

func (t *rdTorrent) broken() bool {
	return text.Contains([]string{"magnet_error", "error", "virus", "dead"}, t.Status)
}

func (t *rdTorrent) common() *Torrent {
	done := t.Status == "downloaded"
	return &Torrent{Hash: t.Hash, Name: t.Filename, Progress: t.Progress / 100, Size: t.Bytes, DownloadSpeed: t.Speed, Seeds: t.Seeders,
		DownloadFinished: done, DownloadPresent: done, CreatedAt: t.Added}
}

type rdError struct {
	code int
	text string
	err  error
}

func (e rdError) Error() string { return fmt.Sprintf("Real-Debrid: %s (%d)", e.text, e.code) }

func (e rdError) Unwrap() error {
	if e.code == 35 { // "infringing file"
		return ErrRefused
	}
	return e.err
}

// rdLimits: too many requests (5, 34), active downloads, used up traffic, fair use.
var rdLimits = map[int]string{5: "rdrate", 34: "rdrate", 21: "rdactive", 23: "rdtraffic", 36: "rdfair"}

func (d *RealDebrid) Name() string { return "Real-Debrid" }

func (d *RealDebrid) call(ctx context.Context, key, method, path string, body []byte, contentType string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	h := fetch.Bearer(key)
	if contentType != "" {
		h["Content-Type"] = contentType
	}
	raw, _, err := d.web.Send(ctx, method, rdURL+path, h, bytes.NewReader(body))
	if err != nil {
		var a struct {
			Error string
			Code  int `json:"error_code"`
		}
		known := json.Unmarshal(raw, &a) == nil && a.Error != ""
		var limited fetch.RateError
		if why := rdLimits[a.Code]; why != "" {
			d.web.Tell(fetch.Limit{Who: "Real-Debrid", Why: why})
		} else if errors.As(err, &limited) {
			d.web.Tell(fetch.Limit{Who: "Real-Debrid", Why: "rdrate", Wait: fetch.RetryAfter(limited.After)})
		}
		if known {
			return rdError{a.Code, a.Error, err}
		}
		return err
	}
	if out != nil && len(raw) > 0 { // an empty list comes as an empty answer
		return json.Unmarshal(raw, out)
	}
	return nil
}

func (d *RealDebrid) form(ctx context.Context, key, path string, out any, pairs ...string) error {
	v := url.Values{}
	for i := 0; i+1 < len(pairs); i += 2 {
		v.Set(pairs[i], pairs[i+1])
	}
	return d.call(ctx, key, "POST", path, []byte(v.Encode()), "application/x-www-form-urlencoded", out)
}

func (d *RealDebrid) CheckKey(ctx context.Context, key string) error {
	var h fetch.StatusError
	if err := d.call(ctx, key, "GET", "user", nil, "", nil); errors.As(err, &h) && (h.Code == 401 || h.Code == 403) {
		return fetch.ErrKey
	}
	return nil
}

func (d *RealDebrid) list(ctx context.Context, key string) ([]rdTorrent, error) {
	var out []rdTorrent
	return out, d.call(ctx, key, "GET", "torrents?limit=1000", nil, "", &out)
}

// byHash returns the best of the user's torrents with this ID; Real-Debrid can hold it several times.
func (d *RealDebrid) byHash(ctx context.Context, key, hash string) (*rdTorrent, error) {
	list, err := d.list(ctx, key)
	var best *rdTorrent
	for i := range list {
		t := &list[i]
		if !strings.EqualFold(t.Hash, hash) || t.broken() {
			continue
		}
		if best == nil || t.Status == "downloaded" && best.Status != "downloaded" || best.Status != "downloaded" && t.Progress > best.Progress {
			best = t
		}
	}
	return best, err
}

// Cached knows only the user's own torrents: Real-Debrid no longer tells what else it has.
func (d *RealDebrid) Cached(ctx context.Context, key string, hashes []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(hashes) == 0 {
		return out, nil
	}
	list, err := d.list(ctx, key)
	for _, t := range list {
		if h := strings.ToLower(t.Hash); t.Status == "downloaded" && text.Contains(hashes, h) {
			out[h] = true
		}
	}
	return out, err
}

func (d *RealDebrid) State(ctx context.Context, key, hash string) (*Torrent, bool, error) {
	t, err := d.byHash(ctx, key, hash)
	if t == nil || err != nil {
		return nil, false, err
	}
	if t.Status == "queued" {
		return nil, true, nil
	}
	return t.common(), false, nil
}

func (d *RealDebrid) Play(ctx context.Context, c Click) (string, error) {
	t, err := d.byHash(ctx, c.Key, c.Hash)
	if err != nil {
		return "", err
	}
	if t != nil && t.Status == "downloaded" {
		if t, err = d.info(ctx, c.Key, t.ID); err != nil {
			return "", err
		}
		link, err := d.link(ctx, c, t)
		if !errors.Is(err, errNotChosen) {
			return link, err
		}
		t = nil // somebody downloaded only other files of it
	}
	if t == nil || t.Status == "magnet_conversion" {
		if t, err = d.add(ctx, c, t); err != nil {
			return "", err
		}
	}
	if t, err = d.start(ctx, c, t.ID); err != nil {
		return "", err
	}
	switch t.Status {
	case "downloaded":
		return d.link(ctx, c, t)
	case "queued": // the ready-made video about waiting speaks of TorBox
		return "pridany", nil
	}
	return infoVideo(t.common(), c.Account.OK()), nil
}

func (d *RealDebrid) Prepare(ctx context.Context, c Click) (bool, error) {
	t, err := d.byHash(ctx, c.Key, c.Hash)
	if err != nil || t != nil && t.Status != "magnet_conversion" {
		return false, err
	}
	if t, err = d.add(ctx, c, t); err == nil {
		_, err = d.start(ctx, c, t.ID)
	}
	return err == nil, err
}

func (d *RealDebrid) info(ctx context.Context, key, id string) (*rdTorrent, error) {
	var t rdTorrent
	return &t, d.call(ctx, key, "GET", "torrents/info/"+fetch.PathEscape(id), nil, "", &t)
}

// add gives the .torrent file, or only the ID when there is no file. An old try that knows only the ID
// and got nothing from it is replaced.
func (d *RealDebrid) add(ctx context.Context, c Click, stuck *rdTorrent) (*rdTorrent, error) {
	var made rdTorrent
	file := torrentFile(ctx, d.skt, c)
	if file == nil && stuck != nil {
		return stuck, nil
	}
	var err error
	if file != nil {
		err = d.call(ctx, c.Key, "PUT", "torrents/addTorrent", file, "application/x-bittorrent", &made)
	} else {
		err = d.form(ctx, c.Key, "torrents/addMagnet", &made, "magnet", "magnet:?xt=urn:btih:"+c.Hash)
	}
	if err == nil && made.ID == "" {
		err = errors.New("Real-Debrid did not take the torrent")
	}
	if err != nil {
		return nil, err
	}
	if stuck != nil {
		d.call(ctx, c.Key, "DELETE", "torrents/delete/"+fetch.PathEscape(stuck.ID), nil, "", nil)
	}
	log.Printf("Real-Debrid: added %s (file: %t)", c.Hash[:8], file != nil)
	return &made, nil
}

// start selects the videos, without that Real-Debrid does nothing. Then it waits a moment: what
// Real-Debrid already has is ready at once.
func (d *RealDebrid) start(ctx context.Context, c Click, id string) (*rdTorrent, error) {
	chosen, since := false, 0
	for i := 0; ; i++ {
		t, err := d.info(ctx, c.Key, id)
		if err != nil {
			return nil, err
		}
		switch {
		case t.broken():
			return nil, errors.New("Real-Debrid: " + t.Status)
		case t.Status == "downloaded" || i >= 10:
			return t, nil
		case t.Status == "waiting_files_selection" && !chosen:
			ids := []string{}
			for _, f := range t.Files {
				if torrent.VideoRe.MatchString(f.Path) {
					ids = append(ids, text.Itoa(f.ID))
				}
			}
			if len(ids) == 0 {
				return nil, ErrNoFile
			}
			if err := d.form(ctx, c.Key, "torrents/selectFiles/"+fetch.PathEscape(id), nil, "files", strings.Join(ids, ",")); err != nil {
				return nil, err
			}
			chosen = true
		case t.Status != "magnet_conversion" && t.Status != "waiting_files_selection" && t.Progress < 100:
			if since++; !chosen || since >= 2 {
				return t, nil
			}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(d.Poll):
		}
	}
}

var errNotChosen = errors.New("this file was not selected")

func (d *RealDebrid) link(ctx context.Context, c Click, t *rdTorrent) (string, error) {
	files, chosen, at := []torrent.File{}, 0, map[int]int{}
	for _, f := range t.Files {
		files = append(files, torrent.File{Path: strings.TrimPrefix(f.Path, "/"), Size: f.Bytes, ID: f.ID})
		if f.Selected == 1 {
			at[f.ID] = chosen
			chosen++
		}
	}
	f := c.Pick(files, t.Filename)
	if f == nil {
		return "", ErrNoFile
	}
	n, ok := at[f.ID]
	if !ok {
		return "", errNotChosen
	}
	if len(t.Links) != chosen { // packed into an archive: which link holds the file is not known
		return "", errors.New("Real-Debrid packed the files, they cannot be played")
	}
	var out struct{ Download string }
	err := d.form(ctx, c.Key, "unrestrict/link", &out, "link", t.Links[n])
	if err == nil && !strings.HasPrefix(out.Download, "http") {
		err = errors.New("Real-Debrid gave no link")
	}
	return out.Download, err
}

// Real-Debrid mostly refuses torrents with these words in the name. The list comes from the older addon.
var OftenRefused = regexp.MustCompile(`(?i)bd-?rip|bd remux|web[-.]?dl|(?:web|hd|dvd)[-.]?rip|rarbg|\byts\b|eztv|\btgx\b|\bamzn\b`)
