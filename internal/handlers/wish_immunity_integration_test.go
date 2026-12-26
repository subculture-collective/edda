//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

const wishImmunity = wish + ":" + srd521.WishImmunity

// immune makes these creatures immune to spells, as a Wish of now does.
func (s sceneTable) immune(spells []string, names ...string) {
	s.t.Helper()
	all, now := []srd521.SpellImmunity{}, s.clock()
	for _, id := range spells {
		all = append(all, srd521.SpellImmunity{WishedImmunity: srd521.WishedImmunity{Spell: id}, CastID: "wish-" + id, CasterID: s.actor.String(), StartedAt: now, ExpiresAt: now + srd521.WishImmunitySeconds})
	}
	for _, name := range names {
		s.exec(`UPDATE npcs SET properties=properties||jsonb_build_object($2::text,$3::jsonb) WHERE id=$1`, s.names[name], srd521.SpellImmunitiesKey, s.encode(all))
	}
}

// casting is the state that a cast leaves, before it is undone.
type casting struct {
	Said      string
	NPCs      map[uuid.UUID]map[string]json.RawMessage
	Caster    json.RawMessage
	Encounter *combat.Encounter
}

// mark is all that the state says about a creature: who it is in the story and in the
// fight, and how often anything else names it.
func (c casting) mark(t *testing.T, id uuid.UUID) (string, int) {
	t.Helper()
	encode := func(v any) string {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	npc := c.NPCs[id]
	mark := string(npc["hp"]) + string(npc["alive"]) + string(npc["location_id"]) + string(npc["properties"])
	named := strings.Count(string(c.Caster), id.String())
	if c.Encounter != nil {
		// The facts about whichever foe the fight is on at the moment are elsewhere.
		if i := slices.IndexFunc(c.Encounter.Actors, func(a combat.EncounterActor) bool { return a.ID == id }); i >= 0 {
			a := c.Encounter.Actors[i]
			a.Foe = nil
			mark += encode(a) + strconv.Itoa(c.Encounter.DistanceTo(id))
		}
		named += strings.Count(encode(c.Encounter), id.String())
	}
	return mark, named
}

const castingState = `jsonb_build_object('npcs',(SELECT jsonb_object_agg(n.id,to_jsonb(n)) FROM npcs n WHERE n.campaign_id=c.campaign_id),'caster',c.stats)`

func (s sceneTable) now(fight bool) casting {
	s.t.Helper()
	var c casting
	s.must(json.Unmarshal([]byte(s.word(`SELECT `+castingState+`::text FROM player_characters c WHERE c.id=$1`, s.actor)), &c))
	if fight {
		c.Encounter = s.encounter()
	}
	return c
}

// undone confirms an action, and undoes it once it has written everything.
func (s sceneTable) undone(request engine.PreparedAction, dice powerDice) casting {
	s.t.Helper()
	s.exec(`CREATE OR REPLACE FUNCTION undo_cast() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'undone' USING DETAIL=(SELECT ` + castingState + `||jsonb_build_object('said',NEW.llm_response,'calls',NEW.tool_calls) FROM player_characters c WHERE c.id='` + s.actor.String() + `')::text; END; $$`)
	s.exec(`CREATE OR REPLACE TRIGGER undo_cast BEFORE INSERT ON session_logs FOR EACH ROW EXECUTE FUNCTION undo_cast()`)
	defer s.exec(`DROP TRIGGER undo_cast ON session_logs`)
	e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(dice))
	s.must(err)
	_, err = e.ConfirmAction(s.t.Context(), s.campaign, request)
	var undone *pgconn.PgError
	if !errors.As(err, &undone) || undone.Message != "undone" {
		s.t.Errorf("%s: %v", request.Intent.EntryID, err)
		return casting{}
	}
	var c struct {
		casting
		Calls []struct {
			Result struct{ Encounter *combat.Encounter }
		}
	}
	s.must(json.Unmarshal([]byte(undone.Detail), &c))
	for _, call := range c.Calls {
		c.Encounter = call.Result.Encounter
	}
	return c.casting
}

// aims are the ways to aim an action: at as many creatures as it can have, or at each of
// them when it has one.
func (s sceneTable) aims(p *game.ActionPreview) []engine.PreparedAction {
	s.t.Helper()
	request := s.request(p, uuid.Nil)
	var each []uuid.UUID
	for _, target := range p.Targets {
		if target.UnavailableReason == "" && target.ID != s.actor {
			each = append(each, target.ID)
		}
	}
	if len(each) == 0 {
		if len(p.Targets) > 0 {
			request.TargetID = p.Targets[0].ID
		}
		return []engine.PreparedAction{request}
	}
	if p.MaxTargets > 1 {
		request.TargetIDs = each[:min(len(each), p.MaxTargets)]
		// Rays and darts are all aimed: at the same creatures again when there are more of them.
		if spell, _, _ := strings.Cut(p.Intent.EntryID, ":"); srd521.AimsEach(spell) {
			for i := 0; len(request.TargetIDs) < p.MaxTargets; i++ {
				request.TargetIDs = append(request.TargetIDs, request.TargetIDs[i])
			}
		}
		return []engine.PreparedAction{request}
	}
	var out []engine.PreparedAction
	for _, id := range each {
		one := s.request(p, id)
		out = append(out, one)
	}
	return out
}

// staged answers what a spell asks about the scene, with these creatures in its area.
func (s sceneTable) staged(intent game.ActionIntent, names ...string) *game.ActionPreview {
	s.t.Helper()
	for range 3 {
		p := s.shown(intent)
		if p.SceneForm == nil || p.Available {
			return p
		}
		values := game.SceneAnswers{}
		for _, f := range p.SceneForm.Fields {
			switch {
			case f.ID == "inside" || f.ID == "here":
				values[f.ID] = names
			case f.ID == "pairs":
				values[f.ID] = []string{names[0] + "/" + names[1]}
			case f.Kind == game.SceneOne:
				values[f.ID] = []string{f.Options[0].ID}
			case f.Kind == game.SceneNumber:
				values[f.ID] = []string{"5"}
			case f.StatBlock:
				values[f.ID] = []string{map[bool]string{true: "Brown Bear", false: "Bandit"}[f.ID == s.block("near")]}
			case f.Kind == game.SceneText:
				values[f.ID] = []string{"something"}
			}
		}
		if err := s.answer(p.SceneForm, values); err != nil {
			s.t.Logf("%s: %v", intent.EntryID, err)
			return p
		}
		if p = s.previewIntent(intent); p.Available {
			return p
		}
	}
	return s.previewIntent(intent)
}

// entriesOf are the ways to cast a spell that do different things.
func entriesOf(id string) []string {
	spell, _ := srd521.CohortSpellByID(id)
	switch id {
	case srd521.ChromaticOrbSpell, srd521.SorcerousBurstSpell, srd521.ContagionSpell:
		return []string{id + ":" + spell.Choices()[0].ID}
	}
	var out []string
	if !spell.ChoiceRequired() {
		out = append(out, id)
	}
	for _, c := range spell.Choices() {
		out = append(out, id+":"+c.ID)
	}
	return out
}

// immunityTable is a Wizard with a bear 5 feet away and a bandit 10 feet away.
func immunityTable(t *testing.T, fight bool) sceneTable {
	t.Helper()
	s := newSceneTable(t, "wizard", 4, fight, map[string]int{"near": 5, "far": 10})
	s.hold(wish)
	s.refill()
	s.holdsFocus()
	if fight {
		s.admit("brown-bear", s.names["near"], 5, "none")
		s.admit("bandit", s.names["far"], 10, "none")
		s.fight(s.names["near"])
		s.healthy("near", "far")
		return s
	}
	s.exec(`UPDATE npcs SET hp=200,properties=properties-'srd521_spell_target'-'srd521_spell_defense' WHERE campaign_id=$1`, s.campaign)
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {"near", "far"}, "distance_feet": {"5"}, s.block("near"): {"Brown Bear"}, s.block("far"): {"Bandit"}}))
	return s
}

// Nothing of a spell reaches a creature that is immune to it, and the same casting does
// something to one that isn't (#587).
func TestIntegrationSpellImmunityShutsEverySpell(t *testing.T)         { immunityShuts(t, false) }
func TestIntegrationSpellImmunityShutsEverySpellInAFight(t *testing.T) { immunityShuts(t, true) }

func immunityShuts(t *testing.T, fight bool) {
	s := immunityTable(t, fight)
	both := []string{"near", "far"}
	refused, silent, cast := map[string][]string{}, []string{}, 0
	for _, c := range srd521.ImmunitySpells() {
		for _, entry := range entriesOf(c.ID) {
			intent := wished(entry)
			if spellLevel(c.ID) == 9 {
				if !srd521.SpellOnClassList("wizard", c.ID) {
					continue
				}
				s.hold(c.ID)
				intent = castIntent(entry, 9)
			}
			s.exec(`UPDATE npcs SET properties=properties-$2::text WHERE campaign_id=$1`, s.campaign, srd521.SpellImmunitiesKey)
			p := s.staged(intent, both...)
			if !p.Available {
				refused[p.Reason] = append(refused[p.Reason], entry)
				continue
			}
			before := s.now(fight)
			acts := func(dice powerDice) (out []string) {
				for _, request := range s.aims(s.previewIntent(intent)) {
					after := s.undone(request, dice)
					for _, name := range both {
						was, named := before.mark(t, s.names[name])
						is, names := after.mark(t, s.names[name])
						if was != is || names > named {
							out = append(out, name+" "+difference(was, is)+" | "+after.Said)
						}
					}
				}
				return out
			}
			hits, misses := powerDice{d20: 15, other: 3}, powerDice{d20: 1, other: 3}
			if len(acts(hits)) == 0 && len(acts(misses)) == 0 {
				silent = append(silent, entry)
			}
			s.immune([]string{c.ID}, both...)
			before = s.now(fight)
			for _, dice := range []powerDice{hits, misses} {
				for _, what := range acts(dice) {
					t.Errorf("%s (%d): %s", entry, dice.d20, what)
				}
			}
			cast++
		}
	}
	for reason, entries := range refused {
		t.Logf("%s: %s", reason, strings.Join(entries, ", "))
	}
	t.Logf("%d castings; without the immunity these did nothing: %s", cast, strings.Join(silent, ", "))
}

// difference is where two marks part.
func difference(a, b string) string {
	i := 0
	for i < min(len(a), len(b)) && a[i] == b[i] {
		i++
	}
	i = max(0, i-60)
	return "was …" + a[i:min(len(a), i+160)] + "… is …" + b[i:min(len(b), i+160)] + "…"
}

// checkpoint returns what takes the campaign back to now.
func (s sceneTable) checkpoint() func() {
	s.t.Helper()
	turn := s.number(`SELECT MAX(turn_number) FROM session_logs WHERE campaign_id=$1`, s.campaign)
	saved := s.word(`SELECT jsonb_build_object('pcs',(SELECT jsonb_agg(to_jsonb(c)) FROM player_characters c WHERE c.campaign_id=$1),'npcs',(SELECT jsonb_agg(to_jsonb(n)) FROM npcs n WHERE n.campaign_id=$1))::text`, s.campaign)
	return func() {
		s.t.Helper()
		s.exec(`DELETE FROM turn_attempts WHERE campaign_id=$1 AND turn_number>$2`, s.campaign, turn)
		s.exec(`DELETE FROM session_logs WHERE campaign_id=$1 AND turn_number>$2`, s.campaign, turn)
		s.exec(`UPDATE player_characters c SET stats=x.stats,hp=x.hp,max_hp=x.max_hp FROM jsonb_populate_recordset(NULL::player_characters,$1::jsonb->'pcs') x WHERE c.id=x.id`, saved)
		s.exec(`UPDATE npcs n SET properties=x.properties,hp=x.hp,alive=x.alive,location_id=x.location_id FROM jsonb_populate_recordset(NULL::npcs,$1::jsonb->'npcs') x WHERE n.id=x.id`, saved)
	}
}

// Through the round after a casting, on the turns of everybody, an immune creature is as
// if the spell weren't there. The one beside it isn't immune.
func TestIntegrationSpellImmunityHoldsThroughTheRound(t *testing.T) {
	s := immunityTable(t, true)
	dice := powerDice{d20: 1, other: 3}
	round := func() string {
		s.rollsAny(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), dice)
		mark, _ := s.now(true).mark(t, s.names["near"])
		return mark
	}
	cast := 0
	for _, c := range srd521.ImmunitySpells() {
		if spellLevel(c.ID) == 9 {
			if !srd521.SpellOnClassList("wizard", c.ID) {
				continue
			}
			s.hold(c.ID)
		}
		s.exec(`UPDATE npcs SET properties=properties-$2::text WHERE campaign_id=$1`, s.campaign, srd521.SpellImmunitiesKey)
		s.immune([]string{c.ID}, "near")
		back := s.checkpoint()
		quiet := round()
		back()
		for _, entry := range entriesOf(c.ID) {
			intent := wished(entry)
			if spellLevel(c.ID) == 9 {
				intent = castIntent(entry, 9)
			}
			ready := func() []engine.PreparedAction {
				if p := s.staged(intent, "near", "far"); p.Available {
					return s.aims(p)
				}
				return nil
			}
			for i := range ready() {
				told := s.rollsAny(ready()[i], dice)
				if after := round(); after != quiet {
					t.Errorf("%s: %s | %s", entry, difference(quiet, after), told)
				}
				cast++
				back()
			}
			back()
		}
	}
	t.Logf("%d castings", cast)
}

// rollsAny confirms an action with these dice, and returns what is told.
func (s sceneTable) rollsAny(request engine.PreparedAction, dice powerDice) string {
	s.t.Helper()
	e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(dice))
	s.must(err)
	result, err := e.ConfirmAction(s.t.Context(), s.campaign, request)
	if err != nil {
		s.t.Errorf("%s: %v", request.Intent.EntryID, err)
		return ""
	}
	return result.Narrative
}

// The player alone says what the creatures become immune to. The immunity is told, holds for
// 8 hours, for every caster, and puts the wizard under stress (#587, #591).
func TestIntegrationWishMakesCreaturesImmune(t *testing.T) {
	s := travelTable(t, "wizard", wish, srd521.FireBoltSpell, srd521.FireballSpell)
	s.beside("Bram")
	cast := castIntent(wishImmunity, 9)
	s.refused(cast, "Say first which spell or other magical effect the creatures become immune to.")
	form := s.shown(cast).SceneForm
	if len(form.Fields) != 2 || !form.Fields[0].Player || !form.Fields[1].Player || len(form.Fields[0].Options) != len(srd521.ImmunitySpells())+1 {
		t.Fatalf("%+v", form)
	}
	s.mustRefuse(form, game.SceneAnswers{"spell": {"wish"}}, "The spell: choose one.")
	s.mustRefuse(form, game.SceneAnswers{"spell": {"other"}}, "What the creatures are immune to: write 1 to 80 characters on one line.")
	// Nobody else is asked: a storyteller without an answer would stop the test.
	s.must(s.asks(&sceneTeller{}, form, game.SceneAnswers{"spell": {srd521.FireBoltSpell}}, ""))
	p := s.previewIntent(cast)
	has(t, strings.Join(p.Options, " "), "Up to 10 creatures that you see are immune to Fire Bolt for 8 hours, whoever casts it.", "33 percent chance")
	if !p.Available || p.MaxTargets != 3 {
		t.Fatalf("%+v", p)
	}
	r := s.wishes(wishImmunity, []string{"me", "Ash", "Bram"}, 1, 1, 100)
	has(t, outcomes(r), "Ash: is immune to Fire Bolt for 8 hours", "Bram: is immune to Fire Bolt for 8 hours", wishStressSays)
	if r.WishStress == nil {
		t.Fatal("no stress")
	}
	shut := func() bool {
		return slices.ContainsFunc(s.sheet().Capabilities, func(c srd521.Capability) bool {
			return c.ID == srd521.SpellImmunitiesKey && strings.Contains(c.Label, "nothing of this affects you: Fire Bolt.")
		})
	}
	if !shut() {
		t.Fatal("the sheet doesn't tell")
	}
	s.mustTell("is immune to Fire Bolt (Wish), for 8 hours more: nothing of it affects them")
	s.mustTell("has made Bram immune to Fire Bolt (Wish), for 8 hours more: nothing of it affects that creature")

	// What was named is used up. The next Wish names something of the player's own, which
	// comes on top and which the storyteller plays.
	s.refill()
	s.refused(cast, "Say first which spell")
	s.must(s.answer(s.shown(cast).SceneForm, game.SceneAnswers{"spell": {"other"}, "effect": {"the breath of dragons"}}))
	has(t, strings.Join(s.previewIntent(cast).Options, " "), "are immune to “the breath of dragons” for 8 hours. The storyteller plays that")
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	s.wishes(wishImmunity, []string{"Bram"}, slices.Concat([]int{1, 1, 100}, slices.Repeat([]int{1}, 9))...)
	s.mustTell("has made Bram immune to “the breath of dragons” (Wish), for 8 hours more")
	if got := s.number(`SELECT jsonb_array_length(properties->$2::text) FROM npcs WHERE id=$1`, s.names["Bram"], srd521.SpellImmunitiesKey); got != 2 {
		t.Fatalf("Bram has %d immunities", got)
	}

	// The bolt does nothing to Bram, until the 8 hours are over.
	s.exec(`UPDATE npcs SET hp=200 WHERE id=$1`, s.names["Bram"])
	bolt := func(faces ...int) string {
		s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
		s.refill()
		return outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(s.previewIntent(castIntent(srd521.FireBoltSpell, 0)), s.names["Bram"]), faces...)))
	}
	if told := bolt(); told != "Bram: is immune to Fire Bolt: nothing happens to it" && !strings.HasPrefix(told, "Bram: is immune to Fire Bolt: nothing happens to it") || s.hurt("Bram") != 0 {
		t.Fatal(told)
	}
	s.exec(`UPDATE player_characters SET stats=stats-$2::text WHERE id=$1`, s.actor, srd521.WishStressKey)
	s.passes(8 * 3600)
	if shut() || strings.Contains(s.tells(), "immune to Fire Bolt") {
		t.Fatal("the immunity outlasts its 8 hours")
	}
	s.beside("Bram")
	if told := bolt(15, 5, 5, 5, 5); s.hurt("Bram") == 0 {
		t.Fatal(told)
	}
}

// A spell that takes hold of nobody because its only target is immune costs its slot, and
// isn't concentrated on. A condition of an earlier casting has no hold meanwhile.
func TestIntegrationSpellImmunityStopsAHold(t *testing.T) {
	s := immunityTable(t, true)
	s.hold(srd521.HoldMonsterSpell)
	near := s.names["near"]
	hold := func(faces ...int) string {
		s.refill()
		return outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(s.previewIntent(castIntent(srd521.HoldMonsterSpell, 5)), near), faces...)))
	}
	has(t, hold(1), "Paralyzed")
	round := func() string {
		return s.rollsAny(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), powerDice{d20: 1, other: 3})
	}
	if told := round(); s.concentrationOf() == nil || strings.Contains(told, "near: ") || !strings.Contains(told, "far: ") {
		t.Fatalf("not held: %s", told)
	}
	s.immune([]string{srd521.HoldMonsterSpell}, "near")
	if told := round(); !strings.Contains(told, "near: ") || strings.Contains(told, "Paralyzed") {
		t.Fatalf("held by a spell that it is immune to: %s", told)
	}
	s.exec(`UPDATE player_characters SET stats=stats #- '{srd521,casting,concentration}' WHERE id=$1`, s.actor)
	if told := hold(); !strings.Contains(told, "near: is immune to Hold Monster: nothing happens to it") || s.concentrationOf() != nil || s.slotsSpent(5) != 1 {
		t.Fatalf("%s; %+v", told, s.concentrationOf())
	}
}

// Rays and darts at an immune creature are spent, and the others strike.
func TestIntegrationSpellImmunitySpendsDarts(t *testing.T) {
	s := immunityTable(t, true)
	s.hold(srd521.MagicMissileSpell)
	s.immune([]string{srd521.MagicMissileSpell}, "near")
	s.refill()
	request := s.request(s.previewIntent(castIntent(srd521.MagicMissileSpell, 1)), uuid.Nil)
	request.TargetIDs = []uuid.UUID{s.names["near"], s.names["near"], s.names["far"]}
	told := s.rollsAny(request, powerDice{d20: 1, other: 3})
	has(t, told, "near: is immune to Magic Missile: nothing happens to it")
	if s.hurt("near") != 0 || s.hurt("far") == 0 || strings.Count(told, "near: ") != 1 {
		t.Fatalf("near lost %d, far %d: %s", s.hurt("near"), s.hurt("far"), told)
	}
}

// A Delayed Blast Fireball that explodes later, and a Tsunami that rolls on outside a
// fight, leave an immune creature alone.
func TestIntegrationSpellImmunityAgainstWhatComesLater(t *testing.T) {
	s := immunityTable(t, true)
	s.hold(srd521.DelayedBlastSpell)
	s.immune([]string{srd521.DelayedBlastSpell}, "near")
	s.refill()
	p := s.staged(castIntent(srd521.DelayedBlastSpell, 7), "near", "far")
	if !p.Available {
		t.Fatalf("%+v", p)
	}
	dice := powerDice{d20: 1, other: 3}
	s.rollsAny(s.aims(p)[0], dice)
	s.rollsAny(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), dice)
	burst := s.staged(castIntent(beadBursts, 0), "near", "far")
	if !burst.Available {
		t.Fatalf("%+v", burst)
	}
	told := s.rollsAny(s.aims(burst)[0], dice)
	has(t, told, "near: is immune to Delayed Blast Fireball: nothing happens to it")
	if s.hurt("near") != 0 || s.hurt("far") == 0 {
		t.Fatalf("near lost %d, far %d: %s", s.hurt("near"), s.hurt("far"), told)
	}

	d := travelTable(t, "druid", wave, storm)
	d.beside("Bram")
	d.exec(`UPDATE npcs SET hp=200 WHERE id=$1`, d.names["Bram"])
	for _, spell := range []struct {
		entry, next string
		slot        int
	}{{wave, waveNext, 8}, {storm, stormNext, 9}} {
		d.immune([]string{spell.entry}, "Bram")
		d.refill()
		p := d.staged(castIntent(spell.entry, spell.slot), "Bram")
		if !p.Available {
			t.Fatalf("%s: %+v", spell.entry, p)
		}
		d.rollsAny(d.aims(p)[0], dice)
		for range 3 {
			next := d.staged(castIntent(spell.next, 0), "Bram")
			if !next.Available {
				t.Fatalf("%s: %+v", spell.next, next)
			}
			if told := d.rollsAny(d.aims(next)[0], dice); d.hurt("Bram") != 0 {
				t.Fatalf("%s: %s", spell.next, told)
			}
		}
	}
}

// The spells of the foes do nothing to a character that is immune to them either.
func TestIntegrationSpellImmunityAgainstFoes(t *testing.T) {
	immune := func(e *circleEnv, spell string) {
		all := []srd521.SpellImmunity{{WishedImmunity: srd521.WishedImmunity{Spell: spell}, CastID: "wish", CasterID: e.mira.String(), StartedAt: 28800, ExpiresAt: 28800 + srd521.WishImmunitySeconds}}
		e.exec(`UPDATE player_characters SET stats=stats||jsonb_build_object($2::text,$3::jsonb) WHERE id=$1`, e.mira, srd521.SpellImmunitiesKey, encodeJSON(t, all))
	}
	e := newCircleEnv(t, "Immune to darts")
	e.startRoster("Hag", "night-hag", 112, 30)
	hp := e.playerHP()
	immune(e, srd521.MagicMissileSpell)
	_, story := e.turnWith(2)
	has(t, story, "Hag casts Magic Missile at Mira", "Mira takes no damage from them (Spell Immunity).")
	if e.playerHP() != hp {
		t.Fatalf("%d of %d Hit Points: %s", e.playerHP(), hp, story)
	}
	e = newCircleEnv(t, "Immune to a hold")
	e.startRoster("Cultist", srd521.FoeCultistFanatic, 44, 30)
	immune(e, srd521.HoldPersonSpell)
	_, story = e.turnWith(3)
	has(t, story, "Cultist casts Hold Person on Mira (Action). Mira can't be Paralyzed.")
	if e.mira2().Conditions.Has(srd521.ConditionParalyzed) || len(e.encounter().Afflictions) != 0 {
		t.Fatal(story)
	}
}
