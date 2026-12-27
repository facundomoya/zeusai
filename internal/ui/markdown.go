package ui

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"zeusai/internal/engine"
)

var (
	boldText   = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)
	inlineCode = regexp.MustCompile("`([^`\n]+)`")
	boldStyle  = lipgloss.NewStyle().Bold(true)
	codeText   = lipgloss.NewStyle().Foreground(lipgloss.Color("81"))
	codeBox    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240")).Padding(0, 1)
)

func pretty(text string, width int) string {
	var out, code []string
	inCode, lang := false, ""
	closeCode := func() {
		box := codeBox
		if longest := lipgloss.Width(strings.Join(code, "\n")) + 4; longest > width {
			box = box.Width(max(width-2, 10))
		}
		if lang != "" {
			out = append(out, muted.Render(" "+lang))
		}
		out = append(out, box.Render(strings.Join(code, "\n")))
		code, inCode = nil, false
	}
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "```") && inCode:
			closeCode()
		case strings.HasPrefix(trimmed, "```"):
			inCode, lang = true, strings.TrimPrefix(trimmed, "```")
		case inCode:
			code = append(code, line)
		case trimmed == engine.SpecMarker || trimmed == engine.ShortMarker || trimmed == engine.QuestionsMarker:
		case strings.HasPrefix(trimmed, engine.QuestionPrefix) || strings.HasPrefix(trimmed, engine.OptionPrefix):
		case strings.HasPrefix(trimmed, engine.TaskPrefix):
			out = append(out, " • "+strings.TrimSpace(strings.TrimPrefix(trimmed, engine.TaskPrefix)))
		case strings.HasPrefix(trimmed, engine.CheckPrefix):
			out = append(out, " ◇ "+strings.TrimSpace(strings.TrimPrefix(trimmed, engine.CheckPrefix)))
		case strings.HasPrefix(trimmed, engine.PassPrefix):
			out = append(out, green.Render(" ✓ ")+strings.TrimSpace(strings.TrimPrefix(trimmed, engine.PassPrefix)))
		case strings.HasPrefix(trimmed, engine.ErrorPrefix):
			out = append(out, Error(trimmed))
		case strings.HasPrefix(trimmed, engine.FailPrefix):
			out = append(out, red.Render(" ✗ ")+strings.TrimSpace(strings.TrimPrefix(trimmed, engine.FailPrefix)))
		case strings.HasPrefix(trimmed, "#"):
			out = append(out, boldStyle.Render(strings.TrimSpace(strings.TrimLeft(trimmed, "#"))))
		default:
			line = boldText.ReplaceAllString(line, boldStyle.Render("$1"))
			out = append(out, inlineCode.ReplaceAllString(line, codeText.Render("$1")))
		}
	}
	if inCode {
		closeCode()
	}
	return strings.Join(out, "\n")
}
