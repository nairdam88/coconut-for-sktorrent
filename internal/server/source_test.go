package server

import (
	"os"

	"coconut/internal/build"
)

// The tests read the pages and pictures from the folder, the program carries them inside.
func init() { build.Source = os.DirFS("../..") }
