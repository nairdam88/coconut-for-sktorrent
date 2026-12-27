package selfupdate

import "os"

// Restart starts the new program in the same window. The caller ends right after.
func Restart(exe string) error {
	p, err := os.StartProcess(exe, append([]string{exe}, os.Args[1:]...), &os.ProcAttr{Files: []*os.File{os.Stdin, os.Stdout, os.Stderr}})
	if err != nil {
		return err
	}
	return p.Release()
}
