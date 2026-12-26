//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/jackc/pgx/v5"
)

const (
	wishRedo  = wish + ":" + srd521.WishRedo
	wishOther = wish + ":" + srd521.WishRedoOther
)

// redoTable is a level 20 wizard with Wish and 60 Hit Points in a fight.
func redoTable(t *testing.T, feet int, foes map[string]string) sceneTable {
	t.Helper()
	s := travelTable(t, "wizard", wish)
	for name := range foes {
		s.meets(name)
	}
	// Some foes act before the caster.
	s.exec(`UPDATE player_characters SET hp=60 WHERE id=$1`, s.actor)
	s.against(feet, foes)
	s.freshens()
	return s
}

// freshens gives the caster 60 Hit Points and a level 9 slot, and ends the stress of an
// earlier Wish. Their Boon of Fate would answer every hit, so it is spent.
func (s sceneTable) freshens() {
	s.t.Helper()
	s.refill()
	s.exec(`UPDATE player_characters SET hp=60,stats=jsonb_set(stats-$2::text,'{srd521,features,fate_spent}','true') WHERE id=$1`, s.actor, srd521.WishStressKey)
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.actor, 60); return nil })
}

// undoes prepares a Wish for the newest roll whose name says what.
func (s sceneTable) undoes(what string) (engine.PreparedAction, *game.ActionPreview) {
	s.t.Helper()
	form := s.shown(castIntent(wishRedo, 9)).SceneForm
	if form == nil || len(form.Fields) != 1 || !form.Fields[0].Player {
		s.t.Fatalf("%+v", form)
	}
	i := slices.IndexFunc(form.Fields[0].Options, func(o game.SceneOption) bool { return strings.Contains(o.Label, what) })
	if i < 0 {
		s.t.Fatalf("no %q in %+v", what, form.Fields[0].Options)
	}
	s.must(s.answer(form, game.SceneAnswers{"roll": {form.Fields[0].Options[i].ID}}))
	p := s.previewIntent(castIntent(wishRedo, 9))
	return s.request(p, p.Targets[0].ID), p
}

// redoes makes such a Wish. These are the new roll's d20s, and the stress costs nothing.
func (s sceneTable) redoes(what string, faces ...int) string {
	s.t.Helper()
	request, _ := s.undoes(what)
	return outcomes(receiptAs[srd521.CohortCastReceipt](s.t, s.roll(request, append(faces, 1, 1, 100)...)))
}

// again are the rolls that a Wish can make again, newest first, each with what it cost.
func (s sceneTable) again() (out []string) {
	s.t.Helper()
	if form := s.shown(castIntent(wishRedo, 9)).SceneForm; form != nil {
		for _, o := range form.Fields[0].Options {
			out = append(out, o.Label+". "+o.Detail)
		}
	}
	return out
}

// A Wish has a foe's hit of the last round rolled again with Disadvantage. A miss takes
// back the damage and the fall, and nothing else of the round (#589).
func TestIntegrationWishUndoesAHit(t *testing.T) {
	s := redoTable(t, 5, map[string]string{"Rex": "brown-bear"})
	const none = "No foe hit you or an ally in the last round"
	s.refused(castIntent(wishRedo, 9), none)
	has(t, s.ends(15, 5, 15, 3), "Bite: hit (d20 15 + 5 = 20), 8 piercing damage", "Claw: hit (d20 15 + 5 = 20), 6 slashing damage")
	if a := s.actor2(s.actor); s.myHP() != 46 || !a.Prone {
		t.Fatalf("%d Hit Points, %+v", s.myHP(), a)
	}
	s.refused(castIntent(wishRedo, 9), "Say first which roll is made again.")
	if got := s.again(); len(got) != 2 || !strings.HasPrefix(got[0], "Rex hits you with Claw: 20 against AC ") || !strings.HasSuffix(got[0], ". It cost: 6 Hit Points, Prone") || !strings.HasPrefix(got[1], "Rex hits you with Bite: 20 against AC ") {
		t.Fatalf("%q", got)
	}
	// What clients see of the fight doesn't have them.
	if e := s.encounter(); len(e.Rolls) != 2 || e.Public().Rolls != nil {
		t.Fatalf("%+v", e.Rolls)
	}

	request, p := s.undoes("Claw")
	has(t, strings.Join(p.Options, " "), "Rex hits you with Claw", "The attack is rolled again with Disadvantage. If it misses, what the hit did is undone")
	if !containsCost(p.Costs, "spell-slot-9", 1) || !containsCost(p.Costs, "magic-action", 1) {
		t.Fatalf("%+v", p.Costs)
	}
	faces := []int{12, 3, 1, 1, 100}
	s.rollsBack(request, faces, actionStages...)
	result := s.roll(request, faces...)
	s.replays(request, result)
	has(t, result.Narrative, "Rex hits you with Claw", "rolled again with Disadvantage: 12, 3. It is 8 now, not 20. The attack misses. You have 6 Hit Points back (46 to 52). You are no longer Prone", wishStressSays)
	if a := s.actor2(s.actor); s.myHP() != 52 || a.HP != 52 || a.Prone {
		t.Fatalf("%d Hit Points, %+v", s.myHP(), a)
	}
	if got := s.again(); len(got) != 1 || !strings.Contains(got[0], "Bite") {
		t.Fatalf("%q", got)
	}

	// The bite was in the last round until the caster's next turn ends.
	s.freshens()
	s.ends(2, 2)
	if got := s.again(); len(got) != 0 {
		t.Fatalf("%q", got)
	}
	s.refused(castIntent(wishRedo, 9), none)
}

// A roll that still hits changes nothing, and one that is no longer a Critical Hit takes
// back the damage of the extra dice (#589).
func TestIntegrationWishSoftensACriticalHit(t *testing.T) {
	s := redoTable(t, 5, map[string]string{"Rex": "brown-bear"})
	has(t, s.ends(20, 5, 6, 1), "Bite: critical-hit", "14 piercing damage")
	_, p := s.undoes("Bite")
	has(t, strings.Join(p.Options, " "), "Rex scores a Critical Hit on you with Bite: 25 against AC", "If it still hits but is no longer a Critical Hit, the damage of the extra dice is undone.")
	has(t, s.redoes("Bite", 16, 15), "It is 20 now, not 25. The attack still hits, but it is no longer a Critical Hit. You have 6 Hit Points back (46 to 52)")
	if got := s.again(); s.myHP() != 52 || len(got) != 1 || !strings.Contains(got[0], "hits you with Bite: 20") || !strings.Contains(got[0], "8 Hit Points") {
		t.Fatalf("%d Hit Points, %q", s.myHP(), got)
	}

	s.freshens()
	s.ends(15, 5, 1)
	has(t, s.redoes("Bite", 18, 19), "rolled again with Disadvantage: 18, 19. The original 20 stays. The attack still hits")
	if s.myHP() != 52 {
		t.Fatalf("%d Hit Points", s.myHP())
	}
	// A natural 20 that is rolled again stays one with two more.
	s.freshens()
	s.ends(20, 5, 6, 1)
	has(t, s.redoes("Bite", 20, 20), "The original 25 stays. The attack still hits")
	if s.myHP() != 46 {
		t.Fatalf("%d Hit Points", s.myHP())
	}
}

// A saving throw that the caster failed is rolled again with Advantage, and what it did
// goes: here the fear of a Mummy, and the curse of its fist with the hit (#589).
func TestIntegrationWishUndoesAFailedSave(t *testing.T) {
	s := redoTable(t, 5, map[string]string{"Ankh": "mummy"})
	told := s.all(2)
	if !s.actor2(s.actor).Has(srd521.ConditionFrightened) {
		t.Fatal(told)
	}
	_, p := s.undoes("Dreadful Glare")
	has(t, strings.Join(p.Options, " "), "You fail a Wisdom saving throw against Dreadful Glare from Ankh", "The saving throw is made again with Advantage.")
	has(t, s.redoes("Dreadful Glare", 1, 2), "The saving throw still fails")
	if !s.actor2(s.actor).Has(srd521.ConditionFrightened) {
		t.Fatal("a failure undid it")
	}
	s.freshens()
	s.all(2)
	has(t, s.redoes("Dreadful Glare", 1, 19), "rolled again with Advantage: 1, 19. ", "The saving throw succeeds. You are no longer Frightened. The Mummy’s Dreadful Glare has no hold on you for 24 hours")
	if a := s.actor2(s.actor); a.Has(srd521.ConditionFrightened) || len(s.encounter().Timed) != 0 {
		t.Fatalf("%+v", a)
	}

	// A success makes the caster immune to this Mummy's glare, so it only strikes.
	s.freshens()
	told = s.ends(15, 1, 1, 1, 1, 2)
	if curses := s.character(); !strings.Contains(string(curses.Stats), srd521.RottingFistSource) || s.myHP() != 53 {
		t.Fatal(told)
	}
	has(t, s.redoes("Rotting Fist", 2, 2), "The attack misses. You have 7 Hit Points back (53 to 60). You have no curse from it")
	if pc := s.character(); strings.Contains(string(pc.Stats), srd521.RottingFistSource) {
		t.Fatal("still cursed")
	}
}

// Life Drain lowers the Hit Point maximum: by a failed save against a Wight, and with the
// hit of a Specter (#589).
func TestIntegrationWishRestoresADrainedMaximum(t *testing.T) {
	s := redoTable(t, 5, map[string]string{"Gast": "specter"})
	full := s.maxHP()
	// 2d6 for 7, and 2d6 more of a Critical Hit.
	told := s.ends(20, 3, 4, 5, 5)
	lost := full - s.maxHP()
	if lost < 1 || s.myHP() != 60-lost {
		t.Fatalf("%d of %d: %s", s.myHP(), s.maxHP(), told)
	}
	has(t, s.redoes("Life Drain", 15, 16), "no longer a Critical Hit", "Your Hit Point maximum is", "10 Hit Points back")
	if s.maxHP() != full-lost+10 || s.myHP() != 70-lost || s.actor2(s.actor).MaxHP != s.maxHP() {
		t.Fatalf("%d of %d", s.myHP(), s.maxHP())
	}
	s.freshens()
	had := s.maxHP()
	s.ends(15, 3, 4)
	has(t, s.redoes("Life Drain", 2, 16), "The attack misses", "Your Hit Point maximum is")
	if s.maxHP() != had || s.myHP() != 60 {
		t.Fatalf("%d of %d", s.myHP(), s.maxHP())
	}

	w := redoTable(t, 5, map[string]string{"Wye": "wight"})
	full = w.maxHP()
	told = w.all(2)
	if w.maxHP() == full {
		t.Fatal(told)
	}
	has(t, w.redoes("Life Drain", 1, 20), "The saving throw succeeds", "Your Hit Point maximum is")
	if w.maxHP() != full || w.myHP() != 60 {
		t.Fatalf("%d of %d", w.myHP(), w.maxHP())
	}
}

// An ally's Hit Points are private, and one that died of a hit never died if the hit
// misses (#589).
func TestIntegrationWishSavesAnAlly(t *testing.T) {
	s := travelTable(t, "wizard", wish, srd521.FingerOfDeathSpell)
	s.here("Commoner", 30, "Bram")
	s.at(srd521.FingerOfDeathSpell, 7, "Bram", 1)
	const zombie = "Bram (Zombie)"
	s.named(zombie)
	s.meets("Rex")
	s.against(30, map[string]string{"Rex": "brown-bear"})
	s.freshens()
	// The bear stands beside the zombie and away from the caster.
	beside := func() {
		t.Helper()
		s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			for _, name := range []string{"Rex", zombie} {
				feet, space := 30, *e.SpaceOf(s.names[name])
				space.DistanceFeet = &feet
				if name == "Rex" {
					space.Near = append(space.Near[:0:0], s.names[zombie])
				}
				e.SetFoeSpace(s.names[name], space)
			}
			return nil
		})
	}
	beside()
	has(t, s.all(15), "Rex attacks "+zombie+": Bite: hit")
	if s.hp(s.names[zombie]) > 14 {
		t.Fatal("unhurt")
	}
	for _, line := range s.again() {
		if !strings.HasSuffix(line, "It cost: Hit Points") && !strings.HasSuffix(line, "It cost: Hit Points, Prone") {
			t.Fatalf("%q", line)
		}
	}
	has(t, s.redoes("Bite", 1, 2), "Rex hits "+zombie+" with Bite", "The attack misses. "+zombie+" has those Hit Points back")

	s.freshens()
	beside()
	s.exec(`UPDATE npcs SET hp=3 WHERE id=$1`, s.names[zombie])
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.names[zombie], 3); return nil })
	told := s.all(20)
	if s.word(`SELECT alive::text FROM npcs WHERE id=$1`, s.names[zombie]) != "false" {
		t.Fatal(told)
	}
	if got := s.again(); len(got) != 1 || !strings.HasSuffix(got[0], "It cost: it died of it") {
		t.Fatalf("%q", got)
	}
	has(t, s.redoes(zombie, 1, 2), "The attack misses. "+zombie+" never died")
	if s.word(`SELECT alive::text||hp FROM npcs WHERE id=$1`, s.names[zombie]) != "true3" || !s.encounter().IsAlly(s.names[zombie]) {
		t.Fatalf("%+v", s.actor2(s.names[zombie]))
	}
	// A normal hit for 11 would have left 3 of its 14 Hit Points.
	s.freshens()
	beside()
	s.exec(`UPDATE npcs SET hp=14 WHERE id=$1`, s.names[zombie])
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.names[zombie], 14); return nil })
	s.all(20)
	has(t, s.redoes(zombie, 15, 16), "no longer a Critical Hit. "+zombie+" never died")
	if s.word(`SELECT alive::text||hp FROM npcs WHERE id=$1`, s.names[zombie]) != "true3" {
		t.Fatalf("%+v", s.actor2(s.names[zombie]))
	}
	has(t, s.passesTurn(), zombie)
}

// Outside a fight, and for any other roll, the storyteller says what was rolled and what
// the other outcome does (#589).
func TestIntegrationWishRedoesATold(t *testing.T) {
	s := travelTable(t, "wizard", wish)
	s.refused(castIntent(wishRedo, 9), "Edda keeps the rolls of a fight only. Choose the other Roll Redo, and describe the roll.")
	s.beside("Bram")
	s.exec(`UPDATE player_characters SET hp=30 WHERE id=$1`, s.actor)
	cast := castIntent(wishOther, 9)
	s.refused(cast, "")
	told := func(more game.SceneAnswers) game.SceneAnswers {
		out := game.SceneAnswers{"what": {"My saving throw against the poison dart"}, "aim": {"higher"}, "possible": {"yes"}, "tells": {"The dart only grazed you."}}
		for id, v := range more {
			out[id] = v
		}
		return out
	}
	save := told(game.SceneAnswers{"kind": {srd521.RedoTest}, "dice": {"1d20+7"}, "was": {"9"}, "needs": {"15"}, "effect": {srd521.RedoGivesBack}, "who": {"me"}, "amount": {"12"}})
	form := s.shown(cast).SceneForm
	for _, wrong := range []struct {
		field, value, want string
	}{
		{"dice", "a d20", "Write the dice as in"},
		{"was", "40", "1d20+7 comes to 8 at least and 27 at most, not to 40."},
		{"kind", srd521.RedoDamage, "Only an attack roll"},
		{"who", "", "Say whose Hit Points change with the roll."},
		{"needs", "", "Give the Armor Class or the DC"},
	} {
		bad := game.SceneAnswers{}
		for id, v := range save {
			bad[id] = v
		}
		if bad[wrong.field] = []string{wrong.value}; wrong.value == "" {
			delete(bad, wrong.field)
		}
		s.mustRefuse(form, bad, wrong.want)
	}
	s.must(s.answer(form, save))
	p := s.previewIntent(cast)
	if text := strings.Join(p.Options, " "); !p.Available || strings.Contains(text, "grazed") || !strings.Contains(text, "You want a higher roll.") {
		t.Fatalf("%+v", p)
	}
	for _, f := range s.shown(cast).SceneForm.Fields {
		if !f.Player && f.ID != "what" && f.ID != "possible" && len(f.Value) > 0 {
			t.Fatalf("the form tells: %+v", f)
		}
	}
	s.refill()
	request := s.request(s.previewIntent(cast), s.previewIntent(cast).Targets[0].ID)
	faces := []int{4, 10, 1, 1, 100}
	s.rollsBack(request, faces, actionStages...)
	result := s.roll(request, faces...)
	s.replays(request, result)
	has(t, result.Narrative, "“My saving throw against the poison dart”", "rolled again with Advantage: 4, 10. It is 17 now, not 9. It succeeds now. The dart only grazed you", "gets back 12 Hit Points")
	if s.myHP() != 42 {
		t.Fatalf("%d Hit Points: %s", s.myHP(), result.Narrative)
	}

	next := func(values game.SceneAnswers, faces ...int) string {
		t.Helper()
		s.exec(`UPDATE player_characters SET hp=30,stats=stats-$2::text WHERE id=$1`, s.actor, srd521.WishStressKey)
		return outcomes(s.trip(wishOther, 9, values, append(faces, 1, 1, 100)...))
	}
	// A failure that stays leaves everything, and says so.
	has(t, next(save, 1, 2), "The original 9 stays. It still fails")
	if s.myHP() != 30 {
		t.Fatalf("%d Hit Points", s.myHP())
	}
	// An attack of the caster's on Bram hits after all, and is a Critical Hit.
	s.exec(`UPDATE npcs SET hp=200 WHERE id=$1`, s.names["Bram"])
	attack := told(game.SceneAnswers{"what": {"My arrow at Bram"}, "kind": {srd521.RedoAttack}, "dice": {"1d20+5"}, "was": {"8"}, "needs": {"14"}, "effect": {srd521.RedoHarms}, "who": {"Bram"}, "amount": {"1d8+3"}, "type": {"piercing"}, "tells": {"The arrow finds him."}})
	has(t, next(attack, 3, 20, 4, 5), "It is a Critical Hit now", "takes 12 Piercing damage.")
	if s.hurt("Bram") != 12 {
		t.Fatalf("%d", s.hurt("Bram"))
	}
	// Damage that was rolled lower: only the difference comes back.
	harm := told(game.SceneAnswers{"what": {"The fire's damage"}, "aim": {"lower"}, "kind": {srd521.RedoDamage}, "dice": {"8d6"}, "was": {"40"}, "who": {"me"}, "type": {"fire"}, "tells": {"The flames were thin."}})
	delete(harm, "needs")
	has(t, next(harm, 1, 1, 1, 1, 2, 2, 2, 2), "It is 12 now, not 40", "gets back 28 Hit Points")
	if s.myHP() != 58 {
		t.Fatalf("%d Hit Points", s.myHP())
	}
	// Healing that comes to less takes Hit Points that nobody regained, down to 1.
	heal := told(game.SceneAnswers{"what": {"Bram's potion"}, "aim": {"lower"}, "kind": {srd521.RedoHealing}, "dice": {"10d4+20"}, "was": {"60"}, "who": {"Bram"}, "tells": {"The potion was watered down."}})
	s.exec(`UPDATE npcs SET hp=5 WHERE id=$1`, s.names["Bram"])
	next(heal, slices.Repeat([]int{1}, 10)...)
	if s.hp(s.names["Bram"]) != 1 {
		t.Fatalf("Bram has %d Hit Points", s.hp(s.names["Bram"]))
	}
	// Anything else changes what the storyteller says, and nobody's Hit Points.
	other := told(game.SceneAnswers{"what": {"The die for the weather"}, "kind": {srd521.RedoOther}, "dice": {"1d100"}, "was": {"12"}, "tells": {"The storm holds off."}})
	has(t, next(other, 77), "rolled again: 77. It is 77 now, not 12. The storm holds off")

	// The ruling is for a roll of the last round.
	s.refill()
	s.must(s.answer(s.shown(cast).SceneForm, other))
	s.passes(60)
	if p := s.previewIntent(cast); p.Available {
		t.Fatalf("a minute later: %+v", p)
	}
}

// The storyteller answers what the player asks of a roll, and is asked again when the
// answer can't be (#589).
func TestIntegrationStorytellerAnswersARedo(t *testing.T) {
	s := redoTable(t, 30, map[string]string{"Rex": "brown-bear"})
	cast := castIntent(wishOther, 9)
	good := map[string]any{"possible": "yes", "tells": "The bear staggers.", "kind": srd521.RedoTest, "dice": "1d20+3", "was": "18", "needs": "17", "effect": srd521.RedoHarms, "who": s.names["Rex"].String(), "amount": "9", "type": "cold"}
	bad := map[string]any{}
	for k, v := range good {
		bad[k] = v
	}
	bad["was"] = "30"
	teller := &sceneTeller{replies: []map[string]any{bad, good}}
	form := s.shown(cast).SceneForm
	s.must(s.asks(teller, form, game.SceneAnswers{"what": {"The bear's saving throw against my cold ray"}, "aim": {"lower"}}, ""))
	if len(teller.asked) != 2 || !strings.Contains(teller.question(), "not to 30.") {
		t.Fatalf("asked %d times, last:\n%s", len(teller.asked), teller.question())
	}
	before := s.hp(s.names["Rex"])
	has(t, outcomes(s.trip(wishOther, 9, nil, 5, 11, 1, 1, 100)), "rolled again with Disadvantage: 5, 11. It is 8 now, not 18. It fails now. The bear staggers", "Rex: takes 9 Cold damage.")
	if got := s.hp(s.names["Rex"]); got != before-9 || s.actor2(s.names["Rex"]).HP != got {
		t.Fatalf("%d and %d", before, got)
	}
	// A ruling lasts for the round it was made in.
	s.freshens()
	teller = &sceneTeller{replies: []map[string]any{good}}
	s.must(s.asks(teller, s.shown(cast).SceneForm, game.SceneAnswers{"what": {"The bear's saving throw against my cold ray"}, "aim": {"lower"}}, ""))
	s.all(1)
	s.refused(cast, "More than a round has passed since that roll.")
}
