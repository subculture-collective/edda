//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func knockObject(t *testing.T, f *featureTable, access []string, arcane bool) string {
	t.Helper()
	id := f.target
	facts := map[string]any{
		"profile": "object-v1", "actor_ids": []string{f.actor.String()},
		"location_id": f.location(), "hidden": false, "distance_feet": 60,
		"line_of_sight": true, "cover": "none", "armor_class": 10,
		"flammable": false, "attended": false, "access_preventers": access,
		"arcane_lock": arcane,
	}
	f.exec(`UPDATE npcs SET properties=jsonb_build_object('srd521_object',$2::jsonb) WHERE id=$1`, id, encodeJSON(t, facts))
	return id.String()
}

func TestIntegrationKnock(t *testing.T) {
	f := newCoverage7Table(t, srd521.KnockSpell)
	locked := knockObject(t, f, []string{"locked", "barred"}, false)
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_object,line_of_sight}','false') WHERE id=$1`, f.target)
	if p := f.cast("knock", 2); p.Available || !strings.Contains(p.Reason, "sk the storyteller") {
		t.Fatal("offered an unseen lock")
	}
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_object,line_of_sight}','true') WHERE id=$1`, f.target)
	p := f.cast("knock", 2)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID.String() != locked || !strings.Contains(strings.Join(p.Options, " "), "300 feet from the target") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, p.Targets[0].ID)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if f.slotSpent(2) != 1 || len(r.Results) != 1 || !strings.Contains(r.Results[0].Outcome, "audible up to 300 feet") || f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND properties#>>'{srd521_object,access_preventers,0}'='unlocked' AND properties#>>'{srd521_object,access_preventers,1}'='barred'`, p.Targets[0].ID) != 1 {
		t.Fatalf("receipt or object: %+v", r)
	}

	arcane := knockObject(t, f, []string{"locked"}, true)
	p = f.cast("knock", 2)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID.String() != arcane {
		t.Fatalf("arcane preview: %+v arcane=%d", p, f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND properties#>>'{srd521_object,arcane_lock}'='true'`, f.target))
	}
	f.roll(f.request(p, p.Targets[0].ID))
	if f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND properties#>>'{srd521_object,arcane_lock}'='true' AND (properties#>>'{srd521_object,arcane_lock_suppressed_until}')::int=$2`, p.Targets[0].ID, f.clock()+game.KnockSuppressionSeconds) != 1 {
		t.Fatal("Knock did not suppress the Arcane Lock without removing it")
	}
	if p = f.cast("knock", 2); !p.Available || len(p.Targets) != 1 {
		t.Fatalf("remaining mundane lock was not offered: %+v", p)
	}
	f.roll(f.request(p, f.target))
	if p = f.cast("knock", 3); p.Available || !strings.Contains(p.Reason, "sk the storyteller") {
		t.Fatal("suppressed Arcane Lock remained available")
	}
	f.exec(`UPDATE campaign_time SET minute=minute+10 WHERE campaign_id=$1`, f.campaign)
	if p = f.cast("knock", 3); !p.Available || len(p.Targets) != 1 {
		t.Fatalf("Arcane Lock was not available when its suppression expired: %+v", p)
	}
}
