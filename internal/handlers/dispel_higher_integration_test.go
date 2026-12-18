//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationPaladinDispelRollsSeparatelyAndUpcasts(t *testing.T) {
	f := newResourceTable(t, "paladin", 13, 16)
	f.entitlePaladinCasting(srd521.DispelMagicLow)
	e := &circleEnv{t: t, campaign: f.campaign, location: f.location(), mira: f.actor, dice: &cohortDice{face: 3}}
	makeCaster := func(class, profile, spell string, hp int) uuid.UUID {
		t.Helper()
		stats := e.encode(map[string]any{"srd521": map[string]any{
			"class": class, "fighting_style": "", "skills": []string{"athletics", "arcana"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": 7,
			"abilities": map[string]int{"strength": 16, "dexterity": 14, "constitution": 14, "intelligence": 10, "wisdom": 16, "charisma": 16},
			"features":  map[string]any{"profile": srd521.FeatureFixtureProfile, "isolated_entitlement": true, "armor_class": 14},
			"casting":   map[string]any{"verbal": true, "somatic": true, "focus": true, "spell_cohort": map[string]any{"profile": profile, "isolated_entitlement": true, "spells": []string{spell}, "slots": make([]int, 9)}},
		}})
		return e.character(class, []byte(stats), 7, hp, classLevelXP[7])
	}
	sorcerer := makeCaster("sorcerer", srd521.ArcaneCastProfile, srd521.GreaterInvisibilitySpell, 44)
	druid := makeCaster("druid", srd521.DruidCastProfile, srd521.StoneskinSpell, 52)
	facts := e.targetRuling(0, "none", true)
	facts["actor_ids"] = []uuid.UUID{sorcerer, druid}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, f.actor, e.encode(facts))
	e.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties,quantity) VALUES($1,$2,'Diamond dust','misc','common',jsonb_build_object('srd521_id',$3::text,'value_gp',100),1)`, f.campaign, druid, srd521.RestorationDustID)
	castSource := func(actor uuid.UUID, id string) engine.PreparedAction {
		t.Helper()
		request := e.request(game.ActionIntent{ActorID: actor, Kind: srd521.SpellCast, EntryID: id, SlotLevel: 4}, f.actor)
		cast := receiptAs[srd521.CohortCastReceipt](t, e.confirm(request))
		if cast.After == nil || cast.After.CastSlotLevel != 4 || !slices.Equal(cast.After.RecipientIDs, []string{f.actor.String()}) {
			t.Fatalf("source did not prove its target and slot level: %+v", cast)
		}
		return request
	}
	invisible := castSource(sorcerer, srd521.GreaterInvisibilitySpell)
	stone := castSource(druid, srd521.StoneskinSpell)
	issued := map[string]bool{invisible.ActionID.String(): true, stone.ActionID.String(): true}
	before := campaignSnapshot(t, f.campaign)
	p := f.cast(srd521.DispelMagicLow, 3)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-3", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("inert Charisma cast preview: %+v", p)
	}
	request := f.request(p, f.actor)
	f.rollsBack(request, []int{10, 11}, actionStages...)
	request, result := f.races(request, 10, 11)
	f.replays(request, result)
	c := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(c.DispelChecks) != 2 || len(c.Dispelled) != 1 || c.SlotLevel != 3 || c.SlotsAfter+1 != c.SlotsBefore {
		t.Fatalf("missing separate d20 checks or paid slot: %+v", c)
	}
	for i, check := range c.DispelChecks {
		wants := []string{"failure", "success"}
		if !issued[check.CastID] || check.Check.Ability != "charisma" || check.Check.DC != nil ||
			len(check.Check.Dice) != 1 || check.Check.Dice[0].Value != 10+i ||
			check.Check.Modifier.Value != 3 || check.Check.Outcome != wants[i] {
			t.Fatalf("ability and hidden threshold receipt: %+v", check)
		}
	}
	if c.Dispelled[0].CastID != c.DispelChecks[1].CastID || c.DispelChecks[0].CastID == c.DispelChecks[1].CastID {
		t.Fatal("ended the wrong cast")
	}
	p = f.cast(srd521.DispelMagicLow, 4)
	auto := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.actor)))
	if len(auto.DispelChecks) != 0 || auto.SlotLevel != 4 || auto.SlotsAfter+1 != auto.SlotsBefore ||
		len(auto.Dispelled) != 1 || auto.Dispelled[0].CastID != c.DispelChecks[0].CastID {
		t.Fatalf("upcast used a check or wrong target: %+v", auto)
	}
	// Check result details never expose the target's slot or the internal DC.
	public, err := json.Marshal(c.DispelChecks)
	f.must(err)
	if strings.Contains(string(public), "cast_slot_level") || strings.Contains(string(public), `"dc"`) {
		t.Fatalf("private thresholds exposed: %s", public)
	}
}
