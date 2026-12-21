//go:build integration

package handlers_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationDaylight(t *testing.T) {
	f := newCoverage7Table(t, srd521.DarknessSpell, srd521.DaylightSpell)
	scene := f.location()
	f.ruleArea(srd521.DarknessSpell, 15, f.actor, f.target)
	rule := func(change map[string]any) {
		r := map[string]any{"profile": "daylight-v1", "location_id": scene, "hidden": false, "distance_feet": 30, "clear_path": true, "bright_ids": []uuid.UUID{f.actor}, "dim_ids": []uuid.UUID{f.target}}
		for k, v := range change {
			r[k] = v
		}
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_daylight_ruling}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, r))
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_scene_light}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, map[string]any{"profile": "scene-light-v1", "location_id": scene, "light": map[string]string{f.actor.String(): combat.LightDark, f.target.String(): combat.LightDark}}))
	lights := func(actor, target string) {
		t.Helper()
		e := f.encounter()
		if e.Light == nil || e.Light.Levels[f.actor] != actor || e.Light.Levels[f.target] != target {
			t.Fatalf("light %+v, want %s and %s", e.Light, actor, target)
		}
	}
	darkness := func(slot int) srd521.CohortCastReceipt {
		t.Helper()
		f.refill()
		return receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(srd521.DarknessSpell, slot), f.actor)))
	}
	daylight := func() srd521.CohortCastReceipt {
		t.Helper()
		f.refill()
		return receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(srd521.DaylightSpell, 3), f.actor)))
	}

	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(castIntent(srd521.DaylightSpell, 3), "needs a ruled point or unattended object")
	if r := darkness(3); r.After == nil || f.encounter().Zone == nil {
		t.Fatalf("slot 3 Darkness: %+v", r)
	}
	lights(combat.LightDark, combat.LightDark)
	f.endTurnAnyway()

	// Whether the two areas overlap is a fact somebody has to rule on.
	rule(nil)
	f.refused(castIntent(srd521.DaylightSpell, 3), "overlaps your Darkness")
	rule(map[string]any{"darkness_overlap": true})
	before := campaignSnapshot(t, f.campaign)
	preview := f.cast(srd521.DaylightSpell, 3)
	if !preview.Available || !slices.Contains(preview.Options, "Your Darkness overlaps the sunlight and is dispelled.") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", preview)
	}
	request := f.request(preview, f.actor)
	f.rollsBack(request, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	result := f.roll(request)
	cast := receiptAs[srd521.CohortCastReceipt](t, result)
	if cast.After != nil || f.encounter().Zone != nil || !strings.Contains(cast.Reason, "sunlight shines for 1 hour, Bright Light in a 60-foot radius and Dim Light 60 feet beyond") || !strings.Contains(cast.Reason, "your Darkness (level 3 slot) is dispelled") {
		t.Fatalf("Daylight: %+v, zone %+v", cast, f.encounter().Zone)
	}
	lights(combat.LightBright, combat.LightDim)
	f.replays(request, result)
	f.endTurnAnyway()

	// Darkness of level 3 or lower cast into live sunlight ends at once.
	if r := darkness(2); r.After != nil || f.encounter().Zone != nil || !strings.Contains(r.Reason, "your Daylight dispels it at once") {
		t.Fatalf("Darkness in Daylight: %+v, zone %+v", r, f.encounter().Zone)
	}
	f.endTurnAnyway()
	// A higher slot's Darkness stays, and recasting Daylight leaves it.
	if r := darkness(4); r.After == nil || f.encounter().Zone == nil {
		t.Fatalf("slot 4 Darkness: %+v", r)
	}
	f.endTurnAnyway()
	if r := daylight(); r.After == nil || f.encounter().Zone == nil || !strings.Contains(strings.Join(f.cast(srd521.DaylightSpell, 3).Options, " "), "level 4 slot, so it remains") {
		t.Fatalf("Daylight under slot 4 Darkness: %+v", r)
	}
	f.endTurnAnyway()

	// An object: not while it is carried, and no light while it is covered.
	facts := func(attended bool) map[string]any {
		return map[string]any{"profile": "object-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": scene, "hidden": false, "distance_feet": 30, "line_of_sight": true, "cover": "none", "armor_class": 10, "flammable": false, "attended": attended}
	}
	var object uuid.UUID
	f.must(testPool.QueryRow(context.Background(), `INSERT INTO npcs(campaign_id,name,hp,location_id,properties)VALUES($1,'Brass Bowl',1,$2,jsonb_build_object('srd521_object',$3::jsonb))RETURNING id`, f.campaign, scene, encodeJSON(t, facts(true))).Scan(&object))
	f.exec(`UPDATE session_logs SET npcs_involved=array_append(npcs_involved,$2) WHERE campaign_id=$1 AND turn_number=1`, f.campaign, object)
	rule(map[string]any{"object_id": object, "covered": false, "darkness_overlap": false})
	f.refused(castIntent(srd521.DaylightSpell, 3), "worn or carried")
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_object}',$2::jsonb) WHERE id=$1`, object, encodeJSON(t, facts(false)))
	if r := daylight(); !strings.Contains(r.Reason, "from Brass Bowl, 30 feet away") {
		t.Fatalf("object Daylight: %+v", r)
	}
	lights(combat.LightBright, combat.LightDim)
	f.endTurnAnyway()
	rule(map[string]any{"object_id": object, "covered": true, "darkness_overlap": false})
	f.endTurnAnyway()
	lights(combat.LightDark, combat.LightDark)
}
