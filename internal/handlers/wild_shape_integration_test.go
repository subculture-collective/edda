//go:build integration

package handlers_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// newDruidTable is an isolated level 5 Druid that knows the Wolf and the
// Riding Horse, facing the spatial fixture's Medium foe at 5 feet.
func newDruidTable(t *testing.T) *featureTable {
	t.Helper()
	f := newResourceTable(t, "druid", 5, 10)
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	f.openFoe()
	f.spend(map[string]any{"known_forms": []string{"wolf", srd521.RidingHorseForm}})
	return f
}

func TestIntegrationWildShapeFormAttackAndEnd(t *testing.T) {
	f := newDruidTable(t)
	shape := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: combat.EncounterWildShape, EntryID: entry}
	}
	temp := func() int {
		return f.number(`SELECT COALESCE((stats#>>'{srd521_temp_hp,amount}')::int,0) FROM player_characters WHERE id=$1`, f.actor)
	}
	f.refused(shape("wolf"), "No supported encounter")
	f.act(combat.EncounterStart, "", f.target, 18, 1)

	// Unknown, unqualified and worn choices are refused; the preview writes nothing.
	f.refused(shape("giant-eagle"), "known Beast forms")
	f.refused(shape("wolf:wear"), "GM's ruling")
	f.refused(shape(srd521.WildShapeEndEntry), "not in a Wild Shape form")
	f.refused(shape("attack:bite"), "not in a Wild Shape form")
	snapshot := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(shape("wolf"))
	options := strings.Join(p.Options, " ")
	if !p.Available || len(p.Costs) != 2 || p.Costs[0].ResourceID != "bonus-action" || p.Costs[1].ResourceID != srd521.FeatureWildShape || !strings.Contains(options, "5 Temporary Hit Points") || !strings.Contains(options, "for 2 hours") || campaignSnapshot(t, f.campaign) != snapshot {
		t.Fatalf("preview: %+v", p)
	}

	now := f.clock()
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.WildShapeReceipt](t, result)
	if receipt.Mode != "assume" || receipt.Form != "wolf" || receipt.EndsAt != now+7200 || receipt.UsesAfter != 1 || receipt.TempHP == nil || receipt.TempHP.After != 5 || receipt.ArmorClass != 12 {
		t.Fatalf("receipt: %+v", receipt)
	}
	ledger, e := f.ledger(), f.encounter()
	if ledger.WildShapeSpent != 1 || ledger.WildShape == nil || ledger.WildShape.Form != "wolf" || temp() != 5 || e.Budget.BonusAction || e.Active().Speed != 40 || e.Budget.Movement != 40 {
		t.Fatalf("saved: %+v temp %d %+v speed %d", ledger, temp(), e.Budget, e.Active().Speed)
	}
	sheet := f.sheet()
	if sheet.Defenses["armor-class"].Value != 12 || f.resources(sheet)[srd521.FeatureWildShape] != "1/2" || !slices.ContainsFunc(sheet.Capabilities, func(c srd521.Capability) bool { return c.ID == "wild-shape-attack:bite" }) {
		t.Fatalf("sheet: %+v %+v", sheet.Defenses, sheet.Capabilities)
	}
	// The Wolf's physical scores and printed Perception replace the Druid's; its own mental scores stay.
	if a, p := sheet.Abilities, sheet.Skills["perception"]; a["strength"].Score != 14 || a["constitution"].Score != 12 || a["wisdom"].Score != 12 || p.Value != 5 {
		t.Fatalf("shaped scores: %+v perception %+v", a, p)
	}
	f.replays(request, result)
	if got := f.ledger(); got.WildShapeSpent != 1 || temp() != 5 {
		t.Fatalf("a replay charged again: %+v", got)
	}

	// In the form the Druid fights with the Wolf's Bite, not its own strikes.
	f.refused(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedDamage}, "form's actions")
	f.refused(shape("wolf"), "Bonus Action")
	hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	a := f.previewIntent(shape("attack:bite"))
	if !a.Available || len(a.Costs) != 1 || a.Costs[0].ResourceID != "attack-action" || !strings.Contains(strings.Join(a.Options, " "), "Bite: +4 to hit") {
		t.Fatalf("attack preview: %+v", a)
	}
	attackRequest := f.request(a, f.target)
	f.rollsBack(attackRequest, []int{15, 4}, actionStages[1:]...)
	attackRequest, attacked := f.races(attackRequest, 15, 4)
	bite := receiptAs[srd521.WildShapeAttackReceipt](t, attacked)
	if len(bite.Attacks) != 1 || bite.Attacks[0].Outcome != "hit" || bite.Attacks[0].Damage != 6 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-6 {
		t.Fatalf("bite: %+v", bite)
	}
	if foe := f.encounter().FocusFoe(); !foe.Prone || f.encounter().Budget.Action {
		t.Fatalf("after the bite: %+v", f.encounter())
	}
	f.replays(attackRequest, attacked)
	f.refused(shape("attack:bite"), "")

	// Leaving takes the next turn's Bonus Action; Hit Points and the use stay.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	end := f.previewIntent(shape(srd521.WildShapeEndEntry))
	if !end.Available || len(end.Costs) != 1 {
		t.Fatalf("end preview: %+v", end)
	}
	playerHP := f.hp()
	endRequest := f.request(end, uuid.Nil)
	f.rollsBack(endRequest, nil, actionStages...)
	endRequest, ended := f.races(endRequest)
	if got := receiptAs[srd521.WildShapeReceipt](t, ended); got.Mode != "end" || got.FormName != "Wolf" {
		t.Fatalf("end receipt: %+v", got)
	}
	if ledger, e := f.ledger(), f.encounter(); ledger.WildShape != nil || ledger.WildShapeSpent != 1 || e.Active().Speed != 0 || f.hp() != playerHP {
		t.Fatalf("after leaving: %+v speed %d", ledger, e.Active().Speed)
	}
	f.replays(endRequest, ended)
	if f.sheet().Defenses["armor-class"].Value != 14 {
		t.Fatal("the Wolf's Armor Class stayed")
	}
}

func TestIntegrationWildShapeEquipmentFallsAndIncapacitatedEndsTheForm(t *testing.T) {
	f := newDruidTable(t)
	f.exec(`UPDATE items SET equipped=true WHERE id=$1`, f.weapon)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterWildShape, EntryID: srd521.RidingHorseForm + ":fall"})
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "fall in your space") {
		t.Fatalf("preview: %+v", p)
	}
	result := f.roll(f.request(p, uuid.Nil))
	r := receiptAs[srd521.WildShapeReceipt](t, result)
	if r.Equipment != srd521.EquipmentFall || len(r.Fallen) != 1 || r.Fallen[0] != f.weapon.String() || f.number(`SELECT COUNT(*) FROM items WHERE id=$1 AND equipped=false AND player_character_id=$2`, f.weapon, f.actor) != 1 {
		t.Fatalf("fall: %+v", r)
	}
	if e := f.encounter(); e.Active().Speed != 60 {
		t.Fatalf("speed %d", e.Active().Speed)
	}
	// A trusted Incapacitated condition ends the form at once, with no refund.
	var condition *srd521.ConditionReceipt
	f.trusted(func(tx pgx.Tx, encounter *combat.Encounter) error {
		var err error
		condition, err = engine.ApplyConditionChange(context.Background(), tx, f.campaign, f.actor, encounter, srd521.ConditionChange{Condition: srd521.ConditionIncapacitated, Apply: true}, nil)
		return err
	})
	if condition.WildShapeEnded != "Riding Horse" {
		t.Fatalf("condition: %+v", condition)
	}
	if ledger, e := f.ledger(), f.encounter(); ledger.WildShape != nil || ledger.WildShapeSpent != 1 || e.Active().Speed != 0 {
		t.Fatalf("after Incapacitated: %+v speed %d", ledger, e.Active().Speed)
	}
}
