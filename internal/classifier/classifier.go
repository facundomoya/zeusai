package classifier

import (
	"strings"
	"unicode"

	"zeusai/internal/core"
)

var rules = []struct {
	task     core.TaskType
	keywords []string
}{
	{core.TaskCommit, []string{"commit", "commitea"}},
	{core.TaskTests, []string{"test", "tests", "testing", "testea", "prueba", "pruebas", "unit"}},
	{core.TaskDebug, []string{"bug", "error", "fix", "crash", "fails", "failing", "panic", "exception", "falla", "arregla", "no funciona", "excepcion"}},
	{core.TaskRefactor, []string{"refactor", "refactoriza", "clean up", "limpia", "simplify", "simplifica", "rename", "renombra"}},
	{core.TaskDocs, []string{"readme", "docs", "document", "documenta", "documentacion"}},
	{core.TaskArchitecture, []string{"architecture", "arquitectura", "design", "diseno", "disena", "structure", "estructura"}},
	{core.TaskExplain, []string{"explain", "what does", "how does", "why", "explica", "que hace", "como funciona", "por que", "entender"}},
	{core.TaskFeature, []string{"add", "implement", "create", "build", "agrega", "implementa", "crea", "hace"}},
}

const smallWords = 6

const stemLength = 5

func Classify(prompt string) core.TaskType {
	words := strings.FieldsFunc(withoutAccents(strings.ToLower(prompt)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	padded := " " + strings.Join(words, " ") + " "
	for _, r := range rules {
		for _, k := range r.keywords {
			end := " "
			if len(k) >= stemLength {
				end = ""
			}
			if strings.Contains(padded, " "+k+end) {
				return r.task
			}
		}
	}
	if len(words) <= smallWords {
		return core.TaskSmall
	}
	return core.TaskFeature
}

var accents = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n")

func withoutAccents(s string) string { return accents.Replace(s) }
