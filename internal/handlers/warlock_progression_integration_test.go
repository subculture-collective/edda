//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// #1560: a casting Warlock 2 takes level 3 through the shared confirmation:
// the Fiend Patron, one new prepared spell and each optional replacement,
// saved once. Replacing Pact of the Blade also drops its bonded weapon.
func TestIntegrationWarlockLevelThreeSavesItsRow(t *testing.T) {
	f := newWarlockTable(t, 2, map[string]any{"invocations": []string{"pact-of-the-blade", "misty-visions", "armor-of-shadows"}, "pact_weapon": "longsword", "pact_slots_spent": 1},
		"eldritch-blast", "chill-touch", "bane", "charm-person", "comprehend-languages")
	advance := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry}
	}
	entry := "fixed+subclass/fiend-patron+spell/hold-person+replace-invocation/pact-of-the-blade/eldritch-mind+replace-spell/bane/hex+replace-cantrip/chill-touch/mage-hand"
	if f.previewIntent(advance(entry)).Available {
		t.Fatal("advanced without the XP")
	}
	f.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, f.actor, classLevelXP[3])
	if len(f.sheet().WarlockLevelChoices) == 0 {
		t.Fatal("no level 3 choices")
	}
	f.refused(advance("fixed"), "choose 1 for Warlock subclass")
	f.refused(advance("fixed+subclass/fiend-patron"), "choose 1 for New prepared spell")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(advance(entry))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Warlock level 3 requires 900 XP") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, choiceStages...)
	request, result := f.races(request)
	f.replays(request, result)
	receipt := receiptAs[srd521.AdvancementReceipt](t, result)
	if receipt.ClassLevel != 3 || !strings.Contains(receipt.WarlockChoices, "New prepared spell — hold-person") || !strings.Contains(result.Narrative, "Warlock level 3") {
		t.Fatalf("receipt: %+v %s", receipt, result.Narrative)
	}
	b := f.savedBuild()
	got := b.Features
	held := b.Casting.SpellCohort.Spells
	if got.Subclass != srd521.FiendPatron || got.PactWeapon != "" || got.PactSlotsSpent != 1 || got.InvocationReplacedAt != 3 || got.SpellReplacedAt != 3 || got.CantripReplacedAt != 3 ||
		!slices.Contains(got.Invocations, "eldritch-mind") || slices.Contains(got.Invocations, "pact-of-the-blade") ||
		!slices.Contains(held, "hold-person") || !slices.Contains(held, "hex") || !slices.Contains(held, "mage-hand") || slices.Contains(held, "bane") || slices.Contains(held, "chill-touch") {
		t.Fatalf("saved: %+v %v", got, held)
	}
	if sheet := f.sheet(); sheet.Scope != "warlock-3-features-isolated-fixture" || len(sheet.WarlockLevelChoices) != 0 || f.resources(sheet)["spell-slot-2"] != "1/2" {
		t.Fatalf("sheet: %s %v", sheet.Scope, f.resources(sheet))
	}
}

// A level 1 Warlock from guided creation earns its 300 XP in play, so the same
// confirmation takes its level 2 row: two invocations and one prepared spell.
func TestIntegrationNativeWarlockReachesLevelTwo(t *testing.T) {
	c := newNativeWarlock(t)
	c.confirm(c.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, uuid.Nil))
	advance := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry}
	}
	entry := "fixed+invocation/agonizing-blast:eldritch-blast+invocation/devils-sight+spell/comprehend-languages"
	if c.prepare(advance(entry)).Available {
		t.Fatal("advanced without the XP")
	}
	c.exec(`UPDATE player_characters SET experience=300 WHERE id=$1`, c.actor)
	if len(c.sheet().WarlockLevelChoices) == 0 {
		t.Fatal("no level 2 choices")
	}
	if p := c.prepare(advance("fixed")); p.Available {
		t.Fatalf("advanced without its choices: %+v", p)
	}
	if p := c.prepare(advance(entry)); !p.Available {
		t.Fatalf("preview: %+v", p)
	}
	c.confirm(c.request(advance(entry), uuid.Nil))
	sheet := c.sheet()
	level := 0
	c.must(testPool.QueryRow(t.Context(), `SELECT level FROM player_characters WHERE id=$1`, c.actor).Scan(&level))
	if level != 2 || sheet.Scope != "warlock-2-features-isolated-fixture" || sheet.MaxHP.Value != 17 {
		t.Fatalf("level %d, scope %s, HP %d", level, sheet.Scope, sheet.MaxHP.Value)
	}
	for _, id := range []string{srd521.FeatureArmorOfShadows, "agonizing-blast:eldritch-blast", "devils-sight"} {
		if !srd521.HasFeature(sheet, id) {
			t.Fatalf("%s missing: %+v", id, sheet.Capabilities)
		}
	}
	for _, r := range sheet.Resources {
		if r.ID == "spell-slot-1" && r.Maximum != 2 {
			t.Fatalf("slots: %+v", r)
		}
	}
	// The row is full, and the new prepared spell casts with the orb in hand.
	if p := c.prepare(game.ActionIntent{Kind: srd521.ChooseWarlock, EntryID: "invocation/misty-visions"}); p.Available {
		t.Fatalf("a fourth invocation: %+v", p)
	}
	c.exec(`UPDATE items SET equipped=true WHERE player_character_id=$1 AND properties->>'srd521_id'='arcane-focus-orb'`, c.actor)
	cast := c.request(game.ActionIntent{Kind: srd521.SpellCast, EntryID: "comprehend-languages", SlotLevel: 1}, c.actor)
	c.confirm(cast)
	for _, r := range c.sheet().Resources {
		if r.ID == "spell-slot-1" && r.Current != 1 {
			t.Fatalf("slots after a cast: %+v", r)
		}
	}
}
