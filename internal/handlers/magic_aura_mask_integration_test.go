//go:build integration

package handlers_test

import (
	"encoding/json"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestIntegrationMagicAuraCreatureMask(t *testing.T) {
	f := newWizardCastTable(t, srd521.MagicAuraSpell, srd521.HoldPersonSpell)
	f.rosterFoe(srd521.FoeSkeleton)
	f.spellRuled(f.target)
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,willing}','true') WHERE id=$1`, f.target)
	en, ctx := f.featureEngine(), t.Context()
	entry := srd521.MagicAuraSpell + ":mask-as-humanoid"
	yes, no := true, false
	set := func(touch *bool) {
		f.must(en.SetMagicAuraTouch(ctx, f.campaign, testUserID, f.actor, game.MagicAuraTouchInput{Target: f.target, Kind: "creature", Touch: touch}))
	}
	actual := func() string {
		var raw []byte
		f.must(testPool.QueryRow(ctx, `SELECT properties->'srd521_target' FROM npcs WHERE id=$1`, f.target).Scan(&raw))
		m, err := game.RosterBlock(raw)
		f.must(err)
		return srd521.CreatureTypeOf(m.Type)
	}
	if actual() != "undead" {
		t.Fatal("not actual skeleton")
	}
	set(&no)
	f.refused(castIntent(entry, 2), "No authorized touch")
	set(&yes)
	f.refused(castIntent(srd521.MagicAuraSpell+":mask-as-undead", 2), "different creature type")
	f.refused(castIntent(srd521.MagicAuraSpell+":mask-as-vehicle", 2), "option")
	before := campaignSnapshot(t, f.campaign)
	p := f.cast(entry, 2)
	if !p.Available || strings.Contains(encodeJSON(t, p), "undead") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("mask preview %+v", p)
	}
	req := f.request(p, f.target)
	f.rollsBack(req, nil, append(slicesCloneStages(), [2]string{"npcs", "UPDATE"})...)
	req, result := f.races(req)
	f.replays(req, result)
	var leaked bool
	f.must(testPool.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM session_logs WHERE campaign_id=$1
		AND concat_ws(' ', player_input, llm_response, tool_calls::text) ILIKE '%mask-as-humanoid%'
	)`, f.campaign).Scan(&leaked))
	if leaked {
		t.Fatal("shared history disclosed the private type choice")
	}
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if r.SlotsBefore-r.SlotsAfter != 1 {
		t.Fatalf("spent %+v", r)
	}
	var raw []byte
	f.must(testPool.QueryRow(ctx, `SELECT properties#>ARRAY[$2::text,$3::text] FROM npcs WHERE id=$1`, f.target, game.MagicAuraKey, f.actor.String()).Scan(&raw))
	var mark srd521.MagicAura
	f.must(json.Unmarshal(raw, &mark))
	if mark.MaskType != "humanoid" || mark.Cast != req.ActionID.String() || !mark.Live(f.clock()) || mark.Live(f.clock()+86400) || actual() != "undead" {
		t.Fatalf("mask %+v", mark)
	}
	if apparent, err := game.MagicCreatureType(ctx, testPool, f.campaign, f.target, actual()); err != nil || apparent != "humanoid" {
		t.Fatalf("apparent %s %v", apparent, err)
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	p = f.cast(srd521.HoldPersonSpell, 2)
	if strings.Contains(encodeJSON(t, p), "mask-as") {
		t.Fatal("mask leaked during target preview")
	}
	held := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.target), 1))
	if len(held.Results) != 1 || !strings.Contains(strings.ToLower(held.Results[0].Outcome), "paralyzed") || actual() != "undead" {
		t.Fatalf("actual masked Hold Person %+v", held)
	}
}
