//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
)

// gripOf is the record of the first creature that this spell holds in a fight.
func gripOf(e *combat.Encounter, spell string) *combat.Affliction {
	if i := slices.IndexFunc(e.Afflictions, func(a combat.Affliction) bool { return a.Spell == spell }); i >= 0 {
		return &e.Afflictions[i]
	}
	return nil
}

// takes casts a spell on these creatures with exactly these dice, and returns what
// it did to each.
func (s sceneTable) takes(entry string, slot int, faces []int, names ...string) string {
	s.t.Helper()
	s.refill()
	p := s.previewIntent(castIntent(entry, slot))
	if !p.Available {
		s.t.Fatalf("%s: %+v", entry, p)
	}
	request := s.request(p, s.names[names[0]])
	if p.MaxTargets > 1 {
		request.TargetID = uuid.Nil
		for _, name := range names {
			request.TargetIDs = append(request.TargetIDs, s.names[name])
		}
	}
	return outcomes(receiptAs[srd521.CohortCastReceipt](s.t, s.roll(request, faces...)))
}

// later moves the campaign clock by seconds.
func (s sceneTable) later(seconds int) {
	s.t.Helper()
	now := s.clock() + seconds
	s.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,$2,$3,$4,$5) ON CONFLICT(campaign_id) DO UPDATE SET day=EXCLUDED.day,hour=EXCLUDED.hour,minute=EXCLUDED.minute,second=EXCLUDED.second`,
		s.campaign, now/86400+1, now%86400/3600, now%3600/60, now%60)
}

// holdsFocus leaves the caster a focus in one hand and nothing in the other.
func (s sceneTable) holdsFocus() {
	s.t.Helper()
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1 AND properties->>'srd521_id'=ANY('{dagger,spellbook}')`, s.actor)
}

// bolts throws three Magic Missiles at a creature, which gets over it, and returns what
// is told.
func (s sceneTable) bolts(name string) string {
	s.t.Helper()
	s.refill()
	hp := s.number(`SELECT hp FROM npcs WHERE id=$1`, s.names[name])
	s.exec(`UPDATE npcs SET hp=200 WHERE id=$1`, s.names[name])
	request := s.request(s.previewIntent(castIntent(srd521.MagicMissileSpell, 1)), uuid.Nil)
	for range 3 {
		request.TargetIDs = append(request.TargetIDs, s.names[name])
	}
	told := s.confirm(request, 10).Narrative
	s.exec(`UPDATE npcs SET hp=$2 WHERE id=$1`, s.names[name], hp)
	return told
}

// fails are n dice that show 1.
func fails(n int, then ...int) []int { return append(slices.Repeat([]int{1}, n), then...) }

func (s sceneTable) mustHold(want string) {
	s.t.Helper()
	if got := s.holding(); got != want {
		s.t.Fatalf("holding %q, want %q", got, want)
	}
}

// storyEnds tells the storyteller's tool that a spell is over, for one creature or for
// everyone.
func (s sceneTable) storyEnds(spell, which, reason string) {
	s.t.Helper()
	if _, err := game.NewStoryService(testPool).EndMagic(s.t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: spell, Which: which, Reason: reason}); err != nil {
		s.t.Fatal(err)
	}
}

// Hold Person outside a fight: each creature repeats its save about every 6 seconds,
// and nobody hears how that goes until it happens.
func TestIntegrationHoldPersonOutsideAFight(t *testing.T) {
	s := heldTable(t, "wizard", "Bandit", []string{srd521.HoldPersonSpell, srd521.MagicMissileSpell, srd521.DispelMagicLow}, []string{"Bram", "Tam"})
	s.holdsFocus()
	hold := srd521.HoldPersonSpell
	p := s.previewIntent(castIntent(hold, 3))
	if !p.Available || p.MaxTargets != 2 || !strings.Contains(strings.Join(p.Options, " "), "Outside a fight it repeats the save about every 6 seconds") {
		t.Fatalf("%+v", p)
	}
	// Bram fails, fails twice more and gets free 18 seconds later. Tam fails every save
	// of the minute.
	got := s.takes(hold, 3, slices.Concat(fails(3, 20), fails(11)), "Bram", "Tam")
	has(t, got, "Bram: fails the Wisdom save: it has the Paralyzed condition, and saves again at the end of each of its turns", "Tam: fails the Wisdom save")
	if c := s.concentrationOf(); c == nil || c.Spell != hold || strings.Contains(got, "18") {
		t.Fatalf("%s; %+v", got, c)
	}
	s.mustHold("hold-person Bram, hold-person Tam")
	s.mustTell("Hold Person")
	s.mustTell("Paralyzed: it can't move, speak or act")
	s.later(12)
	s.mustHold("hold-person Bram, hold-person Tam")
	s.later(6)
	s.mustHold("hold-person Tam")
	if got := s.tells(); strings.Contains(got, "Bram") {
		t.Fatalf("Bram is free: %s", got)
	}
	// Damage doesn't end it.
	has(t, s.bolts("Tam"), "Bram succeeds on a repeated Wisdom save: Hold Person ends on it.")
	s.mustHold("hold-person Tam")
	if told := s.bolts("Tam"); strings.Contains(told, "Bram succeeds") {
		t.Fatalf("told twice: %s", told)
	}
	// Dispel Magic frees the last one, and the caster has nothing left to concentrate on.
	has(t, s.dispels(3, "Tam", 1), "Hold Person: ends on Tam")
	s.mustHold("")
	if c := s.concentrationOf(); c != nil {
		t.Fatalf("still concentrating: %+v", c)
	}

	// A success leaves nobody held, and nothing to concentrate on.
	has(t, s.takes(hold, 2, []int{20}, "Bram"), "Bram: succeeds on the Wisdom save: it is not held")
	s.mustHold("")
	if c := s.concentrationOf(); c != nil {
		t.Fatalf("concentrating on nothing: %+v", c)
	}
	// The last one to get free ends the spell.
	s.takes(hold, 2, fails(1, 20), "Bram")
	s.later(6)
	has(t, s.bolts("Tam"), "Bram succeeds on a repeated Wisdom save: Hold Person ends on it.")
	if c := s.concentrationOf(); c != nil {
		t.Fatalf("concentrating on nothing: %+v", c)
	}
	// The minute is over.
	s.takes(hold, 2, fails(11), "Bram")
	s.later(60)
	s.mustHold("")
}

// A held creature takes the spell into a fight, where its own turns end it, and back
// out of a fight that the caster leaves.
func TestIntegrationHoldMonsterGoesIntoAFight(t *testing.T) {
	s := heldTable(t, "wizard", "Wight", []string{srd521.HoldMonsterSpell, srd521.HoldPersonSpell, srd521.TeleportSpell, srd521.DispelMagicLow}, []string{"Bones"})
	s.holdsFocus()
	// An Undead creature isn't held by Hold Person, and nobody hears why.
	has(t, s.takes(srd521.HoldPersonSpell, 2, nil, "Bones"), "Bones: succeeds on the Wisdom save: it is not held")
	hold := srd521.HoldMonsterSpell
	s.takes(hold, 5, fails(11), "Bones")
	s.later(12)
	s.joins("Bones", "wight")
	s.fight(s.names["Bones"])
	enc := s.encounter()
	grip := gripOf(enc, hold)
	if grip == nil || grip.Ability != "wisdom" || grip.DC != 17 || grip.EndsRound-enc.Round > 8 || !enc.FocusFoe().Has(srd521.ConditionParalyzed) || s.holding() != "" {
		t.Fatalf("in the fight: %+v %+v, holding %q", grip, enc.FocusFoe().Instances, s.holding())
	}
	// It fights on once it can.
	s.refused(game.ActionIntent{Kind: combat.EncounterStandDown}, "Somebody still fights you.")
	has(t, s.all(2), "Bones fails the repeated Wisdom save and stays Paralyzed.")

	// The caster leaves, and the wight stays behind Paralyzed.
	cast := castIntent(srd521.TeleportSpell+":"+srd521.TeleportCreatures, 7)
	s.must(s.answer(s.shown(cast).SceneForm, game.SceneAnswers{"to": {"other"}, "what": {"The mill"}, "possible": {"yes"}, "familiar": {srd521.FamiliarCircle}, "place": {"The mill"}, "sees": {"Flour dust."}}))
	// One die for the way there, and one for each round that the spell still lasts.
	left := gripOf(s.encounter(), hold).EndsRound - s.encounter().Round
	s.roll(s.request(s.previewIntent(cast), s.actor), fails(1+left)...)
	if enc := s.encounter(); enc.Status != "completed" || !enc.Departed {
		t.Fatalf("the fight is %s", enc.Status)
	}
	s.mustHold("hold-monster Bones")

	// A fight's Dispel Magic ends a hold too.
	s = heldTable(t, "wizard", "Wight", []string{hold, srd521.DispelMagicLow}, []string{"Bones"})
	s.holdsFocus()
	s.joins("Bones", "wight")
	s.fight(s.names["Bones"])
	has(t, s.held(hold, 5, 1, "Bones"), "Bones: fails the Wisdom save: it has the Paralyzed condition")
	s.all(2)
	has(t, s.dispels(5, "Bones", 1), "Hold Monster: ends on Bones")
	if gripOf(s.encounter(), hold) != nil || s.encounter().FocusFoe().Has(srd521.ConditionParalyzed) || s.concentrationOf() != nil {
		t.Fatalf("%+v, %+v", s.encounter().FocusFoe().Instances, s.concentrationOf())
	}
}

// sleeps has the storyteller say who lies in a Sleep's area.
func (s sceneTable) sleeps(names ...string) {
	s.t.Helper()
	s.refill()
	s.must(s.answer(s.shown(castIntent(srd521.SleepSpell, 1)).SceneForm, game.SceneAnswers{"inside": names, "sleepless": {}}))
}

// Sleep outside a fight makes both saves at once. A sleeper stays asleep until
// somebody shakes it or hurts it.
func TestIntegrationSleepOutsideAFight(t *testing.T) {
	s := heldTable(t, "wizard", "Bandit", []string{srd521.SleepSpell, srd521.MagicMissileSpell}, []string{"Bram", "Kit", "Tam"})
	s.holdsFocus()
	sleep := srd521.SleepSpell
	s.refused(castIntent(sleep, 1), "")
	s.sleeps("Bram", "Kit", "Tam")
	got := s.takes(sleep, 1, []int{1, 1, 1, 20, 20}, "Bram", "Kit", "Tam")
	has(t, got, "Bram: fails the Wisdom save: it is Incapacitated, fails its second save a few seconds later and falls Unconscious (Prone)", "Kit: fails the Wisdom save: it is Incapacitated for a few seconds, then succeeds on its second save", "Tam: succeeds on the Wisdom save: no effect")
	s.mustHold("sleep Bram")
	s.mustTell("asleep: Unconscious and Prone")
	// Shaking it awake is the storyteller's to tell.
	s.storyEnds("Sleep", "Bram", "Kit shakes Bram awake")
	s.mustHold("")
	if c := s.concentrationOf(); c != nil {
		t.Fatalf("still concentrating: %+v", c)
	}

	s.sleeps("Bram", "Kit")
	s.takes(sleep, 1, fails(4), "Bram", "Kit")
	has(t, s.bolts("Bram"), "Bram took damage: Sleep ends on it.")
	s.mustHold("sleep Kit")

	// A sleeper is asleep when a fight starts. The fight can end while it sleeps, and it
	// sleeps on.
	s.joins("Kit", "bandit")
	s.fight(s.names["Kit"])
	enc := s.encounter()
	if grip := gripOf(enc, sleep); grip == nil || grip.Ability != "" || !enc.FocusFoe().IsUnconscious() || !enc.FocusFoe().Prone || !enc.AtPeace() {
		t.Fatalf("in the fight: %+v, %+v", grip, enc.FocusFoe())
	}
	has(t, s.does(combat.EncounterStandDown), "The fight is over.")
	s.mustHold("sleep Kit")
	s.later(60)
	s.mustHold("")
}

// Two creatures fall asleep in one fight. The caster can shake one awake, and the other
// sleeps on.
func TestIntegrationSleepHoldsSeveralInAFight(t *testing.T) {
	s := heldTable(t, "wizard", "Bandit", []string{srd521.SleepSpell}, []string{"Bram", "Kit"})
	s.holdsFocus()
	for _, name := range []string{"Bram", "Kit"} {
		s.disclose(name)
		s.admit("bandit", s.names[name], 5, "none")
	}
	s.fight(s.names["Bram"])
	s.sleeps("Bram", "Kit")
	has(t, s.held(srd521.SleepSpell, 1, 1, "Bram", "Kit"), "Bram: fails the Wisdom save: it is Incapacitated until the end of its next turn, then saves again", "Kit: fails the Wisdom save")
	s.refused(castIntent(srd521.SleepSpell+":"+srd521.CohortShake, 0), "")
	told := s.all(1)
	for _, name := range []string{"Bram", "Kit"} {
		has(t, told, name+" fails the repeated Wisdom save and falls Unconscious (Prone) for the duration")
		if a := s.actor2(s.names[name]); !a.IsUnconscious() {
			t.Fatalf("%s: %+v", name, a)
		}
	}
	shake := s.previewIntent(castIntent(srd521.SleepSpell+":"+srd521.CohortShake, 0))
	got := outcomes(receiptAs[srd521.CohortCastReceipt](t, s.confirm(s.request(shake, shake.Targets[0].ID), 3)))
	if !strings.HasSuffix(got, "is shaken awake: Sleep ends on it") || len(s.encounter().Afflictions) != 1 || s.concentrationOf() == nil {
		t.Fatalf("%s; %+v", got, s.encounter().Afflictions)
	}
}

// Blindness/Deafness needs no concentration, and Power Word Stun has no duration.
func TestIntegrationBlindedAndStunnedOutsideAFight(t *testing.T) {
	s := heldTable(t, "wizard", "Bandit", []string{srd521.BlindnessDeafnessSpell, srd521.PowerWordStunSpell, srd521.MagicMissileSpell, srd521.DispelMagicLow}, []string{"Bram", "Tam"})
	s.holdsFocus()
	blind, deaf := srd521.BlindnessDeafnessSpell+":"+srd521.ConditionBlinded, srd521.BlindnessDeafnessSpell+":"+srd521.ConditionDeafened
	has(t, s.takes(blind, 2, fails(1, 1, 20), "Bram"), "Bram: fails the Constitution save: it is blinded for up to 1 minute and saves again")
	s.mustTell("Blinded: it can't see")
	s.takes(deaf, 2, fails(11), "Tam")
	s.mustTell("Deafened: it can't hear")
	s.mustHold("blindness-deafness Bram, blindness-deafness Tam")
	if c := s.concentrationOf(); c != nil {
		t.Fatalf("concentrating: %+v", c)
	}
	s.later(12)
	s.mustHold("blindness-deafness Tam")
	has(t, s.bolts("Tam"), "Bram succeeds on a repeated Constitution save: Blindness/Deafness ends on it.")
	s.later(48)
	s.mustHold("")

	// A bandit's Constitution save can still succeed after a day.
	stun := srd521.PowerWordStunSpell
	if got := s.takes(stun, 8, fails(1, 20), "Bram"); !strings.Contains(got, "Bram: needs no saving throw: it is Stunned") {
		t.Fatal(got)
	}
	s.mustHold("power-word-stun Bram")
	s.mustTell("Neither the character nor Dispel Magic can end it")
	if got := s.dispels(3, "Bram", 20); strings.Contains(got, "Power Word Stun") {
		t.Fatalf("Dispel Magic ends it: %s", got)
	}
	s.mustHold("power-word-stun Bram")
	if p := s.previewIntent(castIntent(stun+":"+srd521.StoryEnd, 0)); p.Available {
		t.Fatalf("the caster ends it: %+v", p)
	}
	s.later(12)
	has(t, s.bolts("Tam"), "Bram succeeds on a repeated Constitution save: Power Word Stun ends on it.")
	// Whoever can't succeed stays Stunned, in a fight and after it.
	s.held(stun, 8, 1, "Bram")
	s.passes(86400)
	s.mustHold("power-word-stun Bram")
	s.joins("Bram", "bandit")
	s.fight(s.names["Bram"])
	if grip := gripOf(s.encounter(), stun); grip == nil || grip.Ability != "constitution" || !s.encounter().FocusFoe().Has(srd521.ConditionStunned) {
		t.Fatalf("in the fight: %+v", s.encounter().Afflictions)
	}
	has(t, s.all(20), "Bram succeeds on the repeated Constitution save: Power Word Stun ends on it.")
	// More than 150 Hit Points only stop it for a moment.
	s.does(combat.EncounterEndTurn)
}

// Irresistible Dance outside a fight holds whoever fails, and in a fight the dancer
// spends its actions to get free.
func TestIntegrationIrresistibleDanceOutsideAFight(t *testing.T) {
	s := heldTable(t, "wizard", "Bandit", []string{srd521.IrresistibleDanceSpell, srd521.MagicMissileSpell}, []string{"Bram"})
	s.holdsFocus()
	dance := srd521.IrresistibleDanceSpell
	has(t, s.takes(dance, 6, []int{20}, "Bram"), "Bram: succeeds on the Wisdom save: it dances comically in place for about 6 seconds")
	s.mustHold("")
	if c := s.concentrationOf(); c != nil {
		t.Fatalf("concentrating on nothing: %+v", c)
	}
	has(t, s.takes(dance, 6, fails(1, 1, 20), "Bram"), "Bram: fails the Wisdom save: while Charmed, it dances in place")
	s.mustTell("dances comically in place")
	s.later(12)
	has(t, s.bolts("Bram"), "Bram succeeds on a repeated Wisdom save: Irresistible Dance ends on it.")
	s.mustHold("")

	s.takes(dance, 6, fails(11), "Bram")
	s.joins("Bram", "bandit")
	s.fight(s.names["Bram"])
	enc := s.encounter()
	if !enc.FocusFoe().Has(srd521.ConditionCharmed) || len(enc.Afflictions) != 0 || !slices.ContainsFunc(enc.TurnEffects, func(e combat.TurnEffect) bool {
		return e.Kind == combat.TurnEffectDanceFailure && e.TargetID == s.names["Bram"]
	}) {
		t.Fatalf("in the fight: %+v, %+v", enc.FocusFoe().Instances, enc.TurnEffects)
	}
	if c := s.concentrationOf(); c == nil || c.Spell != dance || s.holding() != "" {
		t.Fatalf("%+v, holding %q", c, s.holding())
	}
	s.refused(game.ActionIntent{Kind: combat.EncounterStandDown}, "Somebody still fights you.")
}
