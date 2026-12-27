//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
)

// wardTable is a level 20 Wizard with what the wards need, who has met Bram.
func wardTable(t *testing.T, spells ...string) sceneTable {
	t.Helper()
	s := travelTable(t, "wizard", spells...)
	s.component(srd521.RestorationDustID, 1000)
	s.component(srd521.SilverRodID, 10)
	s.exec(`UPDATE items SET quantity=10 WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.RestorationDustID)
	return s
}

// ward casts a ward that the storyteller finds possible.
func (s sceneTable) ward(entry string, slot int, values game.SceneAnswers) string {
	s.t.Helper()
	answers := game.SceneAnswers{"what": {"The door of the study. Whoever opens it sets it off, except me"}, "possible": {"yes"}}
	for id, v := range values {
		answers[id] = v
	}
	return outcomes(s.trip(entry, slot, answers))
}

// springs sets off a ward for the storyteller, with these dice.
func (s sceneTable) springs(plan tools.WardSpring, faces ...int) (string, error) {
	s.t.Helper()
	plan.Reason = "the door opens"
	tx, err := testPool.Begin(s.t.Context())
	s.must(err)
	defer tx.Rollback(s.t.Context())
	dice := &fallFaces{faces: faces}
	out, err := engine.SpringWard(s.t.Context(), tx, s.campaign, s.actor, plan, dice)
	if err != nil {
		return "", err
	}
	if dice.calls != len(faces) {
		s.t.Fatalf("%d dice rolled, not %d: %v", dice.calls, len(faces), out)
	}
	s.must(tx.Commit(s.t.Context()))
	return strings.Join(out["results"].([]string), " "), nil
}

func (s sceneTable) springsOn(spell, effect string, names []string, faces ...int) string {
	s.t.Helper()
	plan := tools.WardSpring{Spell: spell, Effect: effect}
	for _, name := range names {
		if name == "me" {
			plan.Character = true
			continue
		}
		plan.Creatures = append(plan.Creatures, tools.WardedCreature{NPCID: s.names[name], StatBlock: "Wight"})
	}
	out, err := s.springs(plan, faces...)
	s.must(err)
	return out
}

func (s sceneTable) wontSpring(plan tools.WardSpring, want string) {
	s.t.Helper()
	if out, err := s.springs(plan); err == nil || !strings.Contains(err.Error(), want) {
		s.t.Fatalf("%q, %v; want %q", out, err, want)
	}
}

func (s sceneTable) under(name, condition string) bool {
	s.t.Helper()
	return s.number(`SELECT count(*) FROM player_characters WHERE id=$1 AND stats#>'{srd521_conditions,instances}' @> jsonb_build_array(jsonb_build_object('condition',$2::text))`, s.names[name], condition) == 1
}

// An explosive rune waits until something in the story sets it off. Edda rolls its
// damage once, and the glyph is gone.
func TestIntegrationGlyphOfWardingExplodes(t *testing.T) {
	s := wardTable(t, srd521.GlyphSpell)
	fire := srd521.GlyphSpell + ":fire"
	dust := s.number(`SELECT sum(quantity) FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.RestorationDustID)
	s.refused(castIntent(fire, 4), "Say what you want to do with Glyph of Warding")
	form := s.shown(castIntent(fire, 4)).SceneForm
	s.must(s.answer(form, game.SceneAnswers{"what": {"The sky"}, "possible": {"no"}, "why": {"Nobody can reach it"}}))
	s.refused(castIntent(fire, 4), "Nobody can reach it")
	has(t, s.ward(fire, 4, nil), "“The door of the study. Whoever opens it sets it off, except me”", "takes 6d8 Fire damage, or half as much on a success")
	if left := s.number(`SELECT sum(quantity) FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.RestorationDustID); left != dust-1 {
		t.Fatalf("%d heaps of dust, then %d", dust, left)
	}
	s.passes(48 * 3600)
	s.mustTell("Call spring_ward when a creature sets it off, and say then what Edda rolls. The DC to notice it is ")

	bram := tools.WardedCreature{NPCID: s.names["Bram"], StatBlock: "Wight"}
	s.wontSpring(tools.WardSpring{Spell: "Symbol", Creatures: []tools.WardedCreature{bram}}, `no "Symbol" working; spring_ward can set off Glyph of Warding`)
	s.wontSpring(tools.WardSpring{Spell: "Glyph of Warding", Effect: "stairs", Creatures: []tools.WardedCreature{bram}}, "leave effect out")
	s.wontSpring(tools.WardSpring{Spell: "Glyph of Warding", Creatures: []tools.WardedCreature{{NPCID: s.names["Bram"], StatBlock: "Emperor"}}}, "Bram needs a stat_block")
	s.wontSpring(tools.WardSpring{Spell: "Glyph of Warding", Creatures: []tools.WardedCreature{{NPCID: uuid.New(), StatBlock: "Wight"}}}, "is there")

	// 6d8 is 9. The wight fails and the caster succeeds.
	s.exec(`UPDATE npcs SET hp=NULL WHERE id=$1`, s.names["Bram"])
	mine := s.characterHP("me")
	out := s.springsOn("glyph of warding", "", []string{"Bram", "me"}, 1, 1, 1, 1, 1, 4, 2, 20)
	has(t, out, "Bram fails the Dexterity save", "takes 9 Fire damage (73 Hit Points left).", "succeeds on the Dexterity save", "takes 4 Fire damage")
	if s.hp(s.names["Bram"]) != 73 || s.characterHP("me") != mine-4 {
		t.Fatalf("Bram has %d, the caster %d of %d", s.hp(s.names["Bram"]), s.characterHP("me"), mine)
	}
	if len(s.storyMagic()) != 0 {
		t.Fatalf("the glyph is still there: %+v", s.storyMagic())
	}
	s.wontSpring(tools.WardSpring{Spell: "Glyph of Warding", Creatures: []tools.WardedCreature{bram}}, "no ward or Contingency that something can set off")

	// One that drops to 0 Hit Points dies. Nobody can dismiss a glyph.
	s.ward(fire, 3, nil)
	s.exec(`UPDATE npcs SET hp=3 WHERE id=$1`, s.names["Bram"])
	has(t, s.springsOn("Glyph of Warding", "", []string{"Bram"}, 1, 1, 1, 1, 1, 1), "takes 5 Fire damage. It dies.")
	s.ward(fire, 3, nil)
	s.refused(castIntent(srd521.GlyphSpell+":"+srd521.StoryEnd, 0), "Choose one of your spells and its option.")
}

// A spell glyph holds a prepared spell with a slot of its own, and casts it on the
// creature that sets it off.
func TestIntegrationSpellGlyph(t *testing.T) {
	s := wardTable(t, srd521.GlyphSpell, srd521.HoldPersonSpell, srd521.FireballSpell, srd521.StinkingCloudSpell, srd521.DisintegrateSpell, srd521.ShieldSpell)
	spell := srd521.GlyphSpell + ":" + srd521.StoredGlyph
	options := func(slot int) (out []string) {
		form := s.shown(castIntent(spell, slot)).SceneForm
		i := slices.IndexFunc(form.Fields, func(f game.SceneField) bool { return f.ID == "spell" })
		for _, o := range form.Fields[i].Options {
			out = append(out, o.ID)
		}
		return out
	}
	if got := options(4); !slices.Contains(got, "fireball::3") || !slices.Contains(got, "fireball::4") || !slices.Contains(got, "hold-person::2") || slices.ContainsFunc(got, func(id string) bool { return strings.HasPrefix(id, srd521.ShieldSpell) }) {
		t.Fatalf("spells for a glyph: %v", got)
	}
	slots := func(level int) int {
		return s.number(`SELECT COALESCE((stats#>>ARRAY['srd521','features','slots_spent',$2])::int,0) FROM player_characters WHERE id=$1`, s.actor, []string{"0", "1", "2", "3", "4", "5"}[level-1])
	}
	has(t, s.ward(spell, 3, game.SceneAnswers{"spell": {"hold-person::2"}}), "It holds Hold Person, cast with a level 2 slot.")
	if slots(2) != 1 || slots(3) != 1 {
		t.Fatalf("spent %d level 2 and %d level 3 slots", slots(2), slots(3))
	}
	s.mustTell("It holds Hold Person, cast with a level 2 slot.")

	// Bram is a Humanoid only as a guard. A wight can't be held.
	guard := []tools.WardedCreature{{NPCID: s.names["Bram"], StatBlock: "Guard"}}
	s.wontSpring(tools.WardSpring{Spell: "Glyph of Warding", Creatures: guard, Character: true}, "affects only one creature at a time")
	out, err := s.springs(tools.WardSpring{Spell: "Glyph of Warding", Creatures: guard}, 2)
	s.must(err)
	has(t, out, "Bram fails the Wisdom save", "it is Paralyzed for 1 minute.")
	s.mustTell("Bram is Paralyzed by it for 1 minute more")
	if s.holding() != "glyph-of-warding Bram" {
		t.Fatalf("held: %q", s.holding())
	}
	s.passes(60)
	if s.holding() != "" || len(s.storyMagic()) != 0 {
		t.Fatalf("after a minute: %+v", s.storyMagic())
	}
	s.ward(spell, 3, game.SceneAnswers{"spell": {"hold-person::2"}})
	has(t, s.springsOn("Glyph of Warding", "", []string{"Bram"}), "Bram is no Humanoid, so Hold Person can't affect it.")

	// A creature that a stored Disintegrate kills is dust.
	s.ward(spell, 6, game.SceneAnswers{"spell": {"disintegrate::6"}})
	s.exec(`UPDATE npcs SET hp=30 WHERE id=$1`, s.names["Bram"])
	has(t, s.springsOn("Glyph of Warding", "", []string{"Bram"}, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 2), "takes 50 Force damage. It dies. It turns to dust, with everything nonmagical that it wears and carries.")

	// Both slots have the same level, and a cloud stays for its full duration.
	s.refill()
	before := slots(3)
	has(t, s.ward(spell, 3, game.SceneAnswers{"spell": {"stinking-cloud::3"}}), "It holds Stinking Cloud, cast with a level 3 slot.")
	if slots(3) != before+2 {
		t.Fatalf("level 3 slots spent: %d, then %d", before, slots(3))
	}
	has(t, s.springsOn("Glyph of Warding", "", []string{"me"}, 1), "it is Poisoned for 6 seconds. It can't take an action or a Bonus Action that turn.")
	if !s.under("me", srd521.ConditionPoisoned) {
		t.Fatal("the cloud doesn't hold the caster")
	}
	s.mustTell("Something has set it off, and it works for 1 minute more. Call spring_ward for each creature that comes into it or ends its turn there.")
	s.passes(60)
	if s.under("me", srd521.ConditionPoisoned) || len(s.storyMagic()) != 0 {
		t.Fatalf("the cloud is still there: %+v", s.storyMagic())
	}
}

// A Symbol glows for 10 minutes. Its hold on a creature goes into a fight and out
// of it again.
func TestIntegrationSymbolHoldsCreatures(t *testing.T) {
	s := wardTable(t, srd521.SymbolSpell, srd521.DispelMagicLow)
	sleep, fear := srd521.SymbolSpell+":"+srd521.SymbolSleep, srd521.SymbolSpell+":"+srd521.SymbolFear
	has(t, s.ward(sleep, 7, nil), "One that fails is Unconscious for 10 minutes")
	s.meets("Bones")
	has(t, s.springsOn("Symbol", "", []string{"Bram", "me"}, 1, 1), "Bram fails the Wisdom save", "it is Unconscious for 10 minutes. Somebody can shake it awake.")
	if !s.under("me", srd521.ConditionUnconscious) || s.holding() != "symbol Bram, symbol Ash the Wizard" && !strings.HasPrefix(s.holding(), "symbol Bram, symbol ") {
		t.Fatalf("held: %q", s.holding())
	}
	// It takes in whoever comes near while it glows, and damage wakes a sleeper.
	has(t, s.springsOn("Symbol", "", []string{"Bones"}, 20), "succeeds on the Wisdom save", "it isn't affected.")
	has(t, s.springsOn("Symbol", "", []string{"Bram"}), "Bram is Unconscious by it already.")
	if _, err := game.NewStoryService(testPool).EndMagic(t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: "Symbol", Which: "Bram", Reason: "somebody shakes Bram"}); err != nil || strings.Contains(s.holding(), "Bram") {
		t.Fatalf("still asleep: %v, %q", err, s.holding())
	}
	s.passes(600)
	if s.under("me", srd521.ConditionUnconscious) || len(s.storyMagic()) != 0 {
		t.Fatalf("after 10 minutes: %+v", s.storyMagic())
	}

	// A frightened wight runs from the caster in the fight, and is still afraid
	// after it.
	s.ward(fear, 7, nil)
	has(t, s.springsOn("Symbol", "", []string{"Bram"}, 2), "it is Frightened for 1 minute. It moves at least 30 feet away from the symbol on each of its turns.")
	s.disclose("Bram")
	s.admit("wight", s.names["Bram"], 20, "none")
	s.fight(s.names["Bram"])
	bram := func() *combat.EncounterActor {
		e := s.encounter()
		return &e.Actors[slices.IndexFunc(e.Actors, func(a combat.EncounterActor) bool { return a.ID == s.names["Bram"] })]
	}
	if !bram().Has(srd521.ConditionFrightened) || len(s.encounter().Afflictions) != 1 || s.encounter().Afflictions[0].Order != srd521.WardAway {
		t.Fatalf("in the fight: %+v, %+v", bram().Conditions, s.encounter().Afflictions)
	}
	near := *s.encounter().SpaceOf(s.names["Bram"]).DistanceFeet
	turn := s.featureTable.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1, 1, 1)
	if far := *s.encounter().SpaceOf(s.names["Bram"]).DistanceFeet; far <= near {
		t.Fatalf("from %d to %d feet: %s", near, far, turn.Narrative)
	}
}

// In a fight the player sets off a ward on their own turn, once the storyteller
// says that the foes do what triggers it.
func TestIntegrationWardGoesOffInAFight(t *testing.T) {
	s := wardTable(t, srd521.GlyphSpell, srd521.SymbolSpell, srd521.GuardsWardsSpell)
	spring := srd521.GlyphSpell + ":" + srd521.StorySpring
	s.ward(srd521.GlyphSpell+":cold", 3, nil)
	s.ward(srd521.SymbolSpell+":"+srd521.SymbolStunning, 7, nil)
	s.ward(srd521.GuardsWardsSpell+":gust-of-wind", 6, nil)
	s.disclose("Bram")
	s.admit("wight", s.names["Bram"], 20, "none")
	s.fight(s.names["Bram"])
	s.wontSpring(tools.WardSpring{Spell: "Symbol", Creatures: []tools.WardedCreature{{NPCID: s.names["Bram"], StatBlock: "Wight"}}}, "a fight is under way")
	s.refused(castIntent(spring, 0), "Say what sets off your Glyph of Warding")
	form := s.shown(castIntent(spring, 0)).SceneForm
	s.mustRefuse(form, game.SceneAnswers{"what": {"It charges through the door"}, "possible": {"yes"}}, "Say which creatures it takes in.")
	s.must(s.answer(form, game.SceneAnswers{"what": {"It stands still"}, "possible": {"no"}, "why": {"The door stays shut"}}))
	s.refused(castIntent(spring, 0), "it doesn't go off: The door stays shut.")
	s.must(s.answer(s.shown(castIntent(spring, 0)).SceneForm, game.SceneAnswers{"what": {"It charges through the door"}, "possible": {"yes"}, "who": {"Bram"}}))
	p := s.previewIntent(castIntent(spring, 0))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "“It charges through the door”. That sets off Glyph of Warding.") {
		t.Fatalf("preview %+v", p)
	}
	before := s.encounter().Budget
	hp := s.hp(s.names["Bram"])
	r := receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID), 4, 4, 4, 4, 4, 2))
	has(t, outcomes(r), "Glyph of Warding: goes off: “It charges through the door”", "Bram: fails the Dexterity save")
	if got := s.encounter().Budget; got.Action != before.Action || got.BonusAction != before.BonusAction {
		t.Fatalf("it took an action: %+v, %+v", before, got)
	}
	// A wight resists Necrotic damage only.
	if got := s.hp(s.names["Bram"]); got != hp-20 {
		t.Fatalf("%d Hit Points, then %d", hp, got)
	}

	stun := srd521.SymbolSpell + ":" + srd521.StorySpring
	s.must(s.answer(s.shown(castIntent(stun, 0)).SceneForm, game.SceneAnswers{"what": {"It steps on the symbol"}, "possible": {"yes"}, "who": {"Bram"}}))
	p = s.previewIntent(castIntent(stun, 0))
	has(t, outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID), 1))), "Bram: fails the Wisdom save", "it is Stunned for 1 minute")
	if e := s.encounter(); len(e.Afflictions) != 1 || !slices.ContainsFunc(e.Actors, func(a combat.EncounterActor) bool { return a.ID == s.names["Bram"] && a.Has(srd521.ConditionStunned) }) {
		t.Fatalf("afflictions %+v", e.Afflictions)
	}
	if s.holding() != "symbol Bram" {
		t.Fatalf("held: %q", s.holding())
	}
	// Dismissing a ward lets go of the creatures that it holds, and no others. A
	// Stunned wight fails a Dexterity save without a roll.
	webs := srd521.GuardsWardsSpell + ":" + srd521.StorySpring
	s.must(s.answer(s.shown(castIntent(webs, 0)).SceneForm, game.SceneAnswers{"what": {"It is dragged to the stairs"}, "possible": {"yes"}, "part": {"stairs"}, "who": {"Bram"}}))
	p = s.previewIntent(castIntent(webs, 0))
	has(t, outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID)))), "it is Restrained")
	if e := s.encounter(); len(e.Afflictions) != 2 {
		t.Fatalf("afflictions %+v", e.Afflictions)
	}
	s.follow(srd521.GuardsWardsSpell + ":" + srd521.StoryEnd)
	if s.holding() != "symbol Bram" || len(s.encounter().Afflictions) != 1 || len(s.storyMagic()) != 1 {
		t.Fatalf("still held: %q, %+v", s.holding(), s.encounter().Afflictions)
	}
}

// Each effect of Guards and Wards works and ends by itself, and the days that a
// caster renews it count towards a ward that stays.
func TestIntegrationGuardsAndWards(t *testing.T) {
	s := wardTable(t, srd521.GuardsWardsSpell, srd521.DispelMagicLow)
	entry := srd521.GuardsWardsSpell + ":gust-of-wind"
	has(t, s.ward(entry, 6, game.SceneAnswers{"what": {"The keep; the password is Ember"}}), "An area of up to 2,500 square feet is warded in four ways.", "It lasts 24 hours.")
	s.mustTell("Call spring_ward when a creature sets it off")
	bram := []tools.WardedCreature{{NPCID: s.names["Bram"], StatBlock: "Wight"}}
	s.wontSpring(tools.WardSpring{Spell: "Guards and Wards", Creatures: bram}, "say in effect which part of Guards and Wards goes off: corridors, stairs, other")
	has(t, s.springsOn("Guards and Wards", "corridors", []string{"Bram"}, 50), "Bram rolls 50 on the d100 (1 to 50): it believes it goes the opposite way from the one it chose.")
	has(t, s.springsOn("Guards and Wards", "corridors", []string{"Bram"}, 51), "the fog doesn't mislead it.")
	has(t, s.springsOn("Guards and Wards", "other", []string{"Bram"}, 1), "Bram fails the Strength save", "It is pushed 15 feet.")
	has(t, s.springsOn("Guards and Wards", "stairs", []string{"Bram"}, 1), "it is Restrained for ", "It breaks free with a Strength (Athletics) check.")
	s.mustTell("Bram is Restrained by it for ")

	// Dispel Magic can end one effect, or the hold on a creature.
	p := s.previewIntent(castIntent(srd521.DispelMagicLow, 3))
	labels := []string{}
	for _, target := range p.Targets {
		labels = append(labels, target.Label)
	}
	has(t, strings.Join(labels, "; "), "the corridors", "the doors", "the stairs", "the last effect")
	end := func(which string) {
		t.Helper()
		_, err := game.NewStoryService(testPool).EndMagic(t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: "Guards and Wards", Which: which, Reason: "somebody dispels it"})
		s.must(err)
	}
	end("stairs")
	if s.holding() != "" {
		t.Fatalf("held without webs: %q", s.holding())
	}
	s.wontSpring(tools.WardSpring{Spell: "Guards and Wards", Effect: "stairs", Creatures: bram}, "corridors, other")
	s.mustTell("something has ended the stairs.")
	for _, which := range []string{"doors", "corridors"} {
		end(which)
	}
	if len(s.storyMagic()) != 1 {
		t.Fatal("it ended with one effect left")
	}
	end("other")
	if len(s.storyMagic()) != 0 {
		t.Fatalf("%+v", s.storyMagic())
	}

	if body := s.characterBody(); strings.Contains(body, "srd521_ward") {
		t.Fatal("the character shows the records of its wards")
	}

	// The next day it is the same area again, and after 365 days it stays.
	s.passes(20 * 3600)
	form := s.shown(castIntent(entry, 6)).SceneForm
	i := slices.IndexFunc(form.Fields, func(f game.SceneField) bool { return f.ID == "area" })
	if i < 0 || len(form.Fields[i].Options) != 2 || !strings.Contains(form.Fields[i].Options[1].Detail, "1 of 365 days in a row: The keep") {
		t.Fatalf("form %+v", form)
	}
	area := form.Fields[i].Options[1].ID
	again := game.SceneAnswers{"what": {"The keep"}, "area": {area}}
	has(t, s.ward(entry, 6, again), "That is day 2 in a row of 365.")
	if m := s.storyMagic(); len(m) != 1 || m[0].Until == 0 || m[0].Ward.Days != 2 {
		t.Fatalf("%+v", m)
	}
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_ward_days,0,days}','364') WHERE id=$1`, s.actor)
	s.passes(24 * 3600)
	has(t, s.ward(entry, 6, again), "You have cast it here for 365 days in a row, so it lasts until dispelled.")
	s.passes(10 * 24 * 3600)
	if m := s.storyMagic(); len(m) != 1 || m[0].Until != 0 {
		t.Fatalf("%+v", m)
	}
	s.mustTell("It lasts until something dispels it.")
}

// Antipathy frightens creatures of one kind for as long as they fail, and leaves
// one alone for a minute after it saves.
func TestIntegrationAntipathySympathy(t *testing.T) {
	s := wardTable(t, srd521.AntipathySympathySpell)
	has(t, s.ward(srd521.AntipathySympathySpell+":"+srd521.Sympathy, 8, game.SceneAnswers{"what": {"The altar, for wights"}}), "One that fails is Charmed", "It lasts 10 days.")
	has(t, s.springsOn("Antipathy/Sympathy", "", []string{"Bram"}, 20), "it isn't affected, and can't be for 1 minute.")
	has(t, s.springsOn("Antipathy/Sympathy", "", []string{"Bram"}), "saved a short while ago, and the ward can't affect it for 1 minute more.")
	s.passes(60)
	has(t, s.springsOn("Antipathy/Sympathy", "", []string{"Bram"}, 1), "it is Charmed for ", "It must move as close as possible on its turns")
	s.mustTell("Bram is Charmed by it for ")
	has(t, s.springsOn("Antipathy/Sympathy", "", []string{"Bram"}, 1), "it is still Charmed.")
	has(t, s.springsOn("Antipathy/Sympathy", "", []string{"Bram"}, 20), "it is free, and the ward can't affect it again for 1 minute.")
	if s.holding() != "" || len(s.storyMagic()) != 1 {
		t.Fatalf("held %q by %+v", s.holding(), s.storyMagic())
	}
	s.passes(10 * 24 * 3600)
	if len(s.storyMagic()) != 0 {
		t.Fatalf("after 10 days: %+v", s.storyMagic())
	}
}

// Private Sanctum secures its area in the ways the caster chose, and says so to
// the storyteller and to spells that teleport.
func TestIntegrationPrivateSanctumSecures(t *testing.T) {
	s := wardTable(t, srd521.PrivateSanctumSpell, srd521.TeleportSpell)
	form := s.shown(castIntent(srd521.PrivateSanctumSpell, 5)).SceneForm
	has(t, form.Help, "A Cube of 5 to 200 feet on each side")
	s.mustRefuse(form, game.SceneAnswers{"what": {"The study"}, "possible": {"yes"}}, "Choose at least one way to secure the area.")
	has(t, s.ward(srd521.PrivateSanctumSpell, 5, game.SceneAnswers{"what": {"The study"}, "secures": {srd521.SanctumTeleport, srd521.SanctumSensors}}),
		"Nothing can teleport into or out of the area.", "Sensors made by Divination spells can't appear inside or pass the edge.", "It lasts 24 hours.")
	s.mustTell("Nothing can teleport into or out of the area")
	has(t, s.shown(castIntent(srd521.TeleportSpell+":"+srd521.TeleportCreatures, 7)).SceneForm.Help, "a Private Sanctum secures “The study”. Sensors made by")
	var here uuid.UUID
	s.must(testPool.QueryRow(t.Context(), `SELECT current_location_id FROM player_characters WHERE id=$1`, s.actor).Scan(&here))
	for way, want := range map[string]bool{srd521.SanctumSensors: true, srd521.SanctumDivination: false, srd521.SanctumTeleport: true} {
		if got, err := game.SecuredAgainst(t.Context(), testPool, s.campaign, here, s.clock(), false, way); err != nil || got != want {
			t.Errorf("secured against %s: %v, %v", way, got, err)
		}
	}
	if got, err := game.SecuredAgainst(t.Context(), testPool, s.campaign, here, s.clock()+24*3600, false, srd521.SanctumSensors); err != nil || got {
		t.Errorf("secured a day later: %v, %v", got, err)
	}
	// A new casting on the same area takes the place of the old one.
	s.passes(12 * 3600)
	area := s.word(`SELECT stats#>>'{srd521_ward_days,0,area_id}' FROM player_characters WHERE id=$1`, s.actor)
	s.ward(srd521.PrivateSanctumSpell, 4, game.SceneAnswers{"what": {"The study"}, "secures": {srd521.SanctumSound}, "area": {area}})
	if m := s.storyMagic(); len(m) != 1 || !slices.Equal(m[0].Ward.Secures, []string{srd521.SanctumSound}) {
		t.Fatalf("%+v", m)
	}
}

// The storyteller sets off a ward with a tool, and the player sees what it did.
func TestIntegrationStorySpringsAWard(t *testing.T) {
	f := newStoryFixture(t)
	_, pc, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	now, err := game.ReadSpellClock(t.Context(), testPool, f.campaign)
	f.must(err)
	springs := func(creatures []any, character bool) map[string]any {
		return map[string]any{"spell": "glyph of warding", "creatures": creatures, "character": character, "reason": "The lid opens"}
	}
	f.refused(uses(domain.SpringWardTool, springs(nil, true)))
	f.must(game.SaveStoryMagic(t.Context(), testPool, f.campaign, f.actor, []game.StoryMagic{{Cast: uuid.New(), Spell: srd521.GlyphSpell, Choice: "cold", Slot: 3, What: "The strongbox", Location: *pc.CurrentLocationID, Place: "The hall", At: now, DC: 13, Ward: &game.WardRecord{}}}))
	f.refused(uses(domain.SpringWardTool, springs(nil, false)))
	turn := f.say("I open the strongbox and forget about the glyph.", tells("Frost bursts from the lid.", uses(domain.SpringWardTool, springs(nil, true))))
	raw, err := json.Marshal(resultOf(t, turn, domain.SpringWardTool))
	f.must(err)
	has(t, string(raw), `"name":"Glyph of Warding"`, "the Dexterity save", "Cold damage")
	if system := f.model.systems[0]; !strings.Contains(system, "Call spring_ward when a creature sets it off") {
		t.Fatalf("the storyteller read:\n%s", system)
	}
}

// A creature that a glyph's Finger of Death kills rises during the storyteller's turn,
// which meets it.
func TestIntegrationStoryGlyphRaisesAZombie(t *testing.T) {
	f := newStoryFixture(t)
	_, pc, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	now, err := game.ReadSpellClock(t.Context(), testPool, f.campaign)
	f.must(err)
	var wat uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO npcs(campaign_id,name,hp,location_id) VALUES($1,'Wat',5,$2) RETURNING id`, f.campaign, *pc.CurrentLocationID).Scan(&wat))
	f.must(game.SaveStoryMagic(t.Context(), testPool, f.campaign, f.actor, []game.StoryMagic{{Cast: uuid.New(), Spell: srd521.GlyphSpell, Choice: srd521.StoredGlyph, Slot: 7, What: "The door", Location: *pc.CurrentLocationID, Place: "The hall", At: now, DC: 13,
		Ward: &game.WardRecord{Stored: fingerOfDeath, StoredSlot: 7, StoredModifier: 5}}}))
	f.say("I send Wat through the door.", tells("Wat falls.", uses(domain.SpringWardTool, map[string]any{"spell": "glyph of warding", "creatures": []any{map[string]any{"npc_id": wat.String(), "stat_block": "Guard"}}, "reason": "It opens the door"})))
	var met bool
	f.must(testPool.QueryRow(t.Context(), `SELECT EXISTS(SELECT 1 FROM session_logs l JOIN npcs n ON n.id=ANY(l.npcs_involved) WHERE l.campaign_id=$1 AND n.name='Wat (Zombie)' AND l.player_input='I send Wat through the door.')`, f.campaign).Scan(&met))
	if !met {
		t.Fatal("the turn didn't meet the Zombie")
	}
}
