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

func TestPersistentAfflictionWaitsForItsOwnEnding(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	indigo := srd521.ConditionInstance{ID: "prismatic:indigo", Condition: srd521.ConditionRestrained, Source: srd521.PrismaticSpraySource}
	afflict(t, e, p, n, indigo, Affliction{CastID: "prismatic-ray", Spell: srd521.PrismaticSpraySpell, Ability: "constitution", DC: 15, Persistent: true}, 0)
	for range 30 {
		e.Advance()
		if due := e.ExpireAfflictions(); len(due) != 0 {
			t.Fatalf("persistent Indigo expired: %+v", due)
		}
	}
	if e.EndAffliction(n, "prismatic-ray") == nil || npcActor(e).Has(srd521.ConditionRestrained) {
		t.Fatal("persistent Indigo did not end only through its own path")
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
	e.BlockHealing(n, p, true)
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
	e.BlockHealing(n, p, true)
	e.BlockHealing(n, p, true)
	if len(e.Timed) != 1 {
		t.Fatalf("timed: %+v", e.Timed)
	}
	if (&Encounter{Status: "complete"}).HealingBlocked(n) {
		t.Fatal("a finished encounter blocks healing")
	}
}

func TestEyebiteSleepEndsOnlyForThisCreatureAndCast(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	npcActor(e).Prone = true
	other := srd521.ConditionInstance{ID: "other", Condition: srd521.ConditionUnconscious, Source: srd521.SourceID(srd521.SleepSpell)}
	addInstance(t, npcActor(e), other)
	i, _ := srd521.EyebiteCondition("cast", n.String(), srd521.EyebiteAsleep)
	afflict(t, e, p, n, i, Affliction{CastID: "cast:asleep", Spell: srd521.EyebiteSpell, Concentration: true, DamageEnds: true}, 10)
	if e.EyebiteSleeper("cast", n) == nil || e.EyebiteSleeper("other", n) != nil || e.EyebiteSleeper("cast", p) != nil {
		t.Fatal("incorrect shake target")
	}
	*e.Space.DistanceFeet = 10
	if e.EyebiteSleeper("cast", n) != nil {
		t.Fatal("shake outside reach")
	}
	if len(e.EndOnDamage(p)) != 0 || len(e.EndOnDamage(n)) != 1 || len(npcActor(e).Instances) != 1 || npcActor(e).Instances[0] != other {
		t.Fatal("damage ended an unrelated Unconscious instance")
	}
}

func TestEyebiteRouteRemainsPrivate(t *testing.T) {
	e, _, _ := meleeEncounter(t, 30)
	e.Space.EyebiteFlight = &EyebiteFlightRoute{Safest: true}
	npcActor(e).Foe = &FoeFacts{Space: e.Space}
	public := e.Public()
	if public.Space.EyebiteFlight != nil || npcActor(public).Foe.Space.EyebiteFlight != nil || e.Space.EyebiteFlight == nil || npcActor(e).Foe.Space.EyebiteFlight == nil {
		t.Fatal("private route exposed or erased")
	}
}

func TestEyebiteEndingLeavesOtherPoison(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	other := srd521.ConditionInstance{ID: "other", Condition: srd521.ConditionPoisoned, Source: srd521.RayOfSicknessSource}
	addInstance(t, npcActor(e), other)
	i, _ := srd521.EyebiteCondition("cast", n.String(), srd521.EyebiteSickened)
	afflict(t, e, p, n, i, Affliction{CastID: "cast:sickened", Spell: srd521.EyebiteSpell, Concentration: true}, 10)
	if len(e.EndOnDamage(n)) != 0 || len(e.EndConcentrationAfflictions("cast")) != 0 || len(e.EndConcentrationAfflictions("")) != 1 || len(npcActor(e).Instances) != 1 || npcActor(e).Instances[0] != other {
		t.Fatal("Sickened did not end with its own casting")
	}
}

// Damage owes one repeated save to each record that asks for one.
func TestMarkDamageSave(t *testing.T) {
	npc, caster := uuid.New(), uuid.New()
	e := &Encounter{Status: "active", Afflictions: []Affliction{
		{CastID: "a", TargetID: npc, CasterID: caster, DamageSave: "wisdom"},
		{CastID: "b", TargetID: npc, CasterID: caster},
	}}
	e.MarkDamageSave(caster)
	if len(e.TakeDamageSaves()) != 0 {
		t.Fatal("damage to another creature owes a save")
	}
	e.MarkDamageSave(npc)
	e.MarkDamageSave(npc)
	if owed := e.TakeDamageSaves(); len(owed) != 1 || owed[0].CastID != "a" {
		t.Fatalf("owed %+v", owed)
	}
	if len(e.TakeDamageSaves()) != 0 {
		t.Fatal("the save is owed twice")
	}
}
