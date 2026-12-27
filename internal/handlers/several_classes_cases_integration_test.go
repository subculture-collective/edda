//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// newPlaythrough is a created character of class, a Human but for its class.
func newPlaythrough(t *testing.T, class string) *playthrough {
	t.Helper()
	table, _, _ := newSpeciesTable(t, class, "human", "")
	p := &playthrough{classTable: table}
	p.confirm(p.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, uuid.Nil))
	p.openChoices()
	return p
}

// score sets an ability score of the character.
func (p *playthrough) score(ability string, value int) {
	p.t.Helper()
	p.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','abilities',$2],to_jsonb($3::int)) WHERE id=$1`, p.actor, ability, value)
}

// prepared lists the spells of level 1 or higher that the character prepares in class.
func (p *playthrough) prepared(class string) (ids []string) {
	p.t.Helper()
	var b srd521.Build
	var raw []byte
	p.must(testPool.QueryRow(p.t.Context(), `SELECT stats->'srd521' FROM player_characters WHERE id=$1`, p.actor).Scan(&raw))
	p.must(json.Unmarshal(raw, &b))
	if class == "wizard" {
		return slices.Clone(b.Features.Spellbook.Prepared)
	}
	for _, share := range b.Classes {
		for _, id := range share.Spells {
			if spell, ok := srd521.CohortSpellByID(id); ok && spell.Level > 0 && share.Class == class {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// swap puts spells in place of those that an entry picks with verb.
func swap(entry, verb string, spells ...string) string {
	return regexp.MustCompile(`\+`+verb+`/[^+]*`).ReplaceAllString(entry, "+"+verb+"/"+strings.Join(spells, "/"))
}

// left reads a resource of the sheet: what is left and its maximum.
func left(sheet *srd521.CharacterSheet, id string) [2]int {
	for _, r := range sheet.Resources {
		if r.ID == id {
			return [2]int{r.Current, r.Maximum}
		}
	}
	return [2]int{}
}

// A Fighter's first level in Sorcerer asks for the scores of both classes and
// the XP of level 5, gives only what a later class gives, and happens once.
func TestIntegrationFirstLevelInAnotherClass(t *testing.T) {
	p := newPlaythrough(t, "fighter")
	p.toLevel(4, "fighter", 10)
	f := p.fighting()
	p.score("charisma", 13)

	p.exec(`UPDATE player_characters SET experience=6499 WHERE id=$1`, p.actor)
	if options := p.sheet().ClassOptions; len(options) != 0 {
		t.Fatalf("offered before 6,500 XP: %+v", options)
	}
	f.refused(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "sorcerer:fixed"}, "6500")

	p.exec(`UPDATE player_characters SET experience=6500 WHERE id=$1`, p.actor)
	before := p.sheet()
	entry := p.inClass("roll", before, "sorcerer")
	for name, tc := range map[string]struct {
		entry, want string
		scores      map[string]int
	}{
		"the new class's score":     {entry, "Charisma", map[string]int{"charisma": 12}},
		"the present class's score": {entry, "Strength or Dexterity", map[string]int{"strength": 12, "dexterity": 12}},
		"nothing chosen":            {"sorcerer:fixed", "Cantrips", nil},
		"too few cantrips":          {swap(entry, "cantrip", "fire-bolt"), "choose 4 for Cantrips", nil},
		"a level 2 spell":           {swap(entry, "prepared", "misty-step", "shield"), "Entering Sorcerer", nil},
		"another class's spell":     {swap(entry, "prepared", "bless", "shield"), "Entering Sorcerer", nil},
		"a later level's choice":    {entry + "+metamagic/quickened-spell/subtle-spell", "no such choice", nil},
		"an unknown class":          {"artificer:fixed", "class", nil},
	} {
		saved := map[string]int{}
		for ability, value := range tc.scores {
			saved[ability] = before.Abilities[ability].Score
			p.score(ability, value)
		}
		preview := p.prepare(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: tc.entry})
		if preview.Available || !strings.Contains(preview.Reason, tc.want) {
			t.Errorf("%s: %t %q, want %q", name, preview.Available, preview.Reason, tc.want)
		}
		for ability, value := range saved {
			p.score(ability, value)
		}
	}

	intent := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry}
	owned := f.number(`SELECT count(*) FROM items WHERE player_character_id=$1`, p.actor)
	request := f.request(f.previewIntent(intent), uuid.Nil)
	f.rollsBack(request, []int{4}, actionStages...)
	request, result := f.races(request, 4)
	f.replays(request, result)
	if !strings.Contains(result.Narrative, "Sorcerer") {
		t.Fatalf("narrative %q", result.Narrative)
	}

	after := p.sheet()
	constitution := before.Abilities["constitution"].Modifier.Value
	if p.level() != 5 || after.Proficiency.Value != 3 || after.MaxHP.Value != before.MaxHP.Value+4+constitution || after.HP.Value != before.HP.Value+4+constitution && after.HP.Value != before.HP.Value {
		t.Fatalf("level %d, proficiency %+v, HP %+v of %+v after %+v of %+v", p.level(), after.Proficiency, after.HP, after.MaxHP, before.HP, before.MaxHP)
	}
	if text := srd521.ClassesText(after); text != "Fighter 4, Sorcerer 1" {
		t.Fatalf("classes %q", text)
	}
	for _, r := range []struct {
		id   string
		want [2]int
	}{{"hit-dice", [2]int{4, 4}}, {"hit-dice-d6", [2]int{1, 1}}, {"spell-slot-1", [2]int{2, 2}}, {"spell-slot-2", [2]int{}}, {srd521.FeatureInnateSorcery, [2]int{2, 2}}, {srd521.FeatureSecondWind, left(before, srd521.FeatureSecondWind)}, {srd521.ActionSurge, left(before, srd521.ActionSurge)}} {
		if got := left(after, r.id); got != r.want {
			t.Errorf("%s %v, want %v", r.id, got, r.want)
		}
	}
	// No saving throw, skill, weapon or armor comes with a later Sorcerer level, and no things.
	for ability, save := range after.Saves {
		if want := before.Saves[ability].Value + after.Proficiency.Value - before.Proficiency.Value; slices.Contains([]string{"strength", "constitution"}, ability) != (save.Value == want) {
			t.Errorf("%s save %d after %d", ability, save.Value, before.Saves[ability].Value)
		}
	}
	if got := f.number(`SELECT count(*) FROM items WHERE player_character_id=$1`, p.actor); got != owned {
		t.Errorf("%d things, had %d", got, owned)
	}
	if len(after.ClassOptions) != 0 {
		t.Errorf("offers %+v without the XP of level 6", after.ClassOptions)
	}
	f.refused(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "sorcerer:fixed"}, "14000")

	// A Short Rest spends Hit Dice by their size, a Long Rest gives all back.
	p.exec(`UPDATE player_characters SET hp=5 WHERE id=$1`, p.actor)
	f.refused(game.ActionIntent{Kind: srd521.ShortRest, EntryID: "hit-dice-1+hit-dice-d6-2"}, "d6 Hit Dice remain")
	rest := f.request(f.previewIntent(game.ActionIntent{Kind: srd521.ShortRest, EntryID: "hit-dice-2+hit-dice-d6-1"}), uuid.Nil)
	f.roll(rest, 3, 4, 6)
	rested := p.sheet()
	if rested.HP.Value != 5+3+4+6+3*constitution || left(rested, "hit-dice") != [2]int{2, 4} || left(rested, "hit-dice-d6") != [2]int{0, 1} {
		t.Fatalf("HP %d, Hit Dice %v and %v", rested.HP.Value, left(rested, "hit-dice"), left(rested, "hit-dice-d6"))
	}
	p.exec(`UPDATE player_characters SET hp=5 WHERE id=$1`, p.actor)
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.LongRest}), uuid.Nil))
	if rested = p.sheet(); rested.HP.Value != rested.MaxHP.Value || left(rested, "hit-dice") != [2]int{4, 4} || left(rested, "hit-dice-d6") != [2]int{1, 1} {
		t.Fatalf("after the Long Rest: HP %d, Hit Dice %v and %v", rested.HP.Value, left(rested, "hit-dice"), left(rested, "hit-dice-d6"))
	}
}

// A Ranger 4 / Sorcerer 3 has the slots of a level 5 caster and prepares what a
// level 4 Ranger and a level 3 Sorcerer do. A slot of a level that neither
// reaches alone still casts their spells.
func TestIntegrationSharedSpellSlots(t *testing.T) {
	p := newPlaythrough(t, "ranger")
	p.eligible()
	p.toLevel(4, "ranger", 10)
	var sheet *srd521.CharacterSheet
	for range 3 {
		sheet = p.take("sorcerer")
	}
	for level, want := range []int{4, 3, 2, 0} {
		if got := left(sheet, fmt.Sprintf("spell-slot-%d", level+1)); got != [2]int{want, want} {
			t.Errorf("level %d slots %v, want %d", level+1, got, want)
		}
	}
	for class, want := range map[string][2]int{"ranger": {5, 1}, "sorcerer": {6, 2}} {
		chosen, highest := p.prepared(class), 0
		for _, id := range chosen {
			spell, _ := srd521.CohortSpellByID(id)
			highest = max(highest, spell.Level)
		}
		if len(chosen) != want[0] || highest > want[1] {
			t.Errorf("%s prepares %v, want %d of up to level %d", class, chosen, want[0], want[1])
		}
	}

	p.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, p.actor)
	f := p.fighting()
	foe := f.ruled("skeleton", 5, "Bones")[0]
	f.fight(foe)
	f.confirm(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 2)
	cast := ""
	for _, s := range sheet.Spellcasting.Spells {
		if !slices.Contains(s.SlotLevels, 3) {
			continue
		}
		preview := f.previewIntent(castIntent(s.ID, 3))
		if !preview.Available || !slices.ContainsFunc(preview.Targets, func(target game.ActionTarget) bool { return target.ID == foe && target.UnavailableReason == "" }) {
			continue
		}
		request := f.request(preview, foe)
		if preview.MaxTargets > 0 {
			request.TargetID, request.TargetIDs = uuid.Nil, []uuid.UUID{foe}
		}
		f.confirm(request, 12)
		cast = s.ID
		break
	}
	if after := p.sheet(); cast == "" || left(after, "spell-slot-3") != [2]int{1, 2} || left(after, "spell-slot-2") != [2]int{3, 3} {
		t.Fatalf("cast %q with a level 3 slot: %+v", cast, after.Resources)
	}
}

// Pact Magic's slots cast a Wizard's spells and the Wizard's slots a Warlock's,
// each with the ability of the class that prepares the spell. A Short Rest gives
// only the Pact Magic slots back.
func TestIntegrationPactSlotsCastAcrossClasses(t *testing.T) {
	p := newPlaythrough(t, "wizard")
	p.score("intelligence", 18)
	p.score("charisma", 14)
	p.exec(`UPDATE player_characters SET experience=300 WHERE id=$1`, p.actor)
	p.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,features,spellbook,book}','["magic-missile","shield","mage-armor","sleep","thunderwave","detect-magic"]'),'{srd521,features,spellbook,prepared}','["magic-missile","shield","mage-armor","thunderwave"]') WHERE id=$1`, p.actor)
	p.confirm(p.request(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: swap(p.inClass("fixed", p.sheet(), "warlock"), "prepared", "hex", "charm-person")}, uuid.Nil))
	p.openChoices()
	p.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, p.actor)
	sheet := p.sheet()
	if left(sheet, "spell-slot-1") != [2]int{2, 2} || left(sheet, "pact-slot-1") != [2]int{1, 1} {
		t.Fatalf("slots %+v", sheet.Resources)
	}

	f := p.fighting()
	// A Warlock's spells with a Material component need the focus in hand.
	f.exec(`UPDATE items SET rarity='common' WHERE id=$1`, f.item("Orb", `{"srd521_id":"arcane-focus-orb"}`, true))
	foe := f.ruled("knight", 30, "Bram")[0]
	f.fight(foe)
	turn := func(intent game.ActionIntent, resource string, want string) {
		t.Helper()
		f.confirm(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 2)
		preview := f.previewIntent(intent)
		if !preview.Available || !slices.Contains(preview.Costs, game.ActionCost{ResourceID: resource, Amount: 1}) {
			t.Fatalf("%s: %+v", intent.EntryID, preview)
		}
		before := left(p.sheet(), resource)
		request := f.request(preview, foe)
		if preview.MaxTargets > 0 {
			request.TargetID, request.TargetIDs = uuid.Nil, []uuid.UUID{foe}
		}
		if result := f.confirm(request, 3); !strings.Contains(encodeJSON(t, result.AppliedToolCalls), want) {
			t.Fatalf("%s: %s lacks %q", intent.EntryID, encodeJSON(t, result.AppliedToolCalls), want)
		}
		if got := left(p.sheet(), resource); got != [2]int{before[0] - 1, before[1]} {
			t.Fatalf("%s: %s %v after %v", intent.EntryID, resource, got, before)
		}
	}
	turn(castIntent("magic-missile", 1), "pact-slot-1", "")
	turn(castIntent("hex:wisdom", 1), "spell-slot-1", "")
	turn(castIntent("charm-person", 1), "spell-slot-1", `"dc":12`)
	if preview := f.previewIntent(castIntent("magic-missile", 1)); preview.Available {
		t.Fatalf("a cast without any slot: %+v", preview)
	}
}

// Metamagic changes a Wizard's cantrip as it does a Sorcerer's, which still uses
// Intelligence for its attack.
func TestIntegrationMetamagicOnAnotherClassesSpell(t *testing.T) {
	p := newPlaythrough(t, "sorcerer")
	p.score("charisma", 13)
	p.score("intelligence", 18)
	p.toLevel(2, "sorcerer", 6)
	p.exec(`UPDATE player_characters SET experience=900, stats=jsonb_set(stats,'{srd521,features,metamagic}','["quickened-spell","subtle-spell"]') WHERE id=$1`, p.actor)
	known := []string{}
	for _, spell := range p.sheet().Spellcasting.Spells {
		known = append(known, spell.ID)
	}
	cantrips := slices.DeleteFunc([]string{"ray-of-frost", "fire-bolt", "shocking-grasp", "light", "mending", "chill-touch", "acid-splash"}, func(id string) bool { return slices.Contains(known, id) })
	attack := cantrips[0]
	p.confirm(p.request(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: swap(p.inClass("fixed", p.sheet(), "wizard"), "cantrip", cantrips[:3]...)}, uuid.Nil))
	p.openChoices()

	f := p.fighting()
	foe := f.ruled("knight", 30, "Bram")[0]
	f.fight(foe)
	f.confirm(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 2)
	points := left(p.sheet(), srd521.ResourceSorceryPoints)
	result := f.confirm(f.request(f.previewIntent(castIntent(attack+"+quickened-spell", 0)), foe), 15)
	if got := left(p.sheet(), srd521.ResourceSorceryPoints); got != [2]int{points[0] - 2, points[1]} {
		t.Fatalf("Sorcery Points %v after %v", got, points)
	}
	if budget := f.encounter().Budget; budget.BonusAction || !budget.Action {
		t.Fatalf("a Quickened cantrip leaves %+v", budget)
	}
	// +4 Intelligence and a Proficiency Bonus of +2.
	if text := encodeJSON(t, result.AppliedToolCalls); !strings.Contains(text, "(d20 15, total 21)") {
		t.Fatalf("the attack: %s", text)
	}
}

// A Cleric's and a Paladin's Channel Divinity each spend their own uses.
func TestIntegrationChannelDivinityOfTwoClasses(t *testing.T) {
	p := newPlaythrough(t, "cleric")
	p.eligible()
	p.toLevel(2, "cleric", 8)
	var sheet *srd521.CharacterSheet
	for range 3 {
		sheet = p.take("paladin")
	}
	cleric, paladin := srd521.FeatureChannelDivinity, "paladin-"+srd521.FeatureChannelDivinity
	if left(sheet, cleric) != [2]int{2, 2} || left(sheet, paladin) != [2]int{2, 2} {
		t.Fatalf("resources %+v", sheet.Resources)
	}
	p.exec(`UPDATE player_characters SET hp=5 WHERE id=$1`, p.actor)
	weapon := p.ready()
	f := p.fighting()
	foe := f.ruled("skeleton", 30, "Bones")[0]
	f.fight(foe)
	f.confirm(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 2)
	for i, tc := range []struct {
		entry   string
		faces   []int
		cost    string
		cleric  int
		paladin int
	}{
		{srd521.ChannelSacredWeapon + ":" + weapon.String(), nil, paladin, 2, 1},
		{srd521.ChannelDivineSpark + ":" + srd521.SparkRadiant, []int{5, 10}, cleric, 1, 1},
	} {
		preview := f.previewIntent(channel(tc.entry))
		target := uuid.Nil
		if len(tc.faces) > 0 {
			target = foe
		}
		request := f.request(preview, target)
		if !slices.ContainsFunc(preview.Costs, func(c game.ActionCost) bool { return c.ResourceID == tc.cost }) {
			t.Errorf("%s costs %+v, want %s", tc.entry, preview.Costs, tc.cost)
		}
		f.roll(request, tc.faces...)
		if after := p.sheet(); left(after, cleric)[0] != tc.cleric || left(after, paladin)[0] != tc.paladin {
			t.Fatalf("%d: %v and %v", i, left(after, cleric), left(after, paladin))
		}
	}
}

// #1776: Wizard levels count in full for the shared spell slots, while a Wizard learns,
// prepares and copies the spells of its own level: a Cleric 4 and Wizard 2 has level 3
// slots and only level 1 Wizard spells.
func TestIntegrationWizardLearnsByItsOwnLevel(t *testing.T) {
	p := newPlaythrough(t, "cleric")
	p.eligible()
	p.toLevel(4, "cleric", 8)
	p.take("wizard")
	sheet := p.take("wizard")
	for level, want := range []int{4, 3, 3, 0} {
		if got := left(sheet, fmt.Sprintf("spell-slot-%d", level+1)); got != [2]int{want, want} {
			t.Errorf("level %d slots %v, want %d", level+1, got, want)
		}
	}
	highest := func(ids []string) (most int) {
		for _, id := range ids {
			spell, _ := srd521.CohortSpellByID(id)
			most = max(most, spell.Level)
		}
		return most
	}
	if wizard, cleric := highest(p.prepared("wizard")), highest(p.prepared("cleric")); wizard != 1 || cleric != 2 {
		t.Fatalf("prepared spells of up to level %d as a Wizard and %d as a Cleric: %+v", wizard, cleric, p.fighting().savedBuild().Classes)
	}
	// Found spells of a higher level stay out of the book, whatever the slots.
	f := p.fighting()
	f.exec(`UPDATE items SET properties=properties||'{"srd521_gold":1000}' WHERE player_character_id=$1 AND properties ? 'srd521_gold'`, f.actor)
	notes := f.item("Burned page", `{"story_item":true,"srd521_id":"spell-notes","srd521_book_spells":["web","fireball","magic-missile","shield"]}`, false)
	offer, copied := f.offer(notes), ""
	if offer == nil || len(offer.Spells) == 0 {
		t.Fatalf("no offer: %+v", offer)
	}
	for _, s := range offer.Spells {
		if copied = s.ID; highest([]string{s.ID}) != 1 {
			t.Errorf("a Wizard 2 can copy %s", s.ID)
		}
	}
	f.refused(bookIntent(notes, "web"), "Choose spells that can be written.")
	before := len(f.book())
	f.confirm(f.request(f.previewIntent(bookIntent(notes, copied)), uuid.Nil), 1)
	if book := f.book(); len(book) != before+1 || !slices.Contains(book, copied) {
		t.Fatalf("the book: %v", book)
	}
	// The third Wizard level opens level 2 spells.
	if p.take("wizard"); highest(p.prepared("wizard")) > 2 || left(p.sheet(), "spell-slot-4") != [2]int{1, 1} {
		t.Fatalf("Wizard 3: %v", p.prepared("wizard"))
	}
	if offer := f.offer(notes); offer == nil || !slices.ContainsFunc(offer.Spells, func(s srd521.BookSpell) bool { return s.ID == "web" }) || slices.ContainsFunc(offer.Spells, func(s srd521.BookSpell) bool { return s.ID == "fireball" }) {
		t.Fatalf("Wizard 3's offer: %+v", offer)
	}
}
