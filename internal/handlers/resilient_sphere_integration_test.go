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

func TestIntegrationResilientSphereAdmission(t *testing.T) {
	id := srd521.ResilientSphereSpell
	f := newWizardCastTable(t, id)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_size}','"medium"') WHERE id=$1`, f.actor)
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,size}','"large"') WHERE id=$1`, f.target)
	var object uuid.UUID
	facts := map[string]any{"profile": "object-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": false, "distance_feet": 30, "line_of_sight": true, "cover": "none", "armor_class": 10, "flammable": false, "attended": false}
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO npcs(campaign_id,name,hp,location_id,properties) VALUES($1,'Jar',10,$2,jsonb_build_object('srd521_object',$3::jsonb)) RETURNING id`, f.campaign, f.location(), encodeJSON(t, facts)).Scan(&object))
	f.exec(`UPDATE session_logs SET npcs_involved=array_append(npcs_involved,$2) WHERE campaign_id=$1 AND turn_number=1`, f.campaign, object)
	offered := func(p *game.ActionPreview, id uuid.UUID) bool {
		return slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == id })
	}
	f.refused(castIntent(id, 3), "level 4")
	p := f.cast(id, 4)
	if !p.Available || offered(p, object) || !offered(p, f.target) || !offered(p, f.actor) {
		t.Fatalf("initial roster %+v", p)
	}
	e := f.featureEngine()
	if err := e.SetSphereObjectSize(t.Context(), f.campaign, uuid.New(), f.actor, object, "large"); err == nil {
		t.Fatal("foreign GM size")
	}
	f.must(e.SetSphereObjectSize(t.Context(), f.campaign, testUserID, f.actor, object, "huge"))
	if offered(f.cast(id, 4), object) {
		t.Fatal("Huge object was offered")
	}
	f.must(e.SetSphereObjectSize(t.Context(), f.campaign, testUserID, f.actor, object, "large"))
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_object,distance_feet}','31') WHERE id=$1`, object)
	if offered(f.cast(id, 4), object) {
		t.Fatal("31-ft object was offered")
	}
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_object,distance_feet}','30') WHERE id=$1`, object)
	for _, field := range []string{"verbal", "somatic", "focus"} {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'false') WHERE id=$1`, f.actor, field)
		if f.cast(id, 4).Available {
			t.Fatalf("missing %s accepted", field)
		}
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'true') WHERE id=$1`, f.actor, field)
	}
	before := campaignSnapshot(t, f.campaign)
	p = f.cast(id, 4)
	if !offered(p, object) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("actual object not offered or preview wrote %+v", p)
	}
	req := f.request(p, object)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	objectCast := receiptAs[srd521.CohortCastReceipt](t, result)
	if objectCast.After == nil || objectCast.After.ExpiresAt-objectCast.After.StartedAt != 60 || !slices.Equal(objectCast.After.RecipientIDs, []string{object.String()}) || objectCast.SlotsBefore-objectCast.SlotsAfter != 1 {
		t.Fatalf("object cast %+v", objectCast)
	}
	resisted := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(id, 4), f.target), 20))
	if resisted.After != nil || resisted.Before == nil || !strings.Contains(resisted.Results[0].Outcome, "not enclosed") {
		t.Fatalf("resisted %+v", resisted)
	}
	contained := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(id, 4), f.target), 1))
	if contained.After == nil || !slices.Equal(contained.After.RecipientIDs, []string{f.target.String()}) || !strings.Contains(contained.Results[0].Outcome, "enclosed") {
		t.Fatalf("contained %+v", contained)
	}
	willing := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(id, 5), f.actor)))
	if willing.After == nil || !slices.Equal(willing.After.RecipientIDs, []string{f.actor.String()}) ||
		willing.After.ExpiresAt-willing.After.StartedAt != 60 ||
		willing.Before == nil || !slices.Equal(willing.Before.RecipientIDs, []string{f.target.String()}) {
		t.Fatalf("willing creature replacement %+v", willing)
	}

}
