package journal

import (
	"fmt"
	"path/filepath"
	"testing"

	"coconut/internal/testkit"
)

func TestJournalKeeps(t *testing.T) {
	file := filepath.Join(t.TempDir(), "debug.json")
	j := New(file)
	for i := range 130 {
		j.Add(Entry{Title: fmt.Sprint(i)})
	}
	testkit.Want(t, []any{len(j.list), j.list[0].Title}, "[100 129]")
	testkit.Want(t, []any{j.SetKeep(20), len(j.list), j.list[0].Title}, "[true 20 129]")
	testkit.Want(t, []any{j.SetKeep(7), j.SetKeep(-1)}, "[false false]")
	testkit.Want(t, New(file).keep, 20)
	j.SetKeep(0)
	j.Add(Entry{})
	testkit.Want(t, len(j.list), 0)
}
