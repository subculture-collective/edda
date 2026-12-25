package combat

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestSlowEndsAtTheCastersNextTurnNotTheTargets(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.Slow(n, p, srd521.RayOfFrostSlowFeet)
	if actorSpeed(*npcActor(e)) != 20 {
		t.Fatalf("Speed %d", actorSpeed(*npcActor(e)))
	}
	// The target's own turn starts slowed: 30 - 10 feet of movement.
	e.Advance()
	if e.Active().ID != n || e.Budget.Movement != 20 {
		t.Fatalf("target's turn: %+v", e.Budget)
	}
	// Its turn ends and the caster's next one starts: the Speed is back.
	e.Advance()
	if e.Active().ID != p || actorSpeed(*npcActor(e)) != 30 || npcActor(e).SlowedBy != uuid.Nil {
		t.Fatalf("caster's turn: %+v", npcActor(e))
	}
	// A Speed can't go below 0.
	e.Slow(n, p, 40)
	if actorSpeed(*npcActor(e)) != 0 {
		t.Fatal("negative Speed")
	}
}

func TestOpportunityRiderEndsAtTheTargetsNextTurnStart(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if !e.CanOpportunityAttack(n) {
		t.Fatal("no rider yet")
	}
	e.DenyOpportunity(n)
	if e.CanOpportunityAttack(n) || !e.CanOpportunityAttack(p) {
		t.Fatal("the rider is the target's alone")
	}
	// Other Reactions stay legal: only Opportunity Attacks are asked about.
	e.Advance()
	if !e.CanOpportunityAttack(n) {
		t.Fatal("the rider outlived the start of the target's turn")
	}
}

func TestDifficultTerrainCostsExtraMovementForRuledCreatures(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if e.MoveCost() != 5 {
		t.Fatalf("cost %d", e.MoveCost())
	}
	e.Hail = &SpellHail{CasterID: p, Members: []uuid.UUID{p}, Round: e.Round, Turn: e.Turn}
	if e.MoveCost() != 10 {
		t.Fatalf("in hail: %d", e.MoveCost())
	}
	// Prone adds its own extra foot per foot.
	player(e).Prone = true
	if e.MoveCost() != 15 {
		t.Fatalf("prone in hail: %d", e.MoveCost())
	}
	e.Hail = nil
	e.Zone = &SpellZone{Spell: srd521.SleetStormSpell, Members: []uuid.UUID{n}}
	player(e).Prone = false
	if e.MoveCost() != 5 {
		t.Fatalf("outside the zone: %d", e.MoveCost())
	}
	e.Zone.Members = append(e.Zone.Members, p)
	if e.MoveCost() != 10 {
		t.Fatalf("in the zone: %d", e.MoveCost())
	}
}

func TestHailEndsAtTheEndOfTheCastersNextTurn(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	e.Hail = &SpellHail{CasterID: p, Round: e.Round, Turn: e.Turn}
	e.EndHail()
	if e.Hail == nil {
		t.Fatal("hail ended on the turn it was cast")
	}
	e.Advance()
	e.EndHail()
	e.Advance()
	if e.Hail == nil || e.Active().ID != p {
		t.Fatal("hail ended at another creature's turn end, or early")
	}
	e.EndHail()
	if e.Hail != nil {
		t.Fatal("hail outlived the end of the caster's next turn")
	}
}

func TestSleepStagesAndWakingTouchOnlySleep(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if err := e.FallAsleep(n, "cast"); err == nil {
		t.Fatal("fell asleep without the spell")
	}
	contract, _ := srd521.AfflictionByID(srd521.SleepSpell)
	first, ok := srd521.AfflictionInstance(srd521.SleepSpell, "", "cast", p.String())
	if !ok {
		t.Fatal("no first stage")
	}
	sleep := func() {
		t.Helper()
		addInstance(t, npcActor(e), first)
		e.StartAffliction(Affliction{CastID: "cast", Spell: srd521.SleepSpell, CasterID: p, TargetID: n, InstanceID: first.ID, Source: contract.Source, Ability: contract.Ability, DC: 15, DamageEnds: contract.DamageEnds, Concentration: contract.Concentration}, 10)
	}
	sleep()
	if foe := npcActor(e); !foe.IsIncapacitated() || foe.IsUnconscious() || len(e.SleepersWithin(5)) != 1 || len(e.SleepersWithin(0)) != 0 || e.AtPeace() {
		t.Fatalf("first stage: %+v", foe)
	}
	// Another Incapacitated source is on the creature as well.
	addInstance(t, npcActor(e), srd521.ConditionInstance{ID: "other", Condition: srd521.ConditionIncapacitated})
	foe := npcActor(e)
	foe.Unconscious, foe.Prone = true, true
	if err := e.FallAsleep(n, "cast"); err != nil {
		t.Fatal(err)
	}
	if a := e.Afflictions[0]; a.Ability != "" || a.InstanceID != srd521.SleepUnconscious("cast").ID || !foe.IsUnconscious() || !foe.Prone || !e.AtPeace() {
		t.Fatalf("second stage: %+v %+v", a, foe)
	}
	if err := e.FallAsleep(n, "cast"); err == nil {
		t.Fatal("fell asleep twice")
	}
	// Damage to somebody else leaves Sleep; damage to the sleeper ends Sleep
	// and only Sleep.
	if len(e.EndOnDamage(p)) != 0 || len(e.Afflictions) != 1 {
		t.Fatal("another creature's damage ended Sleep")
	}
	if len(e.EndOnDamage(n)) != 1 || len(e.Afflictions) != 0 {
		t.Fatal("damage did not end Sleep")
	}
	foe = npcActor(e)
	if !foe.Unconscious || !foe.Prone || !foe.IsIncapacitated() || foe.Has(srd521.ConditionUnconscious) || len(foe.Instances) != 1 || foe.Instances[0].ID != "other" {
		t.Fatalf("other sources cleared: %+v", foe)
	}
}

func TestAFightEndsOnceTheFoesAreCalmed(t *testing.T) {
	for spell, want := range map[string]bool{
		srd521.CharmPersonSpell: true, srd521.SuggestionSpell: true, srd521.DominateMonsterSpell: true, srd521.SleepSpell: true, srd521.ImprisonmentSpell: true,
		srd521.HoldPersonSpell: false, srd521.HoldMonsterSpell: false, srd521.BlindnessDeafnessSpell: false, srd521.PowerWordStunSpell: false, srd521.PhantasmalForceSpell: false, srd521.ModifyMemorySpell: false, srd521.SunburstSpell: false,
	} {
		e, p, n := meleeEncounter(t, 30)
		e.StartAffliction(Affliction{CastID: "cast", Spell: spell, CasterID: p, TargetID: n}, 10)
		if e.AtPeace() != want {
			t.Errorf("%s: at peace %t", spell, !want)
		}
		e.Afflictions[0].FoeCast = true
		if e.AtPeace() {
			t.Errorf("%s of a foe calmed its own side", spell)
		}
	}
}

// A fight that was going on when Hold Person, Hold Monster and Sleep became
// afflictions keeps the creatures they held.
func TestStoredHoldsBecomeAfflictions(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	other, cast := uuid.New(), uuid.NewString()
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	stored := func(old string) *Encounter {
		t.Helper()
		var out Encounter
		if err := json.Unmarshal([]byte(strings.TrimSuffix(string(raw), "}")+","+old+"}"), &out); err != nil {
			t.Fatal(err)
		}
		if out.ID != e.ID || len(out.Actors) != len(e.Actors) || out.Status != e.Status {
			t.Fatalf("the rest of the encounter changed: %+v", out)
		}
		return &out
	}
	got := stored(fmt.Sprintf(`"hold":{"cast_id":%q,"spell":"hold-monster","caster_id":%q,"dc":16,"targets":[%q,%q],"heightened":%q}`, cast, p, n, other, other)).Afflictions
	if len(got) != 2 || got[0].TargetID != n || got[0].Spell != srd521.HoldMonsterSpell || got[0].Source != srd521.HoldMonsterSource || got[0].DC != 16 || got[0].Ability != "wisdom" || !got[0].Concentration || got[0].Heightened || !got[1].Heightened || got[0].InstanceID != "hold-monster:"+cast {
		t.Fatalf("hold: %+v", got)
	}
	got = stored(fmt.Sprintf(`"hold":{"cast_id":%q,"caster_id":%q,"dc":16,"targets":[%q]}`, cast, p, n)).Afflictions
	if len(got) != 1 || got[0].Spell != srd521.HoldPersonSpell || got[0].Source != srd521.HoldPersonSource {
		t.Fatalf("a hold without its spell: %+v", got)
	}
	for stage, ability := range map[string]string{srd521.ConditionIncapacitated: "wisdom", srd521.ConditionUnconscious: ""} {
		got = stored(fmt.Sprintf(`"sleep":{"cast_id":%q,"caster_id":%q,"target_id":%q,"dc":14,"stage":%q}`, cast, p, n, stage)).Afflictions
		if len(got) != 1 || got[0].Spell != srd521.SleepSpell || got[0].Ability != ability || !got[0].DamageEnds || got[0].InstanceID != "sleep:"+cast+":"+stage {
			t.Fatalf("%s: %+v", stage, got)
		}
	}
	if got := stored(`"round":1`).Afflictions; len(got) != 0 {
		t.Fatalf("nothing was held: %+v", got)
	}
}

func TestTeleportMovesTheCasterWithoutProvokingAnything(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if err := e.Grapple(n, grapple(n, "g", srd521.GrappleHandMain)); err != nil {
		t.Fatal(err)
	}
	if !player(e).Has(srd521.ConditionGrappled) {
		t.Fatal("not grappled")
	}
	if err := e.Teleport(25); err != nil || *e.Space.DistanceFeet != 25 || player(e).Has(srd521.ConditionGrappled) {
		t.Fatalf("Teleport: %v %+v", err, e.Space)
	}
	if err := e.Teleport(-1); err == nil {
		t.Fatal("negative distance accepted")
	}
	_ = p
}

func TestStaggeringBlowSpendsOnTheNextSaveAndStopsOpportunityAttacksUntilTheBarbariansTurn(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.Stagger(n, p)
	foe := npcActor(e)
	if e.CanOpportunityAttack(n) || !e.CanOpportunityAttack(p) {
		t.Fatal("the foe alone loses its Opportunity Attacks")
	}
	// The next saving throw has Disadvantage and spends the rider once.
	if reason := foe.SaveConditions().SaveDisadvantage("strength"); reason != srd521.StaggeringBlowSave || foe.StaggeredSave {
		t.Fatalf("first save: %q %+v", reason, foe)
	}
	if reason := foe.SaveConditions().SaveDisadvantage("strength"); reason != "" {
		t.Fatalf("second save: %q", reason)
	}
	// A second blow renews the rider; spell saves spend it the same way.
	e.Stagger(n, p)
	if !foe.TakeStaggered() || foe.TakeStaggered() {
		t.Fatal("TakeStaggered spends once")
	}
	// The suppression outlives the foe's own turn and ends when the Barbarian's
	// next turn starts.
	e.Advance()
	if e.Active().ID != n || e.CanOpportunityAttack(n) {
		t.Fatal("the foe's own turn start ended the rider")
	}
	e.Advance()
	if e.Active().ID != p || !e.CanOpportunityAttack(n) || foe.StaggeredBy != uuid.Nil {
		t.Fatalf("the Barbarian's turn: %+v", foe)
	}
}

func TestOverlappingDifficultTerrainStep(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.Hail = &SpellHail{CasterID: n, Members: []uuid.UUID{p}, Round: e.Round, Turn: e.Turn}
	e.Zone = &SpellZone{Spell: srd521.SleetStormSpell, Members: []uuid.UUID{p}}
	for _, remaining := range []int{9, 10, 11} {
		e.Budget.Movement = remaining
		if cost := e.MoveCost(); cost != 10 {
			t.Fatalf("overlapping terrain costs %d", cost)
		}
		err := e.Spend(p, EncounterMove)
		want := remaining
		if remaining >= 10 {
			want -= 10
		}
		if (err != nil) != (remaining < 10) || e.Budget.Movement != want {
			t.Fatalf("start %d: remaining %d, error %v", remaining, e.Budget.Movement, err)
		}
	}
}
