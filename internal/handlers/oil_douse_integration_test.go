//go:build integration

package handlers_test

import (
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"strings"
	"testing"
)

func prepareOilFoe(f *featureTable, feet int) {
	f.openFoe()
	f.spellRuled(f.target)
	f.exec(`UPDATE npcs SET properties=jsonb_set(jsonb_set(properties,'{srd521_target,distance_feet}',to_jsonb($2::int)),'{srd521_spell_target,distance_feet}',to_jsonb($2::int)),hp=100 WHERE id=$1`, f.target, feet)
}
func oilStack(f *featureTable) uuid.UUID {
	id := f.item("Oil", fmt.Sprintf(`{"srd521_item":%q}`, srd521.OilDouseIdentity), false)
	f.exec(`UPDATE items SET quantity=3,rarity='common' WHERE id=$1`, id)
	return id
}
func TestIntegrationOilDouseCreature(t *testing.T) {
	f := newSorcererTable(t, 1)
	f.entitleCasting([]string{srd521.FireBoltSpell}, nil)
	prepareOilFoe(f, 20)
	oil := oilStack(f)
	intent := game.ActionIntent{Kind: srd521.OilDouse, EntryID: oil.String()}
	f.refused(intent, "ordinary Attack")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(intent)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.target || !strings.Contains(strings.Join(p.Options, " "), "DC 12") || campaignSnapshot(t, f.campaign) != before {
		t.Fatal(p)
	}
	req := f.request(p, f.target)
	foreign := req
	foreign.ActionID = uuid.New()
	foreign.TargetID = uuid.New()
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, foreign); err == nil {
		t.Fatal("foreign target accepted")
	}
	f.rollsBack(req, []int{10}, [][2]string{{"items", "UPDATE"}, {"npcs", "UPDATE"}, {"turn_attempts", "INSERT"}, {"session_logs", "INSERT"}}...)
	winner, result := f.races(req, 10)
	f.replays(winner, result)
	r := receiptAs[srd521.OilDouseReceipt](t, result)
	if !r.Coated || r.Save.DC != 12 || r.Save.Total != 11 || len(r.Save.Dice) != 1 || r.QuantityBefore != 3 || r.QuantityAfter != 2 || r.ExpiresAt != f.clock()+60 {
		t.Fatal(r)
	}
	if enc := f.encounter(); enc.Budget.Action || !enc.Budget.BonusAction || enc.Budget.Attacks != 0 || enc.Budget.AttackRolled {
		t.Fatal(enc.Budget)
	}
	f.refused(intent, "ordinary Attack")
	f.act(combat.EncounterEndTurn, "", uuid.Nil)
	hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	cast := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(srd521.FireBoltSpell, 0), f.target), 15, 5))
	if f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-10 || !strings.Contains(cast.Results[0].Outcome, "Burning Oil adds 5 Fire") {
		t.Fatal(cast)
	}
	// At the exact dry boundary no bonus is possible on a real Fire Bolt.
	f.act(combat.EncounterEndTurn, "", uuid.Nil)
	at := r.ExpiresAt
	f.exec(`UPDATE campaign_time SET day=$2,hour=$3,minute=$4,second=$5 WHERE campaign_id=$1`, f.campaign, at/86400+1, at%86400/3600, at%3600/60, at%60)
	hp = f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	cast = receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(srd521.FireBoltSpell, 0), f.target), 15, 5))
	if f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-5 || strings.Contains(cast.Results[0].Outcome, "Burning Oil") {
		t.Fatal(cast)
	}
	// Successful target save consumes exactly the flask/attack without wetness.
	f.act(combat.EncounterEndTurn, "", uuid.Nil)
	r = receiptAs[srd521.OilDouseReceipt](t, f.roll(f.request(f.previewIntent(intent), f.target), 11))
	if r.Coated || !r.Save.Success || r.Save.Total != 12 || r.QuantityAfter != 1 {
		t.Fatal(r)
	}
}
func TestIntegrationOilDouseRangeAndExtraAttack(t *testing.T) {
	f := newResourceTable(t, "fighter", 5, 10)
	prepareOilFoe(f, 21)
	oil := oilStack(f)
	intent := game.ActionIntent{Kind: srd521.OilDouse, EntryID: oil.String()}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(intent, "within 20 feet")
	// One real closer step brings the actor within the exact source range.
	f.act(combat.EncounterApproach, "", uuid.Nil)
	p := f.previewIntent(intent)
	if !p.Available {
		t.Fatal(p)
	}
	r := receiptAs[srd521.OilDouseReceipt](t, f.roll(f.request(p, f.target), 20))
	if r.Coated || !r.Save.Success {
		t.Fatal(r)
	}
	budget := f.encounter().Budget
	if budget.Action || budget.Attacks != 1 || !budget.BonusAction {
		t.Fatal(budget)
	}
	r = receiptAs[srd521.OilDouseReceipt](t, f.roll(f.request(f.previewIntent(intent), f.target), 1))
	if !r.Coated {
		t.Fatal(r)
	}
	budget = f.encounter().Budget
	if budget.Attacks != 0 || budget.Action || !budget.BonusAction {
		t.Fatal(budget)
	}
	f.refused(intent, "ordinary Attack")

}

func TestIntegrationOilDouseRefusesPackedOil(t *testing.T) {
	f := newResourceTable(t, "fighter", 5, 10)
	prepareOilFoe(f, 20)
	bag := f.item("Backpack", bought(srd521.BackpackIdentity), false)
	oil := f.item("Oil", bought(srd521.OilDouseIdentity), false)
	f.exec(`UPDATE items SET rarity='common' WHERE id=$1 OR id=$2`, oil, bag)
	e := f.featureEngine()
	f.must(e.DeclareBackpackVolume(t.Context(), f.campaign, testUserID, f.actor, oil, 20))
	p := f.previewIntent(game.ActionIntent{Kind: srd521.BackpackStore, EntryID: bag.String(), Load: &game.LoadSelection{Items: []uuid.UUID{oil}}})
	if !p.Available {
		t.Fatalf("real pack unavailable: %s", p.Reason)
	}
	f.roll(f.request(p, uuid.Nil))
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	before := campaignSnapshot(t, f.campaign)
	f.refused(game.ActionIntent{Kind: srd521.OilDouse, EntryID: oil.String()}, "container")
	p = f.previewIntent(game.ActionIntent{Kind: srd521.OilDouse, EntryID: oil.String()})
	if _, err := e.ConfirmAction(t.Context(), f.campaign, engine.PreparedAction{ActionID: uuid.New(), Intent: p.Intent, ExpectedRevision: p.ExpectedRevision, TargetID: f.target}); err == nil {
		t.Fatal("packed flask confirmed")
	}
	if campaignSnapshot(t, f.campaign) != before {
		t.Fatal("refused Oil changed state")
	}
	loose := oilStack(f)
	p = f.previewIntent(game.ActionIntent{Kind: srd521.OilDouse, EntryID: loose.String()})
	if !p.Available {
		t.Fatalf("loose Oil should still be usable: %s", p.Reason)
	}
	r := receiptAs[srd521.OilDouseReceipt](t, f.roll(f.request(p, f.target), 10))
	if r.QuantityBefore != 3 || r.QuantityAfter != 2 || f.number(`SELECT quantity FROM items WHERE id=$1`, oil) != 1 {
		t.Fatal("wrong source quantity", r)
	}

}
