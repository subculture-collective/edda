//go:build integration

package handlers_test

import (
	"fmt"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const rottingDay = 86400

// withers confirms a spell that heals nobody at the campaign second now, with faces for
// what the curses roll, and returns the turn.
func (e *circleEnv) withers(now int, faces ...int) *engine.TurnResult {
	e.t.Helper()
	e.setMummyClock(now)
	e.refill()
	e.dice.queue = faces
	calls := e.dice.calls
	turn := e.confirmTwice(e.request(e.spell("blur", 2), e.mira))
	if used := e.dice.calls - calls; used != len(faces) {
		e.t.Fatalf("rolled %d dice, want %d: %s", used, len(faces), turn.Narrative)
	}
	return turn
}

// rots puts the curse of a Rotting Fist on the character now.
func (s sceneTable) rots() {
	s.t.Helper()
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_curses}',$2::jsonb) WHERE id=$1`, s.actor, rottingCurse(s.clock()))
}

func rottingCurse(at int) string {
	return fmt.Sprintf(`[{"id":%q,"source":%q,"started_at":%d}]`, uuid.NewString(), srd521.RottingFistSource, at)
}

// vitals are the character's Hit Points and maximum.
func (s sceneTable) vitals() string {
	return s.word(`SELECT hp||'/'||max_hp FROM player_characters WHERE id=$1`, s.actor)
}

// rests is what a Long Rest says, before and after it.
func (s sceneTable) rests(faces ...int) (string, string) {
	s.t.Helper()
	p := s.previewIntent(game.ActionIntent{Kind: srd521.LongRest})
	if !p.Available {
		s.t.Fatalf("no rest: %s", p.Reason)
	}
	return strings.Join(p.Options, " "), s.roll(s.request(p, uuid.Nil), faces...).Narrative
}

// #1709: a Rotting Fist's curse takes 3d6 from the character's Hit Point maximum for
// every 24 hours, once. The character regains no Hit Points and no Long Rest restores
// the maximum until the curse ends. The Long Rest after that restores it.
func TestIntegrationRottingCurseTakesItsToll(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	for _, spell := range []string{"remove-curse", "cure-wounds", "shield-of-faith"} {
		s.hold(spell)
	}
	full := s.number(`SELECT max_hp FROM player_characters WHERE id=$1`, s.actor)
	at := func(hp, maximum int, when string) {
		t.Helper()
		if want := fmt.Sprintf("%d/%d", hp, maximum); s.vitals() != want {
			t.Fatalf("%s: %s, want %s", when, s.vitals(), want)
		}
	}
	hurt := func(hp int) { s.exec(`UPDATE player_characters SET hp=$2 WHERE id=$1`, s.actor, hp) }
	idle := func(faces ...int) string {
		t.Helper()
		s.refill()
		return s.roll(s.request(s.previewIntent(castIntent("shield-of-faith", 1)), s.actor), faces...).Narrative
	}
	start := s.clock()
	s.rots()
	hurt(full - 40)
	if curses := s.sheet().Curses; len(curses) != 1 || curses[0].Name != "Rotting Fist" {
		t.Fatalf("the sheet: %+v", curses)
	}

	// Healing does nothing, and neither does a night's rest.
	has(t, s.told("cure-wounds", 1, nil, 3), "regain")
	at(full-40, full, "after Cure Wounds")
	before, after := s.rests()
	has(t, before+after, "keeps you from regaining Hit Points")
	at(full-40, full, "after a rest")

	// Nothing is due a moment before 24 hours have passed. Then three sixes are 18, whole
	// or not at all.
	s.later(start + rottingDay - 60 - s.clock())
	if said := idle(); strings.Contains(said, "Rotting Fist") {
		t.Fatalf("too early: %s", said)
	}
	s.later(start + rottingDay - s.clock())
	s.refill()
	request := s.request(s.previewIntent(castIntent("shield-of-faith", 1)), s.actor)
	s.rollsBack(request, []int{6, 6, 6}, actionStages...)
	result := s.roll(request, 6, 6, 6)
	s.replays(request, result)
	has(t, result.Narrative, fmt.Sprintf("Hit Point maximum by 18 (%d to %d)", full, full-18))
	at(full-40, full-18, "after a day")
	if said := idle(); strings.Contains(said, "Rotting Fist") {
		t.Fatalf("the same day again: %s", said)
	}
	// Two days pass at once.
	s.later(2 * rottingDay)
	has(t, idle(1, 1, 1, 2, 2, 2), fmt.Sprintf("by 9 (%d to %d)", full-18, full-27))
	s.rests()
	at(full-40, full-27, "a Long Rest under the curse")
	if lost := s.word(`SELECT concat_ws(' ',jsonb_array_length(stats->'srd521_hp_max_reductions'),stats#>>'{srd521_hp_max_reductions,0,amount}') FROM player_characters WHERE id=$1`, s.actor); lost != "1 27" {
		t.Fatalf("the reduction: %s", lost)
	}

	// Remove Curse ends it, and gives nothing back by itself.
	s.refill()
	has(t, s.told("remove-curse", 3, nil, 3), "Rotting Fist")
	at(full-40, full-27, "after Remove Curse")
	has(t, s.told("cure-wounds", 1, nil, 3), "regains")
	hurt(full - 40)
	s.later(3 * rottingDay)
	if said := idle(); strings.Contains(said, "Rotting Fist") || len(s.sheet().Curses) != 0 {
		t.Fatalf("the curse is over: %s", said)
	}
	rest := s.request(s.previewIntent(game.ActionIntent{Kind: srd521.LongRest}), uuid.Nil)
	s.rollsBack(rest, nil, actionStages...)
	before, after = s.rests()
	for _, said := range []string{before, after} {
		has(t, said, "Your Hit Point maximum returns to normal (27 more).")
	}
	at(full, full, "after the last rest")
	if s.word(`SELECT concat(stats ? 'srd521_hp_max_reductions') FROM player_characters WHERE id=$1`, s.actor) != "f" {
		t.Fatal("the reduction stays")
	}
}

// A Long Rest restores lowered ability scores and what they took from the maximum, also
// under the curse, which keeps down only what drained the maximum itself.
func TestIntegrationLongRestRestoresAbilityScores(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	full, scores := s.number(`SELECT max_hp FROM player_characters WHERE id=$1`, s.actor), s.sheet().Abilities
	tx, err := testPool.Begin(t.Context())
	s.must(err)
	defer func() { _ = tx.Rollback(t.Context()) }()
	// The rest names the scores in the order they were lowered.
	for i, ability := range []string{"strength", "constitution"} {
		_, err := engine.ReduceAbilityScore(t.Context(), tx, s.campaign, s.actor, nil, srd521.AbilityReduction{ID: uuid.NewString(), Source: shadowSource, Ability: ability, Amount: 3 + i})
		s.must(err)
	}
	s.must(tx.Commit(t.Context()))
	s.rots()
	s.exec(`UPDATE player_characters SET hp=30 WHERE id=$1`, s.actor)
	if s.vitals() != fmt.Sprintf("30/%d", full-40) {
		t.Fatalf("weakened: %s", s.vitals())
	}
	_, said := s.rests()
	has(t, said, "Your Strength, Constitution scores return to normal, which raises your Hit Point maximum by 40.")
	after := s.sheet().Abilities
	if after["strength"].Score != scores["strength"].Score || after["constitution"].Score != scores["constitution"].Score || s.vitals() != fmt.Sprintf("30/%d", full) {
		t.Fatalf("after the rest: %+v %s", after, s.vitals())
	}
}

// A maximum of 0 kills the character. It leaves a body, which no spell brings back.
func TestIntegrationRottingCurseKills(t *testing.T) {
	e := newCircleEnv(t, "Rotting curse kills")
	e.entitle("revivify")
	e.curse(e.bram, srd521.RottingFistSource)
	turn := e.withers(rottingDay, 6, 6, 6)
	if !strings.Contains(turn.Narrative, "lowers Bram's Hit Point maximum by 12, to 0, and Bram dies") {
		t.Fatalf("narrative: %s", turn.Narrative)
	}
	if got := e.scalar(`SELECT concat_ws(' ',hp,max_hp,stats#>>'{srd521_death_saves,dead}',stats#>>'{srd521_death,cause}') FROM player_characters WHERE id=$1`, e.bram); got != "0 0 true "+srd521.DeathByHPMaximum {
		t.Fatalf("death: %s", got)
	}
	// The dead lose nothing more.
	e.withers(3 * rottingDay)
	e.unavailable("revivify", 3, "")
}

// A creature that isn't a character keeps the curse too, with its toll. It regains no Hit
// Points, a night's rest does nothing for it, and Remove Curse ends the curse. What it
// has left is private.
func TestIntegrationRottingCurseOnACreature(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	s.hold("shield-of-faith")
	s.meets("Bram", "Wat")
	s.near(5, "Bram", "Wat")
	bram := s.names["Bram"]
	s.exec(`UPDATE npcs SET hp=60,properties=jsonb_set(properties,'{srd521_curses}',$2::jsonb) WHERE id=$1`, bram, rottingCurse(s.clock()))
	health := func() string {
		return s.word(`SELECT concat_ws(' ',hp,alive,(SELECT sum((r->>'amount')::int) FROM jsonb_array_elements(properties->'srd521_hp_max_reductions') r)) FROM npcs WHERE id=$1`, bram)
	}
	s.later(rottingDay)
	has(t, s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: srd521.LongRest}), uuid.Nil), 3).Narrative, "The curse of a Mummy's Rotting Fist withers Bram.")
	if got := health(); got != "60 t 18" {
		t.Fatalf("after a day and a night: %s", got)
	}
	s.exec(`UPDATE npcs SET location_id=NULL WHERE id=$1`, bram)
	s.later(rottingDay)
	if turn := s.told("shield-of-faith", 1, nil, 3); strings.Contains(turn, "Rotting") {
		t.Fatalf("Bram isn't here: %s", turn)
	}
	if got := health(); got != "46 t 36" {
		t.Fatalf("out of sight: %s", got)
	}

	s.exec(`UPDATE npcs SET hp=20,location_id=(SELECT current_location_id FROM player_characters WHERE id=$2) WHERE id=$1`, bram, s.actor)
	for _, spell := range []string{"cure-wounds", "remove-curse"} {
		s.hold(spell)
	}
	on := func(entry string, slot int) string {
		t.Helper()
		s.refill()
		s.near(5, "Bram", "Wat")
		return receiptAs[srd521.CohortCastReceipt](t, s.confirm(s.request(s.previewIntent(castIntent(entry, slot)), bram), 3)).Results[0].Outcome
	}
	has(t, on("cure-wounds", 1), srd521.RottingFistUnhealed)
	if got := health(); got != "20 t 36" {
		t.Fatalf("healed: %s", got)
	}
	has(t, on("remove-curse", 3), "Rotting Fist")
	if healed := on("cure-wounds", 1); strings.Contains(healed, srd521.RottingFistUnhealed) || health() == "20 t 36" {
		t.Fatalf("after the curse: %s, %s", healed, health())
	}
}

// The storyteller reads the curse, learns what a day of it took when time passes in the
// story, and ends it when somebody else casts Remove Curse.
func TestIntegrationStoryKnowsTheRottingCurse(t *testing.T) {
	f := newStoryFixture(t)
	now, err := game.ReadSpellClock(t.Context(), testPool, f.campaign)
	f.must(err)
	f.exec(`UPDATE player_characters SET hp=30,max_hp=30,stats=jsonb_set(stats,'{srd521_curses}',$2::jsonb) WHERE id=$1`, f.actor, rottingCurse(now))
	state := func() (out string) {
		f.must(testPool.QueryRow(t.Context(), `SELECT concat_ws(' ',hp,max_hp,stats ? 'srd521_curses') FROM player_characters WHERE id=$1`, f.actor).Scan(&out))
		return out
	}
	f.faces.faces = []int{4, 4, 4}
	turn := f.say("I walk on through the day and the night.", tells("The road is long.", uses("advance_time", map[string]any{"hours": 24})))
	for _, want := range []string{"is cursed by a Mummy's Rotting Fist", "every 24 hours, next in ", "call end_magic with the spell “Rotting Fist”"} {
		if system := f.model.systems[0]; !strings.Contains(system, want) {
			t.Fatalf("the storyteller didn't read %q in:\n%s", want, system)
		}
	}
	if data := resultOf(t, turn, "advance_time"); !strings.Contains(fmt.Sprint(data["mummy_curse"]), "by 12 (30 to 18)") || state() != "18 18 t" {
		t.Fatalf("a day passes: %v, %s", data, state())
	}
	f.refused(ends("Cursed Touch", ""))
	turn = f.say("I kneel before the priest.", tells("She lifts the curse.", ends("rotting fist", "")))
	if data := resultOf(t, turn, domain.EndMagicTool); data["name"] != "Rotting Fist" || state() != "18 18 f" {
		t.Fatalf("lifted: %v, %s", data, state())
	}
	f.refused(ends("Remove Curse", ""))
}
