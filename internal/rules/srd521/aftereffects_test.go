package srd521

import (
	"strings"
	"testing"
)

func TestAfterEffects(t *testing.T) {
	for _, c := range []struct {
		spell, condition, ability, effect string
		seconds                           int
	}{
		{RayOfFrostSpell, "", "", "10 feet lower", 6},
		{ShockingGraspSpell, "", "", "Opportunity Attacks", 6},
		{ChillTouchSpell, "", "", "regain Hit Points", 6},
		{RayOfSicknessSpell, ConditionPoisoned, "", "Poisoned", 6},
		{SunburstSpell, ConditionBlinded, "constitution", "Blinded", 60},
	} {
		left, ok := AfterEffectOf(c.spell)
		if !ok || !IsAfterEffect(c.spell) || !IsHeldSpell(c.spell) || left.Seconds != c.seconds || left.Condition != c.condition || left.Words == "" {
			t.Errorf("%s: %+v", c.spell, left)
		}
		a, ok := HeldAffliction(c.spell)
		if !ok || a.Concentration || a.Repeat != (c.ability != "") || a.Ability != c.ability || a.Seconds != c.seconds {
			t.Errorf("%s: %+v", c.spell, a)
		}
		i, gives := HeldInstance(c.spell, "", "cast", "caster")
		if gives != (c.condition != "") || i.Condition != c.condition || gives && (i.Source != SourceID(c.spell) || i.Creator != "") {
			t.Errorf("%s: %+v %t", c.spell, i, gives)
		}
		if s, ok := LastingSpellByID(c.spell); !ok || !strings.Contains(s.Effect, c.effect) {
			t.Errorf("%s: %s", c.spell, s.Effect)
		}
	}
	if _, ok := AfterEffectOf(FireBoltSpell); ok || IsAfterEffect(HoldPersonSpell) {
		t.Error("only five spells leave something without lasting")
	}
	if hail, ok := LastingSpellByID(IceStormSpell); !ok || hail.Seconds != 6 || IsHeldSpell(IceStormSpell) || !strings.Contains(hail.Effect, "Difficult Terrain") {
		t.Errorf("Ice Storm: %+v", hail)
	}
}

func TestZoneHolds(t *testing.T) {
	for spell, name := range map[string]string{WebSpell: "webs", EntangleSpell: "plants", BlackTentaclesSpell: "tentacles"} {
		a, ok := HeldAffliction(spell)
		if !HoldsInZone(spell) || !IsHeldSpell(spell) || ZoneHoldName(spell) != name || !ok || !a.Concentration || a.Repeat {
			t.Errorf("%s: %+v", spell, a)
		}
		i, ok := HeldInstance(spell, "", "cast", "caster")
		if !ok || i != ZoneHold(spell, "cast") || i.Condition != ConditionRestrained || i.Source != SourceID(spell) {
			t.Errorf("%s: %+v", spell, i)
		}
		if _, ok := HeldInstance(spell, "", "", ""); ok {
			t.Errorf("%s holds without a cast", spell)
		}
	}
	if HoldsInZone(StinkingCloudSpell) || HoldsInZone("") || ZoneHoldName(SleetStormSpell) != "" || len(ZoneHoldSources()) != 3 {
		t.Error("other areas hold nobody")
	}
}
