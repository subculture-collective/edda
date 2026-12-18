//go:build integration

package handlers_test

import (
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"slices"
	"strings"
	"testing"
)

func TestIntegrationFamiliarTouchDelivery(t *testing.T) {
	f := newFamiliarCaster(t)
	f.spend(map[string]any{"spellbook": map[string]any{"cantrips": []string{"acid-splash", "chill-touch", "dancing-lights", "fire-bolt"}, "book": []string{"magic-missile", "shield", "sleep", "find-familiar", "protection-from-energy"}, "prepared": []string{"magic-missile", "shield", "find-familiar", "protection-from-energy"}}})
	f.familiarSpace(10, true)
	f.incense(10)
	f.confirmCast(f.castFamiliar("bat", 1))
	id := f.familiarID()
	f.openFoe()
	var target uuid.UUID
	facts := map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": false, "distance_feet": 100, "line_of_sight": true, "cover": "none", "willing": true}
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,experience,status,current_location_id,abilities) SELECT campaign_id,user_id,'Mira’s willing companion',jsonb_set(stats,'{srd521_spell_target}',$2::jsonb),hp,max_hp,level,experience,'active',current_location_id,abilities FROM player_characters WHERE id=$1 RETURNING id`, f.actor, encodeJSON(t, facts)).Scan(&target))
	start := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	f.roll(f.request(start, f.target), 18, 1, 10)
	touch := true
	distance := 101
	r := srd521.FamiliarTouchRuling{Profile: srd521.FamiliarTouchProfile, Scene: f.location(), Familiar: id, Target: target, Encounter: f.encounter().ID, At: f.clock(), Distance: &distance, Touch: &touch}
	entry := "protection-from-energy:familiar-touch-fire"
	intent := game.ActionIntent{Kind: srd521.SpellCast, EntryID: entry, SlotLevel: 3}
	f.refused(intent, "touch ruling")
	f.must(f.engine().SetFamiliarTouch(t.Context(), f.campaign, testUserID, f.actor, r))
	f.refused(intent, "100 feet")
	distance = 100
	f.must(f.engine().SetFamiliarTouch(t.Context(), f.campaign, testUserID, f.actor, r))
	p := f.previewIntent(intent)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != target || !slices.Contains(p.SourceIDs, srd521.FamiliarTouchSource) || !strings.Contains(strings.Join(p.Options, " "), "its own Reaction") {
		t.Fatalf("preview %+v", p)
	}
	slots := f.number(`SELECT COALESCE((stats#>>'{srd521,features,slots_spent,2}')::int,0) FROM player_characters WHERE id=$1`, f.actor)
	req := f.request(p, target)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	cast := receiptAs[srd521.CohortCastReceipt](t, result)
	f.replays(req, result)
	if !f.actor2(id).ReactionSpent || !f.encounter().Reaction.Available || f.number(`SELECT COALESCE((stats#>>'{srd521,features,slots_spent,2}')::int,0) FROM player_characters WHERE id=$1`, f.actor) != slots+1 || !slices.Contains(cast.SourceIDs, srd521.FamiliarTouchSource) || !strings.Contains(cast.Reason, "its own Reaction") {
		t.Fatalf("receipt %+v", cast)
	}
	effects, e := game.ProtectionResistances(t.Context(), testPool, f.campaign, target, f.clock())
	f.must(e)
	links, e := game.ReadCohortEffects(t.Context(), testPool, f.campaign, target, srd521.ProtectionFromEnergySpell, f.clock())
	f.must(e)
	if len(effects) != 1 || len(links) != 1 || links[0].CasterID != f.actor || len(links[0].Concentration.RecipientIDs) != 1 || links[0].Concentration.RecipientIDs[0] != target.String() {
		t.Fatalf("recipient %+v concentration %+v", effects, links)
	}
	f.refused(intent, "Reaction")
}
