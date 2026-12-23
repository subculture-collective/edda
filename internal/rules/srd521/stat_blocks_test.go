package srd521

import (
	"slices"
	"testing"
)

func TestStatBlocksHoldTheWholeSource(t *testing.T) {
	blocks, err := StatBlocks()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, b := range blocks {
		if seen[b.Slug] || seen[b.Monster.Name] || b.Version == "" || b.Monster.HP.Average < 1 {
			t.Errorf("%s: %+v", b.Slug, b.Monster)
		}
		seen[b.Slug], seen[b.Monster.Name] = true, true
	}
	if len(blocks) != 330 {
		t.Fatalf("%d stat blocks", len(blocks))
	}
	for _, slug := range append(FoeRosterSlugs(), "bandit", "wolf", "brown-bear", "commoner", "guard") {
		if _, err := StatBlockNamed(slug); err != nil {
			t.Error(err)
		}
	}
	// The second batch keeps its defenses beside the block, and the Vampire
	// Familiar's immunity names an exception.
	dragon, err := StatBlockNamed("adult black dragon")
	if err != nil || !slices.Contains(dragon.Monster.Immunities, "acid") {
		t.Fatalf("%+v, %v", dragon.Monster.Immunities, err)
	}
	familiar, err := StatBlockNamed("Vampire Familiar")
	if err != nil || !slices.Contains(familiar.Monster.ConditionImmunities, ConditionCharmed) {
		t.Fatalf("%+v, %v", familiar.Monster.ConditionImmunities, err)
	}
	if _, err := StatBlockNamed("Dragonborn Accountant"); err == nil {
		t.Fatal("an unknown stat block was found")
	}
}
