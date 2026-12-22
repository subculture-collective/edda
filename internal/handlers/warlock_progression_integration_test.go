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
