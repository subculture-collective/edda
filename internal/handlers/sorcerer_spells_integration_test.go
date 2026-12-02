//go:build integration

package handlers_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// newSorcererChoiceTable is a class feature Sorcerer of level with the cast
// entitlement for spells and these saved feature fields.
func newSorcererChoiceTable(t *testing.T, level int, features map[string]any, spells ...string) *featureTable {
	t.Helper()
	f := newResourceTable(t, "sorcerer", level, 16)
	f.spend(features)
	casting := map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{"profile": srd521.ArcaneCastProfile, "isolated_entitlement": true, "spells": spells, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, casting))
	return f
}

func sorcererChoice(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.ChooseSorcerer, EntryID: entry}
}

// #1180, #1181: a Sorcerer choice saves once under failures, races and
// replays; a cantrip and a prepared spell are each replaced once for each
// Sorcerer level, a rest being no replacement; Draconic Spells are always
// prepared and outside the counts.
func TestIntegrationSorcererChoicesSaveOnceAndFollowLevelGain(t *testing.T) {
	cantrips := []string{"fire-bolt", "ray-of-frost", "shocking-grasp", "acid-splash"}
	leveled := []string{"burning-hands", "detect-magic", "fog-cloud", "sleep", "blur"}
	f := newSorcererChoiceTable(t, 3, map[string]any{"subclass": srd521.DraconicSorcery}, slices.Concat(cantrips, leveled)...)
	for _, refused := range []struct{ entry, want string }{
		{"learn-sorcerer-cantrip/chill-touch", "most your level allows"},
		{"learn-sorcerer-spell/fireball", "no spell slot of level 3"},
		{"learn-sorcerer-spell/burning-hands", "already prepare"},
		{"learn-sorcerer-spell/chromatic-orb", "always prepared by Draconic Spells"},
		{"learn-sorcerer-spell/sacred-flame", "not a Sorcerer spell"},
		{"swap-sorcerer-cantrip/fire-bolt/fire-bolt", "different spell"},
		{"swap-sorcerer-spell/burning-hands/chromatic-orb", "always prepared by Draconic Spells"},
		{"prepare-sorcerer-spells/web", "A Sorcerer choice is"},
	} {
		f.refused(sorcererChoice(refused.entry), refused.want)
	}

	// Learning the sixth spell: the preview writes nothing, each write rolls
	// back, racing confirmations commit once and a replay changes nothing.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(sorcererChoice("learn-sorcerer-spell/web"))
	if !p.Available || campaignSnapshot(t, f.campaign) != before || !strings.Contains(strings.Join(p.Options, " "), "adds web") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, choiceStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.CreationChoiceReceipt](t, result)
	if receipt.Sorcerer == nil || !slices.Equal(receipt.Sorcerer.Added, []string{"web"}) || len(receipt.Sorcerer.Removed) != 0 {
		t.Fatalf("receipt: %+v", receipt.Sorcerer)
	}
	f.replays(request, result)
	if got := f.savedBuild().Casting.SpellCohort.Spells; !slices.Equal(got, slices.Concat(cantrips, leveled, []string{"web"})) {
		t.Fatalf("saved %v", got)
	}
	// Six chosen spells are the level 3 count, Draconic Spells besides.
	f.refused(sorcererChoice("learn-sorcerer-spell/misty-step"), "most your level allows")

	// One spell replacement for each Sorcerer level, apart from the cantrip's.
	p = f.previewIntent(sorcererChoice("swap-sorcerer-spell/sleep/misty-step"))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "adds misty-step and removes sleep") {
		t.Fatalf("swap preview: %+v", p)
	}
	request = f.request(p, uuid.Nil)
	f.rollsBack(request, nil, choiceStages...)
	request, result = f.races(request)
	f.replays(request, result)
	saved := f.savedBuild()
	if !slices.Contains(saved.Casting.SpellCohort.Spells, "misty-step") || slices.Contains(saved.Casting.SpellCohort.Spells, "sleep") || saved.Features.SorcererSpellReplacedAt != 3 || saved.Features.SorcererCantripReplacedAt != 0 {
		t.Fatalf("saved %v %+v", saved.Casting.SpellCohort.Spells, saved.Features)
	}
	f.refused(sorcererChoice("swap-sorcerer-spell/blur/magic-missile"), "already replaced a prepared spell at Sorcerer level 3")
	f.roll(f.request(f.previewIntent(sorcererChoice("swap-sorcerer-cantrip/acid-splash/chill-touch")), uuid.Nil))
	if saved = f.savedBuild(); saved.Features.SorcererCantripReplacedAt != 3 || !slices.Contains(saved.Casting.SpellCohort.Spells, "chill-touch") {
		t.Fatalf("cantrip swap: %+v", saved.Features)
	}
	// A completed Long Rest is not a level gain: it allows no replacement.
	f.spend(map[string]any{"last_long_rest": 500})
	f.refused(sorcererChoice("swap-sorcerer-spell/blur/magic-missile"), "already replaced a prepared spell at Sorcerer level 3")

	// A stale preview is refused after another choice changed the build.
	f.spend(map[string]any{"sorcerer_spell_replaced_at": 0})
	stale := f.request(f.previewIntent(sorcererChoice("swap-sorcerer-spell/blur/magic-missile")), uuid.Nil)
	f.roll(f.request(f.previewIntent(sorcererChoice("swap-sorcerer-spell/web/thunderwave")), uuid.Nil))
	if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale confirmation: %v", err)
	}
	// The Draconic Spell the sheet lists is prepared though never chosen.
	sheet := f.sheet()
	if s := sheetSpell(sheet, "chromatic-orb"); s == nil || !s.Prepared {
		t.Fatalf("Chromatic Orb: %+v", s)
	}
}

func sheetSpell(sheet *srd521.CharacterSheet, id string) *srd521.Spell {
	for i := range sheet.Spellcasting.Spells {
		if sheet.Spellcasting.Spells[i].ID == id {
			return &sheet.Spellcasting.Spells[i]
		}
	}
	return nil
}

// #1188: while Innate Sorcery is active a Sorcerer's spell attack rolls two d20s
// and keeps the better; an expired or unstarted one rolls one. In an encounter,
// a ranged attack beside an acting foe has Disadvantage, which cancels it. Fire
// Bolt hits Armor Class 14 with +5 (Proficiency Bonus 2, Charisma 3).
func TestIntegrationInnateSorceryAdvantagesSorcererSpellAttacks(t *testing.T) {
	fireBolt := func(encounter bool, offset *int, faces ...int) *engine.TurnResult {
		f := newSorcererTable(t, 3)
		f.entitleCasting([]string{"fire-bolt"}, nil)
		f.spellRuled(f.target)
		if encounter {
			f.act(combat.EncounterStart, "", f.target, 18, 1)
		}
		if offset != nil {
			f.spend(map[string]any{"innate_sorcery_until": f.clock() + *offset})
		}
		p := f.cast("fire-bolt", 0)
		if !p.Available {
			t.Fatalf("Fire Bolt: %+v", p)
		}
		return f.roll(f.request(p, f.target), faces...)
	}
	minute, ended := 60, 0
	outcome := func(r *engine.TurnResult) (string, int) {
		receipt := receiptAs[srd521.CohortCastReceipt](t, r)
		if len(receipt.Results) != 1 {
			t.Fatalf("receipt: %+v", receipt)
		}
		return receipt.Results[0].Outcome, receipt.Total
	}
	// Active: two d20s (4 and 15, so 15 + 5 = 20 hits), then the damage die.
	if got, total := outcome(fireBolt(false, &minute, 4, 15, 6)); !strings.Contains(got, "hit") || total != 6 {
		t.Fatalf("active: %s %d", got, total)
	}
	// Two low d20s still miss: the better one is kept, not added.
	if got, total := outcome(fireBolt(false, &minute, 2, 3)); strings.Contains(got, "hit") || total != 0 {
		t.Fatalf("two low d20s: %s %d", got, total)
	}
	// Expired (ended this second) and never started: one d20.
	for name, offset := range map[string]*int{"expired": &ended, "never started": nil} {
		if got, total := outcome(fireBolt(false, offset, 15, 6)); !strings.Contains(got, "hit") || total != 6 {
			t.Fatalf("%s: %s %d", name, got, total)
		}
	}
	// In an encounter the acting foe's Disadvantage and Innate Sorcery's
	// Advantage cancel: one d20.
	if got, _ := outcome(fireBolt(true, &minute, 4)); !strings.Contains(got, "Advantage (Innate Sorcery)") || !strings.Contains(got, "cancel") {
		t.Fatalf("in an encounter: %s", got)
	}
}

// #1188: the Sorcerer's spell save DC is 14 (8 + Proficiency Bonus 3 + Charisma
// 3) and 15 while Innate Sorcery is active. The ruled creature's Dexterity
// save is d20 + 1: a 13 totals 14, which meets DC 14 and fails against 15.
func TestIntegrationInnateSorceryRaisesTheSpellSaveDC(t *testing.T) {
	burningHands := func(offset *int) string {
		f := newSorcererTable(t, 5)
		f.entitleCasting([]string{"burning-hands"}, map[string]int{"burning-hands": 0})
		f.spellRuled(f.target)
		area := map[string]any{"profile": "spell-area-v1", "location_id": f.location(), "hidden": false, "distance_feet": 0, "clear_path": true, "size_feet": 15, "creature_ids": []uuid.UUID{f.target}, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}}
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, map[string]any{"burning-hands": area}))
		if offset != nil {
			f.spend(map[string]any{"innate_sorcery_until": f.clock() + *offset})
		}
		p := f.cast("burning-hands", 1)
		if !p.Available {
			t.Fatalf("Burning Hands: %+v", p)
		}
		receipt := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.actor), 2, 2, 2, 13))
		if len(receipt.Results) != 1 {
			t.Fatalf("receipt: %+v", receipt)
		}
		return receipt.Results[0].Outcome
	}
	minute := 60
	plain, active := burningHands(nil), burningHands(&minute)
	if !strings.Contains(plain, "succeeds on the Dexterity save") || !strings.Contains(active, "fails the Dexterity save") {
		t.Fatalf("DC 14: %q; DC 15: %q", plain, active)
	}
}
