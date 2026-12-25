//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationReduceWillingCreature(t *testing.T) {
	f := newResourceTable(t, "druid", 5, 16)
	casting := map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{"profile": srd521.DruidCastProfile, "isolated_entitlement": true, "spells": []string{"enlarge-reduce"}, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, casting))
	f.openFoe()
	f.spellRuled(f.target)
	const entry = "enlarge-reduce:reduce"
	// The unwilling foe can be reduced. The Druid can't without a known size, or when it
	// is Tiny already.
	offered := func() []uuid.UUID { return f.targetIDs(f.cast(entry, 2)) }
	if got := offered(); !slices.Equal(got, []uuid.UUID{f.target}) {
		t.Fatalf("without a size: %v", got)
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_size}','"tiny"') WHERE id=$1`, f.actor)
	if got := offered(); !slices.Equal(got, []uuid.UUID{f.target}) {
		t.Fatalf("Tiny: %v", got)
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_size}','"medium"') WHERE id=$1`, f.actor)
	before := campaignSnapshot(t, f.campaign)
	p := f.cast(entry, 2)
	if !p.Available || !slices.Equal(f.targetIDs(p), []uuid.UUID{f.actor, f.target}) ||
		!slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-2", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("willing-target preview: %+v", p)
	}
	dagger := f.equip("dagger", "Dagger") // It shrinks with the Druid.
	p = f.cast(entry, 2)
	request := f.request(p, f.actor)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	c := receiptAs[srd521.CohortCastReceipt](t, result)
	if c.SlotLevel != 2 || c.After == nil || c.After.Choice != "reduce" || c.After.ExpiresAt-c.After.StartedAt != 60 ||
		len(c.Results) != 1 || !strings.Contains(c.Results[0].Outcome, "shrinks to Small") ||
		f.sheet().Size != "small" || !srd521.ReduceActive(f.sheet()) || f.sheet().EnlargedBy != "" {
		t.Fatalf("receipt %+v", c)
	}
	for _, check := range []struct {
		intent game.ActionIntent
		target uuid.UUID
		want   string
		faces  []int
	}{
		{game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "strength"}, uuid.Nil, "disadvantage", []int{17, 4}},
		{game.ActionIntent{Kind: srd521.SavingThrow, Ability: "strength"}, f.actor, "disadvantage", []int{17, 4}},
		{game.ActionIntent{Kind: srd521.SavingThrow, Ability: "dexterity"}, f.actor, "ordinary", []int{17}},
	} {
		r := receiptAs[srd521.CheckReceipt](t, f.roll(f.request(f.previewIntent(check.intent), check.target), check.faces...))
		if r.Mode != check.want {
			t.Fatalf("wrong roll mode: %+v", r)
		}
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	hp := f.foeHP()
	hit := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, dagger.String(), f.target, 15, 1, 4))
	if hit.Outcome != "hit" || hit.Reduce == nil || hit.Reduce.Die != 4 || hit.Reduce.After != 1 || hit.Damage != 1 || f.foeHP() != hp-1 {
		t.Fatalf("weapon minimum: %+v", hit)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	r := receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, "damage", f.target, 15, 4))
	if r.Attack == nil || r.Attack.Reduce == nil || r.Attack.Reduce.After != 1 {
		t.Fatalf("unarmed minimum: %+v", r)
	}
	f.endConcentration()
	if f.sheet().Size != "medium" || srd521.ReduceActive(f.sheet()) {
		t.Fatal("Reduce outlived concentration")
	}
}
