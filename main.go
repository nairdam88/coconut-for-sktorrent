// Coconut for SKTorrent, a Stremio addon.
//
// Copyright (C) 2026 the Coconut authors
// Based on TorrentSK, Copyright (C) 2025 Matej Suchon
//
// This program is free software: you can redistribute it and/or modify it under the terms of the
// GNU Affero General Public License as published by the Free Software Foundation, version 3.
// It comes with ABSOLUTELY NO WARRANTY. See the file LICENSE.
package main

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
)

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// transport is replaced only in the test build that compares Coconut with the older addon.
var transport http.RoundTripper = func() http.RoundTripper {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConnsPerHost = 8
	return t
}()

func main() {
	log.SetFlags(log.Ltime)
	dir := os.Getenv("DATA_DIR")
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			log.Fatal(err)
		}
		dir = filepath.Join(base, "coconut")
	}
	st, err := openStore(dir)
	if err != nil {
		log.Fatalf("settings in %s: %v", dir, err)
	}
	publicURL = strings.TrimRight(os.Getenv("PUBLIC_URL"), "/")
	if u, err := url.Parse(publicURL); publicURL != "" && (err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http") {
		log.Fatal("PUBLIC_URL must look like https://example.org")
	}
	homeDomain = env("LOCAL_IP_DOMAIN", homeDomain)
	if v := os.Getenv("SEARCH_LIMIT"); v != "" {
		if searchLimit, err = strconv.Atoi(v); err != nil || searchLimit < 0 {
			log.Fatal("SEARCH_LIMIT must be a number, 0 for no limit")
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	a := newApp(st, transport)
	a.id = rand.Text()
	a.titles.wiki = newWiki(a.titles.web, filepath.Join(dir, "names.json"))
	a.live = newLive()
	a.journal = newJournal(filepath.Join(dir, "debug.json"))
	a.seen = newSeen(filepath.Join(dir, "words.json"))
	a.shelf.read(filepath.Join(dir, "lists.json"))
	defer a.seen.close()
	handler := a.handler()
	go a.torbox.run(ctx)
	port := env("PORT", "7100")
	a.port = port
	if port := env("HTTPS_PORT", "7543"); port != "0" && publicURL == "" {
		a.tls = &homeTLS{web: newWeb(transport), file: filepath.Join(dir, "certificate.json"), port: port}
		go a.tls.serve(ctx, handler)
	}
	server := &http.Server{Addr: ":" + port, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	go func() { <-ctx.Done(); server.Close() }()
	log.Printf("Coconut %s: http://localhost:%s/configure, settings are saved in %s", version, port, dir)
	if err := server.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
