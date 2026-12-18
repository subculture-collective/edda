//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationSlowedProduceFlameDoesNotReplaceTheLiveFlame(t *testing.T) {
	e := newRangerEnv(t, "Slowed ranger", "produce-flame")
	flame := func() string {
		return e.scalar(`SELECT COALESCE(stats#>>'{srd521,casting,spell_cohort,flame,cast_id}','') FROM player_characters WHERE id=$1`, e.mira)
	}
	e.cast("produce-flame", 0, e.mira)
	old := flame()
	if old == "" {
		t.Fatal("expected an existing flame")
	}
	foe := startWaveEncounter(t, e, true)
	e.mutateEncounter(func(enc *combat.Encounter) {
		enc.AddTurnEffect(combat.TurnEffect{ID: "srd-slow-cast", Kind: combat.TurnEffectSlow, Spell: srd521.SlowSpell, CasterID: foe, TargetID: e.mira}, srd521.EncounterRoundsPerMinute)
	})
	p := e.prepare(e.spell("produce-flame", 0))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "d100 of 25 or less") || len(p.Costs) != 1 || p.Costs[0] != (game.ActionCost{ResourceID: "bonus-action", Amount: 1}) {
		t.Fatalf("preview: %+v", p)
	}
	e.dice.face = 25
	failure := e.cast("produce-flame", 0, e.mira)
	if failure.SlowCast == nil || !failure.SlowCast.Failed || !failure.SlowCast.CostSpent ||
		failure.SlowCast.Percent != 25 || !strings.Contains(failure.Reason, "nothing is refunded") ||
		flame() != old || e.encounter().Budget.BonusAction {
		t.Fatalf("failed cast changed the old flame or refunded its action: %+v", failure)
	}
}

func TestIntegrationSlowedFailedConcentrationCastKeepsOldArea(t *testing.T) {
	e := newCircleEnv(t, "Slow and Fog Cloud")
	foe := startWaveEncounter(t, e, false)
	e.area("fog-cloud", areaOptions{distance: 5, size: 20, creatures: []uuid.UUID{foe}})
	old := e.cast("fog-cloud", 1, e.mira)
	if old.After == nil || e.encounter().Zone == nil {
		t.Fatal("first Fog Cloud did not take effect")
	}
	e.endTurnWith(3)
	e.mutateEncounter(func(enc *combat.Encounter) {
		enc.AddTurnEffect(combat.TurnEffect{ID: "srd-slow-cast", Kind: combat.TurnEffectSlow, Spell: srd521.SlowSpell, CasterID: foe, TargetID: e.mira}, srd521.EncounterRoundsPerMinute)
	})
	e.dice.face = 25
	failed := e.cast("fog-cloud", 1, e.mira)
	area := e.scalar(`SELECT COALESCE(stats#>>'{srd521,casting,spell_cohort,area,cast_id}','') FROM player_characters WHERE id=$1`, e.mira)
	if failed.SlowCast == nil || !failed.SlowCast.Failed || failed.After == nil || failed.After.ID != old.After.ID || area != old.After.ID ||
		failed.SlotsAfter != failed.SlotsBefore-1 || e.encounter().Zone == nil || e.encounter().Zone.CastID != old.After.ID {
		t.Fatalf("failed cast replaced old Fog Cloud or refunded the new cost: %+v area=%q", failed, area)
	}
}
