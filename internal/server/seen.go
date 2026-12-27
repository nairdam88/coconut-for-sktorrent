package server

import (
	"encoding/json"
	"os"
	"sort"
	"sync"
	"time"

	"coconut/internal/disk"
	"coconut/internal/torrent"
)

// Counts what the found torrents were like, to suggest useful blocked words. It keeps only the numbers,
// never names of torrents or what anybody searched for.

var wordNames = map[string]string{
	"en": "EN", "dv": "Dolby Vision", "hdr10p": "HDR10+", "hdr10": "HDR10", "hlg": "HLG", "sdr": "SDR", "3d": "3D",
	"av1": "AV1", "hevc": "HEVC", "avc": "x264", "remux": "Remux", "bluray": "BluRay", "bdrip": "BDRip", "webdl": "WEB-DL", "webrip": "WEBRip", "hdtv": "HDTV", "hdrip": "HDRip",
	"dvd": "DVDRip", "tvrip": "TVRip", "vodrip": "VODRip", "ppv": "PPV", "screener": "Screener", "cam": "CAM",
	"atmos": "Atmos", "truehd": "TrueHD", "dtsx": "DTS:X", "dtshd": "DTS-HD", "dts": "DTS", "ddp": "DD+", "dd": "AC3", "flac": "FLAC", "aac": "AAC", "ch71": "7.1", "ch51": "5.1", "ch20": "2.0",
	"theatrical": "Theatrical", "extended": "Extended", "directors": "Director's cut", "uncut": "Uncut", "remastered": "Remastered", "imax": "IMAX", "openmatte": "Open Matte", "bw": "Black and white",
	"special": "Special edition", "collectors": "Collector's edition", "limited": "Limited edition", "ultimate": "Ultimate edition", "definitive": "Definitive edition", "anniversary": "Anniversary",
}

type seen struct {
	mu     sync.Mutex
	file   string
	counts map[string]int
	known  map[string]bool // every torrent counts once
	saved  time.Time
	fresh  bool
}

func newSeen(file string) *seen {
	s := &seen{file: file, counts: map[string]int{}, known: map[string]bool{}, saved: time.Now()}
	if b, err := os.ReadFile(file); err == nil {
		var old map[string]int
		json.Unmarshal(b, &old) // a broken file only means counting again
		for k, n := range old {
			if wordNames[k] != "" && n > 0 {
				s.counts[k] = n
			}
		}
	}
	return s
}

func (s *seen) add(list []torrent.Result) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.known) > 5000 {
		clear(s.known)
	}
	for _, r := range list {
		if s.known[r.Hash] {
			continue
		}
		s.known[r.Hash], s.fresh = true, true
		for k := range torrent.Properties(r.Name, r.Category) {
			if wordNames[k] != "" {
				s.counts[k]++
			}
		}
	}
	if s.fresh && time.Since(s.saved) > 24*time.Hour {
		s.write()
	}
}

func (s *seen) write() {
	s.saved, s.fresh = time.Now(), false
	if s.file != "" {
		b, _ := json.Marshal(s.counts)
		disk.WriteFile(s.file, b)
	}
}

// close saves what is new when the server stops.
func (s *seen) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fresh {
		s.write()
	}
}

// common returns the words worth suggesting, the most frequent first.
func (s *seen) common() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys := []string{}
	for k, n := range s.counts {
		if n >= 3 {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if a, b := s.counts[keys[i]], s.counts[keys[j]]; a != b {
			return a > b
		}
		return keys[i] < keys[j]
	})
	out := []string{}
	for _, k := range keys[:min(len(keys), 8)] {
		out = append(out, wordNames[k])
	}
	return out
}
