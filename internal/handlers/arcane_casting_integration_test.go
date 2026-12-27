//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// entitleCasting gives the fixture the arcane cast entitlement and an empty
// ruled area for each spell, so an area spell offers its caster.
func (f *featureTable) entitleCasting(spells []string, areas map[string]int) {
	f.t.Helper()
	casting := map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{"profile": srd521.ArcaneCastProfile, "isolated_entitlement": true, "spells": spells, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(f.t, casting))
	rulings := map[string]any{}
	for spell, distance := range areas {
		size := map[string]int{"burning-hands": 15, "fireball": 20, "lightning-bolt": 100}[spell]
		rulings[spell] = map[string]any{"profile": "spell-area-v1", "location_id": f.location(), "hidden": false, "distance_feet": distance, "clear_path": true, "size_feet": size, "creature_ids": []uuid.UUID{}, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}}
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(f.t, rulings))
}

func encodeJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func (f *featureTable) cast(entry string, slot int) *game.ActionPreview {
	f.t.Helper()
	return f.previewIntent(game.ActionIntent{Kind: srd521.SpellCast, EntryID: entry, SlotLevel: slot})
}

func TestIntegrationSorcererCastsThroughTheCohortPath(t *testing.T) {
	f := newResourceTable(t, "sorcerer", 5, 16)
	f.entitleCasting([]string{srd521.BurningHandsSpell, srd521.DetectMagicID, srd521.FireballSpell}, map[string]int{"burning-hands": 0})
	sheet := f.sheet()
	if sheet.Spellcasting == nil || sheet.Spellcasting.Ability != "charisma" || len(sheet.Spellcasting.Spells) != 3 {
		t.Fatalf("sheet: %+v", sheet.Spellcasting)
	}

	before := campaignSnapshot(t, f.campaign)
	p := f.cast(srd521.BurningHandsSpell, 1)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-1", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.LightningBoltSpell, SlotLevel: 3}, "not available")
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.FireballSpell + ":" + srd521.CohortSignature, SlotLevel: 3}, "not one of your Signature Spells")
	request := f.request(p, f.actor)
	f.rollsBack(request, []int{2, 2, 2}, actionStages...)
	request, result := f.races(request, 2, 2, 2)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if receipt.SlotLevel != 1 || receipt.SlotsBefore != 9 || receipt.SlotsAfter != 8 || !slices.Equal(f.ledger().SlotsSpent, []int{1}) {
		t.Fatalf("receipt: %+v ledger %+v", receipt, f.ledger())
	}
	f.replays(request, result)

	// Detect Magic as a Ritual spends no slot, and its concentration is saved
	// with the class feature ledger.
	clock := f.clock()
	ritual := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(srd521.DetectMagicID+":"+srd521.CohortRitual, 0), f.actor)))
	if ritual.SlotLevel != 0 || ritual.TimeAfter != clock+606 || !slices.Equal(f.ledger().SlotsSpent, []int{1}) || f.sheet().Concentration == nil {
		t.Fatalf("ritual: %+v", ritual)
	}
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.DetectMagicID + ":" + srd521.CohortRitual, SlotLevel: 1}, "spends no slot")
}

func TestIntegrationFlexibleCastingConvertsSlotsAndPoints(t *testing.T) {
	f := newSorcererTable(t, 5)
	toPoints := func(level int) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.FlexibleToPoints, SlotLevel: level}
	}
	toSlot := func(level int) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.FlexibleToSlot, SlotLevel: level}
	}
	f.refused(toPoints(3), "nothing to gain")
	f.spend(map[string]any{"sorcery_points_spent": 5})

	// A slot for points takes no action, in or out of an encounter.
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	budget := f.encounter().Budget
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(toPoints(3))
	if !p.Available || p.Costs[0] != (game.ActionCost{ResourceID: "spell-slot-3", Amount: 1}) || !strings.Contains(strings.Join(p.Options, " "), "gain 3 Sorcery Points") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	for _, intent := range []game.ActionIntent{toPoints(0), toPoints(4), {Kind: srd521.FlexibleToPoints, SlotLevel: 3, EntryID: "x"}} {
		if p := f.previewIntent(intent); p.Available {
			t.Fatalf("%+v offered", intent)
		}
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.FlexibleCastingReceipt](t, result)
	if receipt.PointsBefore != 0 || receipt.PointsAfter != 3 || receipt.SlotsAfter != 1 {
		t.Fatalf("receipt: %+v", receipt)
	}
	if got := f.ledger(); got.SorceryPointsSpent != 2 || !slices.Equal(got.SlotsSpent, []int{0, 0, 1}) || f.encounter().Budget != budget {
		t.Fatalf("saved: %+v budget %+v", got, f.encounter().Budget)
	}
	f.replays(request, result)

	// Creating a slot costs the table and the Bonus Action.
	f.refused(toSlot(3), "costs 5")
	f.refused(toSlot(6), "level 1 to 5")
	p = f.previewIntent(toSlot(2))
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "bonus-action", Amount: 1}) {
		t.Fatalf("create preview: %+v", p)
	}
	request = f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	created := receiptAs[srd521.FlexibleCastingReceipt](t, f.roll(request))
	if created.PointsAfter != 0 || !slices.Equal(f.ledger().CreatedSlots, []int{0, 1}) || f.encounter().Budget.BonusAction {
		t.Fatalf("created: %+v %+v", created, f.ledger())
	}
	if got := f.resources(f.sheet()); got["created-slot-2"] != "1/1" {
		t.Fatalf("sheet: %v", got)
	}
	f.spend(map[string]any{"sorcery_points_spent": 0})
	f.refused(toSlot(1), "Bonus Action")

	// A level 4 Sorcerer can't create a level 3 slot.
	g := newResourceTable(t, "sorcerer", 4, 16)
	g.refused(toSlot(3), "Sorcerer level 5")
}

// "You can create a spell slot ... Any spell slot you create with this feature
// vanishes when you finish a Long Rest": a Short Rest leaves it.
func TestIntegrationCreatedSlotsVanishAtALongRest(t *testing.T) {
	f := newResourceTable(t, "sorcerer", 5, 16)
	f.spend(map[string]any{"slots_spent": []int{1}})
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.FlexibleToSlot, SlotLevel: 2}), uuid.Nil))
	if got := f.resources(f.sheet()); !slices.Equal(f.ledger().CreatedSlots, []int{0, 1}) || got["created-slot-2"] != "1/1" || got["spell-slot-1"] != "3/4" {
		t.Fatalf("created: %+v %v", f.ledger(), got)
	}
	f.restOnce(game.ActionIntent{Kind: srd521.ShortRest})
	if got := f.resources(f.sheet()); got["created-slot-2"] != "1/1" {
		t.Fatalf("after a Short Rest: %v", got)
	}
	f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	got := f.resources(f.sheet())
	if _, left := got["created-slot-2"]; left || len(f.ledger().CreatedSlots) != 0 || got["spell-slot-1"] != "4/4" || got["spell-slot-2"] != "3/3" || got[srd521.ResourceSorceryPoints] != "5/5" {
		t.Fatalf("after a Long Rest: %+v %v", f.ledger(), got)
	}
}

func TestIntegrationWizardSignatureAndMasteryCastWithoutASlot(t *testing.T) {
	f := newResourceTable(t, "wizard", 20, 10)
	cantrips := []string{"acid-splash", "chill-touch", "dancing-lights", "fire-bolt", "light"}
	book := []string{"magic-missile", "shield", "sleep", "burning-hands", "detect-magic", "web", "fireball", "lightning-bolt"}
	f.spend(map[string]any{"spellbook": map[string]any{"cantrips": cantrips, "book": book, "prepared": []string{"magic-missile", "shield"}, "mastery": []string{"burning-hands", "web"}, "signature": []string{"fireball", "lightning-bolt"}}})
	f.entitleCasting([]string{}, map[string]int{"burning-hands": 0, "fireball": 100, "lightning-bolt": 0})
	if got := f.resources(f.sheet()); got[srd521.ResourceSignatureFirst] != "1/1" || got[srd521.ResourceSignatureSecond] != "1/1" {
		t.Fatalf("sheet: %v", got)
	}
	signature := srd521.FireballSpell + ":" + srd521.CohortSignature
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: signature, SlotLevel: 4}, "level 3 only")
	p := f.cast(signature, 3)
	if !p.Available || slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return strings.HasPrefix(c.ResourceID, "spell-slot") }) {
		t.Fatalf("signature preview: %+v", p)
	}
	request := f.request(p, f.actor)
	f.rollsBack(request, []int{2, 2, 2, 2, 2, 2, 2, 2}, actionStages...)
	request, result := f.races(request, 2, 2, 2, 2, 2, 2, 2, 2)
	if r := receiptAs[srd521.CohortCastReceipt](t, result); r.SlotLevel != 3 || r.SlotsAfter != r.SlotsBefore || f.ledger().SignatureFirstSpent != 1 || f.ledger().SlotsSpent != nil {
		t.Fatalf("signature: %+v %+v", r, f.ledger())
	}
	f.replays(request, result)
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: signature, SlotLevel: 3}, "since your last Short or Long Rest")
	// The second Signature Spell keeps its own free cast.
	if p := f.cast(srd521.LightningBoltSpell+":"+srd521.CohortSignature, 3); !p.Available {
		t.Fatalf("second signature: %+v", p)
	}
	// Spell Mastery casts at its own level for free, never higher.
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.BurningHandsSpell + ":" + srd521.CohortMastery, SlotLevel: 2}, "level 1 only")
	mastery := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(srd521.BurningHandsSpell+":"+srd521.CohortMastery, 1), f.actor), 2, 2, 2))
	if mastery.SlotLevel != 1 || f.ledger().SlotsSpent != nil {
		t.Fatalf("mastery: %+v %+v", mastery, f.ledger())
	}
	// A Short Rest restores the Signature cast.
	if short := f.restOnce(game.ActionIntent{Kind: srd521.ShortRest}); !slices.ContainsFunc(short.Recovered, func(c srd521.ResourceChange) bool { return c.ID == srd521.ResourceSignatureFirst }) || f.ledger().SignatureFirstSpent != 0 {
		t.Fatalf("short rest: %+v", short)
	}
}
