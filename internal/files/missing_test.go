package files

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestMissing(t *testing.T) {
	dir := t.TempDir()
	there := filepath.Join(dir, "there")
	if err := os.Mkdir(there, 0o755); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(dir, "gone")
	goneChild := filepath.Join(gone, "child")
	root := filepath.VolumeName(dir) + `\`

	got := Missing([]string{there, gone, goneChild, root, "relative", ""})
	slices.Sort(got)
	want := []string{gone, goneChild}
	if !slices.Equal(got, want) {
		t.Fatalf("Missing = %q, want %q", got, want)
	}
}

func TestMissingKeepsUnreachableDrives(t *testing.T) {
	// A drive letter that is very likely not there: its folders are kept.
	for _, letter := range "QWXYZ" {
		root := string(letter) + `:\`
		if _, err := os.Stat(root); err == nil {
			continue
		}
		if got := Missing([]string{root + `Folder`}); len(got) != 0 {
			t.Fatalf("Missing on an absent drive = %q, want none", got)
		}
		return
	}
	t.Skip("every tried drive letter is in use")
}
