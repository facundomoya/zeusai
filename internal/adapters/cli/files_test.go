package cli

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestAddDirsOncePerFolder(t *testing.T) {
	pics, docs := filepath.Join("projects", "pics"), filepath.Join("projects", "docs")
	got := AddDirs([]string{filepath.Join(pics, "a.png"), filepath.Join(pics, "b.pdf"), filepath.Join(docs, "c.txt")})
	if want := []string{"--add-dir", pics, "--add-dir", docs}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
