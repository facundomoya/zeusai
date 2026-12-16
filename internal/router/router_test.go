package router

import (
	"testing"

	"zeusai/internal/catalog"
	"zeusai/internal/core"
)

// claudeModels are the Claude Code models from the real catalog.
func claudeModels(t *testing.T) []Candidate {
	models, err := catalog.Models()
	if err != nil {
		t.Fatal(err)
	}
	var candidates []Candidate
	for _, m := range models {
		if m.Provider == "claude" {
			candidates = append(candidates, Candidate{Model: m})
		}
	}
	return candidates
}

func TestRank(t *testing.T) {
	tests := []struct {
		task core.TaskType
		want string
	}{
		{core.TaskArchitecture, "opus"},
		{core.TaskDebug, "sonnet"},
		{core.TaskFeature, "sonnet"},
		{core.TaskSmall, "haiku"},
		{core.TaskCommit, "haiku"},
	}
	for _, tt := range tests {
		options := Rank(tt.task, claudeModels(t))
		if got := options[0].Model.ID; got != tt.want {
			t.Errorf("%s picked %s, want %s", tt.task, got, tt.want)
		}
	}
}

func TestRankKeepsOrderOnTies(t *testing.T) {
	same := catalog.Model{Speed: 3, Cost: 3, Quality: map[core.TaskType]int{"default": 4}}
	first, second := same, same
	first.Name, second.Name = "first", "second"

	options := Rank(core.TaskDebug, []Candidate{{Model: first}, {Model: second}})
	if options[0].Model.Name != "first" {
		t.Error("a tie changed the candidates' order")
	}
}
