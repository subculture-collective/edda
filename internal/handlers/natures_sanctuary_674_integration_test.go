//go:build integration

package handlers_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// sanctuaryRuling is the GM's ruling of a ground point and who stands there.
func (f *featureTable) sanctuaryRuling(point uuid.UUID, distance, move int, ground bool, occupants ...uuid.UUID) {
	f.t.Helper()
	ruling := map[string]any{"profile": "natures-sanctuary-v1", "location_id": f.location(), "point_id": point, "point_distance_feet": distance, "move_feet": move, "on_ground": ground, "occupants": occupants}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_sanctuary}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(f.t, ruling))
}

// #674, #675: Nature's Sanctuary is raised for a Wild Shape use, covers the
// Druid's side inside it, moves with a Bonus Action and ends with the Druid.
func TestIntegrationNaturesSanctuary(t *testing.T) {
	f, skeleton := channelTable(t, "druid", 14, 10, srd521.CircleOfTheLand)
	raise := game.ActionIntent{Kind: combat.EncounterSanctuary}
	move := game.ActionIntent{Kind: combat.EncounterSanctuaryMove}
	f.refused(raise, "current Nature's Ward")
	f.spend(map[string]any{"subclass": srd521.CircleOfTheLand, "land": "arid"})
	f.refused(raise, "ruled by the GM")
	first, second := uuid.New(), uuid.New()
	f.sanctuaryRuling(first, 125, 0, true, f.actor, skeleton)
	f.refused(raise, "ruled by the GM")
	f.sanctuaryRuling(first, 100, 0, false, f.actor, skeleton)
	f.refused(raise, "ruled by the GM")
	// The foe stands in the Cube too; nothing says so.
	f.sanctuaryRuling(first, 100, 0, true, f.actor, skeleton, f.target)
	f.refused(move, "no Nature's Sanctuary to move")
	f.refused(game.ActionIntent{Kind: combat.EncounterSanctuary, EntryID: "move"}, "takes no entry")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(raise)
	text := strings.Join(p.Options, " ")
	if !p.Available || !containsCost(p.Costs, "magic-action", 1) || !containsCost(p.Costs, srd521.FeatureWildShape, 1) || !strings.Contains(text, "Bone guard") || strings.Contains(text, "Wolf") || !strings.Contains(text, "fire") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.SanctuaryReceipt](t, result)
	f.replays(request, result)
	if receipt.Mode != "raise" || receipt.Resistance != "fire" || receipt.UsesBefore-receipt.UsesAfter != 1 || len(receipt.Inside) != 2 || slices.Contains(receipt.Inside, "Wolf") || f.savedBuild().Features.WildShapeSpent != 1 {
		t.Fatalf("receipt %+v", receipt)
	}
	e := f.encounter()
	if e.Budget.Action || !e.InSanctuary(f.actor) || !e.InSanctuary(skeleton) || e.InSanctuary(f.target) {
		t.Fatalf("cube %+v", e.Sanctuary)
	}
	f.refused(raise, "action is already spent")

	// A new ruled point does nothing until the Cube is moved there.
	f.sanctuaryRuling(second, 100, 65, true, f.actor)
	f.refused(move, "at most 60 feet")
	f.sanctuaryRuling(second, 100, 30, true, f.actor)
	if !f.encounter().InSanctuary(skeleton) {
		t.Fatal("the ruling alone moved the Cube")
	}
	moved := receiptAs[srd521.SanctuaryReceipt](t, f.roll(f.request(f.previewIntent(move), uuid.Nil)))
	e = f.encounter()
	if moved.Mode != "move" || moved.UsesAfter != moved.UsesBefore || f.savedBuild().Features.WildShapeSpent != 1 || e.Budget.BonusAction || !e.InSanctuary(f.actor) || e.InSanctuary(skeleton) {
		t.Fatalf("move %+v %+v", moved, e.Sanctuary)
	}
	f.refused(move, "no new point")

	// Half Cover adds 2 to the Armor Class the Wolf rolls against: a total that
	// equals the Druid's own Armor Class now misses.
	ac := f.sheet().Defenses["armor-class"].Value
	ended := f.act(combat.EncounterEndTurn, "", uuid.Nil, ac-4)
	if want := fmt.Sprintf("Bite: miss (d20 %d + 4 = %d)", ac-4, ac); !strings.Contains(ended.Narrative, want) || !f.encounter().InSanctuary(f.actor) {
		t.Fatalf("AC %d narrative %s", ac, ended.Narrative)
	}
}

// A foe that attacks one of the Druid's allies in the Cube meets the same Half Cover, and
// the ally has the Resistance of the Druid's Nature's Ward (#674).
func TestIntegrationNaturesSanctuaryShieldsAnAlly(t *testing.T) {
	s := travelTable(t, "druid")
	s.spend(map[string]any{"subclass": srd521.CircleOfTheLand, "land": "arid"})
	s.meets("Mara")
	s.befriends(map[string]string{"Mara": "guard"})
	s.against(60, map[string]string{"Bram": "red-dragon-wyrmling"})
	s.sturdy("Bram", "Mara")
	s.spend(map[string]any{"fate_spent": true})
	// The guard's Armor Class is 16.
	has(t, s.round(10), "Bram attacks Mara: Rend: hit (d20 10 + 6 = 16), 20 damage total (14 slashing + 6 fire rolled).")
	raise := game.ActionIntent{Kind: combat.EncounterSanctuary}
	s.must(s.answer(s.form(game.SceneFormSubject(raise)), game.SceneAnswers{"distance_feet": {"30"}, "inside": {"Mara"}}))
	s.confirm(s.request(s.previewIntent(raise), uuid.Nil), 1)
	has(t, s.round(11), "Bram attacks Mara: Rend: miss (d20 11 + 6 = 17)")
	has(t, s.round(12), "Bram attacks Mara: Rend: hit (d20 12 + 6 = 18), 17 damage total (14 slashing + 6 fire rolled). Resistance to Fire damage (Nature's Sanctuary) halves 6 to 3")
}
