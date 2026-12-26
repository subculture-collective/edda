//go:build integration

package handlers_test

import (
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"slices"
	"testing"
)

func TestIntegrationMyriadForms(t *testing.T) {
	intent := func(form string, slot int) game.ActionIntent { return castIntent(srd521.AlterSelfSpell+":"+form, slot) }
	f4 := newWarlockTable(t, 4, map[string]any{}, "eldritch-blast")
	f4.refused(warlockChoice("invocation/"+srd521.FeatureMyriadForms), "Warlock level 5")
	f := newWarlockTable(t, 5, map[string]any{}, "eldritch-blast")
	f.refused(intent("aquatic", 0), "not available")
	chosen := receiptAs[srd521.CreationChoiceReceipt](t, f.roll(f.request(f.previewIntent(warlockChoice("invocation/"+srd521.FeatureMyriadForms)), uuid.Nil)))
	if chosen.Warlock == nil || len(chosen.Warlock.Added) != 2 {
		t.Fatalf("provenance %+v", chosen.Warlock)
	}
	if !slices.ContainsFunc(f.sheet().Spellcasting.Spells, func(s srd521.Spell) bool {
		return s.ID == srd521.AlterSelfSpell && s.SourceID == srd521.MyriadFormsSource && s.ChoiceRequired && len(s.SlotLevels) == 0 && len(s.Choices) == 12 && !slices.ContainsFunc(s.Choices, func(c srd521.SpellChoice) bool { return !c.Slotless })
	}) {
		t.Fatal("actual forms not projected")
	}
	f.refused(intent("aquatic", 3), "no spell slot")
	f.refused(intent("wings", 0), "option")
	f.refused(intent("appearance", 0), "Say what you make yourself look like first.")
	for _, field := range []string{"verbal", "somatic"} {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'false') WHERE id=$1`, f.actor, field)
		if f.previewIntent(intent("aquatic", 0)).Available {
			t.Fatalf("missing component %s", field)
		}
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2],'true') WHERE id=$1`, f.actor, field)
	}
	p := f.previewIntent(intent("aquatic", 0))
	if !p.Available || !slices.Contains(p.SourceIDs, srd521.MyriadFormsSource) || len(p.Costs) != 1 || p.Costs[0].ResourceID != "magic-action" {
		t.Fatalf("preview %+v", p)
	}
	req := f.request(p, f.actor)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if r.After == nil || r.After.Choice != "aquatic" || r.After.ExpiresAt-r.After.StartedAt != 3600 || r.SlotLevel != 2 || r.SlotsAfter != r.SlotsBefore || !slices.Contains(r.SourceIDs, srd521.MyriadFormsSource) {
		t.Fatalf("actual aquatic %+v", r)
	}
	if !slices.ContainsFunc(f.sheet().Capabilities, func(c srd521.Capability) bool { return c.ID == "alter-self-aquatic" }) {
		t.Fatal("no aquatic ability")
	}
	f.openFoe()
	f.spellRuled(f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	swim := func(cost int) {
		en := f.featureEngine()
		scene, err := en.RulingScene(t.Context(), f.campaign, testUserID, f.actor)
		f.must(err)
		f.must(en.DeclareMovementStep(t.Context(), f.campaign, testUserID, game.MovementRuling{Actor: f.actor, Location: *scene.Location, Revision: scene.MovementRevision, Mode: "swim", Check: "not-required"}))
		p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterMove})
		if !p.Available || len(p.Costs) != 1 || p.Costs[0].Amount != cost {
			t.Fatalf("swim %+v", p)
		}
		f.roll(f.request(p, uuid.Nil))
	}
	swim(5)
	changed := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(intent("change-claws", 0)), f.actor)))
	if changed.After == nil || changed.After.ID != r.After.ID || changed.After.ExpiresAt != r.After.ExpiresAt || changed.After.Choice != "claws" {
		t.Fatalf("same transform %+v", changed)
	}
	swim(10)
	f.endTurnAnyway()
	strike := receiptAs[srd521.UnarmedReceipt](t, f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: "damage"}), f.target), 15, 4))
	if strike.Attack == nil || strike.Attack.Damage != 7 || strike.Attack.DamageType != "slashing" {
		t.Fatalf("actual claws %+v", strike)
	}
	g := newWarlockTable(t, 5, map[string]any{"invocations": []string{srd521.FeatureMyriadForms}}, "eldritch-blast")
	appearance := srd521.AlterSelfAppearanceRuling{Description: "silver scales and a resonant voice", SameSize: true, SameBasicShape: true}
	e := g.featureEngine()
	bad := appearance
	bad.SameSize = false
	if e.SetAlterSelfAppearanceRuling(t.Context(), g.campaign, testUserID, g.actor, bad) == nil {
		t.Fatal("promoted new size")
	}
	bad = appearance
	bad.SameBasicShape = false
	if e.SetAlterSelfAppearanceRuling(t.Context(), g.campaign, testUserID, g.actor, bad) == nil {
		t.Fatal("promoted new shape")
	}
	g.must(e.SetAlterSelfAppearanceRuling(t.Context(), g.campaign, testUserID, g.actor, appearance))
	look := receiptAs[srd521.CohortCastReceipt](t, g.roll(g.request(g.previewIntent(intent("appearance", 0)), g.actor)))
	if look.AlterSelfAppearance == nil || look.AlterSelfAppearance.Description != appearance.Description || look.SlotsAfter != look.SlotsBefore {
		t.Fatalf("actual cosmetic %+v", look)
	}
	two := receiptAs[srd521.CohortCastReceipt](t, g.roll(g.request(g.previewIntent(intent("hooves", 0)), g.actor)))
	if two.After == nil || two.After.ID == look.After.ID || two.After.Choice != "hooves" || two.SlotsAfter != look.SlotsBefore {
		t.Fatalf("real repeat %+v", two)
	}
}
