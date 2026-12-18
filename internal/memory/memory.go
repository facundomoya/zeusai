package memory

import (
	"fmt"
	"strings"

	"zeusai/internal/core"
)

const resultLength = 600

func Summary(prompt, ai, answer string) string {
	return fmt.Sprintf("Task: %s\nDone by: %s\nResult: %s", prompt, ai, Tail(answer, resultLength))
}

func Tail(text string, length int) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) <= length {
		return string(runes)
	}
	return "..." + string(runes[len(runes)-length:])
}

func Context(memories []core.Memory, prompt string) string {
	if len(memories) == 0 {
		return prompt
	}
	var b strings.Builder
	b.WriteString("Context from Zeus about earlier work in this project, possibly done by other AIs:\n")
	for _, m := range memories {
		if m.Kind == core.MemoryNote {
			b.WriteString("\n[Note from the user]\n")
		} else {
			b.WriteString("\n[Earlier task]\n")
		}
		b.WriteString(m.Content + "\n")
	}
	b.WriteString("\nThe task:\n" + prompt)
	return b.String()
}
