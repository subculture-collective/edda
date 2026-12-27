//go:build integration

package handlers_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// #2357 I16: a Belt of Dwarvenkind rolls for its wearer's beard at each dawn while
// they are attuned to it.
func TestIntegrationBeltOfDwarvenkindBeard(t *testing.T) {
	f := newThiefTable(t, 5, false)
	f.exec(`UPDATE campaign_time SET day=3,hour=12,minute=0,second=0 WHERE campaign_id=$1`, f.campaign)
	belt := f.ring(srd521.BeltOfDwarvenkindID)
	look := game.ActionIntent{Kind: srd521.AbilityCheck, Skill: "perception", Ability: "wisdom"}
	f.exec(`UPDATE campaign_time SET hour=23,minute=0,second=0 WHERE campaign_id=$1`, f.campaign)
	f.roll(f.request(f.previewIntent(look), uuid.Nil), 10)

	request := f.request(f.previewIntent(game.ActionIntent{Kind: srd521.LongRest}), uuid.Nil)
	f.rollsBack(request, []int{50}, [2]string{"items", "UPDATE"}, [2]string{"campaign_time", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	request, result := f.races(request, 50)
	f.replays(request, result)
	if !strings.Contains(result.Narrative, "By dawn the Belt of Dwarvenkind has grown") || !strings.Contains(f.itemProperty(belt, srd521.ItemRechargedKey), "dawn:4") {
		t.Fatalf("a roll of 50: %s", result.Narrative)
	}
	for _, key := range []string{srd521.ItemDawnsKey, srd521.ItemRechargedKey} {
		if strings.Contains(f.characterBody(), key) {
			t.Errorf("the player sees %s", key)
		}
	}

	// The storyteller passes two dawns: both are rolled with the next action, once.
	f.advance(48, 0)
	if r := f.roll(f.request(f.previewIntent(look), uuid.Nil), 10, 51, 100); strings.Contains(r.Narrative, "beard") {
		t.Fatalf("rolls of 51 and 100: %s", r.Narrative)
	}
	f.roll(f.request(f.previewIntent(look), uuid.Nil), 10)
}

// Items regain their charges for the dawns the storyteller passes too, but not
// for one on a plane without a dawn.
func TestIntegrationStoryDawnsRechargeItems(t *testing.T) {
	f := newWizardCastTable(t)
	f.exec(`UPDATE campaign_time SET day=1,hour=12,minute=0,second=0 WHERE campaign_id=$1`, f.campaign)
	wand := f.chargedWand(srd521.WandOfFearID, 0)
	look := game.ActionIntent{Kind: srd521.AbilityCheck, Skill: "perception", Ability: "wisdom"}
	act := func(faces ...int) {
		t.Helper()
		f.roll(f.request(f.previewIntent(look), uuid.Nil), append([]int{10}, faces...)...)
	}
	paid := func() string { return f.itemProperty(wand, srd521.ItemDawnsKey) }
	act()
	if f.charges(wand) != 0 || paid() != strconv.Itoa(f.clock()) {
		t.Fatalf("no dawn has passed: %d charges, paid to %s", f.charges(wand), paid())
	}
	f.advance(24, 0)
	act(2)
	if f.charges(wand) != 3 {
		t.Fatalf("a dawn the storyteller passed gave %d charges", f.charges(wand))
	}
	act()

	f.must(f.featureEngine().SetMissileDawn(t.Context(), f.campaign, testUserID, game.MissileDawn{ID: uuid.New()}))
	f.advance(24, 0)
	act()
	f.must(f.featureEngine().SetMissileDawn(t.Context(), f.campaign, testUserID, game.MissileDawn{ID: uuid.New(), PlaneHasDawn: true}))
	f.advance(1, 0)
	act()
	if f.charges(wand) != 3 || paid() != strconv.Itoa(f.clock()-3600) {
		t.Fatalf("a day without a dawn: %d charges, paid to %s at %d", f.charges(wand), paid(), f.clock())
	}
}

// #1148: the Wand of Magic Detection regains 1d3 charges with whatever its owner
// does after a dawn. On a plane without one it regains nothing until the moment the
// campaign's owner sets, and then once.
func TestIntegrationWandOfMagicDetectionWithoutADawn(t *testing.T) {
	f := newThiefTable(t, 13, true)
	f.exec(`UPDATE campaign_time SET day=1,hour=12,minute=0,second=0 WHERE campaign_id=$1`, f.campaign)
	wand := f.item("Wand of Magic Detection", `{"srd521_id":"wand-of-magic-detection","srd521_charges":0}`, true)
	charges := func() string { return f.itemProperty(wand, srd521.ItemChargesKey) }
	look := game.ActionIntent{Kind: srd521.AbilityCheck, Skill: "perception", Ability: "wisdom"}
	act := func(faces ...int) string {
		t.Helper()
		return f.roll(f.request(f.previewIntent(look), uuid.Nil), append([]int{10}, faces...)...).Narrative
	}
	act()
	f.advance(24, 0)
	if text := act(1); !strings.Contains(text, "Wand of Magic Detection regains 1 charge (0 to 1).") || charges() != "1" {
		t.Fatalf("a dawn the storyteller passed: %s charges, %s", charges(), text)
	}

	rules := func(at int) {
		t.Helper()
		f.must(f.featureEngine().SetMissileDawn(t.Context(), f.campaign, testUserID, game.MissileDawn{ID: uuid.New(), At: at}))
	}
	rules(0)
	f.advance(48, 0)
	if text := act(); strings.Contains(text, "regains") || charges() != "1" {
		t.Fatalf("no dawn here: %s charges, %s", charges(), text)
	}
	rules(f.clock() + 3600)
	f.advance(2, 0)
	if text := act(2); !strings.Contains(text, "regains 2 charges (1 to 3).") || charges() != "3" {
		t.Fatalf("the owner's recharge: %s charges, %s", charges(), text)
	}
	f.exec(`UPDATE items SET properties=properties||'{"srd521_charges":0}' WHERE id=$1`, wand)
	f.advance(48, 0)
	if act(); charges() != "0" {
		t.Fatalf("the recharge came again: %s", charges())
	}
	if body := f.characterBody(); strings.Contains(body, srd521.ItemRechargedKey) || strings.Contains(body, srd521.ItemDawnsKey) {
		t.Error("the player sees when the wand was recharged")
	}
}
