//go:build integration

package handlers_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func (f *featureTable) rageSpent() int {
	return f.number(`SELECT COALESCE((stats->'srd521'->'features'->>'rage_spent')::int,0) FROM player_characters WHERE id=$1`, f.actor)
}

func (f *featureTable) encounter() *combat.Encounter {
	f.t.Helper()
	e, err := game.ReadEncounter(context.Background(), testPool, f.campaign)
	f.must(err)
	return e
}

// endTurn ends the player's turn; the ordinary foe 15 feet away rolls nothing.
func (f *featureTable) endTurn() *engine.TurnResult {
	f.t.Helper()
	return f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil))
}

func TestIntegrationRageEntryExtensionAndEnding(t *testing.T) {
	f := newFeatureTable(t, "barbarian2")
	rage := game.ActionIntent{Kind: combat.EncounterRage}
	if p := f.previewIntent(rage); p.Available || !strings.Contains(p.Reason, "No supported encounter") {
		t.Fatalf("outside an encounter: %+v", p)
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart}), f.target), 18, 2)
	if p := f.previewIntent(game.ActionIntent{Kind: srd521.ShortRest}); p.Available || !strings.Contains(p.Reason, "Rolling Initiative interrupts") {
		t.Fatalf("rest in an encounter: %+v", p)
	}

	// The preview names the costs and changes nothing.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(rage)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.FeatureRage, Amount: 1}) || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "bonus-action", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	if p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterRage, EntryID: "forged"}); p.Available {
		t.Fatalf("forged entry: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	entered := receiptAs[srd521.RageReceipt](t, result)
	e := f.encounter()
	if entered.Mode != "enter" || entered.UsesBefore != 2 || entered.UsesAfter != 1 || f.rageSpent() != 1 || e.PlayerRage() == nil || e.PlayerRage().StartRound != 1 || e.Budget.BonusAction {
		t.Fatalf("entered: %+v %+v", entered, e)
	}
	f.replays(request, result)
	if p := f.previewIntent(rage); p.Available || !strings.Contains(p.Reason, "Bonus Action is already spent") {
		t.Fatalf("second Bonus Action: %+v", p)
	}
	if r := f.sheet().Resources; !slices.ContainsFunc(r, func(r srd521.Resource) bool { return r.ID == srd521.FeatureRage && r.Current == 1 && r.Maximum == 2 }) {
		t.Fatalf("sheet resources: %+v", r)
	}

	// Round 2: the Rage lasts through its first turn and is extended.
	f.endTurn()
	if f.encounter().PlayerRage() == nil {
		t.Fatal("Rage ended after its first turn")
	}
	extended := receiptAs[srd521.RageReceipt](t, f.roll(f.request(f.previewIntent(rage), uuid.Nil)))
	if extended.Mode != "extend" || extended.Round != 2 || extended.LastsUntil != 3 || f.rageSpent() != 1 {
		t.Fatalf("extended: %+v", extended)
	}
	// Round 3 is not extended, so the Rage ends with that turn.
	f.endTurn()
	if result := f.endTurn(); !strings.Contains(result.Narrative, "Your Rage ended: it was not extended on your turn.") || f.encounter().PlayerRage() != nil {
		t.Fatalf("round 3: %s", result.Narrative)
	}

	// The last use goes; afterwards none remains.
	f.roll(f.request(f.previewIntent(rage), uuid.Nil))
	f.endTurn()
	f.endTurn()
	if p := f.previewIntent(rage); p.Available || p.Reason != "No Rage use remains." || f.rageSpent() != 2 {
		t.Fatalf("no use: %+v", p)
	}
}

func TestIntegrationFeatureShortRest(t *testing.T) {
	f := newFeatureTable(t, "barbarian7")
	f.exec(`UPDATE player_characters SET hp=40,stats=jsonb_set(stats,'{srd521,features,rage_spent}','1') WHERE id=$1`, f.actor)
	rest := game.ActionIntent{Kind: srd521.ShortRest, EntryID: srd521.HitDiceEntry(2)}
	for name, intent := range map[string]game.ActionIntent{
		"too many dice": {Kind: srd521.ShortRest, EntryID: srd521.HitDiceEntry(8)},
		"forged entry":  {Kind: srd521.ShortRest, EntryID: "hit-die"},
	} {
		if p := f.previewIntent(intent); p.Available {
			t.Fatalf("%s: %+v", name, p)
		}
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(rest)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "hit-dice", Amount: 2}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	clock := f.number(`SELECT COALESCE((SELECT (day-1)*86400+hour*3600+minute*60+second FROM campaign_time WHERE campaign_id=$1),28800)`, f.campaign)
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{5, 9}, append(actionStages, [2]string{"campaign_time", "INSERT"})...)
	request, result := f.races(request, 5, 9)
	effect := receiptAs[srd521.EffectReceipt](t, result)
	// d12 + 2 twice from 40, maximum 68.
	if effect.HPAfter != 58 || f.hp() != 58 || effect.HitDiceAfter != 5 || !slices.Equal(effect.HealingDice, []int{5, 9}) || effect.TimeAfter != clock+3600 {
		t.Fatalf("rest: %+v", effect)
	}
	if effect.Recharge == nil || effect.Recharge.Event != srd521.RestCompleted || effect.Recharge.ActionID != request.ActionID.String() || effect.Recharge.CompletedAt != effect.TimeAfter {
		t.Fatalf("recharge: %+v", effect.Recharge)
	}
	// The rest recovers one Rage use (#437) and keeps unrelated stats.
	if f.rageSpent() != 0 || effect.Rage == nil || *effect.Rage != (srd521.UsesChange{Before: 3, After: 4}) || f.number(`SELECT (stats->'custom'->>'keep')::int FROM player_characters WHERE id=$1`, f.actor) != 7 {
		t.Fatalf("rest changed unrelated stats or Rage: %+v", effect.Rage)
	}
	f.replays(request, result)

	// A stale preview is refused without a roll.
	stale := f.request(f.previewIntent(rest), uuid.Nil)
	f.exec(`UPDATE player_characters SET hp=hp-1 WHERE id=$1`, f.actor)
	f.faces.faces, f.faces.calls = []int{4, 4}, 0
	if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) || f.faces.calls != 0 {
		t.Fatalf("stale: %v", err)
	}
	// At 0 HP the character is Unconscious and cannot rest.
	f.exec(`UPDATE player_characters SET hp=0,stats=jsonb_set(stats,'{srd521_conditions}','{"unconscious":true,"prone":true}') WHERE id=$1`, f.actor)
	if p := f.previewIntent(rest); p.Available {
		t.Fatalf("at 0 HP: %+v", p)
	}
}

func TestIntegrationIndomitableMight(t *testing.T) {
	f := newFeatureTable(t, "barbarian18")
	save := game.ActionIntent{Kind: srd521.SavingThrow, Ability: "strength"}
	// Strength 20, save +11: a 2 totals 13, which the score replaces.
	result := f.roll(f.request(f.previewIntent(save), f.actor), 2)
	check := receiptAs[srd521.CheckReceipt](t, result)
	if check.Total != 20 || check.IndomitableMight == nil || check.IndomitableMight.RolledTotal != 13 || check.Dice[0].Value != 2 || !slices.Contains(check.SourceIDs, "srd-5.2.1:content/barbarian/indomitable-might") {
		t.Fatalf("receipt: %+v", check)
	}
	if check := receiptAs[srd521.CheckReceipt](t, f.roll(f.request(f.previewIntent(save), f.actor), 15)); check.Total != 26 || check.IndomitableMight != nil {
		t.Fatalf("high roll: %+v", check)
	}
}
