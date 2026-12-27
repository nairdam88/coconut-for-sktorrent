// Package disk writes files safely.
package disk

import (
	"os"
	"path/filepath"
)

// WriteFile replaces a file in one step, so a crash never leaves half of it. Only this user may read it.
func WriteFile(name string, b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(name), filepath.Base(name)+"-*") // made with 0600
	if err != nil {
		return err
	}
	_, err = tmp.Write(b)
	if err2 := tmp.Close(); err == nil {
		err = err2
	}
	if err == nil {
		err = os.Rename(tmp.Name(), name)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}
