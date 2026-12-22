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

// #702–#720: a casting Druid takes its next level through the shared
// confirmation. Level 2 to 3 adds the Circle of the Land, one prepared spell
// and the open Wild Shape forms, saved once.
func TestIntegrationDruidLevelThreeSavesItsRow(t *testing.T) {
	f := newResourceTable(t, "druid", 2, 10)
	held := []string{"guidance", "poison-spray", "cure-wounds", "detect-magic", "entangle", "faerie-fire", "animal-friendship"}
	casting := map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{"profile": srd521.DruidCastProfile, "isolated_entitlement": true, "spells": held, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,casting}',$2::jsonb),'{srd521,abilities,wisdom}','16') WHERE id=$1`, f.actor, encodeJSON(t, casting))
	advance := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry}
	}
	if f.previewIntent(advance("fixed")).Available {
		t.Fatal("advanced without the XP")
	}
	f.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, f.actor, classLevelXP[3])
	entry := "fixed"
	for _, g := range f.sheet().DruidLevelChoices {
		if g.Replace == nil {
			for _, id := range g.Options[:g.Count] {
				entry += "+" + g.Verb + "/" + id
			}
		}
	}
	if !strings.Contains(entry, "subclass/"+srd521.CircleOfTheLand) || !strings.Contains(entry, "form/") || !strings.Contains(entry, "spell/") {
		t.Fatalf("level 3 choices: %s", entry)
	}
	f.refused(advance("fixed"), "choose 1 for Druid subclass")
	f.refused(advance(entry+"+fury/"+srd521.ElementalFuryPotent), "only options offered")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(advance(entry))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Druid level 3 requires 900 XP") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, choiceStages...)
	request, result := f.races(request)
	f.replays(request, result)
	receipt := receiptAs[srd521.AdvancementReceipt](t, result)
	if receipt.ClassLevel != 3 || !strings.Contains(receipt.ClassChoices, "Druid subclass — "+srd521.CircleOfTheLand) || !strings.Contains(result.Narrative, "Druid level 3") {
		t.Fatalf("receipt: %+v %s", receipt, result.Narrative)
	}
	b := f.savedBuild()
	if b.Features.Subclass != srd521.CircleOfTheLand || !slices.Contains(b.Features.KnownForms, "wolf") || len(b.Casting.SpellCohort.Spells) != len(held)+1 {
		t.Fatalf("saved: %+v %v", b.Features, b.Casting.SpellCohort.Spells)
	}
	level := 0
	f.must(testPool.QueryRow(t.Context(), `SELECT level FROM player_characters WHERE id=$1`, f.actor).Scan(&level))
	if sheet := f.sheet(); level != 3 || len(sheet.DruidLevelChoices) != 0 || f.resources(sheet)["spell-slot-2"] != "2/2" {
		t.Fatalf("sheet: level %d %v", level, f.resources(sheet))
	}
}
