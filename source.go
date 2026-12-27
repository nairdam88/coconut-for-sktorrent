package main

import (
	"archive/zip"
	"embed"
	"io/fs"
	"net/http"
)

// The licence asks to offer the source to everyone who uses the server, so the program carries it along.
//
//go:embed *.go go.mod build.sh LICENSE README.md web
var source embed.FS

func sendSource(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="coconut-`+version+`-source.zip"`)
	z := zip.NewWriter(w)
	defer z.Close()
	fs.WalkDir(source, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := source.ReadFile(path)
		if err != nil {
			return err
		}
		f, err := z.Create("coconut/" + path)
		if err == nil {
			_, err = f.Write(b)
		}
		return err
	})
}
