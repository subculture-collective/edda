package game

import (
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// #464: Retaliation needs the feature and the creature within 5 feet with nothing in
// the way, and no weapon.
func TestRetaliationReady(t *testing.T) {
	berserker := &srd521.CharacterSheet{Scope: "barbarian-10-features-isolated-fixture", Capabilities: []srd521.Capability{{ID: srd521.FeatureRetaliation, Playable: true}}}
	hero, foe := uuid.New(), uuid.New()
	fight := func(feet int, cover string) *combat.Encounter {
		clear := true
		return &combat.Encounter{Status: "active", Actors: []combat.EncounterActor{{ID: hero, Player: true, HP: 30}, {ID: foe, HP: 30}}, Space: &combat.Space{DistanceFeet: &feet, LineOfSight: &clear, Cover: cover}}
	}
	for name, tc := range map[string]struct {
		sheet *srd521.CharacterSheet
		fight *combat.Encounter
		want  bool
	}{
		"beside it":           {berserker, fight(5, "none"), true},
		"10 feet away":        {berserker, fight(10, "none"), false},
		"behind total cover":  {berserker, fight(5, "total"), false},
		"without the feature": {&srd521.CharacterSheet{Scope: berserker.Scope}, fight(5, "none"), false},
	} {
		if got := RetaliationReady(tc.sheet, tc.fight, foe); got != tc.want {
			t.Errorf("%s: %t", name, got)
		}
	}
}

// A Reaction makes one Unarmed Strike that deals damage. What takes an action, a Bonus
// Action or a resource of the turn isn't part of it.
func TestUnarmedReaction(t *testing.T) {
	for entry, want := range map[string]bool{
		"damage": true, "damage+knock-out": true, "martial-arts": true,
		"": false, "grapple": false, "shove-prone": false, "damage+reckless": false, "flurry": false, "martial-arts+bonus": false, uuid.NewString(): false,
	} {
		if _, got := UnarmedReaction(ActionIntent{Kind: combat.EncounterReact, EntryID: entry}); got != want {
			t.Errorf("%q: %t", entry, got)
		}
	}
	if _, ok := UnarmedReaction(ActionIntent{Kind: "combat-unarmed-strike", EntryID: "damage"}); ok {
		t.Error("the Attack action's strike counts as a Reaction")
	}
}
