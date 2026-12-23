//go:build integration

package handlers_test

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// #650: Wild Companion casts Find Familiar with no Material component for a
// spell slot or a Wild Shape use; the familiar is Fey and ends on a Long Rest.
func TestIntegrationWildCompanion(t *testing.T) {
	f := newResourceTable(t, "druid", 2, 10)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{"profile": srd521.DruidCastProfile, "isolated_entitlement": true, "spells": []string{"cure-wounds"}, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}))
	cast := func(choice string, slot int) game.ActionIntent {
		return familiarIntent(srd521.FindFamiliarSpell+":"+choice, slot)
	}
	i := slices.IndexFunc(f.sheet().Spellcasting.Spells, func(s srd521.Spell) bool { return s.ID == srd521.FindFamiliarSpell })
	if i < 0 {
		t.Fatalf("sheet %+v", f.sheet().Spellcasting)
	}
	if s := f.sheet().Spellcasting.Spells[i]; s.SourceID != srd521.WildCompanionSource || slices.ContainsFunc(s.Components, func(c string) bool { return c != "verbal" && c != "somatic" }) {
		t.Fatalf("entry %+v", s)
	}
	f.refused(cast("companion-shape-bat", 0), "unoccupied space")
	f.familiarSpace(10, true)
	// Ordinary and Ritual castings are not a Druid's.
	f.refused(cast("bat", 1), "only through Wild Companion")
	f.refused(cast("ritual-bat", 0), "only through Wild Companion")
	f.refused(cast("chain-bat", 0), "Pact of the Chain")
	f.refused(cast("companion-shape-imp", 0), "Choose one")
	f.refused(cast("companion-shape-bat", 1), "not a spell slot")
	f.refused(cast("companion-slot-bat", 0), "level 1 or higher")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(cast("companion-shape-bat", 0))
	if !p.Available || !containsCost(p.Costs, "magic-action", 1) || !containsCost(p.Costs, srd521.FeatureWildShape, 1) || containsCost(p.Costs, "incense", 1) || !slices.Contains(p.SourceIDs, srd521.WildCompanionSource) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview %+v", p)
	}
	request := f.request(p, p.Targets[0].ID)
	f.rollsBack(request, nil, append(actionStages, [2]string{"npcs", "INSERT"})...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	f.replays(request, result)
	if receipt.TimeAfter != receipt.TimeBefore || receipt.SlotsAfter != receipt.SlotsBefore || f.familiars() != 1 || f.savedBuild().Features.WildShapeSpent != 1 {
		t.Fatalf("receipt %+v %+v", receipt, f.savedBuild().Features)
	}
	id := f.familiarID()
	if got := f.summonOf(id); got.Kind != "bat" || got.Type != "fey" || !got.WildCompanion || got.CasterID != f.actor.String() {
		t.Fatalf("summon %+v", got)
	}

	// A slot casting reshapes the same familiar and spends one slot.
	f.familiarSpace(10, true)
	f.confirmCast(f.previewIntent(cast("companion-slot-owl", 1)))
	if f.familiarID() != id || f.familiars() != 1 || f.summonOf(id).Kind != "owl" || f.savedBuild().Features.SlotsSpent[0] != 1 || f.savedBuild().Features.WildShapeSpent != 1 {
		t.Fatalf("slot casting %+v", f.savedBuild().Features)
	}
	// No Wild Shape use remains after the second.
	f.familiarSpace(10, true)
	f.confirmCast(f.previewIntent(cast("companion-shape-bat", 0)))
	f.familiarSpace(10, true)
	f.refused(cast("companion-shape-bat", 0), "No Wild Shape use remains")

	// A Short Rest keeps the familiar; a completed Long Rest ends it.
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.ShortRest}), uuid.Nil))
	if f.familiars() != 1 {
		t.Fatal("a Short Rest ended the familiar")
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.LongRest}), uuid.Nil))
	if f.familiars() != 0 {
		t.Fatal("the familiar outlived the Long Rest")
	}
}
