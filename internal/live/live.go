// Package live draws the video that shows how a download goes.
package live

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"coconut/internal/build"
	"coconut/internal/debrid"
	"coconut/internal/text"
)

// A video that changes while it plays: per cent and time left. ffmpeg draws it and reads the text from files.
// Without ffmpeg or a font the short ready-made videos are used instead.

type Videos struct {
	ffmpeg, bold, regular string
	mu                    sync.Mutex
	list                  map[string]Video
	running               atomic.Int32
	refresh, linger       time.Duration
	lastWords             time.Duration
}

type Video struct {
	Load     func(context.Context) (t *debrid.Torrent, queued bool, err error)
	Page     string
	Service  string
	LoggedIn bool
	since    time.Time
}

const maxLive = 4

// How long the video is, also written in it. Without that, players think every new picture is the end and offer
// the next episode. Nuvio takes a video over 2 minutes for the episode itself: it offers the next one at the end
// and marks this one as watched. A shorter one is only a message for it.
const liveLength = 115 * time.Second

// lastWords is when the video starts to say how to see newer numbers.
const lastWords = liveLength - 15*time.Second

func New() *Videos {
	l := &Videos{list: map[string]Video{}, refresh: 5 * time.Second, linger: time.Minute, lastWords: lastWords}
	if os.Getenv("LIVE_VIDEO") == "0" {
		return l
	}
	for _, f := range [][2]string{
		{"/usr/share/fonts/truetype/liberation/LiberationSans-Bold.ttf", "/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf"},
		{"/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf", "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"},
		{"/System/Library/Fonts/Supplemental/Arial Bold.ttf", "/System/Library/Fonts/Supplemental/Arial.ttf"},
	} {
		if _, err := os.Stat(f[0]); err == nil {
			l.bold, l.regular = f[0], f[1]
			break
		}
	}
	if path, err := exec.LookPath("ffmpeg"); err == nil && l.bold != "" {
		out, _ := exec.Command(path, "-hide_banner", "-filters").Output()
		if strings.Contains(string(out), " drawtext ") {
			l.ffmpeg = path
		}
	}
	return l
}

// Add returns the address of a new video, or "" when it cannot be made. The address says nothing about the user.
func (l *Videos) Add(v Video) string {
	if l.ffmpeg == "" {
		return ""
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for id, x := range l.list {
		if time.Since(x.since) > 2*time.Hour || len(l.list) > 200 {
			delete(l.list, id)
		}
	}
	v.since = time.Now()
	id := rand.Text()
	l.list[id] = v
	return "/live/" + id + "/video.mkv"
}

func (l *Videos) Serve(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	v, ok := l.list[r.PathValue("id")]
	l.mu.Unlock()
	if !ok {
		http.Redirect(w, r, "/web/video/pridany.mp4", http.StatusFound)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "video/x-matroska")
	h.Set("Cache-Control", "no-store")
	h.Set("Access-Control-Allow-Origin", "*")
	if r.Method == http.MethodHead {
		return
	}
	defer l.running.Add(-1)
	if l.running.Add(1) > maxLive {
		http.Redirect(w, r, "/web/video/pridany.mp4", http.StatusFound)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Hour)
	defer cancel()
	if err := l.draw(ctx, w, v); err != nil && ctx.Err() == nil {
		log.Printf("live video: %v", err)
	}
}

func (l *Videos) draw(ctx context.Context, w http.ResponseWriter, v Video) error {
	dir, err := os.MkdirTemp("", "coconut-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := dogFrames(dir); err != nil {
		return err
	}
	var last *debrid.Torrent
	begin := time.Now()
	update := func() (done bool) {
		t, queued, err := v.Load(ctx)
		if err == nil && t != nil {
			last = t
		}
		lines, done := liveText(last, queued, v.LoggedIn, v.Page, v.Service)
		if !done && time.Since(begin) >= l.lastWords {
			lines = append(lines[:1], again(v.Page)...)
		}
		for i, line := range append(lines, clock(v.Page)) {
			if line == "" {
				line = " "
			}
			// ffmpeg reads the file for every picture, so it must change in one step
			name := filepath.Join(dir, fmt.Sprintf("line%d", i))
			os.WriteFile(name+".new", []byte(line), 0o600)
			os.Rename(name+".new", name)
		}
		return done
	}
	done := update()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go func() {
		for !done {
			select {
			case <-ctx.Done():
				return
			case <-time.After(l.refresh):
				done = update()
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(l.linger):
			stop() // the video ends, so the player leaves it
		}
	}()
	text := func(i int, font, color string, size, y int) string {
		return fmt.Sprintf("drawtext=fontfile='%s':textfile=line%d:reload=1:expansion=none:fontcolor=%s:fontsize=%d:x=910-text_w/2:y=%d", font, i, color, size, y)
	}
	cmd := exec.CommandContext(ctx, l.ffmpeg, "-v", "error", "-re", "-loop", "1", "-framerate", "10", "-i", "dog%02d.png",
		"-vf", strings.Join([]string{text(0, l.bold, "0x2b1f00", 60, 245), text(1, l.regular, "0x2b1f00", 34, 350), text(2, l.regular, "0x2b1f00", 34, 400), text(3, l.regular, "0x6b4d00", 26, 480)}, ","),
		"-c:v", "libx264", "-profile:v", "main", "-pix_fmt", "yuv420p", "-preset", "ultrafast", "-tune", "zerolatency", "-crf", "24", "-g", "10", "-threads", "1",
		"-metadata:s:v", "DURATION=00:"+time.Time{}.Add(liveLength).Format("04:05.000000000"), "-t", fmt.Sprint(int(liveLength.Seconds())), "-f", "matroska", "-cluster_time_limit", "500", "-flush_packets", "1", "pipe:1")
	cmd.Dir = dir
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	_, err = io.Copy(flusher{w, http.NewResponseController(w)}, out)
	stop()
	cmd.Wait()
	return err
}

type flusher struct {
	w http.ResponseWriter
	c *http.ResponseController
}

func (f flusher) Write(b []byte) (int, error) {
	n, err := f.w.Write(b)
	f.c.Flush()
	return n, err
}

// dogFrames makes the 100 pictures that repeat every 10 seconds: the dog drinks with its eyes closed, and the TV blinks with it.
func dogFrames(dir string) error {
	for _, name := range []string{"live", "live-1", "live-2", "live-3", "live-blink"} {
		b, err := fs.ReadFile(build.Source, "web/"+name+".png")
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, name+".png"), b, 0o600)
		}
		if err != nil {
			return err
		}
	}
	for i := range 100 {
		if err := os.Link(filepath.Join(dir, dogFrame(i)+".png"), filepath.Join(dir, fmt.Sprintf("dog%02d.png", i))); err != nil {
			return err
		}
	}
	return nil
}

func dogFrame(i int) string {
	switch {
	case i < 60 || i >= 68:
		return "live"
	case i%4 == 0:
		return "live-blink"
	}
	return "live-" + text.Itoa(i%4)
}

func again(page string) []string {
	if page == "en" {
		return []string{"To see newer numbers, press Back", "and open it again."}
	}
	return []string{"Pre nové čísla stlač Späť", "a otvor to znova."}
}

func clock(page string) string {
	now := time.Now().Format("15:04:05")
	if page == "en" {
		return "Checked " + now
	}
	return "Overené " + now
}

func about(seconds float64, page string) string {
	word, comma := "asi", ","
	if page == "en" {
		word, comma = "about", "."
	}
	switch {
	case seconds < 90:
		return word + " 1 min"
	case seconds < 5400:
		return fmt.Sprintf("%s %.0f min", word, math.Round(seconds/60))
	}
	return strings.Replace(fmt.Sprintf("%s %.1f h", word, seconds/3600), ".", comma, 1)
}

// liveText is a heading and two lines about the torrent.
func liveText(t *debrid.Torrent, queued, loggedIn bool, page, service string) (lines []string, done bool) {
	say := func(sk, en string) []string {
		if page == "en" {
			sk = en
		}
		return strings.Split(strings.ReplaceAll(sk, "{service}", service), "|")
	}
	switch {
	case t != nil && (t.Ready() || t.Progress >= 1 || t.DownloadFinished):
		return say("Hotovo|Stlač Späť a otvor to znova.|Teraz sa to prehrá.", "Done|Press Back and open it again.|Now it will play."), true
	case t == nil && queued:
		return say("Čaká v rade|{service} má plno, sťahuje iné torrenty.|Tento sa potom spustí sám.", "Waiting in line|Your {service} plan is busy with others.|This one starts by itself."), false
	case t == nil:
		return say("Torrent je pridaný|Zisťuje sa, ako je na tom.|", "Torrent added|Checking how it is doing.|"), false
	}
	// TorBox's numbers may be minutes old. The speed fills in what has happened since, for at most 5 minutes.
	progress, left := t.Progress, debrid.Remaining(t)
	if made, err := time.Parse(time.RFC3339, t.UpdatedAt); err == nil && left > 0 {
		age := min(max(time.Since(made).Seconds(), 0), 300)
		if t.Size > 0 {
			progress = max(progress, min(.99, progress+t.DownloadSpeed*age/t.Size))
		}
		left = max(1, left-age)
	}
	if left > 0 || progress > 0 || t.Seeds > 0 {
		percent, speed := fmt.Sprintf("%.1f %%", progress*100), fmt.Sprintf("%.1f MB/s", t.DownloadSpeed/1e6)
		if page != "en" {
			percent, speed = strings.Replace(percent, ".", ",", 1), strings.Replace(speed, ".", ",", 1)
		}
		if t.DownloadSpeed <= 0 {
			speed = ""
		}
		if left > 0 {
			return say(percent+"|Sťahuje sa, ešte "+about(left, page)+"|"+speed, percent+"|Downloading, "+about(left, page)+" left|"+speed), false
		}
		return say(percent+"|Sťahuje sa, čas zatiaľ nevieme|"+speed, percent+"|Downloading, time not known yet|"+speed), false
	}
	if !loggedIn {
		return say("Nesťahuje sa|{service} nevie nájsť, kto torrent zdieľa.|Prihlás sa v nastaveniach na SKTorrent.", "Not downloading|{service} cannot find who shares it.|Log in to SKTorrent in the settings."), false
	}
	if made, err := time.Parse(time.RFC3339, t.CreatedAt); err == nil && time.Since(made) > 3*time.Minute {
		return say("Nesťahuje sa|Nenašiel sa nikto, kto torrent zdieľa.|Ak to potrvá, vyber iný.", "Not downloading|Nobody who shares it was found.|If this takes long, pick another one."), false
	}
	return say("Hľadá sa zdroj|Hľadajú sa ľudia, ktorí torrent zdieľajú.|Môže to trvať 2 minúty.", "Looking for a source|Looking for people who share it.|This can take 2 minutes."), false
}
