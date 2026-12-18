//go:build integration

package handlers_test

import (
	"context"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestIntegrationPactMagic1487(t *testing.T) {
	initial := newWarlockTable(t, 1, map[string]any{})
	for _, entry := range []string{"cantrip/eldritch-blast", "cantrip/chill-touch", "spell/hex", "spell/charm-person"} {
		req := initial.request(initial.previewIntent(warlockChoice(entry)), uuid.Nil)
		req, turn := initial.races(req)
		initial.replays(req, turn)
	}
	initial.refused(warlockChoice("cantrip/poison-spray"), "too many")
	initial.refused(warlockChoice("spell/detect-magic"), "too many")
	initial.refused(warlockChoice("spell/hold-person"), "invalid prepared Warlock spell")
	if resources := initial.resources(initial.sheet()); resources["spell-slot-1"] != "1/1" {
		t.Fatal("first-level Pact slot", resources)
	}
	f := newWarlockTable(t, 5, map[string]any{}, "eldritch-blast", "chill-touch", "hex", "charm-person")
	f.openFoe()
	f.spellRuled(f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	charm := castIntent("charm-person", 3)
	f.refused(charm, "No eligible")
	f.exec("UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,humanoid}','false') WHERE id=$1", f.target)
	non := f.previewIntent(charm)
	f.exec("UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,humanoid}','true') WHERE id=$1", f.target)
	valid := f.previewIntent(charm)
	if !non.Available || !valid.Available || !reflect.DeepEqual(non.Targets, valid.Targets) || !reflect.DeepEqual(non.Options, valid.Options) || !slices.Contains(valid.SourceIDs, srd521.PactMagicSource) || !slices.Contains(valid.Costs, game.ActionCost{ResourceID: "spell-slot-3", Amount: 1}) || valid.MaxTargets != 3 {
		t.Fatalf("private eligible alternatives %v %v", non, valid)
	}
	f.refused(castIntent("charm-person", 1), "No level 1 spell slot")
	f.refused(castIntent("charm-person", 4), "No level 4 spell slot")
	f.refused(castIntent("invisibility", 3), "not available")
	f.refused(castIntent("cure-wounds", 3), "not available")
	f.refused(warlockChoice("spell/charm-monster"), "invalid prepared Warlock spell")
	f.exec("UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,humanoid}','false') WHERE id=$1", f.target)
	req := f.request(f.previewIntent(charm), uuid.Nil)
	req.TargetIDs = []uuid.UUID{f.target}
	f.rollsBack(req, nil, actionStages...)
	req, turn := f.races(req)
	f.replays(req, turn)
	invalid := receiptAs[srd521.CohortCastReceipt](t, turn)
	if invalid.SlotsBefore != 2 || invalid.SlotsAfter != 1 || f.ledger().PactSlotsSpent != 1 || f.hurled().Has(srd521.ConditionCharmed) || !strings.Contains(invalid.Results[0].Outcome, "succeeds") || strings.Contains(strings.ToLower(invalid.Reason), "humanoid") {
		t.Fatalf("private invalid receipt %+v", invalid)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 3)
	f.exec("UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,humanoid}','true') WHERE id=$1", f.target)
	req = f.request(f.previewIntent(charm), uuid.Nil)
	req.TargetIDs = []uuid.UUID{f.target}
	// Advantage keeps 12, plus the ruled Wisdom save +1 = 13; only the actual Charisma DC 14 fails. A Wisdom-derived DC 12 would succeed.
	req, turn = f.races(req, 12, 12)
	f.replays(req, turn)
	got := receiptAs[srd521.CohortCastReceipt](t, turn)
	if got.SlotLevel != 3 || got.SlotsBefore != 1 || got.SlotsAfter != 0 || f.ledger().PactSlotsSpent != 2 || !f.hurled().HasFromSource(srd521.ConditionCharmed, srd521.CharmPersonSource) || !strings.Contains(strings.Join(got.SourceIDs, " "), "warlock/pact-magic") {
		t.Fatalf("positive source receipt %+v", got)
	}
	if f.sheet().Spellcasting.Ability != "charisma" || f.sheet().Spellcasting.Modifier.Value != 3 {
		t.Fatal("Pact Magic ability")
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil)
	f.refused(charm, "No level 3")
	// Quit the completed encounter via its actual owner? Rest validation runs on separate fixture below.
}
func TestIntegrationPactMagic1487TurnLimit(t *testing.T) {
	f := newWarlockTable(t, 5, map[string]any{"invocations": []string{srd521.FeaturePactOfTheBlade, srd521.FeatureEldritchSmite}}, "hex", "charm-person", "eldritch-blast")
	item := f.pactBonded()
	f.monkWolfFoe(5)
	f.spellRuled(f.target)
	f.exec("UPDATE npcs SET hp=100,properties=jsonb_set(properties,'{srd521_spell_defense,humanoid}','true') WHERE id=$1", f.target)
	f.act(combat.EncounterStart, item.String(), f.target, 18, 1)
	hex := castIntent("hex:strength", 3)
	cast := f.request(f.previewIntent(hex), f.target)
	f.roll(cast)
	if !f.encounter().Budget.SpellSlotSpent || f.ledger().PactSlotsSpent != 1 {
		t.Fatal("actual bonus action cast not tracked")
	}
	f.refused(castIntent("charm-person", 3), "only one spell slot")
	smite := game.ActionIntent{Kind: srd521.MartialAttack, EntryID: item.String() + "+eldritch-smite"}
	p := f.previewIntent(smite)
	if !p.Available {
		t.Fatal(p.Reason)
	}
	req := f.request(p, f.target)
	faces := []int{15, 4, 3, 5, 5, 5, 5}
	req, res := f.races(req, faces...)
	f.replays(req, res)
	got := receiptAs[srd521.AttackReceipt](t, res)
	if got.EldritchSmite == nil || f.ledger().PactSlotsSpent != 2 || !f.encounter().Budget.SpellSlotSpent {
		t.Fatalf("resource spend vs cast %+v", got)
	}
	// A separate real Warlock with a spent first slot completes a Short Rest.
	resting := newWarlockTable(t, 5, map[string]any{}, "hex", "detect-magic")
	resting.roll(resting.request(resting.previewIntent(castIntent("detect-magic", 3)), resting.actor))
	resting.restOnce(game.ActionIntent{Kind: srd521.ShortRest})
	if resting.ledger().PactSlotsSpent != 0 || resting.resources(resting.sheet())["spell-slot-3"] != "2/2" {
		t.Fatal("completed short rest did not restore Pact slots")
	}
	if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, req); err != nil {
		t.Fatal("replay", err)
	}
}
