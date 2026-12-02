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

// entitlePaladinCasting gives the fixture the Paladin cast entitlement.
func (f *featureTable) entitlePaladinCasting(spells ...string) {
	f.t.Helper()
	casting := map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{"profile": srd521.PaladinCastProfile, "isolated_entitlement": true, "spells": spells, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(f.t, casting))
}

// #855: a Paladin casts through the same preview and confirmation path with
// Charisma and its half caster slots.
func TestIntegrationPaladinCastsThroughTheCohortPath(t *testing.T) {
	// Level 5, Charisma 16 (+3): slots 4 and 2.
	f := newResourceTable(t, "paladin", 5, 16)
	f.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, f.actor)
	f.entitlePaladinCasting(srd521.CureWoundsSpell, srd521.DetectMagicID, srd521.AidSpell)
	sheet := f.sheet()
	if sheet.Spellcasting == nil || sheet.Spellcasting.Ability != "charisma" || len(sheet.Spellcasting.Spells) != 3 || sheet.Proficiency.Value != 3 {
		t.Fatalf("sheet: %+v", sheet.Spellcasting)
	}
	if got := f.resources(sheet); got["spell-slot-1"] != "4/4" || got["spell-slot-2"] != "2/2" {
		t.Fatalf("slots %v", got)
	}

	before := campaignSnapshot(t, f.campaign)
	p := f.cast(srd521.CureWoundsSpell, 1)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-1", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.RevivifySpell, SlotLevel: 3}, "not available")
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.CureWoundsSpell + ":" + srd521.CohortSignature, SlotLevel: 3}, "no free casting")
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.AidSpell, SlotLevel: 3}, "slot")
	request := f.request(p, f.actor)
	f.rollsBack(request, []int{4, 4}, actionStages...)
	request, result := f.races(request, 4, 4)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	// 2d8 showing 4 and 4, plus the Charisma modifier 3 (Wisdom 12 would add 1).
	if receipt.SlotLevel != 1 || receipt.SlotsBefore != 6 || receipt.SlotsAfter != 5 || receipt.Total != 4+4+3 || !slices.Equal(f.ledger().SlotsSpent, []int{1}) {
		t.Fatalf("receipt: %+v ledger %+v", receipt, f.ledger())
	}
	f.replays(request, result)

	// A prepared Ritual spends no slot and takes 10 minutes longer.
	clock := f.clock()
	ritual := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(srd521.DetectMagicID+":"+srd521.CohortRitual, 0), f.actor)))
	if ritual.SlotLevel != 0 || ritual.TimeAfter != clock+606 || !slices.Equal(f.ledger().SlotsSpent, []int{1}) || f.sheet().Concentration == nil {
		t.Fatalf("ritual: %+v", ritual)
	}
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.DetectMagicID + ":" + srd521.CohortRitual, SlotLevel: 1}, "spends no slot")
}

func TestIntegrationPaladinCannotCastWithoutTheEntitlement(t *testing.T) {
	f := newResourceTable(t, "paladin", 5, 16)
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.CureWoundsSpell, SlotLevel: 1}, "")
	// A Sorcerer's profile gives a Paladin nothing.
	casting := map[string]any{"verbal": true, "somatic": true, "focus": true, "spell_cohort": map[string]any{"profile": srd521.ArcaneCastProfile, "isolated_entitlement": true, "spells": []string{srd521.CureWoundsSpell}, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, casting))
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.CureWoundsSpell, SlotLevel: 1}, "")
}

const restoringConditions = `{"instances":[{"id":"b1","condition":"blinded","source":"srd-5.2.1:content/spells/color-spray"},{"id":"b2","condition":"blinded","source":"srd-5.2.1:content/spells/blindness-deafness"},{"id":"c1","condition":"charmed","source":"srd-5.2.1:content/spells/charm-person","creator":"00000000-0000-4000-8000-000000000001"},{"id":"r1","condition":"restrained","source":"srd-5.2.1:content/spells/web"},{"id":"p1","condition":"poisoned","source":"srd-5.2.1:content/spells/ray-of-sickness"}]}`

// #874: Restoring Touch ends two conditions for 5 pool points each, in one
// atomic receipt, and the points heal nothing.
func TestIntegrationRestoringTouchEndsNamedConditionsInOneReceipt(t *testing.T) {
	// Level 14: pool 70, 20 + 13 * 8 = 116 maximum Hit Points.
	f := newResourceTable(t, "paladin", 14, 10)
	f.exec(`UPDATE player_characters SET hp=100 WHERE id=$1`, f.actor)
	f.conditions(restoringConditions)
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)

	f.refused(f.layOnHands("end:r1"), "only Blinded")
	f.refused(f.layOnHands("end:p1"), "only Blinded")
	f.refused(f.layOnHands("end:nope"), "only Blinded")
	f.refused(f.layOnHands("end:b1+end:b1"), "choose heal-N")
	f.refused(f.layOnHands("heal-17+end:b1"), "missing only")
	f.refused(f.layOnHands("restore:b1"), "choose heal-N")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(f.layOnHands("heal-3+end:b1+end:c1"))
	options := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(options, "spend 13 of 70 pool points (57 left), restoring 3 Hit Points (100 to 103)") || !strings.Contains(options, "Restoring Touch ends 2 chosen condition instance(s) for 5 points each") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	if !containsCost(p.Costs, srd521.FeatureLayOnHands, 13) {
		t.Fatalf("costs: %+v", p.Costs)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result := f.races(request)
	laid := receiptAs[srd521.LayOnHandsReceipt](t, result)
	if laid.Healing != 3 || laid.Spent != 13 || laid.PoolAfter != 57 || laid.HPAfter != 103 || len(laid.RestoringEnded) != 2 || laid.RemovedPoison {
		t.Fatalf("receipt: %+v", laid)
	}
	ids := []string{}
	for _, i := range f.playerActor().Conditions.Instances {
		ids = append(ids, i.ID)
	}
	if f.hp() != 103 || f.poolSpent() != 13 || !slices.Equal(ids, []string{"b2", "r1", "p1"}) || !f.playerActor().Conditions.Has(srd521.ConditionBlinded) {
		t.Fatalf("saved state: hp %d spent %d conditions %v", f.hp(), f.poolSpent(), ids)
	}
	f.replays(request, result)
}

func TestIntegrationRestoringTouchNeedsPaladinLevelFourteen(t *testing.T) {
	f := newResourceTable(t, "paladin", 13, 10)
	f.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, f.actor)
	f.conditions(restoringConditions)
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(f.layOnHands("end:b1"), "Restoring Touch needs Paladin level 14")
}

// #872: a Paladin of level 10 or more is immune to Frightened while not
// Incapacitated; an instance it already holds has no effect and is kept.
func TestIntegrationAuraOfCourageSuppressesFrightened(t *testing.T) {
	f := newResourceTable(t, "paladin", 10, 10)
	frightened := `{"instances":[{"id":"f1","condition":"frightened","source":"srd-5.2.1:content/spells/fear","creator":"00000000-0000-4000-8000-000000000001"}]}`
	f.conditions(frightened)
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	if !f.playerActor().Courage || !f.playerActor().Conditions.Has(srd521.ConditionFrightened) {
		t.Fatalf("actor: %+v", f.playerActor())
	}
	young := newResourceTable(t, "paladin", 9, 10)
	young.openFoe()
	young.act(combat.EncounterStart, "", young.target, 18, 1)
	if young.playerActor().Courage {
		t.Fatal("level 9 has Aura of Courage")
	}
}
