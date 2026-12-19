package srd521

import "testing"

func TestDancingLightsAndMageHandCasting(t *testing.T) {
	for _, tt := range []struct {
		id, followUp, cost, material string
		distance, duration           int
	}{
		{DancingLightsSpell, DancingLightsMove, CastingBonusAction, "a bit of phosphorus", 120, 60},
		{MageHandSpell, MageHandControl, CastingAction, "", 30, 0},
	} {
		spell, ok := CohortSpellByID(tt.id)
		if !ok || spell.Level != 0 || spell.Casting != CastingAction || spell.CastingFor(tt.followUp) != tt.cost || !spell.Somatic || spell.MaterialText != tt.material || spell.RangeFeet != tt.distance || spell.Concentration != tt.duration || !spell.ChoiceRequired() {
			t.Fatalf("wrong cantrip contract %+v", spell)
		}
		choices := spell.Choices()
		if len(choices) != 3 || choices[2].ID != tt.followUp || !choices[2].Slotless || !FollowUp(tt.followUp) || FollowUp(choices[0].ID) || FollowUp(choices[1].ID) {
			t.Fatalf("choices for %s: %+v", tt.id, choices)
		}
	}
}
