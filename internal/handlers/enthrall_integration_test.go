//go:build integration

package handlers_test

import (
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestIntegrationEnthrallPerception(t *testing.T) {
	f := newWarlockTable(t, 3, map[string]any{}, srd521.EnthrallSpell)
	f.openFoe()
	f.spellRuled(f.target)
	raw, err := os.ReadFile("../rules/srd521/testdata/fighter1.json")
	f.must(err)
	var stats map[string]any
	f.must(json.Unmarshal(raw, &stats))
	stats["srd521"].(map[string]any)["abilities"].(map[string]any)["wisdom"] = 16
	raw = []byte(encodeJSON(t, stats))
	base, err := srd521.Project(raw, 1, 12, 12, 0)
	f.must(err)
	if base.PassivePerception.Value.Value != 15 {
		t.Fatalf("baseline %+v", base.PassivePerception)
	}
	mk := func(name string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,status,abilities,current_location_id)VALUES($1,$2,$3,$4,12,12,1,'active','[]',$5)RETURNING id`, f.campaign, testUserID, name, raw, f.location()).Scan(&id))
		return id
	}
	first, second, third := mk("Affected"), mk("Saved"), mk("Out of range")
	facts := func(id uuid.UUID, dist int, see bool) {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, id, encodeJSON(t, map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": false, "distance_feet": dist, "line_of_sight": see, "cover": "none", "willing": false}))
	}
	facts(first, 60, true)
	facts(second, 10, true)
	facts(third, 61, true)
	sheet := func(actor uuid.UUID) *srd521.CharacterSheet {
		pcs, err := statedb.New(testPool).GetPlayerCharacterByCampaign(t.Context(), dbutil.ToPgtype(f.campaign))
		f.must(err)
		for _, pc := range pcs {
			if dbutil.FromPgtype(pc.ID) == actor {
				s, err := game.ProjectCharacterSheet(t.Context(), testPool, pc)
				f.must(err)
				return s
			}
		}
		t.Fatal("missing actor")
		return nil
	}
	preview := func(actor uuid.UUID, skill string) *game.ActionPreview {
		c, pc, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, actor, testUserID, false)
		f.must(err)
		p, err := game.PrepareStoredAction(t.Context(), testPool, c, pc, game.ActionIntent{ActorID: actor, Kind: srd521.AbilityCheck, Ability: "wisdom", Skill: skill}, false)
		f.must(err)
		return p.Preview
	}
	cast := castIntent(srd521.EnthrallSpell, 2)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,focus}','false')WHERE id=$1`, f.actor)
	p := f.previewIntent(cast)
	if !p.Available || len(p.Targets) != 3 || !slices.ContainsFunc(p.Targets, func(x game.ActionTarget) bool { return x.ID == f.target }) {
		t.Fatalf("preview %+v", p)
	}
	req := f.request(p, uuid.Nil)
	req.TargetIDs = []uuid.UUID{first, second}
	f.rollsBack(req, []int{1, 20}, actionStages...)
	req, result := f.races(req, 1, 20)
	f.replays(req, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(r.EnthrallSaves) != 2 || r.EnthrallSaves[0].Success || !r.EnthrallSaves[1].Success || len(r.After.RecipientIDs) != 1 || r.After.RecipientIDs[0] != first.String() || r.After.ExpiresAt-r.After.StartedAt != 60 {
		t.Fatalf("cast %+v", r)
	}
	if got := sheet(first); got.PassivePerception.Value.Value != 5 || got.Skills["perception"].Value != -5 {
		t.Fatalf("passive %+v", got.PassivePerception)
	}
	if got := sheet(second); got.PassivePerception.Value.Value != 15 {
		t.Fatal("successful target affected")
	}
	p = preview(first, "perception")
	if !p.Available || p.Modifier.Value != -5 || !strings.Contains(strings.Join(p.Options, " "), "Enthrall") {
		t.Fatalf("active preview %+v", p)
	}
	cr := receiptAs[srd521.CheckReceipt](t, f.roll(f.request(p, uuid.Nil), 10))
	if cr.Total != 5 {
		t.Fatalf("check %+v", cr)
	}
	pp := preview(first, "insight")
	if !pp.Available || pp.Modifier.Value != base.Skills["insight"].Value {
		t.Fatalf("other wisdom check %+v", pp)
	}
	if c, err := srd521.DecodeConditions(func() []byte {
		var b []byte
		f.must(testPool.QueryRow(t.Context(), `SELECT stats FROM player_characters WHERE id=$1`, first).Scan(&b))
		return b
	}()); err != nil || c.Has(srd521.ConditionCharmed) {
		t.Fatal("invented Charmed")
	}
	f.act(srd521.EndConcentration, "", uuid.Nil)
	if got := sheet(first); got.PassivePerception.Value.Value != 15 {
		t.Fatal("ending")
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	p = f.previewIntent(cast)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.target {
		t.Fatalf("fighting target %+v", p)
	}
	req = f.request(p, uuid.Nil)
	req.TargetIDs = []uuid.UUID{f.target}
	r = receiptAs[srd521.CohortCastReceipt](t, f.roll(req))
	if !r.EnthrallSaves[0].Automatic || !r.EnthrallSaves[0].Success || len(r.After.RecipientIDs) != 0 {
		t.Fatalf("auto success %+v", r)
	}
}
