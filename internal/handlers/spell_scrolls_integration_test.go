//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// scrollOf gives the actor one found Spell Scroll.
func (f *featureTable) scrollOf(spell string, level int) uuid.UUID {
	f.t.Helper()
	return f.item("Spell Scroll", fmt.Sprintf(`{"srd521_id":"spell-scroll","srd521_scroll":{"spell":%q,"level":%d}}`, spell, level), false)
}

// scrollIntent casts entry from an owned item.
func scrollIntent(entry string, item uuid.UUID) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.SpellCast, EntryID: entry, ItemID: item}
}

// midDice shows the middle face of every die.
type midDice struct{}

func (midDice) Intn(n int) int { return n / 2 }

// scrollTable is a level 20 caster of the class with creatures 5 and 20 feet
// away, who owns every costly component.
func scrollTable(t *testing.T, class string, fight bool) sceneTable {
	t.Helper()
	die := 8
	if class == "sorcerer" || class == "wizard" {
		die = 4
	}
	s := newSceneTable(t, class, die, fight, map[string]int{"near": 5, "far": 20})
	for id, gp := range map[string]int{srd521.RevivifyDiamondID: 25000, srd521.BindingJewelID: 1000, srd521.HolyWaterID: 25, srd521.RestorationDustID: 1000, srd521.SilverRodID: 10, srd521.RubyDustID: 1500, srd521.SilverPowderID: 100, srd521.HeroesFeastBowl: 1000, srd521.MushroomPowderID: 25, srd521.HolyAuraReliquary: 1000, srd521.BlackPearlPowderID: 500, srd521.GoldDustID: 25, srd521.GemDustID: 5000, srd521.MiniatureDoorID: 15, srd521.AgateID: 1000, srd521.DivinationToolsID: 100, srd521.RareChestID: 5000, srd521.ChestReplicaID: 50, srd521.ForkedRodID: 250, srd521.SelfStatuetteID: 1500, srd521.SealableVesselID: 2000, srd521.JadeCircletID: srd521.JadeCircletMinGP, srd521.RareOilsID: srd521.RareOilsMinGP, srd521.IncenseID: srd521.HallowIncenseMinGP, srd521.IdentifyPearlID: srd521.IdentifyPearlGP, srd521.SoulGemID: srd521.SoulGemMinGP, srd521.JacinthID: srd521.JacinthMinGP, srd521.SilverBarID: srd521.SilverBarMinGP, "ink": 10, srd521.MagicMouthJadeID: srd521.ProgrammedIllusionJadeGP, srd521.ClairvoyanceEyeID: srd521.ClairvoyanceFocusGP, srd521.ClairvoyanceHornID: srd521.ClairvoyanceFocusGP, srd521.ArcaneSwordFocusID: srd521.ArcaneSwordFocusGP, srd521.ScryingFocusID: srd521.ScryingFocusGP} {
		s.component(id, gp)
	}
	for range srd521.IvoryStripCount {
		s.component(srd521.IvoryStripID, srd521.IvoryStripGP)
	}
	holding, reason, err := game.ReadCoinHolding(t.Context(), testPool, s.campaign, s.actor, false)
	s.must(err)
	if holding == nil {
		t.Fatal(reason)
	}
	coins := holding.Coins
	coins.CP += 10
	tx, err := testPool.Begin(t.Context())
	s.must(err)
	_, err = game.WriteCoinHolding(t.Context(), tx, s.campaign, s.actor, holding, coins)
	s.must(err)
	s.must(tx.Commit(t.Context()))
	// A Somatic spell with no Material component needs a hand without a focus.
	if fight {
		s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1 AND properties->>'srd521_id'=ANY('{dagger,spellbook}')`, s.actor)
	}
	return s
}

// A spell cast from a scroll offers the targets, and gives the refusals, of the
// same spell cast by the same character who has it prepared and holds its
// components. Only what pays for it differs. Each available casting then
// confirms: it uses up the scroll and spends no slot.
//
// Each class has tests of its own, so that they run on different CI runners.
func TestIntegrationWizardSpellScrolls(t *testing.T)          { compareScrolls(t, "wizard", false) }
func TestIntegrationClericSpellScrolls(t *testing.T)          { compareScrolls(t, "cleric", false) }
func TestIntegrationDruidSpellScrolls(t *testing.T)           { compareScrolls(t, "druid", false) }
func TestIntegrationWarlockSpellScrolls(t *testing.T)         { compareScrolls(t, "warlock", false) }
func TestIntegrationPaladinSpellScrolls(t *testing.T)         { compareScrolls(t, "paladin", false) }
func TestIntegrationBardSpellScrolls(t *testing.T)            { compareScrolls(t, "bard", false) }
func TestIntegrationSorcererSpellScrolls(t *testing.T)        { compareScrolls(t, "sorcerer", false) }
func TestIntegrationRangerSpellScrolls(t *testing.T)          { compareScrolls(t, "ranger", false) }
func TestIntegrationWizardSpellScrollsInAFight(t *testing.T)  { compareScrolls(t, "wizard", true) }
func TestIntegrationClericSpellScrollsInAFight(t *testing.T)  { compareScrolls(t, "cleric", true) }
func TestIntegrationDruidSpellScrollsInAFight(t *testing.T)   { compareScrolls(t, "druid", true) }
func TestIntegrationWarlockSpellScrollsInAFight(t *testing.T) { compareScrolls(t, "warlock", true) }
func TestIntegrationPaladinSpellScrollsInAFight(t *testing.T) { compareScrolls(t, "paladin", true) }

func compareScrolls(t *testing.T, class string, fight bool) {
	// A spell that is also on the list of a class before this one is only
	// compared: that class confirms it.
	classes := []string{"wizard", "cleric", "druid", "warlock", "paladin", "bard", "sorcerer", "ranger"}
	classes = classes[:slices.Index(classes, class)]
	s := scrollTable(t, class, fight)
	before := s.resources()
	compared, cast := 0, 0
	for _, listed := range srd521.ClassSpellList(class) {
		spell, ok := srd521.CohortSpellByID(listed.ID)
		if !ok || srd521.ItemCastGap(listed.ID) != "" {
			continue
		}
		if !srd521.SpellOnClassList(class, spell.ID) {
			t.Errorf("%s is not on the %s list a scroll reads", spell.ID, class)
		}
		tried := slices.ContainsFunc(classes, func(c string) bool { return srd521.SpellOnClassList(c, spell.ID) })
		scroll := s.scrollOf(spell.ID, spell.Level)
		entries := []string{spell.ID}
		for _, c := range srd521.ItemCastChoices(spell.ID) {
			entries = append(entries, spell.ID+":"+c.ID)
		}
		if spell.ChoiceRequired() {
			entries = entries[1:]
		}
		read := map[string]*game.ActionPreview{}
		for _, entry := range entries {
			read[entry] = s.previewIntent(scrollIntent(entry, scroll))
			if read[entry].Available && !tried {
				cast++
				s.tryScroll(read[entry], scroll)
			}
		}
		// A Warlock has no slot above level 5.
		slot := spell.Level
		if class == "warlock" && slot > 0 {
			if slot = 5; spell.Level > slot {
				continue
			}
		}
		s.kept = map[string]bool{}
		s.hold(spell.ID)
		if spell.ID == srd521.WardingBondSpell {
			// The one component worn rather than held.
			s.item(srd521.PlatinumRingID, fmt.Sprintf(`{"srd521_id":%q,"value_gp":%d}`, srd521.PlatinumRingID, srd521.PlatinumRingMinGP), true)
		}
		for _, entry := range entries {
			own := s.previewIntent(castIntent(entry, slot))
			// The scroll itself can't be the object that Light touches.
			own.Targets = slices.DeleteFunc(own.Targets, func(o game.ActionTarget) bool { return o.ID == scroll })
			got := read[entry]
			compared++
			if got.Available != own.Available || got.Reason != own.Reason || slot == spell.Level && !reflect.DeepEqual(got.Targets, own.Targets) {
				t.Errorf("%s:\n scroll %v %q %d targets\n own    %v %q %d targets", entry, got.Available, got.Reason, len(got.Targets), own.Available, own.Reason, len(own.Targets))
			}
			if got.Available && (!slices.Contains(got.Costs, game.ActionCost{ResourceID: "item:" + scroll.String(), Amount: 1}) || len(got.Costs) != 2) {
				t.Errorf("%s costs %+v", entry, got.Costs)
			}
		}
		s.exec(`DELETE FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.PlatinumRingID)
	}
	if after := s.resources(); after != before {
		t.Errorf("resources: %s\nbefore: %s", after, before)
	}
	t.Logf("%d castings compared, %d confirmed", compared, cast)
}

// resources are the caster's spell slots and feature uses.
func (s sceneTable) resources() string {
	s.t.Helper()
	_, pc, err := game.ReadActionSnapshot(s.t.Context(), testPool, s.campaign, s.actor, testUserID, false)
	s.must(err)
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	s.must(err)
	return string(s.encode(sheet.Resources))
}

// tryScroll confirms the casting on its first target, then rolls it back. The
// caster, who doesn't have the spell, must stay readable with what it saved.
func (s sceneTable) tryScroll(p *game.ActionPreview, scroll uuid.UUID) {
	s.t.Helper()
	s.try(p, `(SELECT quantity FROM items WHERE id='`+scroll.String()+`')`)
}

// try confirms a casting on its first target, then rolls it back, and returns what it
// said. left is SQL for how many of what pays for it are left, which must be none.
func (s sceneTable) try(p *game.ActionPreview, left string) string {
	s.t.Helper()
	s.exec(`CREATE OR REPLACE FUNCTION undo_cast() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'undone: % left. %', ` + left + `, NEW.llm_response USING DETAIL=(SELECT to_jsonb(c) FROM player_characters c WHERE c.id='` + s.actor.String() + `')::text; END; $$`)
	s.exec(`CREATE OR REPLACE TRIGGER undo_cast BEFORE INSERT ON session_logs FOR EACH ROW EXECUTE FUNCTION undo_cast()`)
	defer s.exec(`DROP TRIGGER undo_cast ON session_logs`)
	request := s.request(p, uuid.Nil)
	for _, target := range p.Targets {
		if target.UnavailableReason == "" {
			if request.TargetID = target.ID; p.MaxTargets > 1 {
				request.TargetID, request.TargetIDs = uuid.Nil, []uuid.UUID{target.ID}
			}
			break
		}
	}
	e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(midDice{}))
	s.must(err)
	_, err = e.ConfirmAction(s.t.Context(), s.campaign, request)
	var undone *pgconn.PgError
	if !errors.As(err, &undone) || !strings.Contains(undone.Message, "undone: 0 left") || strings.Contains(undone.Message, "consumed") {
		s.t.Errorf("%s: %v", p.Intent.EntryID, err)
		return ""
	}
	var saved struct {
		Stats                 json.RawMessage
		Level, HP, Experience int
		MaxHP                 int `json:"max_hp"`
	}
	s.must(json.Unmarshal([]byte(undone.Detail), &saved))
	if _, err := srd521.Project(saved.Stats, saved.Level, saved.HP, saved.MaxHP, saved.Experience); err != nil {
		s.t.Errorf("%s leaves an unreadable character: %v", p.Intent.EntryID, err)
	}
	return undone.Message
}

// A scroll above the caster's own spell level needs a check with their
// spellcasting ability against 10 + its level. The cast and the failed reading
// each commit once under failure, a race and a replay, and each uses up the
// scroll; neither spends a spell slot.
func TestIntegrationSpellScrollReadingCheck(t *testing.T) {
	const finger = "finger-of-death"
	f := newWizardCastTable(t)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	slots := f.resources(f.sheet())
	scroll := f.scrollOf(finger, 7)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(scrollIntent(finger, scroll))
	if options := strings.Join(p.Options, " "); !p.Available || campaignSnapshot(t, f.campaign) != before || !strings.Contains(options, "Intelligence check, DC 17") || !strings.Contains(options, "save DC 18") || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "item:" + scroll.String(), Amount: 1}) {
		t.Fatalf("preview: %+v", p)
	}
	// Reading 16 fails: the spell is lost, the action is spent and nothing else
	// happens.
	request := f.request(p, f.target)
	f.rollsBack(request, []int{16}, itemStages...)
	request, result := f.races(request, 16)
	f.replays(request, result)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if receipt.Scroll == nil || receipt.Scroll.Cast || !receipt.Scroll.Consumed || receipt.Scroll.CheckDC != 17 || len(receipt.Results) != 0 || !strings.Contains(receipt.Reason, "Intelligence check 16 vs DC 17 fails") {
		t.Fatalf("failed reading: %+v %+v", receipt, receipt.Scroll)
	}
	if left := f.number(`SELECT quantity FROM items WHERE id=$1`, scroll); left != 0 || f.foeHP() != 100 || !reflect.DeepEqual(f.resources(f.sheet()), slots) {
		t.Fatalf("after the failed reading: %d scrolls, foe %d HP, %v", left, f.foeHP(), f.resources(f.sheet()))
	}
	f.refused(scrollIntent(finger, scroll), "not one of your items")
	second := f.scrollOf(finger, 7)
	f.refused(scrollIntent(finger, second), "action")
	f.passTurn(1)

	// Reading 17 casts it: 7d8+30 with the scroll's DC 18. The foe's save
	// would beat the Wizard's own DC 12.
	p = f.previewIntent(scrollIntent(finger, second))
	request = f.request(p, f.target)
	faces := []int{17, 1, 1, 1, 1, 1, 1, 1, 13}
	f.rollsBack(request, faces, append(itemStages, [2]string{"npcs", "UPDATE"})...)
	request, result = f.races(request, faces...)
	f.replays(request, result)
	receipt = receiptAs[srd521.CohortCastReceipt](t, result)
	if receipt.Scroll == nil || !receipt.Scroll.Cast || receipt.SlotLevel != 7 || receipt.SlotsBefore != receipt.SlotsAfter || !strings.Contains(receipt.Reason, "17 vs DC 17 succeeds") || !strings.Contains(receipt.Reason, "cast from a Spell Scroll") {
		t.Fatalf("cast: %+v %+v", receipt, receipt.Scroll)
	}
	if f.foeHP() != 100-37 || !reflect.DeepEqual(f.resources(f.sheet()), slots) {
		t.Fatalf("after the cast: foe %d HP, %v, %+v", f.foeHP(), f.resources(f.sheet()), receipt)
	}
}

// The scroll's save DC holds for as long as its spell does, and its caster may
// hold a stack of scrolls and use them one at a time.
func TestIntegrationSpellScrollKeepsItsSaveDC(t *testing.T) {
	f := newWizardCastTable(t)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	scroll := f.scrollOf("hold-monster", 5)
	f.exec(`UPDATE items SET quantity=2 WHERE id=$1`, scroll)
	p := f.previewIntent(scrollIntent("hold-monster", scroll))
	// The foe's 15 and +1 beat the Wizard's DC 12, not the scroll's 17.
	result := f.roll(f.request(p, f.target), 15)
	held := f.concentrationOf()
	if held == nil || held.ItemDC != 17 || !f.foe().Has(srd521.ConditionParalyzed) || f.number(`SELECT quantity FROM items WHERE id=$1`, scroll) != 1 {
		t.Fatalf("held %+v: %+v", held, receiptAs[srd521.CohortCastReceipt](t, result))
	}
	turn := func(face int) {
		f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), face)
	}
	if turn(15); !f.foe().Has(srd521.ConditionParalyzed) {
		t.Fatal("16 ended a spell of save DC 17")
	}
	if turn(16); f.foe().Has(srd521.ConditionParalyzed) {
		t.Fatal("17 did not end a spell of save DC 17")
	}
}

// A scribed scroll keeps its scribe's values, a scroll above the spell's own
// level casts it at that level, and a cantrip is read at its scribe's level.
func TestIntegrationSpellScrollValues(t *testing.T) {
	f := newWizardCastTable(t)
	higher := f.scrollOf("magic-missile", 3)
	p := f.previewIntent(scrollIntent("magic-missile", higher))
	if !p.Available || p.Intent.SlotLevel != 3 || !strings.Contains(strings.Join(p.Options, " "), "save DC 15, attack bonus +7") {
		t.Fatalf("a level 3 scroll: %+v", p)
	}
	scribed := f.item("Spell Scroll", `{"srd521_id":"spell-scroll","srd521_scroll":{"spell":"fire-bolt","level":0},"srd521_scroll_scribe":{"spell":"fire-bolt","class":"wizard","character_level":5,"save_dc":14,"attack_bonus":6}}`, false)
	p = f.previewIntent(scrollIntent("fire-bolt", scribed))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "save DC 14, attack bonus +6, saved from its level 5 scribe") {
		t.Fatalf("a scribed scroll: %+v", p)
	}
	receipt := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.target), 15, 3, 4))
	if len(receipt.Results) != 1 || f.foeHP() != 100-7 {
		t.Fatalf("a level 5 cantrip rolls 2d10: %+v", receipt)
	}
}

// What a scroll can't do is refused before any roll, and says why.
func TestIntegrationSpellScrollRefusals(t *testing.T) {
	f := newWizardCastTable(t, "fireball")
	bolt := f.scrollOf("lightning-bolt", 3)
	wand := f.item("Wand", `{"srd521_id":"wand-of-magic-missiles"}`, false)
	for _, refusal := range []struct {
		intent game.ActionIntent
		want   string
	}{
		{scrollIntent("fireball", bolt), "does not hold Fireball"},
		{scrollIntent("lightning-bolt", uuid.New()), "not one of your items"},
		{scrollIntent("fireball", wand), "no spell from that item"},
		{scrollIntent("cure-wounds", f.scrollOf("cure-wounds", 1)), "class's spell list"},
		{scrollIntent("true-strike", f.scrollOf("true-strike", 0)), "True Strike weapon"},
		{scrollIntent("bless", f.scrollOf("bless", 1)), "class's spell list"},
		{scrollIntent("shield", f.scrollOf("shield", 1)), "reaction window"},
		{scrollIntent("fireball", f.scrollOf("fireball", 2)), "spell and level are not known"},
		{scrollIntent("detect-magic:ritual", f.scrollOf("detect-magic", 1)), "from an item"},
		{game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "wisdom", ItemID: bolt}, "Only a spell"},
	} {
		f.refused(refusal.intent, refusal.want)
	}
	f.refused(scrollIntent("lightning-bolt+distant-spell", bolt), "Metamagic")
}

// A flame held without concentration is hurled with the attack bonus of the
// scroll that made it, by a Druid who doesn't know the cantrip, until it ends.
func TestIntegrationScrollFlameKeepsItsAttack(t *testing.T) {
	f := newResourceTable(t, "druid", 3, 10)
	f.hold("druid", 3)
	f.openFoe()
	f.spellRuled(f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	hurl := castIntent("produce-flame:"+srd521.FlameAttack, 0)
	f.refused(hurl, "")
	f.roll(f.request(f.previewIntent(scrollIntent(srd521.ProduceFlameSpell, f.scrollOf(srd521.ProduceFlameSpell, 0))), f.actor))
	// Its own attack bonus would be +3. The foe is within 5 feet.
	receipt := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(hurl), f.target), 10, 11, 2))
	if len(receipt.Results) != 1 || !strings.Contains(receipt.Results[0].Outcome, "d20 10, total 15") {
		t.Fatalf("hurled: %+v", receipt)
	}
	if saved := f.savedBuild().Casting.SpellCohort.ItemEffects; len(saved) != 1 || saved[0].Attack != 5 {
		t.Fatalf("saved: %+v", saved)
	}
	f.passTurn(1)
	f.roll(f.request(f.previewIntent(castIntent("produce-flame:"+srd521.CohortExtinguish, 0)), f.actor))
	if p := f.previewIntent(hurl); p.Available {
		t.Fatalf("an extinguished flame: %+v", p)
	}
}

// Light and Bless have routes of their own. A Cleric who has neither prepared,
// and no Holy Symbol, casts both from scrolls.
func TestIntegrationLightAndBlessScrolls(t *testing.T) {
	f := newResourceTable(t, "cleric", 3, 10)
	f.hold("cleric", 3)
	slots := f.resources(f.sheet())
	helm := f.item("Helmet", `{"srd521_id":"helmet"}`, false)

	light := f.scrollOf("light", 0)
	f.refused(scrollIntent("light", light), "Light color")
	f.refused(game.ActionIntent{Kind: srd521.DismissLight, ItemID: light}, "Only a spell")
	p := f.previewIntent(scrollIntent("light:blue", light))
	if !p.Available || !slices.ContainsFunc(p.Targets, func(o game.ActionTarget) bool { return o.ID == helm }) || slices.ContainsFunc(p.Targets, func(o game.ActionTarget) bool { return o.ID == light }) || strings.Contains(strings.Join(p.Options, " "), "focus") || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "item:" + light.String(), Amount: 1}) {
		t.Fatalf("Light: %+v", p)
	}
	request := f.request(p, helm)
	f.rollsBack(request, nil, itemStages...)
	request, result := f.races(request)
	f.replays(request, result)
	lit := receiptAs[srd521.LightReceipt](t, result)
	if lit.After == nil || lit.After.Color != "blue" || lit.Scroll == nil || !lit.Scroll.Cast || f.sheet().Light == nil || f.sheet().LightItem != "Helmet" || f.number(`SELECT count(*) FROM items WHERE id=$1 AND quantity>0`, light) != 0 {
		t.Fatalf("lit: %+v, sheet %+v", lit, f.sheet().Light)
	}

	// A level 3 scroll blesses five, and a level 3 Cleric needs a check for it:
	// Wisdom +1 against DC 13.
	bless := f.scrollOf("bless", 3)
	f.exec(`UPDATE items SET quantity=2 WHERE id=$1`, bless)
	f.refused(scrollIntent("cleric-bless", bless), "your own spell slot")
	p = f.previewIntent(scrollIntent("bless", bless))
	if options := strings.Join(p.Options, " "); !p.Available || p.MaxTargets != 5 || p.Intent.SlotLevel != 3 || strings.Contains(options, "Holy Symbol") || !strings.Contains(options, "Wisdom check, DC 13") {
		t.Fatalf("Bless: %+v", p)
	}
	request = f.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{f.actor}
	failed := receiptAs[srd521.CohortCastReceipt](t, f.roll(request, 11))
	if failed.Label != "Bless" || failed.Scroll == nil || failed.Scroll.Cast || f.concentrationOf() != nil || f.number(`SELECT quantity FROM items WHERE id=$1`, bless) != 1 {
		t.Fatalf("failed reading: %+v", failed)
	}
	request = f.request(f.previewIntent(scrollIntent("bless", bless)), uuid.Nil)
	request.TargetIDs = []uuid.UUID{f.actor}
	f.rollsBack(request, []int{12}, itemStages...)
	request, result = f.races(request, 12)
	f.replays(request, result)
	cast := receiptAs[srd521.EffectReceipt](t, result)
	held := f.concentrationOf()
	if cast.SlotsBefore != cast.SlotsAfter || cast.Scroll == nil || !strings.Contains(cast.Reason, "13 vs DC 13 succeeds") || held == nil || held.Spell != srd521.BlessSpell || held.BlessSlot != 3 || !reflect.DeepEqual(f.resources(f.sheet()), slots) || f.number(`SELECT quantity FROM items WHERE id=$1`, bless) != 0 {
		t.Fatalf("blessed: %+v, held %+v", cast, held)
	}
	save := receiptAs[srd521.CheckReceipt](t, f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.SavingThrow, Ability: "strength"}), f.actor), 10, 4))
	if save.Bless == nil || save.Bless.Die != 4 {
		t.Fatalf("the blessed save: %+v", save)
	}
}

// Every client finds the scroll's spell in the inventory and casts it by naming
// the item. A Wizard without the spell in the spellbook then gets its later
// uses on the sheet, at the scroll's attack bonus.
func TestIntegrationSpellScrollClients(t *testing.T) {
	const touch = srd521.VampiricTouchSpell
	f := newWizardCastTable(t)
	scroll := f.scrollOf(touch, 3)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	if slices.ContainsFunc(f.sheet().Spellcasting.Spells, func(s srd521.Spell) bool { return s.ID == touch }) {
		t.Fatal("the Wizard already has the spell")
	}
	c := &classTable{t: t, campaign: f.campaign, actor: f.actor, queries: statedb.New(testPool), dice: &lifecycleIntegrationDice{values: []int{11, 5, 5, 5}}}
	call := campaignActionHTTP(t, c)
	var items []api.ItemResponse
	f.must(json.Unmarshal([]byte(call("GET", "/character/inventory", "", 200)), &items))
	for _, item := range items {
		if item.ID != scroll.String() {
			if len(item.Spells) != 0 {
				t.Errorf("%s casts %+v", item.Name, item.Spells)
			}
			continue
		}
		if len(item.Spells) != 1 || item.Spells[0].ID != touch || !slices.Equal(item.Spells[0].SlotLevels, []int{3}) || len(item.Spells[0].Choices) != 0 || !item.Spells[0].Playable {
			t.Fatalf("scroll: %+v", item.Spells)
		}
	}
	path := "/character/action-preview?kind=spell-cast&entry_id=" + touch + "&actor_id=" + f.actor.String() + "&item_id="
	call("GET", path+"scroll", "", 400)
	var p game.ActionPreview
	f.must(json.Unmarshal([]byte(call("GET", path+scroll.String(), "", 200)), &p))
	ctx := engine.WithActor(t.Context(), f.actor)
	terminal, err := f.featureEngine().PreviewSpellCohort(ctx, f.campaign, "scroll:"+scroll.String(), 0)
	if err != nil || !p.Available || p.Intent.ItemID != scroll || terminal.ExpectedRevision != p.ExpectedRevision || !reflect.DeepEqual(terminal.Intent, p.Intent) {
		t.Fatalf("browser %+v, terminal %+v, %v", p, terminal, err)
	}
	for _, bad := range []string{"scroll:" + scroll.String() + ":repeat", "scroll:" + uuid.NewString()} {
		if refused, err := f.featureEngine().PreviewSpellCohort(ctx, f.campaign, bad, 0); err != nil || refused.Available {
			t.Errorf("%s: %+v %v", bad, refused, err)
		}
	}
	if _, err := f.featureEngine().PreviewSpellCohort(ctx, f.campaign, "scroll:"+scroll.String(), 3); err == nil {
		t.Error("the terminal chose a slot for a scroll")
	}
	records, err := game.LoadPlayerRecords(t.Context(), statedb.New(testPool), testPool, f.campaign)
	f.must(err)
	if i := slices.IndexFunc(records.Inventory, func(i domain.Item) bool { return i.ID == scroll }); i < 0 || !reflect.DeepEqual(records.Inventory[i].Casts, []domain.ItemCastOption{{ID: "vampiric-touch", Label: "Vampiric Touch", Level: 3}}) {
		t.Errorf("terminal inventory: %+v", records.Inventory)
	}

	before := f.foeHP()
	body := string(f.encode(engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: f.target}))
	if first := call("POST", "/action/confirm", body, 200); !jsonEqual(t, []byte(first), []byte(call("POST", "/action/confirm", body, 200))) || !strings.Contains(first, "cast from a Spell Scroll") {
		t.Fatalf("confirm: %s", first)
	}
	if f.foeHP() >= before {
		t.Fatalf("the foe has %d of %d HP", f.foeHP(), before)
	}
	i := slices.IndexFunc(f.sheet().Spellcasting.Spells, func(s srd521.Spell) bool { return s.ID == touch })
	if i < 0 {
		t.Fatal("the sheet lists no later use")
	}
	later := f.sheet().Spellcasting.Spells[i]
	if !later.GrantedAction || !later.ChoiceRequired || len(later.Choices) != 1 || later.Choices[0].ID != srd521.CohortRepeat || later.Prepared || len(later.SlotLevels) != 0 {
		t.Fatalf("later use: %+v", later)
	}
	f.passTurn(1)
	again := f.previewIntent(castIntent(touch+":"+srd521.CohortRepeat, 0))
	receipt := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(again, f.target), 10, 1, 1, 1))
	// The Wizard's own spell attack is +4.
	if len(receipt.Results) != 1 || !strings.Contains(receipt.Results[0].Outcome, "d20 10, total 17") {
		t.Errorf("the scroll attacks at +7: %+v", receipt.Results)
	}
	f.endConcentration()
	if slices.ContainsFunc(f.sheet().Spellcasting.Spells, func(s srd521.Spell) bool { return s.ID == touch }) {
		t.Error("the sheet still lists the ended spell")
	}
}

// The storyteller gives a scroll by its spell's name, and hears when the
// character can't cast it.
func TestIntegrationStoryGivesSpellScrolls(t *testing.T) {
	f := newPurseFixture(t)
	turn := f.say("What is in the case?", tells("A rolled page.", gives("Scroll of Fireball", 1)))
	scroll := f.has("Spell Scroll of Fireball")
	if len(scroll) != 1 || f.itemRarity(scroll[0].id) != "uncommon" || !strings.Contains(scroll[0].properties, `"srd521_scroll": {"level": 3, "spell": "fireball"}`) {
		t.Fatalf("scroll: %+v", scroll)
	}
	if data := resultOf(t, turn, domain.GiveItemTool); data["gives"] == nil || !strings.Contains(fmt.Sprint(data["note"]), "can't cast it") {
		t.Errorf("the storyteller hears %v", data)
	}
	f.say("Is there another?", tells("A blessing.", gives("Spell Scroll of Bless", 1)))
	if scroll := f.has("Spell Scroll of Bless"); len(scroll) != 1 || !strings.Contains(scroll[0].properties, `"srd521_scroll": {"level": 1, "spell": "bless"}`) {
		t.Errorf("Bless: %+v", scroll)
	}
	f.refused(gives("Spell Scroll of Finger of Death", 1))
	f.refused(gives("Spell Scroll of Wish", 1))
	f.say("I hand it back.", tells("He rolls it up.", takes("Spell Scroll of Fireball", 1)))
	if left := f.has("Spell Scroll of Fireball"); len(left) != 0 {
		t.Errorf("still carried: %+v", left)
	}
}

// A Thief reads any scroll with Use Magic Device, with or without spells of
// their own: with Intelligence, whatever the class list, and with an Arcana check
// above level 1 that disintegrates the scroll when it fails.
func TestIntegrationSpellScrollsForAThief(t *testing.T) {
	for name, casts := range map[string]bool{"without spells": false, "with Magic Initiate": true} {
		t.Run(name, func(t *testing.T) {
			f := newThiefTable(t, 13, true)
			if casts {
				f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,casting}','{"verbal":true,"somatic":true,"focus":true,"spell_cohort":{"profile":"magic-initiate-cast-isolated-v1","isolated_entitlement":true,"spells":[]}}'),'{srd521,features,feats}','[{"grant":"level-4","feat":"magic-initiate","magic_initiate":{"list":"cleric","ability":"wisdom","cantrips":["sacred-flame","guidance"],"spell":"cure-wounds"}}]') WHERE id=$1`, f.actor)
			}
			if s := f.sheet(); (s.Spellcasting != nil) != casts || casts && s.Spellcasting.Ability == "intelligence" {
				t.Fatalf("the Thief casts with %+v", s.Spellcasting)
			}
			f.openFoe()
			f.spellRuled(f.target)
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			bolt, ruin := f.scrollOf("magic-missile", 1), f.scrollOf("disintegrate", 6)
			p := f.previewIntent(scrollIntent("magic-missile", bolt))
			if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "you read it with Intelligence") {
				t.Fatalf("a level 1 scroll: %+v", p)
			}
			before := f.foeHP()
			darts := f.request(p, uuid.Nil)
			darts.TargetIDs = []uuid.UUID{f.target}
			f.roll(darts, 1, 2, 3)
			if f.foeHP() != before-9 || f.number(`SELECT count(*) FROM items WHERE id=$1 AND quantity>0`, bolt) != 0 {
				t.Fatalf("Magic Missile leaves %d of %d HP", f.foeHP(), before)
			}
			f.passTurn(1)
			p = f.previewIntent(scrollIntent("disintegrate", ruin))
			if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Intelligence (Arcana) check, DC 16; on a failure the scroll disintegrates") {
				t.Fatalf("a level 6 scroll: %+v", p)
			}
			before = f.foeHP()
			// Reliable Talent reads the 1 as a 10, which with +5 still misses DC 16.
			receipt := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.target), 1))
			if receipt.Scroll == nil || receipt.Scroll.Outcome != srd521.ScrollDisintegrate || f.foeHP() != before || f.number(`SELECT count(*) FROM items WHERE id=$1 AND quantity>0`, ruin) != 0 {
				t.Fatalf("a failed reading: %+v", receipt)
			}
			if s := f.sheet(); (s.Spellcasting != nil) != casts {
				t.Errorf("the scrolls left the Thief casting with %+v", s.Spellcasting)
			}
		})
	}
}

// A Thief with no spells keeps what a lasting spell of a scroll needs: a Light,
// a concentration and its later uses. Nothing is left when they end.
func TestIntegrationLastingScrollsForAThief(t *testing.T) {
	f := newThiefTable(t, 13, true)
	f.openFoe()
	f.spellRuled(f.target)
	torch := f.item("Torch", `{}`, false)
	own := func(want bool) {
		t.Helper()
		if s := f.sheet(); (s.Spellcasting != nil) != want || want && (s.Spellcasting.Ability != "" || s.Spellcasting.Modifier.Value != 0) {
			t.Fatalf("spellcasting %+v, want %v", s.Spellcasting, want)
		}
	}
	red := game.ActionIntent{Kind: srd521.SpellCast, EntryID: game.LightEntryPrefix + "red", ItemID: f.scrollOf("light", 0)}
	p := f.previewIntent(red)
	terminal, err := f.featureEngine().PreviewSpellCohort(engine.WithActor(t.Context(), f.actor), f.campaign, "scroll:"+red.ItemID.String()+":red", 0)
	if f.must(err); terminal.Intent != p.Intent || terminal.ExpectedRevision != p.ExpectedRevision {
		t.Errorf("the terminal previews %+v", terminal)
	}
	light := f.request(p, torch)
	f.rollsBack(light, nil, append(itemStages, [2]string{"player_characters", "UPDATE"})...)
	light, result := f.races(light)
	f.replays(light, result)
	if s := f.sheet(); s.Light == nil || s.Light.ItemID != torch.String() {
		t.Fatalf("Light: %+v", s.Light)
	}
	own(false)
	f.act(srd521.CoverLight, "", uuid.Nil)
	f.act(srd521.DismissLight, "", uuid.Nil)
	if s := f.sheet(); s.Light != nil {
		t.Fatalf("Light stays: %+v", s.Light)
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	// Reliable Talent and +5 read the scroll, DC 15. The foe's 12 and +1 miss 17.
	f.roll(f.request(f.previewIntent(scrollIntent("hold-monster", f.scrollOf("hold-monster", 5))), f.target), 10, 12)
	if held := f.concentrationOf(); held == nil || held.ItemDC != 17 || !f.foe().Has(srd521.ConditionParalyzed) {
		t.Fatalf("Hold Monster: %+v, foe %+v", held, f.foe())
	}
	own(true)
	f.act(srd521.EndConcentration, "", uuid.Nil)
	if f.foe().Has(srd521.ConditionParalyzed) {
		t.Fatal("the foe stays Paralyzed")
	}
	own(false)
}

// componentText names a Material component in a receipt.
var componentText = regexp.MustCompile(`(?i)\b(retain|consumed|dust|ink|focus|incense|strips|pearl|platinum|GP)\b`)

// componentKept names a component the caster would have to own, in an option.
var componentKept = regexp.MustCompile(`(?i)\b0 GP|retain your|are retained|keep the jade|waives`)

// maxDice shows every die's highest face.
type maxDice struct{}

func (maxDice) Intn(n int) int { return n - 1 }

// A spell that needs a GM ruling of its own takes it for a scroll too, from a
// caster who neither has the spell nor owns its components. Once cast, its
// later uses stay open to them.
func TestIntegrationSpellScrollsUseGMRulings(t *testing.T) {
	for id, stage := range stagedSpells() {
		t.Run(id, func(t *testing.T) {
			f := newWizardCastTable(t)
			if id == srd521.DancingLightsSpell {
				f = newResourceTable(t, "bard", 11, 10)
				f.hold("bard", 11)
			}
			listed := func() []srd521.SpellChoice {
				// The sheet route shows the last character made, which can be a witness.
				pc, err := statedb.New(testPool).GetPlayerCharacterByID(t.Context(), dbutil.ToPgtype(f.actor))
				f.must(err)
				sheet, err := game.ProjectCharacterSheet(t.Context(), testPool, pc)
				f.must(err)
				for _, s := range sheet.Spellcasting.Spells {
					if s.ID == id {
						return s.Choices
					}
				}
				return nil
			}
			if listed() != nil {
				t.Fatal("the reader has the spell")
			}
			scroll := f.scrollOf(id, stage.level)
			stage.rule(f)
			p := f.previewIntent(scrollIntent(stage.entry, scroll))
			if !p.Available || len(p.Targets) == 0 {
				t.Fatalf("preview: %s %+v", p.Reason, p.Targets)
			}
			if options := strings.Join(p.Options, " "); componentKept.MatchString(options) {
				t.Errorf("options: %s", options)
			}
			e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(maxDice{}))
			f.must(err)
			request := f.request(p, p.Targets[0].ID)
			if p.MaxTargets > 1 {
				request.TargetID, request.TargetIDs = uuid.Nil, []uuid.UUID{p.Targets[0].ID}
			}
			result, err := e.ConfirmAction(t.Context(), f.campaign, request)
			f.must(err)
			r := receiptAs[srd521.CohortCastReceipt](t, result)
			if r.Spell != id || r.SlotLevel != stage.level || r.SlotsAfter != r.SlotsBefore || f.number(`SELECT count(*) FROM items WHERE id=$1 AND quantity>0`, scroll) != 0 || componentText.MatchString(r.Reason) && id != srd521.InstantSummonsSpell {
				t.Fatalf("receipt: %+v", r)
			}
			later := []string{}
			for _, c := range listed() {
				q := f.previewIntent(castIntent(id+":"+c.ID, 0))
				later = append(later, fmt.Sprintf("%s %v %s", c.ID, q.Available, q.Reason))
				if c.ID == srd521.StoryStep && !q.Available {
					t.Errorf("the reader can't go through their own circle: %s", q.Reason)
				}
			}
			spell, _ := srd521.CohortSpellByID(id)
			// The open way of a circle is a story use, which the live spell lists.
			if (srd521.HasLaterUses(spell) || id == srd521.TeleportCircleSpell) != (len(later) > 0) {
				t.Errorf("later uses: %q", later)
			}
			t.Logf("%s later: %q", id, later)
		})
	}
}
