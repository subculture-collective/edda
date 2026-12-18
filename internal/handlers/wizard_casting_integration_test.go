//go:build integration

package handlers_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func wizardMixedTable(t *testing.T, own int) *featureTable {
	t.Helper()
	f := newResourceTable(t, "fighter", 4, 10)
	classes := []srd521.ClassLevel{{Class: "fighter", Level: 4}}
	entry := map[string]any{"class": "wizard", "wizard_spellbook": wizardRowBook(own)}
	if own >= 2 {
		classes = append(classes, srd521.ClassLevel{Class: "wizard", Level: own - 1})
		entry["wizard_scholar"] = "arcana"
	}
	if own == 3 {
		entry["wizard_subclass"] = srd521.Evoker
	}
	multi := map[string]any{"profile": srd521.MulticlassProfile, "isolated_entitlement": true, "classes": classes, "enter": entry}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(jsonb_set(stats #- '{srd521,features}','{srd521,multiclass}',$2::jsonb),'{srd521,abilities,intelligence}','16'),'{srd521,hit_dice}',to_jsonb($3::int)),level=$3,max_hp=$4,hp=1,experience=$5 WHERE id=$1`, f.actor, encodeJSON(t, multi), 3+own, 36+(own-1)*6, classLevelXP[4+own])
	f.entitleCasting(nil, nil)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,focus}','false') WHERE id=$1`, f.actor)
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	return f
}

func TestIntegrationWizardMulticlassCasting(t *testing.T) {
	for own := 1; own <= 3; own++ {
		t.Run(fmt.Sprintf("Wizard%d", own), func(t *testing.T) {
			f := wizardMixedTable(t, own)
			if f.cast("mage-armor", 1).Available {
				t.Fatal("unconfirmed book granted casting")
			}
			r := confirmWizardRow(t, f, "fixed")
			sheet := f.sheet()
			if r.ClassLevel != own || r.LevelAfter != 4+own || r.HPGain != 6 || sheet.WizardLevel != own || sheet.Spellcasting == nil || sheet.Spellcasting.Ability != "intelligence" || srd521.SpellSaveDC(sheet) != 14 || sheet.Proficiency.Value != 3 || srd521.CastSlotsLeft(sheet, 1) != srd521.FullCasterSlots(own)[0] || sheet.Spellbook.PreparedMax != srd521.WizardPreparedCount(own) {
				t.Fatalf("Wizard %d of %d cast projection %+v", own, 4+own, r)
			}
			spell, _ := srd521.CohortSpellByID(srd521.FireBoltSpell)
			attack, err := srd521.ResolveSpellAttack(sheet, spell, 4+own, 15, srd521.IncomingAttack{}, &castingDice{})
			f.must(err)
			if attack.Modifier.Value != 6 || srd521.EvokerPotentAttackEligible(sheet, spell) != (own == 3) {
				t.Fatalf("spell attack %+v", attack)
			}
			f.openFoe()
			f.spellRuled(f.target)
			ruled := map[string]any{"profile": "spell-area-v1", "location_id": f.location(), "hidden": false, "distance_feet": 5, "clear_path": true, "size_feet": 5, "creature_ids": []uuid.UUID{f.target}, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}}
			f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, map[string]any{srd521.AcidSplashSpell: ruled}))
			hp := f.foeHP()
			p := f.cast(srd521.AcidSplashSpell, 0)
			if !p.Available {
				t.Fatal(p.Reason)
			}
			req := f.request(p, f.actor)
			result := f.roll(req, 2, 4, 20)
			f.replays(req, result)
			want := 0
			if own == 3 {
				want = 3
			}
			if f.foeHP() != hp-want {
				t.Fatalf("Potent Cantrip damage %d want %d", hp-f.foeHP(), want)
			}
		})
	}
}

func TestIntegrationWizardOwnBookFocus(t *testing.T) {
	f := wizardMixedTable(t, 1)
	confirmWizardRow(t, f, "fixed")
	id := uuid.New()
	f.exec(`INSERT INTO items(id,campaign_id,player_character_id,name,item_type,rarity,properties,equipped,quantity)
 VALUES($1,$2,$3,'Spellbook','misc','common','{"srd521_id":"spellbook"}',true,1)`, id, f.campaign, f.actor)
	setOwner := func(owner uuid.UUID) {
		f.exec(`UPDATE items SET properties=jsonb_set(properties,'{srd521_wizard_owner}',to_jsonb($2::text)) WHERE id=$1`, id, owner.String())
	}
	if f.cast("mage-armor", 1).Available {
		t.Fatal("unidentified book supplied focus")
	}
	setOwner(uuid.New())
	if f.cast("mage-armor", 1).Available {
		t.Fatal("foreign book supplied focus")
	}
	setOwner(f.actor)
	p := f.cast("mage-armor", 1)
	if !p.Available || !slices.Contains(p.SourceIDs, game.WizardBookFocusSource) {
		t.Fatalf("book preview %+v", p)
	}
	req := f.request(p, f.actor)
	setOwner(uuid.New())
	before := campaignSnapshot(t, f.campaign)
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, req); !errors.Is(err, engine.ErrActionRefresh) || before != campaignSnapshot(t, f.campaign) {
		t.Fatalf("changed owner %v", err)
	}
	setOwner(f.actor)
	req = f.request(f.cast("mage-armor", 1), f.actor)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	saved := f.savedBuild()
	if r.SlotLevel != 1 || !slices.Contains(r.SourceIDs, game.WizardBookFocusSource) || srd521.CastSlotsLeft(f.sheet(), 1) != 1 || saved.Class != "fighter" || saved.Features != nil || saved.Casting.Focus || f.sheet().Defenses["armor-class"].Value != 15 {
		t.Fatalf("book cast %+v, AC %d", r, f.sheet().Defenses["armor-class"].Value)
	}
}
