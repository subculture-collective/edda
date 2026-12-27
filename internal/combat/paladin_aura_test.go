package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The Aura of Protection covers a living ally within its radius that nothing solid
// hides, and Aura of Courage and Aura of Devotion go with it.
func TestPaladinAuraCoversAllies(t *testing.T) {
	e, _, foe := shieldEncounter(true)
	paladin := &e.Actors[0]
	paladin.Aura = &Aura{Feet: 10, Bonus: 3}
	feet, id := 10, uuid.New()
	e.Actors = append(e.Actors, EncounterActor{ID: id, Name: "Hound", HP: 10, Ally: true, Foe: &FoeFacts{Space: &Space{DistanceFeet: &feet, Cover: "none"}}})
	paladin = &e.Actors[0]
	ally := &e.Actors[2]
	ally.Instances = []srd521.ConditionInstance{{ID: "a", Condition: srd521.ConditionFrightened, Source: "x"}, {ID: "b", Condition: srd521.ConditionCharmed, Source: "x"}}
	if a := e.AuraOn(id); a == nil || a.Bonus != 3 {
		t.Fatalf("aura: %+v", a)
	}
	if e.AuraOn(paladin.ID) != nil || e.AuraOn(foe.ID) != nil || e.AuraOn(uuid.New()) != nil || (*Encounter)(nil).AuraOn(id) != nil {
		t.Fatal("the aura covers more than allies")
	}
	holds := func(frightened, charmed bool) {
		t.Helper()
		c := e.conditionsOf(*ally)
		if c.Has(srd521.ConditionFrightened) != frightened || c.Has(srd521.ConditionCharmed) != charmed {
			t.Errorf("conditions: %+v", c.Instances)
		}
		if e.AuraWards(id, srd521.ConditionFrightened) == frightened || e.AuraWards(id, srd521.ConditionCharmed) == charmed || e.AuraWards(id, srd521.ConditionPoisoned) {
			t.Error("immunities")
		}
	}
	holds(true, true)
	paladin.Courage = true
	holds(false, true)
	paladin.Devotion = true
	holds(false, false)
	for name, step := range map[string]struct{ out, back func() }{
		"too far":           {func() { feet = 11 }, func() { feet = 10 }},
		"behind a wall":     {func() { ally.Foe.Space.Cover = "total" }, func() { ally.Foe.Space.Cover = "none" }},
		"parted by a spell": {func() { e.Walls = []Wall{{CastID: uuid.New(), Shut: []uuid.UUID{id}, Around: true}} }, func() { e.Walls = nil }},
		"nobody has said":   {func() { ally.Foe.Space.DistanceFeet = nil }, func() { ally.Foe.Space.DistanceFeet = &feet }},
		"down":              {func() { paladin.Incapacitated = true }, func() { paladin.Incapacitated = false }},
	} {
		step.out()
		if e.AuraOn(id) != nil {
			t.Error(name)
		}
		holds(true, true)
		step.back()
		if e.AuraOn(id) == nil {
			t.Errorf("%s: it doesn't come back", name)
		}
	}
	paladin.Aura = nil
	if e.AuraOn(id) != nil {
		t.Error("no feature")
	}
}
