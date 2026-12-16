package classifier

import (
	"testing"

	"zeusai/internal/core"
)

func TestClassify(t *testing.T) {
	tests := []struct {
		prompt string
		want   core.TaskType
	}{
		{"write the commit message", core.TaskCommit},
		{"agregá tests para el parser", core.TaskTests},
		{"the login fails with a nil pointer", core.TaskDebug},
		{"why is there a bug?", core.TaskDebug},
		{"arreglá el error del login", core.TaskDebug},
		{"refactor the storage package", core.TaskRefactor},
		{"explicá qué hace este proyecto", core.TaskExplain},
		{"explicame este codigo", core.TaskExplain},
		{"arreglame los errores del login", core.TaskDebug},
		{"agregame un boton de salir en la pantalla principal", core.TaskFeature},
		{"how does the router work in this project", core.TaskExplain},
		{"write a sql query for monthly sales", core.TaskSQL},
		{"analiza el csv de ventas", core.TaskDataAnalysis},
		{"add a dark mode to the settings screen", core.TaskFeature},
		{"rename the variable to count", core.TaskRefactor},
		{"update the version number", core.TaskSmall},
		{"the settings screen should remember the last tab the user opened", core.TaskFeature},
		{"address the reviewer's notes on the settings page please", core.TaskFeature}, // "add" must not match "address"
	}
	for _, tt := range tests {
		if got := Classify(tt.prompt); got != tt.want {
			t.Errorf("Classify(%q) = %s, want %s", tt.prompt, got, tt.want)
		}
	}
}
