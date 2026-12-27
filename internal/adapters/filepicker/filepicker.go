package filepicker

import (
	"strings"
	"unicode/utf16"

	"zeusai/internal/ports"
)

var _ ports.FilePicker = Picker{}

type Picker struct{}

func (Picker) Pick() ([]string, error) { return pick() }

func split(buffer []uint16) []string {
	var parts []string
	for start, i := 0, 0; i < len(buffer); i++ {
		if buffer[i] != 0 {
			continue
		}
		if i == start {
			break
		}
		parts = append(parts, string(utf16.Decode(buffer[start:i])))
		start = i + 1
	}
	if len(parts) < 2 {
		return parts
	}
	dir := strings.TrimRight(parts[0], `\`) + `\`
	files := parts[1:]
	for i, name := range files {
		files[i] = dir + name
	}
	return files
}
