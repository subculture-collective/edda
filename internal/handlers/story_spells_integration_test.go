//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// storyMagicTable is a level 20 caster who owns every costly component of the
// story spells.
func storyMagicTable(t *testing.T, class string) sceneTable {
	t.Helper()
	die := 8
	if class == "wizard" {
		die = 4
	}
	s := newSceneTable(t, class, die, false, nil)
	for id, gp := range map[string]int{srd521.GoldDustID: 25, srd521.GemDustID: 5000, srd521.MiniatureDoorID: 15, srd521.AgateID: 1000, srd521.DivinationToolsID: 100, srd521.RareChestID: 5000, srd521.ChestReplicaID: 50} {
		s.component(id, gp)
	}
	// A Somatic spell with no Material component needs a hand without a focus.
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1 AND properties->>'srd521_id'=ANY('{dagger,spellbook}')`, s.actor)
	return s
}

// storyMagic are the caster's live story spells.
func (s sceneTable) storyMagic() []game.StoryMagic {
	s.t.Helper()
	var stats []byte
	var location *uuid.UUID
	s.must(testPool.QueryRow(s.t.Context(), `SELECT stats,current_location_id FROM player_characters WHERE id=$1`, s.actor).Scan(&stats, &location))
	return game.StoryMagicOn(stats, location, s.clock())
}

// follow confirms a later use of a live story spell, and returns what it said.
func (s sceneTable) follow(entry string) string {
	s.t.Helper()
	p := s.previewIntent(castIntent(entry, 0))
	if !p.Available || len(p.Targets) == 0 {
		s.t.Fatalf("%s: %+v", entry, p)
	}
	return receiptAs[srd521.CohortCastReceipt](s.t, s.confirm(s.request(p, p.Targets[0].ID), 3)).Results[0].Outcome
}

// passes moves the campaign clock.
func (s sceneTable) passes(seconds int) {
	s.t.Helper()
	s.advance(seconds/3600, seconds%3600/60)
}

type storySpellCase struct {
	entry string
	slot  int
	// asks are the player's words and the storyteller's answers, or nil for a
	// spell that asks nothing.
	asks game.SceneAnswers
	// says is part of what the casting reports, and lasts how long the sheet
	// says it lasts, or "" for an effect that is over at once.
	says, lasts string
	// after is how the spell ends: "" for time, or a later use.
	after string
}

func words(what string) game.SceneAnswers {
	return game.SceneAnswers{"what": {what}, "possible": {"yes"}}
}

// Every story spell asks what it has to, pays its cost, shows on the sheet for
// as long as it lasts, and ends when it should.
func TestIntegrationStorySpells(t *testing.T) {
	demiplane := words("A door in the cellar wall, a wooden room")
	demiplane["room"] = []string{"new"}
	weather := words("From clear to light clouds, and no wind")
	weather["tells"] = []string{"A thin grey sky, and still air."}
	awaken := words("The old wolf, and Common")
	awaken["tells"] = []string{"A dry, patient wit."}
	path := words("The mill at Harrow")
	path["tells"] = []string{"Nine miles north, by the river road first."}
	for class, cases := range map[string][]storySpellCase{
		"wizard": {
			{entry: "floating-disk", slot: 1, says: "carries up to 500 pounds", lasts: "1 hour left", after: srd521.StoryEnd},
			{entry: "unseen-servant", slot: 1, says: "An Invisible, mindless force", lasts: "1 hour left"},
			{entry: "phantom-steed", slot: 3, says: "Speed of 100 feet", lasts: "1 hour left", after: srd521.StoryEnd},
			{entry: "tiny-hut", slot: 3, says: "A dome reaches 10 feet from the caster", lasts: "8 hours left"},
			{entry: "magnificent-mansion", slot: 7, says: "food for a banquet", lasts: "24 hours left", after: srd521.StoryEnd},
			{entry: "demiplane", slot: 8, asks: demiplane, says: "“A door in the cellar wall, a wooden room”", lasts: "1 hour left", after: srd521.StoryEnd},
			{entry: "rope-trick", slot: 2, says: "up to eight creatures", lasts: "1 hour left"},
			{entry: "arcane-lock", slot: 2, asks: words("The cellar door; Bram may open it"), says: "The lock can't be opened by any means that isn't magic", lasts: "Arcane Lock: The cellar door"},
			{entry: "stone-shape", slot: 4, asks: words("A gap through the garden wall"), says: "“A gap through the garden wall”"},
			{entry: "fabricate", slot: 4, asks: words("Hemp into 50 feet of rope"), says: "“Hemp into 50 feet of rope”"},
			{entry: "passwall", slot: 5, asks: words("The north wall, 5 by 8 feet and 10 deep"), says: "A passage opens", lasts: "1 hour left"},
			{entry: "mirage-arcane", slot: 7, asks: words("The meadow is a marsh"), says: "Terrain up to 1 mile square", lasts: "10 days left", after: srd521.StoryEnd},
			{entry: "control-weather", slot: 8, asks: weather, says: "The weather once the change is complete: “A thin grey sky, and still air.”", lasts: "8 hours left; the change is complete in 40 minutes", after: srd521.EndConcentration},
			{entry: "sequester", slot: 7, asks: words("The crown, until the king returns"), says: "no Divination spell or other magic", lasts: "Sequester: The crown"},
			{entry: "secret-chest", slot: 4, asks: words("The letters and the seal"), says: "go to the Ethereal Plane", lasts: "Secret Chest (on the Ethereal Plane): The letters"},
			{entry: "creation:stone", slot: 6, asks: words("A plinth"), says: "fits in a 10-foot Cube", lasts: "12 hours left"},
			{entry: "move-earth", slot: 6, asks: words("A trench before the gate"), says: "The change is complete in 10 minutes.", lasts: "2 hours left; the change is complete in 10 minutes", after: srd521.EndConcentration},
		},
		"druid": {
			{entry: "create-or-destroy-water:create-water", slot: 3, asks: words("The empty trough"), says: "Up to 30 gallons of clean water"},
			{entry: "create-or-destroy-water:destroy-fog", slot: 1, asks: words("The fog on the bridge"), says: "The fog in a 30-foot Cube is gone."},
			{entry: "awaken", slot: 5, asks: awaken, says: "“A dry, patient wit.”", lasts: "30 days left"},
			{entry: "find-the-path", slot: 6, asks: path, says: "“Nine miles north, by the river road first.”", lasts: "24 hours left", after: srd521.EndConcentration},
			{entry: "stone-shape", slot: 4, asks: words("A bowl"), says: "“A bowl”"},
		},
	} {
		t.Run(class, func(t *testing.T) {
			s := storyMagicTable(t, class)
			for _, c := range cases {
				id, _, _ := strings.Cut(c.entry, ":")
				s.refill()
				s.hold(id)
				if c.asks != nil {
					s.refused(castIntent(c.entry, c.slot), "ask the storyteller whether it can be done")
					s.must(s.answer(s.form(game.SceneFormSubject(s.previewIntent(castIntent(c.entry, c.slot)).Intent)), c.asks))
				}
				p := s.previewIntent(castIntent(c.entry, c.slot))
				if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != s.actor {
					t.Fatalf("%s: %+v", c.entry, p)
				}
				r := receiptAs[srd521.CohortCastReceipt](t, s.confirm(s.request(p, s.actor), 3))
				// The steed is a creature with its own result.
				if (len(r.Results) != 1) != (id == srd521.PhantomSteedSpell) || !strings.Contains(r.Results[0].Outcome, c.says) {
					t.Fatalf("%s: %+v", c.entry, r.Results)
				}
				if form := s.form(game.SceneSubject{Spell: id, Choice: strings.TrimPrefix(strings.TrimPrefix(c.entry, id), ":"), SlotLevel: c.slot}); c.asks != nil && (form == nil || !form.Needed) {
					t.Fatalf("%s kept its answer: %+v", c.entry, form)
				}
				live := s.shownMagic(id)
				if (live != "") != (c.lasts != "") || !strings.Contains(live, c.lasts) {
					t.Fatalf("%s on the sheet: %q, want %q", c.entry, live, c.lasts)
				}
				if c.lasts == "" {
					continue
				}
				switch {
				case c.after == srd521.EndConcentration:
					s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: srd521.EndConcentration}), uuid.Nil), 3)
				case c.after != "":
					if said := s.follow(id + ":" + c.after); !strings.HasPrefix(said, "is over") {
						t.Fatalf("%s: %s", c.entry, said)
					}
				case strings.Contains(c.lasts, "left"):
					last := s.storyMagic()[len(s.storyMagic())-1]
					s.passes(last.Until - s.clock() - 60)
					if s.shownMagic(id) == "" {
						t.Fatalf("%s ended early", c.entry)
					}
					s.passes(60)
				default:
					// It lasts until dispelled.
					s.passes(50 * 86400)
					if s.shownMagic(id) == "" {
						t.Fatalf("%s ended by itself", c.entry)
					}
					continue
				}
				if left := s.shownMagic(id); left != "" {
					t.Fatalf("%s is still there: %q", c.entry, left)
				}
			}
			// What the consumed components were worth is gone, and the rest is there.
			for id, consumed := range map[string]bool{srd521.GoldDustID: class == "wizard", srd521.GemDustID: class == "wizard", srd521.AgateID: class == "druid", srd521.MiniatureDoorID: false, srd521.DivinationToolsID: false, srd521.RareChestID: false, srd521.ChestReplicaID: false} {
				if left := s.number(`SELECT COALESCE(SUM(quantity),0)::int FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, id); (left == 0) != consumed {
					t.Errorf("%s left: %d", id, left)
				}
			}
		})
	}
}

// shownMagic is what the character sheet says of a live story spell, or "".
func (s sceneTable) shownMagic(id string) string {
	s.t.Helper()
	for _, c := range s.sheet().Capabilities {
		if c.ID == id && (strings.Contains(c.Label, "(") || strings.Contains(c.Label, ":")) {
			return c.Label
		}
	}
	return ""
}

// The storyteller says whether a casting can be done. A no keeps the slot, and
// another answer replaces it.
func TestIntegrationStorySpellsAskTheStoryteller(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.FabricateSpell)
	s.hold(srd521.CreationSpell)
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_creation,tool}','"Weaver''s Tools"') WHERE id=$1 AND stats ? 'srd521_creation'`, s.actor)
	cast := castIntent(srd521.FabricateSpell, 4)
	form := s.form(game.SceneFormSubject(s.previewIntent(cast).Intent))
	if form == nil || !form.Needed || form.Title != "What you do with Fabricate" || !strings.Contains(form.Help, "Your character is proficient with Weaver's Tools.") {
		t.Fatalf("form: %+v", form)
	}
	s.mustRefuse(form, game.SceneAnswers{"possible": {"yes"}}, "")
	p := &sceneTeller{replies: []map[string]any{{"possible": "no", "why": "The plate is bolted to the wall"}}}
	s.mustNotAsk(p, form, nil, "", "The raw materials, and what you make of them")
	s.must(s.asks(p, form, game.SceneAnswers{"what": {"The iron plate into a crowbar"}}, ""))
	if q := p.question(); !strings.Contains(q, "The iron plate into a crowbar") || !strings.Contains(q, "Weaver's Tools") || !strings.Contains(q, "Can you see enough of that material within 120 feet") {
		t.Fatalf("the storyteller was asked:\n%s", q)
	}
	s.refused(cast, "The storyteller says that can't be done: The plate is bolted to the wall.")
	if said := s.ruled(); !strings.Contains(said, "Fabricate can't do this: “The iron plate into a crowbar”. The plate is bolted to the wall.") {
		t.Fatalf("history: %s", said)
	}
	form = s.form(game.SceneFormSubject(s.previewIntent(cast).Intent))
	if !form.Needed || len(chosen(form, "what")) != 1 {
		t.Fatalf("after a no: %+v", form)
	}
	p = &sceneTeller{replies: []map[string]any{{"possible": "yes"}}}
	s.must(s.asks(p, form, game.SceneAnswers{"what": {"The planks into a ladder"}}, ""))
	after := s.previewIntent(cast)
	if !after.Available || !strings.Contains(strings.Join(after.Options, " "), "You said: “The planks into a ladder”.") {
		t.Fatalf("after a yes: %+v", after)
	}
	// The answer is for this spell, and Creation's for its material and slot.
	creation := castIntent(srd521.CreationSpell+":stone", 5)
	s.refused(creation, "ask the storyteller")
	s.must(s.answer(s.form(game.SceneFormSubject(s.previewIntent(creation).Intent)), words("A statue")))
	if !s.previewIntent(creation).Available {
		t.Fatalf("%+v", s.previewIntent(creation))
	}
	s.refused(castIntent(srd521.CreationSpell+":gem", 5), "ask the storyteller")
	s.refused(castIntent(srd521.CreationSpell+":stone", 6), "ask the storyteller")

	// An answer given elsewhere doesn't count here.
	s.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, s.actor, s.place("The yard", "town"))
	s.refused(creation, "ask the storyteller")
}

// A later casting can open an earlier room, and the hut stays behind.
func TestIntegrationStorySpellsAndPlaces(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.DemiplaneSpell)
	s.hold(srd521.TinyHutSpell)
	s.hold(srd521.UnseenServantSpell)
	room := func(values game.SceneAnswers) string {
		t.Helper()
		s.refill()
		cast := castIntent(srd521.DemiplaneSpell, 8)
		s.must(s.answer(s.form(game.SceneFormSubject(s.previewIntent(cast).Intent)), values))
		return receiptAs[srd521.CohortCastReceipt](t, s.confirm(s.request(s.previewIntent(cast), s.actor), 3)).Results[0].Outcome
	}
	first := words("A door on the chapel wall, a stone room")
	first["room"] = []string{"new"}
	room(first)
	second := words("A door on the tavern wall, a wooden room")
	second["room"] = []string{"new"}
	room(second)
	again := words("A door on the boulder")
	again["room"] = []string{"1"}
	if said := room(again); !strings.Contains(said, "A door on the boulder (to room 1, made with “A door on the chapel wall, a stone room”)") {
		t.Fatalf("the earlier room: %s", said)
	}
	form := s.form(game.SceneSubject{Spell: srd521.DemiplaneSpell, SlotLevel: 8})
	if options := form.Fields[0].Options; len(options) != 3 || options[2].Detail != "A door on the tavern wall, a wooden room" {
		t.Fatalf("rooms: %+v", options)
	}
	again["room"] = []string{"3"}
	s.mustRefuse(form, again, "")

	cast := func(entry string, slot int) {
		t.Helper()
		s.confirm(s.request(s.previewIntent(castIntent(entry, slot)), s.actor), 3)
	}
	// A second hut ends the first. A second servant is one more.
	cast(srd521.TinyHutSpell, 3)
	cast(srd521.TinyHutSpell, 3)
	cast(srd521.UnseenServantSpell, 1)
	cast(srd521.UnseenServantSpell, 1)
	count := func() map[string]int {
		out := map[string]int{}
		for _, m := range s.storyMagic() {
			out[m.Spell]++
		}
		return out
	}
	if c := count(); c[srd521.TinyHutSpell] != 1 || c[srd521.UnseenServantSpell] != 2 {
		t.Fatalf("live: %v", c)
	}
	s.follow(srd521.UnseenServantSpell + ":" + srd521.StoryEnd)
	yard := s.place("The yard", "town")
	s.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, s.actor, yard)
	if c := count(); c[srd521.TinyHutSpell] != 0 || c[srd521.UnseenServantSpell] != 1 {
		t.Fatalf("live in the yard: %v", c)
	}
}

// Control Weather and Move Earth change again only once the last change is done.
func TestIntegrationStorySpellsChangeAgain(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.ControlWeatherSpell)
	cast := castIntent(srd521.ControlWeatherSpell, 8)
	first := words("Light clouds")
	first["tells"] = []string{"Clouds gather."}
	s.must(s.answer(s.form(game.SceneFormSubject(s.previewIntent(cast).Intent)), first))
	s.confirm(s.request(s.previewIntent(cast), s.actor), 3)
	again := srd521.ControlWeatherSpell + ":" + srd521.StoryWeather
	s.refused(castIntent(again, 0), "Your last change is complete in 40 minutes.")
	s.passes(2400)
	s.refused(castIntent(again, 0), "ask the storyteller")
	next := words("Rain")
	next["tells"] = []string{"A steady rain."}
	s.must(s.answer(s.form(game.SceneFormSubject(s.previewIntent(castIntent(again, 0)).Intent)), next))
	before := s.resources()
	if said := s.follow(again); !strings.Contains(said, "“Rain”") || !strings.Contains(said, "“A steady rain.”") || !strings.Contains(said, "complete in 40 minutes") {
		t.Fatalf("again: %s", said)
	}
	if s.resources() != before {
		t.Fatal("a later change spent a slot")
	}
	if live := s.storyMagic(); len(live) != 1 || live[0].What != "Rain" || live[0].Until-s.clock() != 8*3600-2400 {
		t.Fatalf("live: %+v at %d", live, s.clock())
	}
}

// A new area waits for the last one too, and a ritual spends no slot.
func TestIntegrationStorySpellsMoveEarthAndRituals(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.MoveEarthSpell)
	s.hold(srd521.TinyHutSpell)
	cast := castIntent(srd521.MoveEarthSpell, 6)
	s.must(s.answer(s.form(game.SceneFormSubject(s.previewIntent(cast).Intent)), words("A trench")))
	s.confirm(s.request(s.previewIntent(cast), s.actor), 3)
	area := srd521.MoveEarthSpell + ":" + srd521.StoryArea
	s.refused(castIntent(area, 0), "Your last change is complete in 10 minutes.")
	s.passes(600)
	s.must(s.answer(s.form(game.SceneFormSubject(s.previewIntent(castIntent(area, 0)).Intent)), words("A mound")))
	if said := s.follow(area); !strings.Contains(said, "“A mound”") || !strings.Contains(said, "complete in 10 minutes") {
		t.Fatalf("a new area: %s", said)
	}
	before, start := s.resources(), s.clock()
	ritual := s.previewIntent(castIntent(srd521.TinyHutSpell+":ritual", 0))
	s.confirm(s.request(ritual, s.actor), 3)
	// Eleven minutes of ritual end Move Earth, and the hut starts after them.
	if live := s.storyMagic(); s.resources() != before || s.clock() != start+660 || len(live) != 1 || live[0].Spell != srd521.TinyHutSpell || live[0].Until != s.clock()+8*3600 {
		t.Fatalf("ritual: %d seconds, live %+v", s.clock()-start, live)
	}
}

// The chest goes and comes. A casting waits for a chest that is away, and one
// that stays away too long is lost.
func TestIntegrationSecretChest(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.SecretChestSpell)
	chests := func() int {
		return s.number(`SELECT quantity FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.RareChestID)
	}
	put := func() {
		t.Helper()
		s.refill()
		cast := castIntent(srd521.SecretChestSpell, 4)
		s.must(s.answer(s.form(game.SceneFormSubject(s.previewIntent(cast).Intent)), words("The seal")))
		s.confirm(s.request(s.previewIntent(cast), s.actor), 3)
	}
	recall, hide := srd521.SecretChestSpell+":"+srd521.StoryRecall, srd521.SecretChestSpell+":"+srd521.StoryHide
	put()
	s.refused(castIntent(srd521.SecretChestSpell, 4), "Call your chest back first")
	s.refused(castIntent(hide, 0), "No Secret Chest of yours is there for that.")
	if said := s.follow(recall); !strings.Contains(said, "appears within 5 feet of you") || !strings.Contains(said, "The seal") {
		t.Fatalf("recall: %s", said)
	}
	if said := s.follow(hide); !strings.Contains(said, "goes back to the Ethereal Plane") {
		t.Fatalf("hide: %s", said)
	}
	s.follow(recall)
	put()
	if live := s.storyMagic(); len(live) != 1 || !live[0].Hidden {
		t.Fatalf("live: %+v", live)
	}
	// The highest d100 is over the daily chance until the 80th day.
	if ends := s.storyMagic()[0].Until - s.storyMagic()[0].At; ends != 80*86400 {
		t.Fatalf("ends after %d seconds", ends)
	}
	s.passes(80 * 86400)
	if said := s.follow(recall); !strings.Contains(said, "stays on the Ethereal Plane") || chests() != 0 || len(s.storyMagic()) != 0 {
		t.Fatalf("after 80 days: %s, %d chests, live %+v", said, chests(), s.storyMagic())
	}
	s.refused(castIntent(srd521.SecretChestSpell, 4), "a rare chest you own recorded at 5000 GP or more")
}

// Extended Spell doubles a story spell's time, and a story spell needs its
// component.
func TestIntegrationStorySpellsExtendedAndComponents(t *testing.T) {
	f := newMetamagicTable(t, []string{"extended-spell", "distant-spell", "subtle-spell", "quickened-spell"}, srd521.CreationSpell)
	s := sceneTable{ruledTable: ruledTable{f}, class: "sorcerer"}
	extended := castIntent(srd521.CreationSpell+":gem+extended-spell", 5)
	s.must(s.answer(s.form(game.SceneFormSubject(s.previewIntent(extended).Intent)), words("A glass key")))
	r := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(extended), f.actor)))
	if live := s.storyMagic(); !strings.Contains(r.Results[0].Outcome, "It lasts 20 minutes.") || len(live) != 1 || live[0].Until-live[0].At != 1200 {
		t.Fatalf("extended: %+v, live %+v", r.Results, live)
	}

	w := storyMagicTable(t, "wizard")
	w.hold(srd521.ArcaneLockSpell)
	w.exec(`UPDATE items SET properties=jsonb_set(properties,'{value_gp}','24') WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, w.actor, srd521.GoldDustID)
	w.refused(castIntent(srd521.ArcaneLockSpell, 2), "Arcane Lock needs gold dust you own recorded at 25 GP or more.")
}

// The Staff of the Woodlands casts Awaken for 5 charges, with the storyteller's
// answer and without an agate. The casting still takes 8 hours.
func TestIntegrationStorySpellFromAStaff(t *testing.T) {
	s := storyMagicTable(t, "druid")
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, s.actor)
	s.exec(`DELETE FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.AgateID)
	staff := s.staff(srd521.StaffOfWoodlandsID, 6)
	cast := chargeIntent(srd521.AwakenSpell, staff, 0)
	s.refused(cast, "ask the storyteller")
	awaken := words("The oak at the gate, and Common")
	awaken["tells"] = []string{"An Awakened Tree, slow and kind."}
	s.must(s.answer(s.form(game.SceneFormSubject(s.previewIntent(cast).Intent)), awaken))
	before, start := s.resources(), s.clock()
	r := receiptAs[srd521.CohortCastReceipt](t, s.confirm(s.request(s.previewIntent(cast), s.actor), 3))
	if !strings.Contains(r.Results[0].Outcome, "“An Awakened Tree, slow and kind.”") || s.charges(staff) != 1 || s.resources() != before || s.clock() != start+8*3600 || s.shownMagic(srd521.AwakenSpell) == "" {
		t.Fatalf("%+v, %d charges, %d seconds", r.Results, s.charges(staff), s.clock()-start)
	}
}

// In a fight a servant takes a Bonus Action to command, and a casting takes the
// Magic action.
func TestIntegrationStorySpellsInAFight(t *testing.T) {
	f := newWizardCastTable(t, srd521.UnseenServantSpell, srd521.TinyHutSpell, srd521.FloatingDiskSpell)
	f.monkWolfFoe(5)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(castIntent(srd521.TinyHutSpell, 3), "")
	command := castIntent(srd521.UnseenServantSpell+":"+srd521.StoryCommand, 0)
	f.refused(command, "")
	request := f.request(f.previewIntent(castIntent(srd521.UnseenServantSpell, 1)), f.actor)
	f.rollsBack(request, nil, actionStages...)
	f.roll(request)
	if b := f.encounter().Budget; b.Action || !b.BonusAction {
		t.Fatalf("after the casting: %+v", b)
	}
	p := f.previewIntent(command)
	if !p.Available || len(p.Targets) != 1 || p.Costs[0].ResourceID != "bonus-action" {
		t.Fatalf("command: %+v", p)
	}
	request = f.request(p, p.Targets[0].ID)
	request, result := f.races(request)
	f.replays(request, result)
	if b := f.encounter().Budget; b.BonusAction {
		t.Fatalf("after the command: %+v", b)
	}
	f.refused(command, "")
	// Dismissing it takes no action.
	end := f.previewIntent(castIntent(srd521.UnseenServantSpell+":"+srd521.StoryEnd, 0))
	f.roll(f.request(end, end.Targets[0].ID))
	if s := f.sheet(); hasCapability(s, srd521.UnseenServantSpell) {
		t.Fatal("the servant is still there")
	}
}

func ends(spell, which string) llm.ToolCall {
	return uses(domain.EndMagicTool, map[string]any{"spell": spell, "which": which, "reason": "The story broke it"})
}

// The storyteller reads what the character's story spells do, and ends one that
// the story breaks.
func TestIntegrationStoryEndsMagic(t *testing.T) {
	f := newStoryFixture(t)
	cast := func(m game.StoryMagic) {
		t.Helper()
		_, pc, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, f.actor, testUserID, false)
		f.must(err)
		now, err := game.ReadSpellClock(t.Context(), testPool, f.campaign)
		f.must(err)
		m.Cast, m.Location, m.Place, m.At = uuid.New(), *pc.CurrentLocationID, "The hall", now
		if m.Until > 0 {
			m.Until += now
		}
		f.must(game.SaveStoryMagic(t.Context(), testPool, f.campaign, f.actor, append(game.StoryMagicOn(pc.Stats, pc.CurrentLocationID, now), m)))
	}
	live := func() (out []string) {
		_, pc, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, f.actor, testUserID, false)
		f.must(err)
		now, err := game.ReadSpellClock(t.Context(), testPool, f.campaign)
		f.must(err)
		for _, m := range game.StoryMagicOn(pc.Stats, pc.CurrentLocationID, now) {
			out = append(out, strings.TrimSpace(m.Spell+" "+m.What))
		}
		return out
	}
	f.refused(ends("Tiny Hut", ""))
	cast(game.StoryMagic{Spell: srd521.UnseenServantSpell, Until: 3600})
	cast(game.StoryMagic{Spell: srd521.ArcaneLockSpell, What: "The cellar door"})
	cast(game.StoryMagic{Spell: srd521.ArcaneLockSpell, What: "The strongbox"})
	cast(game.StoryMagic{Spell: srd521.TinyHutSpell, Until: 8 * 3600})
	turn := f.say("The servant carries the lamp.", tells("The bandit's club shatters the servant.", ends("unseen servant", "")))
	system := f.model.systems[0]
	for _, want := range []string{"- Magic: the character has cast Unseen Servant, which lasts 1 hour more. An Invisible, mindless force", "a task would take it more than 60 feet from the character", "has cast Arcane Lock: “The strongbox”", "has cast Tiny Hut, which lasts 8 hours more"} {
		if !strings.Contains(system, want) {
			t.Fatalf("the storyteller didn't read %q in:\n%s", want, system)
		}
	}
	if data := resultOf(t, turn, domain.EndMagicTool); data["name"] != "Unseen Servant" {
		t.Fatalf("ended: %v", data)
	}
	f.refused(ends("Arcane Lock", ""))
	f.refused(ends("Arcane Lock", "the gate"))
	f.say("I tell her the word.", tells("She dispels the lock on the box.", ends("Arcane Lock", "strongbox")))
	if got := live(); !slices.Equal(got, []string{"arcane-lock The cellar door", "tiny-hut"}) {
		t.Fatalf("live: %v", got)
	}
}
