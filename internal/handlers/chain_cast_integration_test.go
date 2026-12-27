//go:build integration

package handlers_test

import (
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"slices"
	"strings"
	"testing"
)

func TestIntegrationChainCastMode(t *testing.T) {
	f := newWarlockTable(t, 1, map[string]any{"pact_slots_spent": 1}, "eldritch-blast", "chill-touch", "hex")
	intent := familiarIntent(srd521.FindFamiliarSpell+":chain-bat.fey", 0)
	f.refused(intent, "not available")
	p := f.previewIntent(warlockChoice("invocation/" + srd521.FeaturePactOfTheChain))
	if !p.Available {
		t.Fatalf("choice %+v", p)
	}
	f.roll(f.request(p, uuid.Nil))
	sheet := f.sheet()
	if !srd521.HasFeature(sheet, srd521.FeaturePactOfTheChain) || !slices.ContainsFunc(sheet.Spellcasting.Spells, func(s srd521.Spell) bool {
		return s.ID == srd521.FindFamiliarSpell && s.SourceID == srd521.PactOfTheChainSource && slices.ContainsFunc(s.Choices, func(c srd521.SpellChoice) bool { return c.ID == "chain-bat.fey" && c.Slotless })
	}) {
		t.Fatalf("sheet %+v", sheet.Spellcasting)
	}
	f.refused(intent, "unoccupied space")
	f.familiarSpace(10, true)
	f.incense(9)
	f.refused(intent, "burning incense")
	f.incense(10)
	f.refused(familiarIntent(srd521.FindFamiliarSpell+":chain-bat.fey", 1), "no spell slot")
	f.refused(familiarIntent(srd521.FindFamiliarSpell+":ritual-bat", 0), "Choose Pact")
	f.refused(familiarIntent(srd521.FindFamiliarSpell+":bat", 1), "No level 1 spell slot")
	f.refused(familiarIntent("hex:chain-bat", 0), "Choose one")
	f.refused(familiarIntent(srd521.FindFamiliarSpell+":chain-wolf", 0), "Choose one")
	before := campaignSnapshot(t, f.campaign)
	slots := srd521.CastSlotsLeft(f.sheet(), 1)
	if slots != 0 {
		t.Fatalf("expected zero slots, got %d", slots)
	}
	p = f.previewIntent(intent)
	if !p.Available || len(p.Targets) != 1 || !containsCost(p.Costs, "magic-action", 1) || !containsCost(p.Costs, "incense", 1) || containsCost(p.Costs, "campaign-minute", 60) || !slices.Contains(p.SourceIDs, srd521.PactOfTheChainSource) || strings.Contains(strings.Join(p.Options, " "), "1 hour") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview %+v", p)
	}
	request := f.request(p, p.Targets[0].ID)
	f.rollsBack(request, nil, append(actionStages, [2]string{"npcs", "INSERT"}, [2]string{"items", "UPDATE"})...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	f.replays(request, result)
	if receipt.TimeAfter != receipt.TimeBefore || receipt.SlotsBefore != 0 || receipt.SlotsAfter != 0 || !slices.Contains(receipt.SourceIDs, srd521.PactOfTheChainSource) || !strings.Contains(receipt.Reason, "Magic action") || !strings.Contains(receipt.Reason, "Pact of the Chain") || f.familiars() != 1 {
		t.Fatalf("receipt %+v", receipt)
	}
	id := f.familiarID()
	if got := f.summonOf(id); got.Kind != "bat" || got.Type != "fey" || got.CasterID != f.actor.String() {
		t.Fatalf("summon %+v", got)
	}
	if f.number(`SELECT COALESCE(SUM(quantity),0) FROM items WHERE campaign_id=$1 AND name='Incense' AND (properties->>'value_gp')::int=10`, f.campaign) != 0 {
		t.Fatal("incense not consumed")
	}
	f.incense(10)
	f.familiarSpace(10, true)
	p = f.previewIntent(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.FindFamiliarSpell + ":chain-owl"})
	if !p.Available {
		t.Fatalf("reform %+v", p)
	}
	f.confirmCast(p)
	if f.familiarID() != id || f.familiars() != 1 || f.summonOf(id).Kind != "owl" || srd521.CastSlotsLeft(f.sheet(), 1) != 0 {
		t.Fatal("recast did not retain one familiar and zero slots")
	}
}
