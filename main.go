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
	"embed"
	"fmt"
	"os"

	"coconut/internal/build"
	"coconut/internal/server"
)

var version = "0.1.10" // a release sets it to its tag

// The program carries its pages along, and its source code, because the licence asks to offer it.
//
//go:embed main.go go.mod build.sh LICENSE README.md internal web
var carried embed.FS

func main() {
	if len(os.Args) == 2 && os.Args[1] == "version" { // an update tries the new program so, keep it
		fmt.Println(version)
		return
	}
	build.Version, build.Source = version, carried
	server.Run()
}
