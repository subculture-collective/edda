//go:build integration

package handlers_test

import (
	"slices"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// #1314: a failed target remains available to a later Eyebite Magic action,
// while a creature that saved against this exact casting never returns.
func TestIntegrationEyebiteRetargetsOnlyFailedTargets(t *testing.T) {
	f := newCoverage7Table(t, srd521.EyebiteSpell)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	first := f.request(f.cast("eyebite:sickened", 6), f.target)
	hp := f.foe().HP
	f.rollsBack(first, []int{3}, actionStages...)
	first, result := f.races(first, 3)
	f.replays(first, result)
	deadline := f.concentrationOf().ExpiresAt
	if f.foe().HP != hp || f.encounter().Budget.Action {
		t.Fatal("Sickened dealt damage or did not use the action")
	}
	if !f.foe().Has(srd521.ConditionPoisoned) || f.slotSpent(6) != 1 {
		t.Fatal("initial failed Eyebite did not poison once")
	}
	f.endTurnAnyway()
	retarget := f.cast("eyebite:retarget-sickened", 0)
	if !retarget.Available || !slices.Equal(retarget.Costs, []game.ActionCost{{ResourceID: "magic-action", Amount: 1}}) {
		t.Fatalf("failed target retarget preview: %+v", retarget)
	}
	// A second failed save against the same mode does not stack a duplicate
	// condition or extend the original concentration.
	f.roll(f.request(retarget, f.target), 3)
	ledger := f.savedBuild().Casting.SpellCohort.Eyebite
	if ledger == nil || ledger.CastID != first.ActionID.String() || len(f.foe().Instances) != 1 || ledger.ExpiresAt != deadline || f.encounter().Budget.Action {
		t.Fatalf("repeat failed save changed cast or stacked a condition: %+v %+v", ledger, f.foe().Instances)
	}
	f.endTurnAnyway()
	retarget = f.cast("eyebite:retarget-sickened", 0)
	if !retarget.Available {
		t.Fatalf("failed target was not available again: %+v", retarget)
	}
	f.roll(f.request(retarget, f.target), 20)
	ledger = f.savedBuild().Casting.SpellCohort.Eyebite
	if ledger == nil || ledger.CastID != first.ActionID.String() || !slices.Equal(ledger.Succeeded, []string{f.target.String()}) || f.slotSpent(6) != 1 {
		t.Fatalf("success ledger or slot: %+v slots=%d", ledger, f.slotSpent(6))
	}
	f.endTurnAnyway()
	blocked := f.cast("eyebite:retarget-asleep", 0)
	if blocked.Available || blocked.Reason == "" {
		t.Fatalf("successful target was offered again: %+v", blocked)
	}
	if !f.foe().Has(srd521.ConditionPoisoned) {
		t.Fatal("later save removed existing Sickened")
	}
	f.act(srd521.EndConcentration, "", uuid.Nil)
	if f.foe().Has(srd521.ConditionPoisoned) || f.cast("eyebite:retarget-sickened", 0).Available {
		t.Fatal("Sickened or retargeting survived dismissal")
	}
	next := f.cast("eyebite:asleep", 7)
	if !next.Available {
		t.Fatalf("immunity leaked to a new casting: %s", next.Reason)
	}
	f.roll(f.request(next, f.target), 3)
	if !f.foe().IsUnconscious() {
		t.Fatal("failed save against a fresh cast had no effect")
	}
}

func TestIntegrationEyebitePoisonImmunity(t *testing.T) {
	f := newCoverage7Table(t, srd521.EyebiteSpell)
	f.rosterFoe(srd521.FoeSkeleton)
	f.spellRuled(f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	hp := f.foe().HP
	f.roll(f.request(f.cast("eyebite:sickened", 6), f.target), 3)
	if f.foe().Has(srd521.ConditionPoisoned) || len(f.encounter().Afflictions) != 0 || f.foe().HP != hp || f.slotSpent(6) != 1 {
		t.Fatal("an immune target took damage, gained Sickened or refunded the cast")
	}
}

func TestIntegrationEyebiteTargetBoundaries(t *testing.T) {
	for _, facts := range []string{
		`"distance_feet":61,"line_of_sight":true,"cover":"none"`,
		`"distance_feet":5,"line_of_sight":false,"cover":"none"`,
		`"distance_feet":5,"line_of_sight":true,"cover":"total"`,
	} {
		f := newCoverage7Table(t, srd521.EyebiteSpell)
		f.facts(facts)
		f.spellRuled(f.target)
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		p := f.cast("eyebite:asleep", 6)
		if p.Available || len(p.Targets) > 0 || p.Reason == "" {
			t.Fatalf("bad offer for %s: %+v", facts, p)
		}
	}
}

// A save belongs to one creature. The next target uses its own defenses,
// even while the encounter focuses on the first foe.
func TestIntegrationEyebiteTwoFoes(t *testing.T) {
	f := newCoverage7Table(t, srd521.EyebiteSpell)
	second := f.addNPC("Skeleton", 13)
	f.packFacts(f.target, 5, second)
	f.exec(`UPDATE npcs SET properties=jsonb_build_object('srd521_target',$2::jsonb || '{"encounter_group":"pack"}'::jsonb) WHERE id=$1`, second, rosterRuling(t, f.actor, srd521.FoeSkeleton, 5))
	f.spellRuled(f.target)
	f.spellRuled(second)
	f.act(combat.EncounterStart, "", f.target, 18, 1, 1)
	first := f.cast("eyebite:sickened", 6)
	if !first.Available || len(first.Targets) != 2 {
		t.Fatalf("initial targets: %+v %s", first.Targets, first.Reason)
	}
	f.roll(f.request(first, f.target), 20)
	f.endTurnAnyway()
	next := f.cast("eyebite:retarget-sickened", 0)
	if !next.Available || len(next.Targets) != 1 || next.Targets[0].ID != second {
		t.Fatalf("after save: %+v %s", next.Targets, next.Reason)
	}
	f.roll(f.request(next, second), 3)
	if f.actor2(second).Has(srd521.ConditionPoisoned) || f.actor2(f.target).Has(srd521.ConditionPoisoned) || f.slotSpent(6) != 1 {
		t.Fatal("the skeleton inherited the wolf's susceptibility or spent another slot")
	}
}

func TestIntegrationEyebiteExpiresAfterTenRounds(t *testing.T) {
	f := newCoverage7Table(t, srd521.EyebiteSpell)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.roll(f.request(f.cast("eyebite:asleep", 6), f.target), 3)
	for range 9 {
		f.endTurnAnyway()
	}
	if !f.foe().IsUnconscious() {
		t.Fatal("sleep ended early")
	}
	f.roll(f.request(f.cast("eyebite:retarget-sickened", 0), f.target), 3)
	if !f.foe().Has(srd521.ConditionPoisoned) {
		t.Fatal("late retarget failed")
	}
	f.endTurnAnyway()
	if f.foe().IsUnconscious() || f.foe().Has(srd521.ConditionPoisoned) || f.cast("eyebite:retarget-sickened", 0).Available {
		t.Fatal("retargeting extended the spell past its original deadline")
	}
}
