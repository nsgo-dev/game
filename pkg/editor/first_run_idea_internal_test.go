package editor

import "testing"

// TestPickTemplateForIdeaRoutesFarmingToFarm2d checks that a farming idea starts from the farming template, and a town or quest idea still from the RPG.
func TestPickTemplateForIdeaRoutesFarmingToFarm2d(t *testing.T) {
	tmpls := []ProjectTemplate{{Name: "farm2d", Title: "Thistle Acre"}, {Name: "rpg2d", Title: "2D RPG"}}
	for idea, want := range map[string]string{
		"a cozy farming game":             "farm2d",
		"grow crops and sell the harvest": "farm2d",
		"a town full of quests":           "rpg2d",
	} {
		if got, _ := pickTemplateForIdea(idea, tmpls, ""); got != want {
			t.Errorf("idea %q picked %q, want %q", idea, got, want)
		}
	}
}
