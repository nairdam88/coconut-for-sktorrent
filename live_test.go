package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"math"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLiveText(t *testing.T) {
	ago := func(d time.Duration) string { return time.Now().Add(-d).UTC().Format(time.RFC3339) }
	text := func(x *tbTorrent, queued, in bool, page string) string {
		lines, done := liveText(x, queued, in, page, "TorBox")
		want(t, len(lines), 3)
		for i, line := range lines { // longer lines run into the picture
			if most := []int{20, 41, 41}[i]; len([]rune(line)) > most {
				t.Errorf("too long for the video: %q", line)
			}
		}
		if done {
			lines = append(lines, "end")
		}
		return strings.Join(lines, "/")
	}
	want(t, text(nil, true, true, "en"), "Waiting in line/Your TorBox plan is busy with others./This one starts by itself.")
	want(t, text(&tbTorrent{CreatedAt: ago(0)}, false, true, "sk"), "Hľadá sa zdroj/Hľadajú sa ľudia, ktorí torrent zdieľajú./Môže to trvať 2 minúty.")
	want(t, strings.HasPrefix(text(&tbTorrent{CreatedAt: ago(9 * time.Minute)}, false, true, "sk"), "Nesťahuje sa/Nenašiel"), true)
	want(t, strings.HasPrefix(text(&tbTorrent{CreatedAt: ago(0)}, false, false, "sk"), "Nesťahuje sa/TorBox"), true)
	want(t, text(&tbTorrent{Progress: .125, ETA: 600, DownloadSpeed: 4.2e6}, false, true, "sk"), "12,5 %/Sťahuje sa, ešte asi 10 min/4,2 MB/s")
	want(t, text(&tbTorrent{Progress: .125, ETA: 9000, DownloadSpeed: 4.2e6}, false, true, "en"), "12.5 %/Downloading, about 2.5 h left/4.2 MB/s")
	want(t, text(&tbTorrent{Progress: .1, ETA: 600, Size: 1e10, DownloadSpeed: 1e6, UpdatedAt: ago(100 * time.Second)}, false, true, "en"), "11.0 %/Downloading, about 8 min left/1.0 MB/s")
	for _, page := range []string{"sk", "en"} {
		for _, x := range []*tbTorrent{nil, {CreatedAt: ago(0)}, {CreatedAt: ago(time.Hour)}, {Progress: .5}, {Progress: .5, ETA: 99999, DownloadSpeed: 99e6}, {Progress: 1}} {
			for _, flag := range []bool{true, false} {
				text(x, flag, flag, page)
			}
		}
	}
	want(t, strings.HasSuffix(text(&tbTorrent{Progress: 1, DownloadFinished: true}, false, true, "en"), "/end"), true)
}

func TestLiveVideo(t *testing.T) {
	x := start(t, &world{})
	if x.app.live = newLive(); x.app.live.ffmpeg == "" {
		t.Skip("no ffmpeg")
	}
	x.app.live.refresh, x.app.live.linger = 200*time.Millisecond, 500*time.Millisecond
	asked := 0
	at := x.app.live.add(liveVideo{page: "sk", loggedIn: true, load: func(context.Context) (*tbTorrent, bool, error) {
		asked++
		return &tbTorrent{Progress: float64(asked) / 3, ETA: 60}, false, nil
	}})
	res, err := http.Get(x.url + at)
	want(t, err, nil)
	b, _ := io.ReadAll(res.Body)
	want(t, res.Header.Get("Content-Type"), "video/x-matroska")
	want(t, len(b) > 5000 && bytes.HasPrefix(b, []byte{0x1a, 0x45, 0xdf, 0xa3}), true) // real Matroska
	length := binary.BigEndian.AppendUint64([]byte{0x44, 0x89, 0x88}, math.Float64bits(115*1000))
	want(t, bytes.Contains(b[:min(len(b), 1000)], length), true) // says it is 1:55 long, before the first picture
	want(t, asked, 3)
	want(t, x.app.live.running.Load(), 0)
	want(t, x.open(x.url+"/live/unknown/video.mkv"), "302 /web/video/pridany.mp4")
}

// Nuvio takes only a video under 2 minutes for a message, see liveLength.
func TestLiveVideoIsShort(t *testing.T) {
	want(t, liveLength < 2*time.Minute && lastWords+10*time.Second <= liveLength, true)
	for _, page := range []string{"sk", "en"} {
		for _, line := range again(page) {
			want(t, len([]rune(line)) <= 41, true)
		}
	}
}

func TestDogFrames(t *testing.T) {
	dir := t.TempDir()
	want(t, dogFrames(dir), nil)
	list, _ := filepath.Glob(filepath.Join(dir, "dog*.png"))
	count := map[string]int{}
	for i := range 100 {
		count[dogFrame(i)]++
	}
	want(t, []any{len(list), count}, "[100 map[live:92 live-1:2 live-2:2 live-3:2 live-blink:2]]")
}
