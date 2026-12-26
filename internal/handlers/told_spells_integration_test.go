//go:build integration

package handlers_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// with adds answers to what words says.
func with(what string, more map[string]string) game.SceneAnswers {
	out := words(what)
	for id, one := range more {
		out[id] = []string{one}
	}
	return out
}

// toldCase is one casting of an older spell that the storyteller plays.
type toldCase struct {
	entry string
	slot  int
	asks  game.SceneAnswers
	// says is part of what the casting reports, and lasts part of what the sheet says
	// then, or "".
	says, lasts string
	// next is a later use, with its answers and part of what it reports.
	next     string
	nextAsks game.SceneAnswers
	nextSays string
	face     int
}

// told casts an older spell with the storyteller's answers and returns what it reports.
func (s sceneTable) told(entry string, slot int, values game.SceneAnswers, face int) string {
	s.t.Helper()
	cast := castIntent(entry, slot)
	if values != nil {
		form := s.shown(cast).SceneForm
		if form == nil {
			s.t.Fatalf("%s asks nothing: %+v", entry, s.shown(cast))
		}
		s.must(s.answer(form, values))
	}
	p := s.previewIntent(cast)
	if !p.Available || len(p.Targets) == 0 {
		s.t.Fatalf("%s: %q %+v", entry, p.Reason, p)
	}
	return outcomes(receiptAs[srd521.CohortCastReceipt](s.t, s.confirm(s.request(p, p.Targets[0].ID), face)))
}

// Without a ruling by hand, the storyteller plays the spells that needed one: the player
// says what they want, the storyteller answers, and Edda pays the cost and keeps the time.
func TestIntegrationToldSpells(t *testing.T) {
	for class, cases := range map[string][]toldCase{
		"wizard": {
			{entry: "dancing-lights:lights", says: "Up to four lights as large as a torch", lasts: "1 minute left", next: srd521.DancingLightsMove, nextSays: "move up to 60 feet"},
			{entry: "dancing-lights:form", says: "Four lights join into one glowing shape", lasts: "1 minute left"},
			{entry: "mage-hand:manifest", says: "A spectral hand floats", lasts: "1 minute left", next: srd521.MageHandControl, nextAsks: words("It opens the hatch"), nextSays: "“It opens the hatch”"},
			{entry: "mage-hand:use", asks: words("It lifts the latch"), says: "“It lifts the latch”", lasts: "1 minute left"},
			{entry: "message", asks: with("Bram, by the gate: wait for us", map[string]string{"tells": "I'll wait."}), says: "The answer: “I'll wait.”"},
			{entry: "minor-illusion:sound", asks: words("A dog barks behind the shed"), says: "“A dog barks behind the shed”", lasts: "1 minute left"},
			{entry: "minor-illusion:image", asks: words("A crate in the doorway"), says: "The image of an object appears", lasts: "1 minute left"},
			{entry: "mending", asks: words("The torn cloak"), says: "One break or tear in an object is mended"},
			{entry: "disguise-self", slot: 1, asks: words("A tall guard in blue"), says: "look different", lasts: "1 hour left"},
			{entry: "illusory-script", slot: 1, asks: words("On a page, for Bram: meet me at dawn. Others see a bill."), says: "reads the hidden text", lasts: "10 days left"},
			{entry: "silent-image", slot: 1, asks: words("A bear in the yard"), says: "“A bear in the yard”", lasts: "10 minutes left", next: srd521.SilentImageMove, nextAsks: words("The bear walks to the well"), nextSays: "“The bear walks to the well”"},
			{entry: "knock", slot: 2, asks: with("The chest", map[string]string{"tells": "Its one lock opens."}), says: "The answer: “Its one lock opens.”"},
			{entry: "locate-object:specific", slot: 2, asks: with("My grandfather's sword", map[string]string{"tells": "It is north, and still."}), says: "It is north, and still.", lasts: "10 minutes left", next: srd521.CohortSense, nextAsks: game.SceneAnswers{"tells": {"It moves east now."}}, nextSays: "It moves east now."},
			{entry: "magic-mouth", slot: 2, asks: with("The statue's lips, when somebody opens the door, every time", map[string]string{"message": "Who goes there?"}), says: "The message: “Who goes there?”", lasts: "Magic Mouth: The statue's lips"},
			{entry: "clairvoyance:seeing", slot: 3, asks: with("The cellar of this house", map[string]string{"tells": "Three men play dice."}), says: "Three men play dice.", lasts: "you see through it", next: srd521.ClairvoyanceSwitch, nextAsks: game.SceneAnswers{"tells": {"They argue about a debt."}}, nextSays: "you hear through it now. "},
			{entry: "major-image", slot: 3, asks: words("A roaring ogre"), says: "with the sounds, smells and temperature", lasts: "10 minutes left", next: srd521.MajorImageMove, nextAsks: words("The ogre stamps toward the gate"), nextSays: "“The ogre stamps toward the gate”"},
			{entry: "major-image", slot: 4, asks: words("A lasting fountain"), says: "It lasts until dispelled", lasts: "until dispelled", next: srd521.MajorImageMove, nextAsks: words("The fountain turns to ice"), nextSays: "“The fountain turns to ice”"},
			{entry: "sending", slot: 3, asks: with("Captain Ilse, whom I sailed with", map[string]string{"message": "Come to Harrow by the new moon.", "elsewhere": "no", "tells": "I'll be there."}), says: "The answer: “I'll be there.”"},
			{entry: "arcane-eye", slot: 4, asks: with("Just inside the keyhole", map[string]string{"tells": "A dark hall."}), says: "A dark hall.", lasts: "1 hour left", next: srd521.ArcaneEyeMove, nextAsks: with("Down the hall", map[string]string{"tells": "A guard asleep on a stool."}), nextSays: "A guard asleep on a stool."},
			{entry: "hallucinatory-terrain", slot: 4, asks: words("The meadow is a swamp"), says: "looks, sounds and smells like another kind", lasts: "24 hours left"},
			{entry: "locate-creature:specific", slot: 4, asks: with("Bram", map[string]string{"tells": "Nothing: too far."}), says: "Nothing: too far.", lasts: "1 hour left", next: srd521.CohortSense, nextAsks: game.SceneAnswers{"tells": {"Now he is west."}}, nextSays: "Now he is west."},
			{entry: "legend-lore", slot: 5, asks: with("The crown of Harrow", map[string]string{"tells": "Whoever wears it dreams of drowning."}), says: "Whoever wears it dreams of drowning."},
			{entry: "programmed-illusion", slot: 6, asks: words("A king speaks from the throne when somebody bows"), says: "Nobody can see the illusion until", lasts: "Programmed Illusion: A king"},
			{entry: "seeming", slot: 5, asks: game.SceneAnswers{"what": {"Two old farmers"}, "who": {"me", "Bram"}, "possible": {"yes"}}, says: "Two old farmers", lasts: "8 hours left"},
			{entry: "detect-magic", slot: 1, says: "senses the magical effects within 30 feet", lasts: "10 minutes left", next: srd521.CohortSense, nextAsks: game.SceneAnswers{"tells": {"Something in the chest."}}, nextSays: "The answer: “Something in the chest.”"},
			{entry: "detect-magic", slot: 1, says: "senses the magical effects within 30 feet", lasts: "10 minutes left", next: srd521.CohortStudyAura, nextAsks: with("The ring in the chest", map[string]string{"tells": "Conjuration."}), nextSays: "“The ring in the chest”. The answer: “Conjuration.”"},
			{entry: "detect-thoughts", slot: 2, asks: game.SceneAnswers{"tells": {"Two minds upstairs."}}, says: "The answer: “Two minds upstairs.”", lasts: "1 minute left", next: srd521.CohortReadThoughtsAgain, nextAsks: with("The guard at the door", map[string]string{"tells": "He is hungry."}), nextSays: "“The guard at the door”. The answer: “He is hungry.”"},
			{entry: "contact-other-plane", slot: 5, asks: game.SceneAnswers{"what": {"An old sage: is the king alive?"}, "tells": {"Yes."}}, says: "The answer: “Yes.”", face: 20},
			{entry: "scrying:location", slot: 5, asks: with("The throne room of Harrow", map[string]string{"tells": "It is empty."}), says: "It is empty.", lasts: "10 minutes left", next: srd521.ScryingObserve, nextAsks: game.SceneAnswers{"tells": {"The king walks in."}}, nextSays: "The king walks in."},
			{entry: "arcanists-magic-aura:mask-as-fey", slot: 2, asks: words("Bram, who agrees"), says: "treat the creature as Fey", lasts: "24 hours left"},
			{entry: "arcanists-magic-aura:appear-nonmagical", slot: 2, asks: with("The amulet on the table", map[string]string{"area": "new"}), says: "the object seems nonmagical", lasts: "24 hours left"},
			{entry: "mislead", slot: 5, says: "A double of the caster appears", lasts: "1 hour left", next: srd521.MisleadMove, nextAsks: words("It runs to the gate and shouts"), nextSays: "“It runs to the gate and shouts”"},
		},
		"cleric": {
			{entry: "detect-evil-and-good", slot: 1, asks: game.SceneAnswers{"tells": {"A Fiend behind the altar."}}, says: "A Fiend behind the altar.", lasts: "10 minutes left", next: srd521.CohortSense, nextAsks: game.SceneAnswers{"tells": {"It is gone."}}, nextSays: "It is gone."},
			{entry: "detect-poison-and-disease", slot: 1, asks: game.SceneAnswers{"tells": {"Poison in the wine."}}, says: "Poison in the wine.", lasts: "10 minutes left", next: srd521.CohortSense, nextAsks: game.SceneAnswers{"tells": {"Nothing now."}}, nextSays: "Nothing now."},
			{entry: "find-traps", slot: 2, asks: game.SceneAnswers{"tells": {"There is one: it drops you into something."}}, says: "it drops you into something"},
		},
		"druid": {
			{entry: "animal-messenger", slot: 2, asks: with("The raven on the fence, to the mill at Harrow, for the miller", map[string]string{"message": "The bridge is out.", "beast": "raven", "miles": "10"}), says: "sets off", lasts: "the Raven gets there in 4 hours 48 minutes", face: 2},
			{entry: "commune-with-nature:settlements,portals,water", slot: 5, asks: game.SceneAnswers{"possible": {"yes"}, "tells": {"One village, no portal, a spring to the north."}}, says: "One village, no portal, a spring to the north."},
		},
	} {
		t.Run(class, func(t *testing.T) {
			s := storyMagicTable(t, class)
			s.meets("Bram")
			for id, gp := range map[string]int{srd521.MagicMouthJadeID: 100, "ink": 100, srd521.ClairvoyanceEyeID: 100, srd521.IncenseID: 250, srd521.IvoryStripID: 50, srd521.ScryingFocusID: 1000} {
				s.component(id, gp)
			}
			s.component(srd521.MagicMouthJadeID, 25) // Magic Mouth uses up the other one.
			s.exec(`UPDATE items SET quantity=4 WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.IvoryStripID)
			for _, c := range cases {
				id, choice, _ := strings.Cut(c.entry, ":")
				s.refill()
				s.hold(id)
				if id == srd521.SeemingSpell {
					s.here("Commoner", 10, "Bram")
				}
				if c.asks != nil {
					s.refused(castIntent(c.entry, c.slot), "sk the storyteller")
				}
				if said := s.told(c.entry, c.slot, c.asks, max(c.face, 3)); !strings.Contains(said, c.says) {
					t.Fatalf("%s: %q, want %q", c.entry, said, c.says)
				}
				if c.asks != nil {
					if form := s.form(game.SceneSubject{Spell: id, Choice: choice, SlotLevel: c.slot}); form == nil || !form.Needed {
						t.Fatalf("%s kept its answer: %+v", c.entry, form)
					}
				}
				live := s.shownMagic(id)
				if (live != "") != (c.lasts != "") || !strings.Contains(live, c.lasts) {
					t.Fatalf("%s on the sheet: %q, want %q", c.entry, live, c.lasts)
				}
				if c.next != "" {
					if said := s.told(id+":"+c.next, 0, c.nextAsks, 3); !strings.Contains(said, c.nextSays) {
						t.Fatalf("%s then: %q, want %q", c.entry, said, c.nextSays)
					}
					if s.shownMagic(id) == "" {
						t.Fatalf("%s ended with its later use", c.entry)
					}
				}
				if live == "" || !strings.Contains(live, " left") {
					continue
				}
				last := s.storyMagic()[len(s.storyMagic())-1]
				s.passes(last.Until - s.clock())
				if left := s.shownMagic(id); left != "" {
					t.Fatalf("%s is still there: %q", c.entry, left)
				}
			}
		})
	}
}

// notice is the question what one enemy makes of an illusion.
func (s sceneTable) notice(name string) string { return "notice:" + s.names[name].String() }

// In a fight the storyteller says what each enemy makes of an illusion, and the enemies act
// on it on their turns: they take it for real, examine it, or go at it and find out.
func TestIntegrationIllusionsInAFight(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.SilentImageSpell)
	s.meets("Bones", "Tam")
	s.against(60, map[string]string{"Bones": "zombie", "Tam": "berserker"})
	s.healthy("Bones", "Tam")
	cast, notice := castIntent(srd521.SilentImageSpell, 1), srd521.SilentImageSpell+":"+srd521.FoesNotice
	if s.lists(notice) {
		t.Fatal("offered without an image")
	}
	form := s.shown(cast).SceneForm
	if form == nil || len(field(t, form, s.notice("Bones")).Options) != 4 {
		t.Fatalf("form: %+v", form)
	}
	wall := words("A wall of thorns between us")
	s.mustRefuse(form, wall, "makes of it")
	wall[s.notice("Bones")], wall[s.notice("Tam")] = []string{srd521.NoticeHeeds}, []string{srd521.NoticeStudies}
	s.must(s.answer(form, wall))
	p := s.previewIntent(cast)
	if !p.Available || !containsCost(p.Costs, "magic-action", 1) {
		t.Fatalf("%+v", p)
	}
	has(t, strings.Join(p.Options, " "), "You said: “A wall of thorns between us”.", "The storyteller says what each enemy makes of it.")
	request := s.request(p, s.actor)
	s.rollsBack(request, nil, actionStages...)
	s.roll(request)
	if b := s.encounter().Budget; b.Action || !b.BonusAction {
		t.Fatalf("after the casting: %+v", b)
	}
	bones, tam := s.feet("Bones"), s.feet("Tam")
	has(t, s.ends(20), "Bones takes your Silent Image for real and spends its turn on it.", "Tam takes a Study action to examine your Silent Image, an Intelligence (Investigation) check", "and knows it for an illusion.")
	if s.feet("Bones") != bones || s.feet("Tam") != tam {
		t.Fatalf("Bones went from %d to %d feet, Tam from %d to %d", bones, s.feet("Bones"), tam, s.feet("Tam"))
	}
	s.mustTell("Knowing it for an illusion: Tam")

	// Tam isn't asked about again, and Bones doesn't fall for the same image twice.
	if !s.lists(notice) {
		t.Fatal("not offered in a fight")
	}
	s.refused(castIntent(notice, 0), "Ask the storyteller what your enemies make of your Silent Image.")
	form = s.shown(castIntent(notice, 0)).SceneForm
	if form == nil || len(form.Fields) != 1 || len(field(t, form, s.notice("Bones")).Options) != 3 {
		t.Fatalf("form: %+v", form)
	}
	has(t, form.Help, "You said: “A wall of thorns between us”.")
	s.must(s.answer(form, game.SceneAnswers{s.notice("Bones"): {srd521.NoticeStudies}}))
	has(t, s.ruled(), "The GM ruled on what your enemies make of your Silent Image.")
	has(t, s.follow(notice), "your enemies act on it on their next turns")
	if b := s.encounter().Budget; !b.Action || !b.BonusAction {
		t.Fatalf("it took an action: %+v", b)
	}
	has(t, s.ends(1), "Bones takes a Study action to examine your Silent Image", "and finds nothing wrong with it.", "Tam")
	if s.feet("Tam") >= tam {
		t.Fatalf("Tam stays %d feet away", s.feet("Tam"))
	}

	// A new look is new to whoever still takes it for real.
	move := castIntent(srd521.SilentImageSpell+":"+srd521.SilentImageMove, 0)
	form = s.shown(move).SceneForm
	if form == nil || len(field(t, form, s.notice("Bones")).Options) != 4 {
		t.Fatalf("form: %+v", form)
	}
	thorns := words("The thorns grow toward Bones")
	thorns[s.notice("Bones")] = []string{srd521.NoticeTouches}
	s.must(s.answer(form, thorns))
	p = s.previewIntent(move)
	if !p.Available || !containsCost(p.Costs, "magic-action", 1) {
		t.Fatalf("%+v", p)
	}
	s.roll(s.request(p, p.Targets[0].ID))
	has(t, s.passesTurn(), "Bones spends its turn on your Silent Image, finds nothing solid there and knows it for an illusion.")
	s.mustTell("Knowing it for an illusion: Tam and Bones")
	if s.lists(notice) {
		t.Fatal("offered though everybody knows")
	}
	bones = s.feet("Bones")
	s.passesTurn()
	if s.feet("Bones") >= bones {
		t.Fatalf("Bones stays %d feet away", s.feet("Bones"))
	}
}

// The storyteller's answer decides: a no keeps the slot, a creature can resist, a message
// can get lost, and nobody has a legend to tell about what isn't famous.
func TestIntegrationToldSpellAnswers(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.meets("Bram")
	for id, gp := range map[string]int{srd521.IncenseID: 250, srd521.IvoryStripID: 50, srd521.MagicMouthJadeID: 10} {
		s.component(id, gp)
	}
	s.exec(`UPDATE items SET quantity=4 WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.IvoryStripID)
	for _, id := range []string{srd521.KnockSpell, srd521.LegendLoreSpell, srd521.SendingSpell, srd521.LocateObjectSpell, srd521.MagicMouthSpell, srd521.SilentImageSpell, srd521.DispelMagicLow} {
		s.hold(id)
	}

	knock := castIntent(srd521.KnockSpell, 2)
	teller := &sceneTeller{replies: []map[string]any{{"possible": "no", "why": "The door isn't locked, only stuck"}}}
	s.must(s.asks(teller, s.shown(knock).SceneForm, game.SceneAnswers{"what": {"The cellar door"}}, ""))
	has(t, teller.question(), "The cellar door", "does something hold it shut, such as a lock, a bar or Arcane Lock?")
	s.refused(knock, "The storyteller says that can't be done: The door isn't locked, only stuck.")
	has(t, s.ruled(), "Knock can't do this: “The cellar door”.")

	// Only casting Legend Lore shows whether its subject is famous.
	lore := castIntent(srd521.LegendLoreSpell, 5)
	form := s.shown(lore).SceneForm
	s.must(s.answer(form, game.SceneAnswers{"what": {"Bram's hat"}, "possible": {"no"}}))
	if said := s.ruled(); strings.Contains(said, "can't") || !strings.Contains(said, "The GM ruled on your Legend Lore: “Bram's hat”.") {
		t.Fatalf("history: %s", said)
	}
	has(t, s.told(srd521.LegendLoreSpell, 5, nil, 3), "“Bram's hat”. Sad notes on a trombone sound")
	if s.left(srd521.IncenseID) != 0 || s.left(srd521.IvoryStripID) != 4 {
		t.Fatalf("incense %d, ivory %d", s.left(srd521.IncenseID), s.left(srd521.IvoryStripID))
	}

	// One Sending in twenty gets lost on its way to another plane.
	s.refill()
	far := with("Ilse, in the Feywild", map[string]string{"message": "Where are you?", "elsewhere": "yes", "tells": "Under the hill."})
	long := maps.Clone(far)
	long["message"] = []string{strings.Repeat("word ", srd521.MessageWords+1)}
	form = s.shown(castIntent(srd521.SendingSpell, 3)).SceneForm
	s.mustRefuse(form, long, "up to 25 words")
	lost := s.told(srd521.SendingSpell, 3, far, 1)
	has(t, lost, "The message doesn't get to the other plane (d20 1), and you know it")
	if strings.Contains(lost, "Under the hill") {
		t.Fatalf("an answer to a lost message: %s", lost)
	}
	has(t, s.told(srd521.SendingSpell, 3, far, 2), "The answer: “Under the hill.”")

	// The nearest object of a kind needs no words from the player.
	key := srd521.LocateObjectSpell + ":nearest-key"
	form = s.shown(castIntent(key, 2)).SceneForm
	if form == nil || len(form.Fields) != 1 || form.Fields[0].ID != "tells" {
		t.Fatalf("form: %+v", form)
	}
	has(t, s.told(key, 2, game.SceneAnswers{"tells": {"Under the mat."}}, 3), "“the nearest key”. The answer: “Under the mat.”")

	// Another Concentration spell takes the place of the first one.
	s.told(srd521.SilentImageSpell, 1, words("A fire"), 3)
	if s.shownMagic(srd521.LocateObjectSpell) != "" || s.shownMagic(srd521.SilentImageSpell) == "" {
		t.Fatalf("live: %v", s.lasting())
	}
	has(t, s.dispels(3, "Silent Image", 3), "Silent Image: the spell ends")
	if got := s.lasting(); len(got) != 0 || s.concentrationOf() != nil {
		t.Fatalf("still working: %v, concentrating on %+v", got, s.concentrationOf())
	}

	// As a Ritual it takes no slot, and a dispelled mouth says nothing.
	before := s.slotsSpent(2)
	s.told(srd521.MagicMouthSpell+":"+srd521.CohortRitual, 0, with("The door, when it opens, once", map[string]string{"message": "Welcome."}), 3)
	if s.slotsSpent(2) != before || s.left(srd521.MagicMouthJadeID) != 0 {
		t.Fatalf("level 2 slots spent %d, before %d; jade %d", s.slotsSpent(2), before, s.left(srd521.MagicMouthJadeID))
	}
	has(t, s.dispels(3, "Magic Mouth", 3), "Magic Mouth: the spell ends")
}

// A Beast can resist Animal Messenger, and one that is too slow loses the message.
func TestIntegrationToldAnimalMessenger(t *testing.T) {
	s := storyMagicTable(t, "druid")
	s.hold(srd521.AnimalMessengerSpell)
	send := func(beast, miles string, slot, face int) string {
		t.Helper()
		s.refill()
		return s.told(srd521.AnimalMessengerSpell, slot, with("To the mill, for the miller", map[string]string{"message": "The bridge is out.", "beast": beast, "miles": miles}), face)
	}
	has(t, send("raven", "10", 2, 20), "Raven: succeeds on its Charisma saving throw (18 against DC ", "It doesn't carry your message")
	has(t, send("venomous-snake", "10", 2, 1), "Venomous Snake: succeeds on its Charisma saving throw by itself, because its Challenge Rating isn't 0.")
	if s.shownMagic(srd521.AnimalMessengerSpell) != "" {
		t.Fatal("a messenger is on its way")
	}
	has(t, send("rat", "30", 2, 1), "Rat: fails its Charisma saving throw (")
	has(t, s.shownMagic(srd521.AnimalMessengerSpell), "24 hours left", "the Rat won't get there before the spell ends")
	s.mustTell("The spell ends before the Rat arrives, so nobody gets the message")
	s.passes(day)
	if s.shownMagic(srd521.AnimalMessengerSpell) != "" {
		t.Fatal("the first messenger still goes on")
	}
	has(t, send("rat", "30", 3, 1), "sets off")
	has(t, s.shownMagic(srd521.AnimalMessengerSpell), "3 days left", "the Rat gets there in 28 hours 48 minutes")
	s.passes(29 * 3600)
	s.mustTell("The Rat has arrived and has given the message")

	// A Beast can set off from the middle of a fight.
	s.meets("Bones")
	s.against(60, map[string]string{"Bones": "zombie"})
	has(t, send("raven", "10", 2, 1), "Raven: fails its Charisma saving throw (", "sets off")
	if s.encounter().Budget.Action {
		t.Fatal("the casting took no action")
	}
}

// The storyteller also plays these spells from a scroll, a wish, an invocation and an item.
func TestIntegrationToldSpellsFromElsewhere(t *testing.T) {
	t.Run("scroll and wish", func(t *testing.T) {
		s := storyMagicTable(t, "wizard")
		s.hold(srd521.WishSpell)
		s.hold(srd521.SilentImageSpell)
		play := func(intent game.ActionIntent, values game.SceneAnswers) string {
			t.Helper()
			s.refused(intent, "sk the storyteller")
			s.must(s.answer(s.shown(intent).SceneForm, values))
			p := s.previewIntent(intent)
			if !p.Available {
				t.Fatalf("%+v", p)
			}
			return outcomes(receiptAs[srd521.CohortCastReceipt](t, s.confirm(s.request(p, p.Targets[0].ID), 20)))
		}
		scroll := s.scrollOf(srd521.SilentImageSpell, 1)
		has(t, play(scrollIntent(srd521.SilentImageSpell, scroll), words("A wall")), "“A wall”")
		has(t, play(wished(srd521.ProgrammedIllusionSpell), words("A ghost when the clock strikes")), "“A ghost when the clock strikes”")
		if got := s.lasting(); !slices.Contains(got, srd521.SilentImageSpell) || !slices.Contains(got, srd521.ProgrammedIllusionSpell) {
			t.Fatalf("live: %v", got)
		}
	})
	t.Run("invocations", func(t *testing.T) {
		f := newWarlockTable(t, 9, map[string]any{"invocations": []string{srd521.FeatureMaskOfManyFaces, srd521.FeatureMistyVisions, srd521.FeatureDistantRealms}}, "eldritch-blast")
		s := sceneTable{ruledTable: ruledTable{featureTable: f}, class: "warlock", names: map[string]uuid.UUID{"me": f.actor}}
		has(t, s.told(srd521.DisguiseSelfSpell+":"+srd521.CohortMaskOfManyFaces, 0, words("A beggar"), 3), "“A beggar”")
		has(t, s.told(srd521.SilentImageSpell+":"+srd521.CohortMistyVisions, 0, words("A cat"), 3), "“A cat”")
		has(t, s.told(srd521.SilentImageSpell+":"+srd521.SilentImageMove, 0, words("The cat sits down"), 3), "“The cat sits down”")
		eye := with("By the ceiling", map[string]string{"tells": "An empty room."})
		has(t, s.told(srd521.ArcaneEyeSpell+":"+srd521.CohortDistantRealms, 0, eye, 3), "An empty room.")
		if got := s.lasting(); !slices.Equal(got, []string{srd521.DisguiseSelfSpell, srd521.ArcaneEyeSpell}) {
			t.Fatalf("live: %v", got)
		}
	})
	t.Run("Hat of Disguise", func(t *testing.T) {
		f := newResourceTable(t, "fighter", 5, 10)
		s := sceneTable{ruledTable: ruledTable{featureTable: f}, class: "fighter", names: map[string]uuid.UUID{"me": f.actor}}
		hat := f.spellItem(srd521.HatOfDisguiseID)
		cast := scrollIntent(srd521.DisguiseSelfSpell, hat)
		s.must(s.answer(s.shown(cast).SceneForm, words("An old sailor")))
		p := s.previewIntent(cast)
		has(t, outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID)))), "“An old sailor”")
		if s.shownMagic(srd521.DisguiseSelfSpell) == "" {
			t.Fatal("no disguise")
		}
		off := f.request(f.previewIntent(f.takeOff(hat)), uuid.Nil)
		f.rollsBack(off, nil, [2]string{"items", "UPDATE"}, [2]string{"player_characters", "UPDATE"}, [2]string{"session_logs", "INSERT"})
		has(t, f.roll(off).Narrative, "The disguise from the hat ends")
		if left := s.shownMagic(srd521.DisguiseSelfSpell); left != "" {
			t.Fatalf("still disguised: %s", left)
		}
	})
}

// Seeming changes others too, and somebody who doesn't want it can resist. In a fight a
// disguise keeps an enemy busy, and Truesight sees through what is only there to see.
func TestIntegrationDisguisesInAFight(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	for _, id := range []string{srd521.SeemingSpell, srd521.MinorIllusionSpell, srd521.MajorImageSpell} {
		s.hold(id)
	}
	s.meets("Bones", "Eye")
	s.against(60, map[string]string{"Bones": "zombie", "Eye": "planetar"})
	s.healthy("Bones", "Eye")
	// Its Boon of Fate would answer every hit.
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,fate_spent}','true') WHERE id=$1`, s.actor)

	sound := s.shown(castIntent(srd521.MinorIllusionSpell+":"+srd521.MinorIllusionSound, 0)).SceneForm
	if f := field(t, sound, s.notice("Eye")); slices.ContainsFunc(f.Options, func(o game.SceneOption) bool { return o.ID == srd521.NoticeTouches }) {
		t.Fatalf("a sound can be touched: %+v", f)
	}
	image := s.shown(castIntent(srd521.MajorImageSpell, 4)).SceneForm
	if slices.ContainsFunc(image.Fields, func(f game.SceneField) bool { return f.ID == s.notice("Eye") }) {
		t.Fatalf("Truesight is asked about: %+v", image.Fields)
	}

	seeming := castIntent(srd521.SeemingSpell, 5)
	form := s.shown(seeming).SceneForm
	who := field(t, form, "who")
	if slices.ContainsFunc(who.Options, func(o game.SceneOption) bool { return o.ID == s.names["Bones"].String() }) {
		t.Fatalf("Bones is farther than 30 feet: %+v", who.Options)
	}
	if busy := field(t, form, s.notice("Bones")).Options[1].Label; !strings.Contains(busy, "another creature") {
		t.Fatalf("what Bones can do: %q", busy)
	}
	look := game.SceneAnswers{"who": {s.actor.String()}, "what": {"A zombie"}, "possible": {"yes"}, s.notice("Bones"): {srd521.NoticeHeeds}}
	s.must(s.answer(form, look))
	p := s.previewIntent(seeming)
	s.roll(s.request(p, p.Targets[0].ID))
	has(t, s.misses(), "Bones is taken in by your Seeming and spends its turn on something other than the fight.")

	// Cast with a level 4 slot, Major Image stays without Concentration.
	s.refill()
	ogre := words("An ogre with a drum")
	ogre[s.notice("Bones")] = []string{srd521.NoticeIgnores}
	s.told(srd521.MajorImageSpell, 4, ogre, 3)
	if s.concentrationOf() != nil || len(s.encounter().Notices) != 1 {
		t.Fatalf("concentrating on %+v, notices %+v", s.concentrationOf(), s.encounter().Notices)
	}
	has(t, s.shownMagic(srd521.MajorImageSpell), "until dispelled")
}

// Illusions that were there before the fight can be examined in it, and so can a sound.
func TestIntegrationEarlierIllusionsInAFight(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	for _, id := range []string{srd521.HallucinatoryTerrainSpell, srd521.ProgrammedIllusionSpell, srd521.MinorIllusionSpell} {
		s.hold(id)
	}
	s.component(srd521.MagicMouthJadeID, 25)
	s.told(srd521.HallucinatoryTerrainSpell, 4, words("The meadow is a chasm"), 3)
	s.told(srd521.ProgrammedIllusionSpell, 6, words("A dragon wakes when somebody draws a blade"), 3)
	s.meets("Tam")
	s.against(60, map[string]string{"Tam": "berserker"})
	s.healthy("Tam")
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,fate_spent}','true') WHERE id=$1`, s.actor)
	for id, label := range map[string]string{srd521.HallucinatoryTerrainSpell: "Hallucinatory Terrain", srd521.ProgrammedIllusionSpell: "Programmed Illusion"} {
		notice := id + ":" + srd521.FoesNotice
		if !s.lists(notice) {
			t.Fatalf("%s: enemies can't notice it", id)
		}
		s.must(s.answer(s.shown(castIntent(notice, 0)).SceneForm, game.SceneAnswers{s.notice("Tam"): {srd521.NoticeStudies}}))
		s.follow(notice)
		if b := s.encounter().Budget; !b.Action || !b.BonusAction {
			t.Fatalf("%s took an action: %+v", id, b)
		}
		has(t, s.ends(20), "Tam takes a Study action to examine your "+label, "and knows it for an illusion.")
		if s.lists(notice) {
			t.Fatalf("%s: Tam knows it and is still asked about", id)
		}
	}
	drums := with("Drums behind the hill", map[string]string{s.notice("Tam"): srd521.NoticeStudies})
	s.told(srd521.MinorIllusionSpell+":"+srd521.MinorIllusionSound, 0, drums, 3)
	has(t, s.ends(20), "Tam takes a Study action to examine your Minor Illusion", "and knows it for an illusion.")
}
