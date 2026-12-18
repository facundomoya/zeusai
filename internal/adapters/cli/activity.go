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
	file := filepath.Base(text("file_path", "filePath", "path"))
	switch strings.ToLower(tool) {
	case "read", "view":
		return "Reading " + file
	case "edit", "write", "create", "multiedit", "str_replace", "apply_patch":
		return "Editing " + file
	case "bash", "powershell", "shell":
		command := []rune(strings.Join(strings.Fields(text("command")), " "))
		if len(command) > commandLength {
			command = append(command[:commandLength], []rune("...")...)
		}
		return "Running " + string(command)
	case "glob", "grep", "search", "list", "ls":
		return strings.TrimSpace("Searching " + text("pattern"))
	}
	return "Using " + tool
}
