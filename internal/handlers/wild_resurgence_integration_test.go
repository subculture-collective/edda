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

func TestIntegrationWildResurgenceSlotForUseOncePerTurn(t *testing.T) {
	f := newDruidTable(t)
	convert := func(level int) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.WildResurgenceUse, SlotLevel: level}
	}
	shape := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: combat.EncounterWildShape, EntryID: entry}
	}
	// With a use left nothing is offered.
	f.refused(convert(2), "only when you have none left")
	f.spend(map[string]any{"wild_shape_spent": 2, "slots_spent": []int{0, 1}})
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	budget := f.encounter().Budget

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(convert(2))
	if !p.Available || p.Costs[0] != (game.ActionCost{ResourceID: "spell-slot-2", Amount: 1}) || !strings.Contains(strings.Join(p.Options, " "), "not casting") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	for _, intent := range []game.ActionIntent{{Kind: srd521.WildResurgenceUse}, convert(0), convert(10), convert(4), {Kind: srd521.WildResurgenceUse, SlotLevel: 2, EntryID: "x"}, {Kind: srd521.WildResurgenceUse, SlotLevel: 2, Ability: "wisdom"}} {
		if p := f.previewIntent(intent); p.Available {
			t.Fatalf("%+v was offered", intent)
		}
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.WildResurgenceReceipt](t, result)
	if receipt.SlotLevel != 2 || receipt.SlotsBefore != 2 || receipt.SlotsAfter != 1 || receipt.UsesBefore != 0 || receipt.UsesAfter != 1 {
		t.Fatalf("receipt: %+v", receipt)
	}
	// No action is spent: only the turn's marker changes.
	want := budget
	want.ResurgenceUsed = true
	if got, e := f.ledger(), f.encounter(); got.WildShapeSpent != 1 || !slices.Equal(got.SlotsSpent, []int{0, 2}) || e.Budget != want {
		t.Fatalf("saved: %+v budget %+v", got, e.Budget)
	}
	f.replays(request, result)
	if got := f.ledger(); got.WildShapeSpent != 1 || !slices.Equal(got.SlotsSpent, []int{0, 2}) {
		t.Fatalf("a replay charged again: %+v", got)
	}

	// Spend the regained use, and the same turn offers no second conversion.
	f.roll(f.request(f.previewIntent(shape("wolf")), uuid.Nil))
	f.refused(convert(1), "already used Wild Resurgence this turn")
	// The next turn gives the marker back.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if e := f.encounter(); e.Budget.ResurgenceUsed {
		t.Fatalf("the marker outlived the turn: %+v", e.Budget)
	}
	if p := f.previewIntent(convert(1)); !p.Available {
		t.Fatalf("next turn: %+v", p)
	}
}

func TestIntegrationWildResurgenceUseForSlotOncePerLongRest(t *testing.T) {
	f := newDruidTable(t)
	gain := game.ActionIntent{Kind: srd521.WildResurgenceSlot}
	// Not before level 5, and not for a higher slot.
	f.refused(game.ActionIntent{Kind: srd521.WildResurgenceSlot, SlotLevel: 2}, "level 1 spell slot only")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(gain)
	if !p.Available || p.Costs[0] != (game.ActionCost{ResourceID: srd521.FeatureWildShape, Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.WildResurgenceReceipt](t, result)
	if receipt.SlotLevel != 1 || receipt.UsesBefore != 2 || receipt.UsesAfter != 1 || receipt.SlotsAfter != 5 {
		t.Fatalf("receipt: %+v", receipt)
	}
	got := f.ledger()
	if got.WildShapeSpent != 1 || got.WildResurgenceSpent != 1 || !slices.Equal(got.CreatedSlots, []int{1}) {
		t.Fatalf("saved: %+v", got)
	}
	sheet := f.sheet()
	if res := f.resources(sheet); res["created-slot-1"] != "1/1" || res[srd521.FeatureWildShape] != "1/2" || res["wild-resurgence-slot"] != "0/1" {
		t.Fatalf("sheet: %v", res)
	}
	f.replays(request, result)
	if again := f.ledger(); again.WildShapeSpent != 1 {
		t.Fatalf("a replay charged again: %+v", again)
	}
	f.refused(gain, "finish a Long Rest")
	// A Long Rest takes the unspent created slot away and gives the lock back.
	f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	if rested := f.ledger(); rested.CreatedSlots != nil || rested.WildResurgenceSpent != 0 || rested.WildShapeSpent != 0 {
		t.Fatalf("after a Long Rest: %+v", rested)
	}
}

func TestIntegrationNatureMagicianConvertsUsesToOneSlot(t *testing.T) {
	f := newResourceTable(t, "druid", 20, 10)
	f.spend(map[string]any{"known_forms": []string{"wolf"}})
	magic := func(level int) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.NatureMagicianUse, SlotLevel: level}
	}
	for _, intent := range []game.ActionIntent{magic(0), magic(1), magic(3), magic(9), magic(10), {Kind: srd521.NatureMagicianUse, SlotLevel: 4, EntryID: "x"}} {
		if p := f.previewIntent(intent); p.Available {
			t.Fatalf("%+v was offered", intent)
		}
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(magic(4))
	if !p.Available || p.Costs[0] != (game.ActionCost{ResourceID: srd521.FeatureWildShape, Amount: 2}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.WildResurgenceReceipt](t, result)
	if receipt.UsesConverted != 2 || receipt.UsesBefore != 4 || receipt.UsesAfter != 2 || receipt.SlotLevel != 4 {
		t.Fatalf("receipt: %+v", receipt)
	}
	got := f.ledger()
	if got.WildShapeSpent != 2 || got.NatureMagicianSpent != 1 || !slices.Equal(got.CreatedSlots, []int{0, 0, 0, 1}) {
		t.Fatalf("saved: %+v", got)
	}
	f.replays(request, result)
	if again := f.ledger(); again.WildShapeSpent != 2 {
		t.Fatalf("a replay charged again: %+v", again)
	}
	// Once until a Long Rest, apart from Wild Resurgence's own lock.
	f.refused(magic(2), "finish a Long Rest")
	if p := f.previewIntent(game.ActionIntent{Kind: srd521.WildResurgenceSlot}); !p.Available {
		t.Fatalf("Wild Resurgence is locked by Nature Magician: %+v", p)
	}
}

func TestIntegrationWildResurgenceRefusals(t *testing.T) {
	// Not earned before level 5; Nature Magician before level 20.
	f := newResourceTable(t, "druid", 4, 10)
	f.spend(map[string]any{"known_forms": []string{"wolf"}, "wild_shape_spent": 2})
	f.refused(game.ActionIntent{Kind: srd521.WildResurgenceUse, SlotLevel: 1}, "level 5 or more")
	f.refused(game.ActionIntent{Kind: srd521.WildResurgenceSlot}, "level 5 or more")
	f.refused(game.ActionIntent{Kind: srd521.NatureMagicianUse, SlotLevel: 2}, "level 20 or more")
	// No slot of that level, and no use left to expend.
	f = newResourceTable(t, "druid", 5, 10)
	f.spend(map[string]any{"known_forms": []string{"wolf"}, "wild_shape_spent": 2, "slots_spent": []int{4}})
	f.refused(game.ActionIntent{Kind: srd521.WildResurgenceUse, SlotLevel: 1}, "No level 1 spell slot remains")
	f.refused(game.ActionIntent{Kind: srd521.WildResurgenceSlot}, "No Wild Shape use remains")
	// A Cleric has neither feature.
	f = newResourceTable(t, "cleric", 20, 10)
	f.refused(game.ActionIntent{Kind: srd521.WildResurgenceUse, SlotLevel: 1}, "isolated Druid")
	f.refused(game.ActionIntent{Kind: srd521.NatureMagicianUse, SlotLevel: 2}, "isolated Druid")
}

func TestIntegrationLongRestReplacesAFormAndChoosesALand(t *testing.T) {
	f := newResourceTable(t, "druid", 8, 10)
	f.spend(map[string]any{"known_forms": []string{"wolf", srd521.RidingHorseForm}, "subclass": srd521.CircleOfTheLand})
	rest := func(entry string) game.ActionIntent { return game.ActionIntent{Kind: srd521.LongRest, EntryID: entry} }
	// Refusals change nothing.
	f.refused(rest("+form=giant-eagle>wolf"), "know the form")
	f.refused(rest("+form=wolf>riding-horse"), "already know")
	f.refused(rest("+land=swamp"), "arid, polar, temperate or tropical")
	f.refused(rest("stopped-after-2+land=arid"), "Choose")
	if got := f.ledger(); got.Land != "" || !slices.Equal(got.KnownForms, []string{"wolf", srd521.RidingHorseForm}) {
		t.Fatalf("a refusal saved: %+v", got)
	}
	sheet := f.sheet()
	if slices.ContainsFunc(sheet.Capabilities, func(c srd521.Capability) bool { return strings.HasPrefix(c.ID, "circle-spell:") }) {
		t.Fatal("spells before a land was chosen")
	}
	receipt := f.restOnce(rest("+form=wolf>brown-bear+land=tropical"))
	if !strings.Contains(receipt.Reason, "wolf replaced by brown-bear") || !strings.Contains(receipt.Reason, "current land is tropical") {
		t.Fatalf("receipt: %+v", receipt)
	}
	got := f.ledger()
	if got.Land != "tropical" || !slices.Equal(got.KnownForms, []string{"brown-bear", srd521.RidingHorseForm}) {
		t.Fatalf("saved: %+v", got)
	}
	var spells []string
	for _, c := range f.sheet().Capabilities {
		if id, ok := strings.CutPrefix(c.ID, "circle-spell:"); ok {
			spells = append(spells, id)
		}
	}
	if !slices.Equal(spells, []string{"acid-splash", "ray-of-sickness", "web", "stinking-cloud", "polymorph"}) {
		t.Fatalf("tropical spells at level 8: %v", spells)
	}
}
