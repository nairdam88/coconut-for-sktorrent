package server

import (
	"context"
	"crypto/rand"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"coconut/internal/build"
	"coconut/internal/fetch"
	"coconut/internal/journal"
	"coconut/internal/live"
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

// Run starts the server and ends with the program.
func Run() {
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
	a.titles.Wiki = titles.NewWiki(a.titles.Web, filepath.Join(dir, "names.json"))
	a.live = live.New()
	a.journal = journal.New(filepath.Join(dir, "debug.json"))
	a.seen = newSeen(filepath.Join(dir, "words.json"))
	a.shelf.Read(filepath.Join(dir, "lists.json"))
	defer a.seen.close()
	handler := a.handler()
	go a.torbox.Run(ctx)
	port := env("PORT", "7100")
	a.port = port
	if port := env("HTTPS_PORT", "7543"); port != "0" && publicURL == "" {
		a.tls = &homeTLS{web: fetch.New(transport), file: filepath.Join(dir, "certificate.json"), port: port}
		go a.tls.serve(ctx, handler)
	}
	server := &http.Server{Addr: ":" + port, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	go func() { <-ctx.Done(); server.Close() }()
	log.Printf("Coconut %s: http://localhost:%s/configure, settings are saved in %s", build.Version, port, dir)
	if err := server.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
