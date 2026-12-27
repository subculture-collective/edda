//go:build integration

package handlers_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// Burst of Ingenuity (#1688): the Sphinx of Wonder adds 2 to its Warlock's
// ability check or save within 30 feet, twice a day, and the uses come back
// only when the sphinx itself completes a Long Rest.
func TestIntegrationBurstOfIngenuity(t *testing.T) {
	f := newWarlockTable(t, 3, map[string]any{}, "eldritch-blast", "chill-touch", "hex")
	f.roll(f.request(f.previewIntent(warlockChoice("invocation/"+srd521.FeaturePactOfTheChain)), uuid.Nil))
	save := game.ActionIntent{Kind: srd521.SavingThrow, Ability: "wisdom", EntryID: srd521.BurstEntry}
	f.refused(save, "Sphinx of Wonder familiar within 30 feet")
	f.familiarSpace(10, true)
	f.incense(10)
	f.confirmCast(f.previewIntent(familiarIntent(srd521.FindFamiliarSpell+":"+srd521.ChainCastPrefix+srd521.SphinxForm, 0)))
	id := f.familiarID()
	distance := func(feet int) {
		f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,distance_feet}',to_jsonb($2::int)) WHERE id=$1`, id, feet)
	}
	uses := func() int {
		return f.number(`SELECT COALESCE(jsonb_array_length(properties->'`+srd521.BurstKey+`'->'spent_at'),0) FROM npcs WHERE id=$1`, id)
	}

	distance(31)
	f.refused(save, "within 30 feet")
	distance(30)
	preview := f.previewIntent(save)
	if !preview.Available || uses() != 0 {
		t.Fatalf("preview spent or refused: %+v uses %d", preview, uses())
	}
	request := f.request(preview, f.actor)
	first := f.roll(request, 9)
	if uses() != 1 || !strings.Contains(first.Narrative, "Burst of Ingenuity added 2") {
		t.Fatalf("first use: %d %s", uses(), first.Narrative)
	}
	// A retry of the same action returns the saved result and spends nothing.
	if again := f.roll(request); again.Narrative != first.Narrative || uses() != 1 {
		t.Fatalf("retry: %d %s", uses(), again.Narrative)
	}
	// A preview made before a use is stale after it.
	stale := f.request(f.previewIntent(save), f.actor)
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.AbilityCheck, Skill: "arcana", EntryID: srd521.BurstEntry}), uuid.Nil), 9)
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, stale); err == nil || uses() != 2 {
		t.Fatalf("stale: %v uses %d", err, uses())
	}
	f.refused(save, "used Burst of Ingenuity twice")
	// The Warlock's own rest returns nothing; only the sphinx's does.
	f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,2,3,46,40) ON CONFLICT(campaign_id) DO UPDATE SET day=2,hour=3,minute=46,second=40`, f.campaign)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_long_rest}','{"completed_at":100000}') WHERE id=$1`, f.actor)
	f.refused(save, "used Burst of Ingenuity twice")
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{`+srd521.CreatureLongRestKey+`}',$2::jsonb) WHERE id=$1`, id, fmt.Sprintf(`{"completed_at":%d}`, 100_000))
	// A declared save takes the use too.
	f.declare(`{"id":"gas","ability":"dexterity","dc":14,"dc_known":true,"on_success":"half","dice_count":1,"die_sides":6,"damage_type":"poison"}`)
	declared := f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "gas" + srd521.BurstSuffix}), uuid.Nil), 2, 19)
	if uses() != 1 || !strings.Contains(declared.Narrative, "Burst of Ingenuity added 2") {
		t.Fatalf("declared save: %d %s", uses(), declared.Narrative)
	}
	// A Long Rest that the two take together is the sphinx's own too.
	f.roll(f.request(f.previewIntent(save), f.actor), 9)
	f.refused(save, "used Burst of Ingenuity twice")
	f.exec(`UPDATE campaign_time SET day=day+1 WHERE campaign_id=$1`, f.campaign)
	f.refused(save, "used Burst of Ingenuity twice")
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.LongRest}), uuid.Nil))
	f.roll(f.request(f.previewIntent(save), f.actor), 9)
	if uses() != 1 {
		t.Fatalf("after the rest: %d uses", uses())
	}
}
