package catalog

import (
	"testing"

	"zeusai/internal/core"
)

func TestModels(t *testing.T) {
	models, err := Models()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range models {
		if m.Provider == "" || m.Name == "" || m.Quality["default"] == 0 {
			t.Errorf("incomplete model: %+v", m)
		}
		for _, r := range []int{m.Speed, m.Cost, m.QualityFor(core.TaskImplement)} {
			if r < 1 || r > 5 {
				t.Errorf("%s %s: rating %d is outside 1-5", m.Provider, m.Name, r)
			}
		}
	}
}

func TestQualityFor(t *testing.T) {
	m := Model{Quality: map[core.TaskType]int{"default": 3, core.TaskExplain: 5}}
	if m.QualityFor(core.TaskExplain) != 5 || m.QualityFor(core.TaskImplement) != 3 {
		t.Errorf("QualityFor ignores the per-type rating or the default")
	}
}

func TestWithListed(t *testing.T) {
	models := []Model{
		{Provider: "opencode", Name: "listed", Speed: 3, Cost: 1, Quality: map[core.TaskType]int{"default": 3}},
		{Provider: "opencode", ID: "opencode/rated", Name: "Rated", Speed: 5},
		{Provider: "claude", ID: "sonnet"},
	}

	got := WithListed(models, "opencode", []string{"opencode/big-pickle", "opencode/rated"})

	if len(got) != 3 {
		t.Fatalf("got %d models, want sonnet, rated and big-pickle: %+v", len(got), got)
	}
	added := got[2]
	if added.ID != "opencode/big-pickle" || added.Name != "big-pickle" || added.Cost != 1 || added.QualityFor(core.TaskImplement) != 3 {
		t.Errorf("listed model = %+v, want the template's ratings", added)
	}
	if got[0].Name != "Rated" {
		t.Error("a model the catalog rates must keep its own entry")
	}
}

func TestWithListedDropsModelsTheAccountDoesNotHave(t *testing.T) {
	models := []Model{
		{Provider: "antigravity", Name: "listed"},
		{Provider: "antigravity", ID: "gemini-4-hydrogen-low", Name: "Gemini 4 Hydrogen Low"},
		{Provider: "antigravity", ID: "gemini-4-hydrogen-xhigh", Name: "Gemini 4 Hydrogen XHigh"},
		{Provider: "claude", ID: "sonnet"},
	}

	got := WithListed(models, "antigravity", []string{"gemini-4-hydrogen-low"})

	if len(got) != 2 || got[0].ID != "gemini-4-hydrogen-low" || got[1].ID != "sonnet" {
		t.Errorf("got %+v, want only the listed model and other providers' models", got)
	}
}
