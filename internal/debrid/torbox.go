package debrid

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"mime/multipart"
	"sort"
	"strings"
	"sync"
	"time"

	"coconut/internal/fetch"
	"coconut/internal/sktorrent"
	"coconut/internal/text"
	"coconut/internal/torrent"
)

const torboxURL = "https://api.torbox.app/v1/api/"

type TorBox struct {
	web   *fetch.Client
	skt   *sktorrent.Client
	mu    sync.Mutex
	wait  map[string]time.Time // queued torrents to start: key|hash, since when
	coded map[string]bool      // key|hash of torrents already sent with the user's code
	Poll  time.Duration
}

func NewTorBox(w *fetch.Client, s *sktorrent.Client) *TorBox {
	return &TorBox{web: w, skt: s, wait: map[string]time.Time{}, coded: map[string]bool{}, Poll: 1500 * time.Millisecond}
}

func (b *TorBox) Name() string { return "TorBox" }

type Torrent struct {
	ID    int64
	Hash  string
	Name  string
	Files []struct {
		ID   int
		Name string
		Size int64
	}
	Cached           bool
	Active           bool
	DownloadFinished bool    `json:"download_finished"`
	DownloadPresent  bool    `json:"download_present"`
	DownloadSpeed    float64 `json:"download_speed"`
	Progress         float64
	Size             float64
	ETA              float64
	Seeds            float64
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
	FinishedAt       string `json:"download_finished_at"`
}

// "download_finished" stays true after TorBox throws the files away, so it is not enough on its own.
func (t *Torrent) Ready() bool {
	return len(t.Files) > 0 && (t.Cached || t.DownloadFinished && t.DownloadPresent)
}

// stuck: TorBox knows only the ID and has got nothing from it.
func (t *Torrent) stuck() bool {
	return !t.DownloadFinished && !t.Cached && t.Progress <= 0 && t.Size <= 0
}

// noSource: some minutes in TorBox, and still nobody to download from.
func (t *Torrent) noSource() bool {
	made, err := time.Parse(time.RFC3339, t.CreatedAt)
	return err == nil && time.Since(made) > sourceTime && !t.DownloadFinished && !t.Cached && t.Progress <= 0 && t.Seeds <= 0
}

const sourceTime = 3 * time.Minute

// again: the torrent found nobody and the user has now allowed their code. It is sent with the code only once.
func (b *TorBox) again(c Click, t *Torrent) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return c.Private && c.Account.OK() && t.noSource() && !b.coded[c.Key+"|"+c.Hash]
}

type tbAnswer struct {
	Success bool
	Error   string
	Detail  string
	Data    json.RawMessage
}

func (b *TorBox) call(ctx context.Context, key, method, path string, body []byte, contentType string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	h := fetch.Bearer(key)
	if contentType != "" {
		h["Content-Type"] = contentType
	}
	raw, _, err := b.web.Send(ctx, method, torboxURL+path, h, bytes.NewReader(body))
	var a tbAnswer
	if json.Unmarshal(raw, &a) == nil && !a.Success && (a.Error != "" || a.Detail != "") {
		if why := tbLimits[a.Error]; why != "" {
			b.web.Tell(fetch.Limit{Who: "TorBox", Why: why})
		} else {
			b.tooMany(err)
		}
		return tbError{a.Error, a.Detail, err}
	}
	if err != nil {
		b.tooMany(err)
		return err
	}
	if out != nil && len(a.Data) > 0 {
		return json.Unmarshal(a.Data, out)
	}
	return nil
}

// tbLimits are the limits of the plan. The debug page has an advice for each.
var tbLimits = map[string]string{"MONTHLY_LIMIT": "tbmonth", "COOLDOWN_LIMIT": "tbcool", "ACTIVE_LIMIT": "tbactive", "DOWNLOAD_TOO_LARGE": "tbsize"}

func (b *TorBox) tooMany(err error) {
	var limited fetch.RateError
	if errors.As(err, &limited) {
		b.web.Tell(fetch.Limit{Who: "TorBox", Why: "tbrate", Wait: fetch.RetryAfter(limited.After)})
	}
}

type tbError struct {
	code, detail string
	err          error
}

func (e tbError) Error() string { return "TorBox: " + strings.TrimSpace(e.code+" "+e.detail) }

func (e tbError) Unwrap() error { return e.err }

func (b *TorBox) post(ctx context.Context, key, path string, data map[string]any) error {
	body, _ := json.Marshal(data)
	return b.call(ctx, key, "POST", path, body, "application/json", nil)
}

func (b *TorBox) list(ctx context.Context, key string, fresh bool) ([]Torrent, error) {
	var out []Torrent
	path := "torrents/mylist"
	if fresh {
		path += "?bypass_cache=true"
	}
	return out, b.call(ctx, key, "GET", path, nil, "", &out)
}

func (b *TorBox) byHash(ctx context.Context, key, hash string) (*Torrent, error) {
	list, err := b.list(ctx, key, true)
	for i := range list {
		if strings.EqualFold(list[i].Hash, hash) {
			return &list[i], nil
		}
	}
	return nil, err
}

// Cached looks into TorBox's shared store and at what the user already has.
func (b *TorBox) Cached(ctx context.Context, key string, hashes []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(hashes) == 0 {
		return out, nil
	}
	var wg sync.WaitGroup
	var mine []Torrent
	var shared []struct{ Hash string }
	var err error
	wg.Go(func() { mine, _ = b.list(ctx, key, false) })
	wg.Go(func() {
		err = b.call(ctx, key, "GET", "torrents/checkcached?format=list&hash="+strings.Join(hashes, ","), nil, "", &shared)
	})
	wg.Wait()
	for _, x := range shared {
		out[strings.ToLower(x.Hash)] = true
	}
	for i := range mine {
		if mine[i].Ready() {
			out[strings.ToLower(mine[i].Hash)] = true
		}
	}
	return out, err
}

func (b *TorBox) CheckKey(ctx context.Context, key string) error {
	err := b.call(ctx, key, "GET", "user/me", nil, "", nil)
	var h fetch.StatusError
	var t tbError
	if errors.As(err, &h) && (h.Code == 401 || h.Code == 403) || errors.As(err, &t) && strings.Contains(t.code, "TOKEN") {
		return fetch.ErrKey
	}
	return nil
}

func (b *TorBox) State(ctx context.Context, key, hash string) (*Torrent, bool, error) {
	t, err := b.byHash(ctx, key, hash)
	if t != nil || err != nil {
		return t, false, err
	}
	b.mu.Lock()
	_, queued := b.wait[key+"|"+hash]
	b.mu.Unlock()
	return nil, queued, nil
}

func (b *TorBox) link(ctx context.Context, c Click, t *Torrent) (string, error) {
	files := make([]torrent.File, len(t.Files))
	for i, f := range t.Files {
		files[i] = torrent.File{Path: f.Name, Size: f.Size, ID: f.ID}
	}
	f := c.Pick(files, t.Name)
	if f == nil {
		return "", ErrNoFile
	}
	var link string
	// TorBox wants the key in the address here; errors never repeat the address.
	err := b.call(ctx, c.Key, "GET", fetch.Query("torrents/requestdl", "token", c.Key, "torrent_id", fmt.Sprint(t.ID), "file_id", text.Itoa(f.ID), "zip_link", "false"), nil, "", &link)
	if err == nil && !strings.HasPrefix(link, "http") {
		err = errors.New("TorBox gave no link")
	}
	return link, err
}

func (b *TorBox) Play(ctx context.Context, c Click) (string, error) {
	t, err := b.byHash(ctx, c.Key, c.Hash)
	if err != nil {
		return "", err
	}
	if t != nil && t.Ready() {
		return b.link(ctx, c, t)
	}
	if t != nil && !t.DownloadFinished && !t.stuck() && !b.again(c, t) {
		return infoVideo(t, c.Account.OK()), nil
	}
	if t == nil {
		switch queued, started := b.startQueued(ctx, c.Key, c.Hash); {
		case started:
			return "nove", nil
		case queued:
			b.freeSlot(ctx, c.Key)
			if _, started = b.startQueued(ctx, c.Key, c.Hash); started {
				return "nove", nil
			}
			b.watch(c.Key, c.Hash)
			return "rad", nil
		}
	}
	state, err := b.add(ctx, c, t)
	if err != nil {
		return "", err
	}
	switch state {
	case "queued":
		return "rad", nil
	case "sent": // the live video finds out by itself how it goes
		return infoVideo(&Torrent{}, c.Account.OK()), nil
	}
	for range 5 {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(b.Poll):
		}
		if now, _ := b.byHash(ctx, c.Key, c.Hash); now != nil {
			if t = now; t.Ready() {
				return b.link(ctx, c, t)
			}
		}
	}
	return infoVideo(t, c.Account.OK()), nil
}

func (b *TorBox) Prepare(ctx context.Context, c Click) (bool, error) {
	old, err := b.byHash(ctx, c.Key, c.Hash)
	if err != nil || old != nil && !old.stuck() {
		return false, err
	}
	_, err = b.add(ctx, c, old)
	return err == nil, err
}

// add gives the torrent to TorBox. For one that TorBox already has the ID is enough. Otherwise it gets
// the real .torrent file, because from the ID alone it mostly finds nobody who shares it.
func (b *TorBox) add(ctx context.Context, c Click, old *Torrent) (state string, err error) {
	var file []byte
	state = "cached"
	if have, _ := b.Cached(ctx, c.Key, []string{c.Hash}); !have[c.Hash] {
		state = "sent"
		file = torrentFile(ctx, b.skt, c)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	form.WriteField("seed", "2")
	form.WriteField("allow_zip", "false")
	if file != nil {
		if old != nil && (old.stuck() || b.again(c, old)) { // TorBox would return the old try and ignore the file
			b.post(ctx, c.Key, "torrents/controltorrent", map[string]any{"torrent_id": old.ID, "operation": "delete"})
		}
		w, _ := form.CreateFormFile("file", c.Hash+".torrent")
		w.Write(file)
		if c.Private {
			b.mu.Lock()
			if len(b.coded) > 1000 {
				clear(b.coded)
			}
			b.coded[c.Key+"|"+c.Hash] = true
			b.mu.Unlock()
		}
	} else {
		form.WriteField("magnet", "magnet:?xt=urn:btih:"+c.Hash)
	}
	form.Close()
	var made struct {
		TorrentID int64 `json:"torrent_id"`
		QueuedID  int64 `json:"queued_id"`
	}
	err = b.call(ctx, c.Key, "POST", "torrents/createtorrent", body.Bytes(), form.FormDataContentType(), &made)
	var te tbError
	if errors.As(err, &te) && te.code == "DUPLICATE_ITEM" {
		err = nil
	}
	if err != nil {
		return "", err
	}
	log.Printf("TorBox: added %s (%s, file: %t)", c.Hash[:8], state, file != nil)
	if made.QueuedID != 0 && made.TorrentID == 0 {
		b.freeSlot(ctx, c.Key)
		if _, started := b.startQueued(ctx, c.Key, c.Hash); started {
			return state, nil
		}
		b.watch(c.Key, c.Hash)
		return "queued", nil
	}
	return state, nil
}

func (b *TorBox) startQueued(ctx context.Context, key, hash string) (queued, started bool) {
	var list []struct {
		ID   int64
		Hash string
	}
	if b.call(ctx, key, "GET", "queued/getqueued?type=torrent&bypass_cache=true", nil, "", &list) != nil {
		return false, false
	}
	for _, q := range list {
		if strings.EqualFold(q.Hash, hash) {
			return true, b.post(ctx, key, "queued/controlqueued", map[string]any{"queued_id": q.ID, "operation": "start"}) == nil
		}
	}
	return false, false
}

// freeSlot stops sharing the oldest finished torrent; it stays in the account and still plays.
func (b *TorBox) freeSlot(ctx context.Context, key string) {
	list, err := b.list(ctx, key, true)
	if err != nil {
		return
	}
	done := text.Filter(list, func(t Torrent) bool { return t.Active && t.DownloadFinished })
	if len(done) == 0 {
		return
	}
	sort.Slice(done, func(i, j int) bool { return done[i].FinishedAt < done[j].FinishedAt })
	b.post(ctx, key, "torrents/controltorrent", map[string]any{"torrent_id": done[0].ID, "operation": "stop_seeding"})
}

// watch remembers a queued torrent. TorBox leaves it waiting even when a slot is free, so run starts it.
func (b *TorBox) watch(key, hash string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.wait[key+"|"+hash]; !ok {
		b.wait[key+"|"+hash] = time.Now()
	}
}

func (b *TorBox) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
			b.Round(ctx)
		}
	}
}

func (b *TorBox) Round(ctx context.Context) {
	b.mu.Lock()
	waiting := map[string]time.Time{}
	for k, v := range b.wait {
		waiting[k] = v
	}
	b.mu.Unlock()
	for id, since := range waiting {
		key, hash, _ := strings.Cut(id, "|")
		queued, started := b.startQueued(ctx, key, hash)
		if queued && !started && time.Since(since) < 24*time.Hour {
			b.freeSlot(ctx, key) // the next round tries again
			continue
		}
		if started {
			log.Printf("TorBox: started %s from the queue", hash[:8])
		} else if !queued && time.Since(since) < 5*time.Minute {
			continue // perhaps TorBox only did not answer
		}
		b.mu.Lock()
		delete(b.wait, id)
		b.mu.Unlock()
	}
}

// ---- Info videos: a player can only show a video, so there is a short one for every state ----

var videoMinutes = []int{1, 2, 3, 5, 10, 15, 20, 30, 45, 60, 90, 120, 180}

const unknownETA = 8640000 // TorBox writes 100 days when it does not know

// Remaining is the number of seconds left, 0 when nobody knows.
func Remaining(t *Torrent) float64 {
	if t.ETA > 0 && t.ETA < unknownETA {
		return t.ETA
	}
	if t.Size > 0 && t.DownloadSpeed > 0 && t.Progress < 1 {
		return t.Size * (1 - t.Progress) / t.DownloadSpeed
	}
	return 0
}

func infoVideo(t *Torrent, loggedIn bool) string {
	if t == nil {
		return "pridany"
	}
	if s := Remaining(t); s > 0 {
		for _, m := range videoMinutes {
			if s <= float64(m*60) {
				return text.Itoa(m)
			}
		}
		return "dlho"
	}
	if t.Progress > 0 || t.Seeds > 0 {
		return "pridany"
	}
	if !loggedIn {
		return "subor"
	}
	if made, err := time.Parse(time.RFC3339, t.CreatedAt); err == nil && time.Since(made) > sourceTime {
		return "hlada"
	}
	return "nove"
}
