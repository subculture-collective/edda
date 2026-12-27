//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Ascendant Step (#1504): a level 5 Warlock with no Pact Magic slot left casts Levitate on
// themself, goes down again as part of a move, and can't lift anything else with it.
func TestIntegrationAscendantStep(t *testing.T) {
	const choose = "invocation/" + srd521.FeatureAscendantStep
	entry := levitate + ":" + srd521.CohortAscendantStep
	atFour := newWarlockTable(t, 4, map[string]any{}, "chill-touch")
	atFour.refused(warlockChoice(choose), "Ascendant Step needs Warlock level 5.")

	f := newWarlockTable(t, 5, map[string]any{"pact_slots_spent": 2}, "chill-touch", "hex")
	f.refused(castIntent(entry, 0), "not available")
	learned := receiptAs[srd521.CreationChoiceReceipt](t, f.roll(f.request(f.previewIntent(warlockChoice(choose)), uuid.Nil)))
	if learned.Warlock == nil || !slices.ContainsFunc(learned.Warlock.Added, func(g srd521.WarlockGrant) bool {
		return g.Instance == choose && g.Kind == "spell" && g.ID == levitate && g.SourceID == srd521.AscendantStepSource
	}) {
		t.Fatalf("grant %+v", learned.Warlock)
	}
	f.refused(castIntent(entry, 2), "with no slot")
	f.spend(map[string]any{"pact_slots_spent": 0})
	f.refused(castIntent(levitate+":"+srd521.FloatSelf, 3), "choose that casting")
	f.refused(castIntent(levitate+":"+srd521.FloatStory, 3), "choose that casting")
	f.spend(map[string]any{"pact_slots_spent": 2})
	f.refused(castIntent("hex:"+srd521.CohortAscendantStep, 0), "not available")

	s := sceneTable{ruledTable: ruledTable{f}, class: "warlock", names: map[string]uuid.UUID{"me": f.actor}}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(castIntent(entry, 0))
	if !p.Available || slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return strings.HasPrefix(c.ResourceID, "spell-slot") }) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview %+v", p)
	}
	has(t, strings.Join(p.Options, " "), "Ascendant Step: cast Levitate on yourself without a slot", "You rise into the air")
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, f.request(p, uuid.New())); err != engine.ErrActionRefresh {
		t.Fatalf("another target: %v", err)
	}
	high := slices.IndexFunc(p.Targets, func(t game.ActionTarget) bool { return t.Label == "20 feet up" })
	if high < 0 {
		t.Fatalf("heights %+v", p.Targets)
	}
	request := f.request(p, p.Targets[high].ID)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	cast := receiptAs[srd521.CohortCastReceipt](t, result)
	has(t, outcomes(cast), "you rise and hang 20 feet up in the air")
	if cast.SlotLevel != 2 || cast.SlotsBefore != 0 || cast.SlotsAfter != 0 || !slices.Contains(cast.SourceIDs, srd521.AscendantStepSource) {
		t.Fatalf("cast %+v", cast)
	}
	if c := s.concentrationOf(); c == nil || c.Spell != levitate {
		t.Fatalf("concentration %+v", c)
	}
	has(t, s.lifts(levitate+":"+srd521.FloatRise, 0, "10 feet up"), "you are now 10 feet up in the air")

	// Without the invocation the slotless casting is gone.
	f.spend(map[string]any{"invocations": []string{}})
	f.refused(castIntent(entry, 0), "not available")
}
