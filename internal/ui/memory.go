package ui

import (
	"fmt"
	"strings"

	"zeusai/internal/core"
)

func memoryList(project string, memories []core.Memory) string {
	var b strings.Builder
	b.WriteString(accent.Render("What Zeus remembers about "+project) + "\n")
	if len(memories) == 0 {
		b.WriteString(muted.Render(" Nothing yet. Finished tasks are remembered on their own.") + "\n")
	}
	for _, m := range memories {
		kind, text := "task", strings.TrimPrefix(firstLine(m.Content), "Task: ")
		if m.Kind == core.MemoryNote {
			kind, text = "note", m.Content
		}
		fmt.Fprintf(&b, " %s  %s  %s\n", muted.Render(m.CreatedAt.Local().Format("Jan 2 15:04")), violet.Render(kind), text)
	}
	b.WriteString(muted.Render(" /remember <note> adds a note every AI gets · /forget clears this project's memory") + "\n")
	return b.String()
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
