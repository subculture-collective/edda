package combat

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestEncounterInitiativeAdvantageRollsOnce(t *testing.T) {
	for _, tc := range []struct {
		name       string
		conditions srd521.Conditions
		advantage  []string
		faces      queueEncounterDice
		die        int
		mode       string
	}{
		// Raw zero-based values: the player's die or dice, then the foe's 11.
		{"advantage keeps the higher", srd521.Conditions{}, []string{srd521.FeralInstinctAdvantage}, queueEncounterDice{3, 17, 10}, 18, "advantage"},
		{"incapacitated cancels it", srd521.Conditions{Incapacitated: true}, []string{srd521.FeralInstinctAdvantage}, queueEncounterDice{3, 10}, 4, "ordinary"},
		{"ordinary", srd521.Conditions{}, nil, queueEncounterDice{3, 10}, 4, ""},
	} {
		dice := slices.Clone(tc.faces)
		e, err := NewEncounter(EncounterActor{ID: uuid.New(), HP: 10, Conditions: tc.conditions}, EncounterActor{ID: uuid.New(), HP: 10}, 2, &dice, tc.advantage...)
		if err != nil || len(dice) != 0 {
			t.Fatalf("%s: unused %v, %v", tc.name, dice, err)
		}
		player := e.Actors[slices.IndexFunc(e.Actors, func(a EncounterActor) bool { return a.Player })]
		if player.InitiativeDie != tc.die || player.Initiative != tc.die+2 {
			t.Fatalf("%s: %+v", tc.name, player)
		}
		if tc.mode == "" {
			if player.InitiativeRoll != nil {
				t.Fatalf("%s: %+v", tc.name, player.InitiativeRoll)
			}
			continue
		}
		public := e.Public().Actors
		if player.InitiativeRoll == nil || player.InitiativeRoll.Mode != tc.mode || len(public) != 2 || !slices.ContainsFunc(public, func(a EncounterActor) bool { return a.InitiativeRoll != nil }) {
			t.Fatalf("%s: %+v", tc.name, player.InitiativeRoll)
		}
		// Advantage never makes the player immune to losing the order.
		if (e.Actors[0].Player) != (player.Initiative >= 11) {
			t.Fatalf("%s: order %+v", tc.name, e.Actors)
		}
	}
}
