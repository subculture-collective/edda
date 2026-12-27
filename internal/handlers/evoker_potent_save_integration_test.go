//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationEvokerAcidSplashSuccessfulSave(t *testing.T) {
	for _, tt := range []struct {
		name, subclass string
		save, damage   int
		potent         bool
	}{
		{"Evoker successful save", srd521.Evoker, 20, 3, true},
		{"Evoker failed save", srd521.Evoker, 1, 7, false},
		{"Wizard successful save", "", 20, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newWizardCastTable(t)
			f.spend(map[string]any{"subclass": tt.subclass})
			ruled := map[string]any{"profile": "spell-area-v1", "location_id": f.location(), "hidden": false, "distance_feet": 5, "clear_path": true, "size_feet": 5, "creature_ids": []uuid.UUID{f.target}, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}}
			f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, map[string]any{srd521.AcidSplashSpell: ruled}))
			original := f.foeHP()
			before := campaignSnapshot(t, f.campaign)
			p := f.cast(srd521.AcidSplashSpell, 0)
			if !p.Available || strings.Contains(strings.Join(p.Options, " "), "Potent Cantrip") != (tt.subclass != "") || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("preview %+v", p)
			}
			req := f.request(p, f.actor)
			faces := []int{1, 2, 4, tt.save}
			var result *engine.TurnResult
			if tt.potent {
				f.rollsBack(req, faces, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"})
				req, result = f.races(req, faces...)
			} else {
				result = f.roll(req, faces...)
			}
			got := receiptAs[srd521.CohortCastReceipt](t, result)
			if got.SlotLevel != 0 || got.Total != 7 || !slices.Equal(got.Dice, faces[:3]) || f.foeHP() != original-tt.damage || slices.Contains(got.SourceIDs, srd521.EvokerPotentAttackSource) != tt.potent || strings.Contains(got.Results[0].Outcome, "Potent Cantrip") != tt.potent {
				t.Fatalf("wrong damage and receipt %+v before=%d after=%d", got, original, f.foeHP())
			}
			acted := campaignSnapshot(t, f.campaign)
			f.roll(req)
			if campaignSnapshot(t, f.campaign) != acted {
				t.Fatal("replay mutated")
			}
		})
	}
}

// The Evoker's cantrip is any cantrip, such as the Sacred Flame of an Acolyte's
// Magic Initiate: a creature that saves takes half of its damage.
func TestIntegrationEvokerHalvesABorrowedCantrip(t *testing.T) {
	e := createdSpecies(t, "wizard", "acolyte", "b", "human", "")
	e.levelled(2, "wizard", 6)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,feats}',(SELECT jsonb_agg(CASE WHEN feat->>'grant'='background' THEN jsonb_set(feat,'{magic_initiate,cantrips}','["sacred-flame","guidance"]') ELSE feat END) FROM jsonb_array_elements(stats#>'{srd521,features,feats}') feat)) WHERE id=$1`, e.mira)
	foe := e.creature("Bandit", 40, 30, "none")
	flame := func(faces ...int) srd521.CohortCastReceipt {
		e.dice.queue = faces
		defer func() { e.dice.queue = nil }()
		return e.cast(srd521.SacredFlameSpell, 0, foe)
	}
	if got := flame(20); got.Total != 0 || !strings.Contains(got.Results[0].Outcome, "no damage") {
		t.Fatalf("a level 2 Wizard: %+v", got)
	}
	e.levelled(3, "wizard", 6)
	got := flame(20, 7)
	if e.npcHP(foe) != 37 || !slices.Equal(got.Dice, []int{7}) || got.Total != 3 || !slices.Contains(got.SourceIDs, srd521.EvokerPotentAttackSource) || !strings.Contains(got.Results[0].Outcome, "succeeds on the Dexterity save: takes 3 radiant damage (Potent Cantrip: half") {
		t.Fatalf("an Evoker's Sacred Flame: %+v, %d HP", got, e.npcHP(foe))
	}
	if got = flame(1, 7); e.npcHP(foe) != 30 || got.Total != 7 || strings.Contains(got.Results[0].Outcome, "Potent Cantrip") {
		t.Fatalf("a failed save: %+v, %d HP", got, e.npcHP(foe))
	}
}
