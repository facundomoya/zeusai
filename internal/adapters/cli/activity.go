package cli

import (
	"io"
	"path/filepath"
	"strings"

	"zeusai/internal/ports"
)

const commandLength = 60

func Activity(out io.Writer, tool string, input map[string]any) {
	w, ok := out.(ports.ActivityWriter)
	if !ok {
		return
	}
	w.Activity(describe(tool, input))
}

func describe(tool string, input map[string]any) string {
	text := func(keys ...string) string {
		for _, k := range keys {
			if s, ok := input[k].(string); ok && s != "" {
				return s
			}
		}
		return ""
	}
	file := filepath.Base(text("file_path", "filePath", "path", "Path"))
	switch strings.ToLower(tool) {
	case "read", "view", "read_file", "view_file":
		return "Reading " + file
	case "edit", "write", "create", "multiedit", "str_replace", "apply_patch", "edit_file", "write_file":
		return "Editing " + file
	case "bash", "powershell", "shell", "run_command":
		command := []rune(strings.Join(strings.Fields(text("command", "CommandLine")), " "))
		if len(command) > commandLength {
			command = append(command[:commandLength], []rune("...")...)
		}
		return "Running " + string(command)
	case "glob", "grep", "search", "list", "ls", "grep_search", "find_by_name", "list_dir":
		return strings.TrimSpace("Searching " + text("pattern"))
	}
	return "Using " + tool
}
