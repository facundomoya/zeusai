package ui

import (
	"strings"
	"testing"
)

func TestPretty(t *testing.T) {
	got := plain(pretty("Run this:\n```powershell\nnpm install\nnpm test\n```\n**Requirements:** `node` 18\n## Steps\nTASK: Add the page\nZEUS PLAN", 80))

	for _, want := range []string{" powershell\n╭", "│ npm install │", "│ npm test    │", "Requirements: node 18", "\nSteps", " • Add the page"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	for _, gone := range []string{"```", "**", "`", "##", "ZEUS PLAN", "TASK:"} {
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
