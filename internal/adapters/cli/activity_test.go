package cli

import (
	"strings"
	"testing"
)

type activityLog struct {
	strings.Builder
	seen []string
}

func (a *activityLog) Activity(text string) { a.seen = append(a.seen, text) }

func TestActivity(t *testing.T) {
	tests := []struct {
		tool  string
		input map[string]any
		want  string
	}{
		{"Read", map[string]any{"file_path": `C:\shop\index.html`}, "Reading index.html"},
		{"read", map[string]any{"filePath": `C:\shop\app.js`}, "Reading app.js"},
		{"view", map[string]any{"path": `C:\shop\style.css`}, "Reading style.css"},
		{"Edit", map[string]any{"file_path": `C:\shop\index.html`}, "Editing index.html"},
		{"PowerShell", map[string]any{"command": "python  --version"}, "Running python --version"},
		{"bash", map[string]any{"command": strings.Repeat("x", 70)}, "Running " + strings.Repeat("x", 60) + "..."},
		{"Grep", map[string]any{"pattern": "TODO"}, "Searching TODO"},
		{"glob", nil, "Searching"},
		{"edit_file", map[string]any{"Path": `C:\\shop\\nota.txt`}, "Editing nota.txt"},
		{"run_command", map[string]any{"CommandLine": "python --version"}, "Running python --version"},
		{"WebFetch", nil, "Using WebFetch"},
	}
	for _, tt := range tests {
		var out activityLog
		Activity(&out, tt.tool, tt.input)
		if len(out.seen) != 1 || out.seen[0] != tt.want {
			t.Errorf("%s gave %v, want %q", tt.tool, out.seen, tt.want)
		}
	}
	var plain strings.Builder
	Activity(&plain, "Read", nil)
	if plain.Len() != 0 {
		t.Error("activity must not be written as answer text")
	}
}
