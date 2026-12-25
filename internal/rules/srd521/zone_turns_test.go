package srd521

import (
	"slices"
	"testing"
)

// Each area whose creatures meet it again has a use that lets 6 seconds pass, and what it
// deals then is what it deals on a later turn of a fight.
func TestZoneTurns(t *testing.T) {
	for id, want := range map[string]struct {
		slot, count, sides int
		kind               string
	}{
		WebSpell:             {slot: 2},
		SleetStormSpell:      {slot: 3},
		StinkingCloudSpell:   {slot: 3},
		GustOfWindSpell:      {slot: 2},
		SpikeGrowthSpell:     {slot: 2},
		BlackTentaclesSpell:  {4, 3, 6, "bludgeoning"},
		MoonbeamSpell:        {3, 3, 10, "radiant"},
		FlamingSphereSpell:   {3, 3, 6, "fire"},
		InsectPlagueSpell:    {6, 5, 10, "piercing"},
		CloudkillSpell:       {6, 6, 8, "poison"},
		IncendiaryCloudSpell: {8, 10, 8, "fire"},
		BladeBarrierSpell:    {6, 6, 10, "force"},
		WallOfFireSpell:      {5, 6, 8, "fire"},
		WallOfThornsSpell:    {7, 8, 8, "slashing"},
	} {
		spell := circle(t, id)
		if !ZoneTurns(id) || !slices.ContainsFunc(spell.Choices(), func(c SpellChoice) bool { return c.ID == NextTurn }) {
			t.Errorf("%s has no next turn", id)
		}
		d := ZoneDamage(spell, want.slot)
		if d.Count != want.count || d.Count > 0 && (d.Sides != want.sides || d.Type != want.kind) {
			t.Errorf("%s with a level %d slot: %+v", id, want.slot, d)
		}
		c := &Concentration{Spell: id, StartedAt: 100, ExpiresAt: 160}
		if after, err := passTurn(spell, c, 100); err != nil || after != 106 {
			t.Errorf("%s: %d, %v", id, after, err)
		}
	}
	// Entangle catches whoever is there when it is cast and nobody later, and the storms
	// have turns of their own.
	for _, id := range []string{EntangleSpell, FogCloudSpell, GreaseSpell, StormOfVengeanceSpell, TsunamiSpell} {
		if ZoneTurns(id) {
			t.Errorf("%s meets creatures again", id)
		}
	}
	for feet, dice := range map[int]int{5: 2, 9: 2, 20: 8, ThornFeetMost: 48} {
		if d := ThornDamage(feet); d.Count != dice || d.Sides != 4 || d.Type != "piercing" {
			t.Errorf("%d feet over the thorns: %+v", feet, d)
		}
	}
}
