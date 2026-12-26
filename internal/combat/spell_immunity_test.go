package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// While a creature is immune to a spell, what the spell already did to it stops, and comes
// back with the end of the immunity. Other spells go on.
func TestSpellImmunityStopsWhatASpellDid(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	foe := npcActor(e)
	addInstance(t, foe, srd521.ConditionInstance{ID: "held", Condition: srd521.ConditionParalyzed, Source: srd521.SourceID(srd521.HoldMonsterSpell)})
	addInstance(t, foe, srd521.ConditionInstance{ID: "blind", Condition: srd521.ConditionBlinded, Source: srd521.SourceID(srd521.BlindnessDeafnessSpell)})
	foe.SlowSpell = true
	e.AddTurnEffect(TurnEffect{ID: "cast", Kind: TurnEffectSlow, Spell: srd521.SlowSpell, CasterID: p, TargetID: n, At: TurnEnd, Ability: "wisdom", DC: 15, Concentration: true}, 10)
	immune := func(spells ...string) {
		var all []srd521.SpellImmunity
		for _, spell := range spells {
			all = append(all, srd521.SpellImmunity{WishedImmunity: srd521.WishedImmunity{Spell: spell}})
		}
		foe.Wards = srd521.ShutWards(all)
		e.SettleShut()
	}
	check := func(when string, held, slowed bool) {
		t.Helper()
		if foe.Has(srd521.ConditionParalyzed) != held || !foe.Has(srd521.ConditionBlinded) || e.Slowed(n) != slowed || e.ArmorPenalty(n) != 0 == !slowed {
			t.Errorf("%s: %+v, slowed %v", when, foe.Conditions, e.Slowed(n))
		}
	}
	immune()
	check("before", true, true)
	immune(srd521.HoldMonsterSpell)
	check("immune to the hold", false, true)
	immune(srd521.HoldMonsterSpell, srd521.SlowSpell)
	check("to both", false, false)
	if !e.Shuts(n, srd521.SlowSpell) || e.Shuts(n, srd521.BlindnessDeafnessSpell) || e.Shuts(p, srd521.SlowSpell) {
		t.Error("shuts another spell, or for another creature")
	}
	immune()
	check("over", true, true)
}
