// Package classifier guesses the task type of a prompt from its words, in English and Spanish.
package classifier

import (
	"strings"
	"unicode"

	"zeusai/internal/core"
)

// rules are checked in order; the first type with a matching keyword wins,
// so specific types come before broad ones such as feature.
// Keywords are written without accents; prompts lose theirs before matching.
var rules = []struct {
	task     core.TaskType
	keywords []string
}{
	{core.TaskCommit, []string{"commit", "commitea"}},
	{core.TaskTests, []string{"test", "tests", "testing", "testea", "prueba", "pruebas", "unit"}},
	{core.TaskSQL, []string{"sql", "query", "queries", "consulta", "consultas", "join"}},
	{core.TaskDataPipeline, []string{"pipeline", "etl", "airflow", "dbt", "spark", "ingesta"}},
	{core.TaskML, []string{"machine learning", "train", "entrena", "modelo predictivo", "regression", "regresion", "classifier", "neural"}},
	{core.TaskDataAnalysis, []string{"analyze", "analysis", "analiza", "analisis", "dataset", "csv", "pandas", "chart", "grafico", "plot"}},
	{core.TaskDebug, []string{"bug", "error", "fix", "crash", "fails", "failing", "panic", "exception", "falla", "arregla", "no funciona", "excepcion"}},
	{core.TaskRefactor, []string{"refactor", "refactoriza", "clean up", "limpia", "simplify", "simplifica", "rename", "renombra"}},
	{core.TaskDocs, []string{"readme", "docs", "document", "documenta", "documentacion"}},
	{core.TaskArchitecture, []string{"architecture", "arquitectura", "design", "diseno", "disena", "structure", "estructura"}},
	{core.TaskExplain, []string{"explain", "what does", "how does", "why", "explica", "que hace", "como funciona", "por que", "entender"}},
	{core.TaskFeature, []string{"add", "implement", "create", "build", "agrega", "implementa", "crea", "hace"}},
}

// smallWords is the length under which a prompt with no keyword counts as a small task.
const smallWords = 6

// stemLength is the keyword length from which a keyword also matches longer
// words that start with it, such as "explica" in "explicame" or "error" in "errores".
// Shorter keywords must match whole words, so "add" never matches "address".
const stemLength = 5

// Classify returns the task type of the prompt.
func Classify(prompt string) core.TaskType {
	words := strings.FieldsFunc(withoutAccents(strings.ToLower(prompt)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) // punctuation does not hide a keyword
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
