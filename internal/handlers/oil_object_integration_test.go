//go:build integration

package handlers_test

import (
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"slices"
	"strings"
	"testing"
)

func TestIntegrationOilDouseObject(t *testing.T) {
	f := newSorcererTable(t, 1)
	f.entitleCasting([]string{srd521.FireBoltSpell}, nil)
	prepareOilFoe(f, 20)
	location := f.location()
	bottle := func(name string, feet int, agreed bool) uuid.UUID {
		facts := map[string]any{"profile": "object-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": location, "hidden": false, "distance_feet": feet, "line_of_sight": true, "cover": "none", "armor_class": 13, "flammable": false, "attended": false, "magical": false}
		var id uuid.UUID
		f.must(testPool.QueryRow(t.Context(), `INSERT INTO npcs(campaign_id,name,hp,alive,location_id,properties) VALUES($1,$2,1,true,$3,$4::jsonb) RETURNING id`, f.campaign, name, location, encodeJSON(t, map[string]any{"srd521_object": facts})).Scan(&id))
		f.exec(`UPDATE session_logs SET npcs_involved=array_append(COALESCE(npcs_involved,'{}'::uuid[]),$2) WHERE campaign_id=$1`, f.campaign, id)
		if agreed {
			f.must(f.featureEngine().DeclareGlassBottle(t.Context(), f.campaign, testUserID, game.GlassBottleDeclaration{Actor: f.actor, Object: id, Location: location, Profile: game.GlassBottleProfile}))
		}
		return id
	}
	wet, dry := bottle("Wet bottle", 20, true), bottle("Dry bottle", 20, true)
	far := bottle("Too far", 21, true)
	unagreed := bottle("Unagreed", 10, false)
	oil := oilStack(f)
	intent := game.ActionIntent{Kind: srd521.OilDouse, EntryID: oil.String()}
	f.refused(intent, "ordinary Attack")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	p := f.previewIntent(intent)
	has := func(p *game.ActionPreview, id uuid.UUID) bool {
		return slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == id })
	}
	if !p.Available || !has(p, wet) || !has(p, dry) || !has(p, f.target) || has(p, far) || has(p, unagreed) || !strings.Contains(strings.Join(p.Options, " "), "automatically fails") {
		t.Fatal(p)
	}
	hp := func(id uuid.UUID) int {
		return f.number(`SELECT (properties#>>'{srd521_agreed_glass_bottle,hp}')::int FROM npcs WHERE id=$1`, id)
	}
	before := campaignSnapshot(t, f.campaign)
	req := f.request(p, wet)
	bad := req
	bad.ActionID = uuid.New()
	bad.TargetID = unagreed
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, bad); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatal(err)
	}
	if campaignSnapshot(t, f.campaign) != before {
		t.Fatal("invalid target wrote")
	}
	f.rollsBack(req, nil, [2]string{"items", "UPDATE"}, [2]string{"npcs", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
	winner, result := f.races(req)
	f.replays(winner, result)
	r := receiptAs[srd521.OilDouseReceipt](t, result)
	if !r.Coated || !r.Save.Auto || r.Save.Success || r.Save.DC != 12 || len(r.Save.Dice) != 0 || r.QuantityBefore != 3 || r.QuantityAfter != 2 || r.ExpiresAt != f.clock()+60 || hp(wet) != 2 {
		t.Fatal(r)
	}
	if enc := f.encounter(); enc.Budget.Action || !enc.Budget.BonusAction || enc.Budget.AttackRolled {
		t.Fatal(enc.Budget)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil)
	// An actual miss does not damage the object or apply Oil.
	cast := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(srd521.FireBoltSpell, 0), wet), 1))
	if hp(wet) != 2 || strings.Contains(cast.Results[0].Outcome, "Burning Oil") {
		t.Fatal(cast)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil)
	fire := f.request(f.cast(srd521.FireBoltSpell, 0), wet)
	f.rollsBack(fire, []int{15, 1}, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	fw, res := f.races(fire, 15, 1)
	f.replays(fw, res)
	cast = receiptAs[srd521.CohortCastReceipt](t, res)
	if hp(wet) != 0 || !strings.Contains(cast.Results[0].Outcome, "Burning Oil adds 5 Fire damage") || !strings.Contains(cast.Results[0].Outcome, "Glass Bottle breaks") || !slices.Contains(cast.SourceIDs, srd521.OilDouseIdentity) {
		t.Fatal(cast)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil)
	p = f.previewIntent(intent)
	if has(p, wet) || !has(p, dry) {
		t.Fatal("destroyed object offered", p)
	}
	r = receiptAs[srd521.OilDouseReceipt](t, f.roll(f.request(p, dry)))
	if !r.Coated || !r.Save.Auto || hp(dry) != 2 {
		t.Fatal(r)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil)
	at := r.ExpiresAt
	f.exec(`UPDATE campaign_time SET day=$2,hour=$3,minute=$4,second=$5 WHERE campaign_id=$1`, f.campaign, at/86400+1, at%86400/3600, at%3600/60, at%60)
	cast = receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(srd521.FireBoltSpell, 0), dry), 15, 1))
	if hp(dry) != 1 || strings.Contains(cast.Results[0].Outcome, "Burning Oil") || slices.Contains(cast.SourceIDs, srd521.OilDouseIdentity) {
		t.Fatal(cast)
	}
}
