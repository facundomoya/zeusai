package ui

import (
	"strings"
	"testing"
)

func TestPretty(t *testing.T) {
	got := plain(pretty("Run this:\n```powershell\nnpm install\nnpm test\n```\n**Requirements:** `node` 18\n## Steps\nTASK: Add the page\nCHECK: the page opens\nPASS: it builds\nFAIL: it opens - 404\nZEUS SPEC", 80))

	for _, want := range []string{" powershell\n╭", "│ npm install │", "│ npm test    │", "Requirements: node 18", "\nSteps", " • Add the page", " ◇ the page opens", " ✓ it builds", " ✗ it opens - 404"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	for _, gone := range []string{"```", "**", "`", "##", "ZEUS SPEC", "TASK:", "CHECK:", "PASS:", "FAIL:"} {
		if strings.Contains(got, gone) {
			t.Errorf("%q should not be shown:\n%s", gone, got)
		}
	}
}

func TestPrettyKeepsAnOpenCodeBlockWhileItArrives(t *testing.T) {
	got := plain(pretty("```go\nfunc main() {", 80))
	if !strings.Contains(got, "│ func main() { │") {
		t.Errorf("an unfinished code block must still be drawn:\n%s", got)
	}
}

func TestPrettyFitsLongCodeInTheScreen(t *testing.T) {
	got := plain(pretty("```\n"+strings.Repeat("x", 200)+"\n```", 60))
	for _, line := range strings.Split(got, "\n") {
		if len([]rune(line)) > 60 {
			t.Errorf("line is %d wide, want at most 60: %q", len([]rune(line)), line)
		}
	}
}

func TestZeusErrorsAreRed(t *testing.T) {
	got := pretty("Done.\n\nZeus could not commit: fatal: not a git repository", 80)
	if !strings.Contains(got, Error("Zeus could not commit: fatal: not a git repository")) {
		t.Errorf("the commit error must be red:\n%q", got)
	}
}
