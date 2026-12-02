package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func afflict(t *testing.T, e *Encounter, caster, target uuid.UUID, instance srd521.ConditionInstance, a Affliction, rounds int) {
	t.Helper()
	addInstance(t, npcActor(e), instance)
	a.CasterID, a.TargetID, a.InstanceID, a.Source = caster, target, instance.ID, instance.Source
	e.StartAffliction(a, rounds)
}

func TestAfflictionEndsOnlyItsOwnInstance(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	other := srd521.ConditionInstance{ID: "ghoul-gaze", Condition: srd521.ConditionBlinded, Source: "srd-5.2.1:content/monsters/ghoul"}
	addInstance(t, npcActor(e), other)
	blind := srd521.ConditionInstance{ID: "blindness-deafness:cast-1", Condition: srd521.ConditionBlinded, Source: srd521.BlindnessDeafnessSource}
	afflict(t, e, p, n, blind, Affliction{CastID: "cast-1", Spell: srd521.BlindnessDeafnessSpell, Ability: "constitution", DC: 15}, 10)
	if got := e.AfflictionsOn(n); len(got) != 1 || got[0].Ability != "constitution" {
		t.Fatalf("repeating afflictions: %+v", got)
	}
	if e.EndAffliction(n, "cast-2") != nil || e.EndAffliction(p, "cast-1") != nil {
		t.Fatal("ended another cast or creature")
	}
	if a := e.EndAffliction(n, "cast-1"); a == nil || len(e.Afflictions) != 0 {
		t.Fatalf("not ended: %+v", e.Afflictions)
	}
	// The spell's own contribution is gone; the other Blinded stays.
	if !npcActor(e).Has(srd521.ConditionBlinded) || len(npcActor(e).Instances) != 1 || npcActor(e).Instances[0].ID != "ghoul-gaze" {
		t.Fatalf("instances: %+v", npcActor(e).Instances)
	}
	if e.EndAffliction(n, "cast-1") != nil {
		t.Fatal("a second end is not an affliction")
	}
}

func TestAfflictionRunsOutAfterItsRounds(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	blind := srd521.ConditionInstance{ID: "blindness-deafness:cast-1", Condition: srd521.ConditionBlinded, Source: srd521.BlindnessDeafnessSource}
	afflict(t, e, p, n, blind, Affliction{CastID: "cast-1", Spell: srd521.BlindnessDeafnessSpell}, srd521.EncounterRoundsPerMinute)
	a := e.Afflictions[0]
	if a.EndsRound != e.Round+10 || a.EndsTurn != e.Turn {
		t.Fatalf("span: %+v at round %d turn %d", a, e.Round, e.Turn)
	}
	if len(e.ExpireAfflictions()) != 0 {
		t.Fatal("ended at once")
	}
	// Nine full rounds pass and the spell holds; the tenth round's turn that
	// cast it ends it, a minute after the cast.
	for round := 0; round < 9*2; round++ {
		e.Advance()
		if due := e.ExpireAfflictions(); len(due) != 0 {
			t.Fatalf("ended early at round %d turn %d", e.Round, e.Turn)
		}
	}
	for len(e.Afflictions) > 0 {
		e.Advance()
		if e.Round > a.EndsRound+1 {
			t.Fatalf("never ended: round %d", e.Round)
		}
		if due := e.ExpireAfflictions(); len(due) == 1 {
			if e.Round != a.EndsRound || e.Turn != a.EndsTurn {
				t.Fatalf("ended at round %d turn %d, want %d/%d", e.Round, e.Turn, a.EndsRound, a.EndsTurn)
			}
		}
	}
	if npcActor(e).Has(srd521.ConditionBlinded) {
		t.Fatal("the condition outlived the spell")
	}
}

func TestCharmEndsOnDamageAndOnlyItsOwnCharm(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	own := srd521.ConditionInstance{ID: "charm-person:cast-1", Condition: srd521.ConditionCharmed, Source: srd521.CharmPersonSource, Creator: p.String()}
	afflict(t, e, p, n, own, Affliction{CastID: "cast-1", Spell: srd521.CharmPersonSpell, DamageEnds: true}, 600)
	// A second charm from another source (a monster's) is not the spell's.
	addInstance(t, npcActor(e), srd521.ConditionInstance{ID: "siren", Condition: srd521.ConditionCharmed, Source: "srd-5.2.1:content/monsters/harpy", Creator: p.String()})
	// A blindness has no damage clause: damage leaves it.
	blind := srd521.ConditionInstance{ID: "blindness-deafness:cast-2", Condition: srd521.ConditionBlinded, Source: srd521.BlindnessDeafnessSource}
	afflict(t, e, p, n, blind, Affliction{CastID: "cast-2", Spell: srd521.BlindnessDeafnessSpell}, 10)
	if len(e.EndOnDamage(uuid.New())) != 0 || len(e.Afflictions) != 2 {
		t.Fatal("damage to another creature ended a charm")
	}
	ended := e.EndOnDamage(n)
	if len(ended) != 1 || ended[0].Spell != srd521.CharmPersonSpell || ended[0].CasterID != p || len(e.Afflictions) != 1 || e.Afflictions[0].Spell != srd521.BlindnessDeafnessSpell {
		t.Fatalf("ended %+v, left %+v", ended, e.Afflictions)
	}
	if !npcActor(e).HasFrom(srd521.ConditionCharmed, p.String()) || npcActor(e).HasFromSource(srd521.ConditionCharmed, srd521.CharmPersonSource) || !npcActor(e).Has(srd521.ConditionBlinded) {
		t.Fatalf("instances: %+v", npcActor(e).Instances)
	}
	// A completed encounter keeps none of them.
	e.EndSpellConditions()
	if len(e.Afflictions) != 0 || npcActor(e).Has(srd521.ConditionBlinded) {
		t.Fatalf("after the encounter: %+v %+v", e.Afflictions, npcActor(e).Instances)
	}
	var none *Encounter
	if len(none.EndOnDamage(n)) != 0 {
		t.Fatal("a missing encounter ended a charm")
	}
}

func TestChillTouchBlocksHealingUntilTheCastersNextTurnEnds(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if e.HealingBlocked(n) {
		t.Fatal("blocked before the hit")
	}
	e.BlockHealing(n, p)
	if !e.HealingBlocked(n) || e.HealingBlocked(p) {
		t.Fatal("block")
	}
	// The turn the cast was on doesn't end it, nor does the foe's turn.
	if len(e.EndTimed()) != 0 || !e.HealingBlocked(n) {
		t.Fatal("ended on the cast turn")
	}
	e.Advance()
	e.EndTimed()
	if !e.HealingBlocked(n) {
		t.Fatal("ended on the foe's turn")
	}
	e.Advance()
	e.EndTimed()
	if e.HealingBlocked(n) || len(e.Timed) != 0 {
		t.Fatalf("outlived the caster's next turn: %+v", e.Timed)
	}
	// A new hit renews it rather than stacking.
	e.BlockHealing(n, p)
	e.BlockHealing(n, p)
	if len(e.Timed) != 1 {
		t.Fatalf("timed: %+v", e.Timed)
	}
	if (&Encounter{Status: "complete"}).HealingBlocked(n) {
		t.Fatal("a finished encounter blocks healing")
	}
}
