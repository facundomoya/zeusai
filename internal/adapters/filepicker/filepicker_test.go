package filepicker

import (
	"slices"
	"testing"
	"unicode/utf16"
)

func buffer(s string) []uint16 { return append(utf16.Encode([]rune(s)), 0, 0, 0) }

func TestSplitOneFile(t *testing.T) {
	if got := split(buffer(`C:\fotos\diseño.png`)); !slices.Equal(got, []string{`C:\fotos\diseño.png`}) {
		t.Errorf("got %q", got)
	}
}

func TestSplitManyFiles(t *testing.T) {
	got := split(buffer("C:\\fotos\x00a.png\x00my notes.txt"))
	if !slices.Equal(got, []string{`C:\fotos\a.png`, `C:\fotos\my notes.txt`}) {
		t.Errorf("got %q", got)
	}
	if got := split(buffer("C:\\\x00a.png\x00b.pdf")); !slices.Equal(got, []string{`C:\a.png`, `C:\b.pdf`}) {
		t.Errorf("a drive root must not double the slash, got %q", got)
	}
}

func TestSplitCancelled(t *testing.T) {
	if got := split(make([]uint16, 8)); len(got) != 0 {
		t.Errorf("got %q", got)
	}
}

func TestLinesSkipsBlankLines(t *testing.T) {
	got := lines("/home/ana/a.png\n\n/home/ana/my notes.txt\n")
	if !slices.Equal(got, []string{"/home/ana/a.png", "/home/ana/my notes.txt"}) {
		t.Errorf("got %q", got)
	}
}
