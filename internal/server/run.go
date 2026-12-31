package server

import (
	"context"
	"crypto/rand"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"coconut/internal/build"
	"coconut/internal/fetch"
	"coconut/internal/journal"
	"coconut/internal/live"
	"coconut/internal/selfupdate"
	"coconut/internal/settings"
	"coconut/internal/sktorrent"
	"coconut/internal/titles"
)

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// Run starts the server and ends with the program. After an update the new program takes over.
func Run() {
	exe := selfupdate.Program()
	if serve(exe) {
		log.Printf("starting the new version")
		if err := selfupdate.Restart(exe); err != nil {
			log.Fatalf("the new version did not start: %v, start %s again", err, exe)
		}
	}
}

// serve returns true when the program was replaced and has to start again.
func serve(exe string) bool {
	log.SetFlags(log.Ltime)
	dir := os.Getenv("DATA_DIR")
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			log.Fatal(err)
		}
		dir = filepath.Join(base, "coconut")
	}
	st, err := settings.Open(dir)
	if err != nil {
		log.Fatalf("settings in %s: %v", dir, err)
	}
	publicURL = strings.TrimRight(os.Getenv("PUBLIC_URL"), "/")
	if u, err := url.Parse(publicURL); publicURL != "" && (err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http") {
		log.Fatal("PUBLIC_URL must look like https://example.org")
	}
	homeDomain = env("LOCAL_IP_DOMAIN", homeDomain)
	if v := os.Getenv("SEARCH_LIMIT"); v != "" {
		if sktorrent.SearchLimit, err = strconv.Atoi(v); err != nil || sktorrent.SearchLimit < 0 {
			log.Fatal("SEARCH_LIMIT must be a number, 0 for no limit")
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 8
	a := newApp(st, transport)
	a.id = rand.Text()
	var again atomic.Bool
	a.program, a.restart = exe, func() { again.Store(true); stop() }
	a.titles.Wiki = titles.NewWiki(a.titles.Web, filepath.Join(dir, "names.json"))
	a.beta = betaSwitch{filepath.Join(dir, "beta")}
	a.live = live.New()
	a.journal = journal.New(filepath.Join(dir, "debug.json"))
	a.seen = newSeen(filepath.Join(dir, "words.json"))
	a.shelf.Read(filepath.Join(dir, "lists.json"))
	a.lists.Read(filepath.Join(dir, "tmdblist.json"))
	defer a.seen.close()
	handler := a.handler()
	go a.torbox.Run(ctx)
	port := env("PORT", "7100")
	a.port = port
	if port := env("HTTPS_PORT", "7543"); port != "0" && publicURL == "" {
		a.tls = &homeTLS{web: fetch.New(transport), file: filepath.Join(dir, "certificate.json"), port: port}
		go a.tls.serve(ctx, handler)
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	var closing sync.WaitGroup // the new program needs the ports
	closing.Go(func() { <-ctx.Done(); server.Close() })
	l, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Coconut %s listens on 0.0.0.0:%s (all interfaces), settings are saved in %s", build.Version, port, dir)
	log.Printf("settings on this computer: http://localhost:%s/configure", port)
	if err := server.Serve(l); err != http.ErrServerClosed {
		log.Fatal(err)
	}
	closing.Wait()
	if a.tls != nil {
		a.tls.closing.Wait()
	}
	return again.Load()
}
