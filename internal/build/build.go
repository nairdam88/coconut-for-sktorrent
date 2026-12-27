// Package build holds the version and the source code that the program carries along.
package build

import (
	"archive/zip"
	"io/fs"
	"net/http"
)

var Version = "0.0.0" // main sets it

// Source are the files the program carries along: the pages, and all of its source code.
var Source fs.FS

// The licence asks to offer the source to everyone who uses the server.
func SendSource(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="coconut-`+Version+`-source.zip"`)
	z := zip.NewWriter(w)
	defer z.Close()
	fs.WalkDir(Source, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(Source, path)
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
