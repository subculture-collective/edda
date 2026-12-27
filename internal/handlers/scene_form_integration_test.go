//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// sceneTable is a guided level 20 caster who can be given any spell of its
// class's list, with creatures the owner rules.
type sceneTable struct {
	ruledTable
	class string
	names map[string]uuid.UUID
	kept  map[string]bool
}

// newSceneTable admits Skeletons for a fight at these distances, or outside a
// fight rules them known targets of spells.
func newSceneTable(t *testing.T, class string, die int, fight bool, feet map[string]int) sceneTable {
	t.Helper()
	return newSceneTableOf(t, "goliath", "cloud", class, die, fight, feet)
}

// newSceneTableOf is newSceneTable for a character of another species.
func newSceneTableOf(t *testing.T, species, lineage, class string, die int, fight bool, feet map[string]int) sceneTable {
	t.Helper()
	table, _, _ := newSpeciesTable(t, class, species, lineage)
	p := &playthrough{classTable: table}
	p.confirm(p.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, uuid.Nil))
	p.openChoices()
	p.ready()
	// A weapon and a Shield leave no hand for a Somatic component.
	for _, shield := range p.armor(`equipped AND properties->>'srd521_id'='shield'`) {
		p.confirm(p.request(game.ActionIntent{Kind: srd521.EquipmentRemove, EntryID: shield.String()}, uuid.Nil))
	}
	p.toLevel(20, class, die)
	// Boon of Fate would wait for an answer at every hit and failed save.
	p.exec(`UPDATE player_characters SET stats=replace(stats::text,'"boon-of-fate"',$2::text)::jsonb WHERE id=$1`, p.actor, `"`+srd521.FeatBoonOfTheNightSpirit+`"`)
	s := sceneTable{ruledTable: p.fighting(), class: class, names: map[string]uuid.UUID{"me": p.actor}, kept: map[string]bool{}}
	s.exec(`DELETE FROM npcs WHERE campaign_id=$1`, s.campaign)
	for _, name := range slices.Sorted(maps.Keys(feet)) {
		s.names[name] = s.creature(name)
		s.disclose(name)
		if fight {
			s.admit("skeleton", s.names[name], feet[name], "none")
			continue
		}
		s.spellRuled(s.names[name])
		s.exec(`UPDATE npcs SET hp=60,properties=jsonb_set(properties,'{srd521_spell_target,distance_feet}',to_jsonb($2::int)) WHERE id=$1`, s.names[name], feet[name])
		s.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) SELECT $1::uuid,COALESCE(MAX(turn_number),0)+1,'Arrive','game_action','Someone waits.',ARRAY[$2::uuid] FROM session_logs WHERE campaign_id=$1`, s.campaign, s.names[name])
	}
	return s
}

// hold swaps one prepared spell for id when the character doesn't have it.
func (s sceneTable) hold(id string) {
	s.t.Helper()
	s.kept[id] = true
	path := `{srd521,casting,spell_cohort,spells}`
	if s.class == "wizard" {
		path = `{srd521,features,spellbook,prepared}`
		if spellLevel(id) == 0 {
			path = `{srd521,features,spellbook,cantrips}`
		}
	}
	var original, raw []byte
	var level, hp, maxHP, xp int
	var held []string
	// A Wizard's sheet also lists the unprepared Rituals of the book.
	prepared := func(x srd521.Spell) bool { return x.ID == id && (x.Prepared || spellLevel(id) == 0) }
	holds := func() bool {
		s.must(testPool.QueryRow(s.t.Context(), `SELECT stats,level,hp,max_hp,experience FROM player_characters WHERE id=$1`, s.actor).Scan(&raw, &level, &hp, &maxHP, &xp))
		sheet, err := srd521.Project(raw, level, hp, maxHP, xp)
		return err == nil && slices.ContainsFunc(sheet.Spellcasting.Spells, prepared)
	}
	if holds() {
		return
	}
	s.must(testPool.QueryRow(s.t.Context(), `SELECT stats,stats#>$2::text[] FROM player_characters WHERE id=$1`, s.actor, path).Scan(&original, &raw))
	s.must(json.Unmarshal(raw, &held))
	for i, old := range held {
		if s.kept[old] || (spellLevel(old) == 0) != (spellLevel(id) == 0) {
			continue
		}
		next := slices.Clone(held)
		next[i] = id
		s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,$3::text[],$2::jsonb) WHERE id=$1`, s.actor, s.encode(next), path)
		if s.class == "wizard" && spellLevel(id) > 0 {
			s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,spellbook,book}',(stats#>'{srd521,features,spellbook,book}')||to_jsonb($2::text)) WHERE id=$1 AND NOT stats#>'{srd521,features,spellbook,book}' ? $2`, s.actor, id)
		}
		if holds() {
			return
		}
		s.exec(`UPDATE player_characters SET stats=$2 WHERE id=$1`, s.actor, original)
	}
	s.t.Fatalf("%s can't hold %s", s.class, id)
}

func (s sceneTable) form(subject game.SceneSubject) *game.SceneForm {
	s.t.Helper()
	c, pc, err := game.ReadActionSnapshot(s.t.Context(), testPool, s.campaign, s.actor, testUserID, false)
	s.must(err)
	form, err := game.SceneFormFor(s.t.Context(), testPool, c, pc, subject, false)
	s.must(err)
	return form
}

// answer has the owner answer the form. A name stands for its creature, and
// "a/b" for a pair in either order.
func (s sceneTable) answer(form *game.SceneForm, values game.SceneAnswers) error {
	s.t.Helper()
	sent := game.SceneAnswers{}
	for id, given := range values {
		if name, ok := strings.CutPrefix(id, "from:"); ok {
			id = "from:" + s.names[name].String()
		}
		sent[id] = []string{}
		for _, v := range given {
			if x, y, pair := strings.Cut(v, "/"); pair {
				v = s.names[x].String() + "/" + s.names[y].String()
				if !slices.ContainsFunc(form.Fields[0].Options, func(o game.SceneOption) bool { return o.ID == v }) {
					v = s.names[y].String() + "/" + s.names[x].String()
				}
			} else if who, ok := s.names[v]; ok {
				v = who.String()
			}
			sent[id] = append(sent[id], v)
		}
	}
	return s.rulings().DeclareScene(context.Background(), s.campaign, testUserID, game.SceneRulingRequest{SceneSubject: form.SceneSubject, Actor: form.Actor, Location: form.Location, Revision: form.Revision, Values: sent})
}

// moves puts a foe at another distance, behind this cover.
func (s sceneTable) moves(name string, feet int, cover string) {
	s.t.Helper()
	enc, id := s.encounter(), s.names[name]
	space := *enc.SpaceOf(id)
	space.DistanceFeet, space.Cover = &feet, cover
	enc.SetFoeSpace(id, space)
	s.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,tool_calls) SELECT $1,MAX(turn_number)+1,'Trusted state','meta','',$2 FROM session_logs WHERE campaign_id=$1`,
		s.campaign, []byte(s.encode([]map[string]any{{"Result": map[string]any{"encounter": enc}}})))
}

func (s sceneTable) mustRefuse(form *game.SceneForm, values game.SceneAnswers, want string) {
	s.t.Helper()
	var refusal engine.RulingRefusal
	if err := s.answer(form, values); !errors.As(err, &refusal) || !strings.Contains(refusal.Reason, want) {
		s.t.Fatalf("%s %v: %v, want %q", form.Spell, values, err, want)
	}
}

type sceneCase struct {
	entry string
	slot  int
	// values answer the form.
	values game.SceneAnswers
	// blocked is what still stops the cast afterwards: a costly component.
	blocked string
	// optional says the spell works, less well, without the answer.
	optional bool
}

// Each of these spells reads the scene. Before the owner answers, its preview
// refuses; after, it can be cast, and the form has nothing left to ask.
func TestIntegrationSceneFormsOpenSpells(t *testing.T) {
	for _, class := range []struct {
		id    string
		die   int
		cases []sceneCase
	}{
		{"wizard", 6, []sceneCase{
			{entry: "fireball", slot: 3, values: game.SceneAnswers{"inside": {"Bones", "Rattle"}, "half_cover": {"Rattle"}}},
			{entry: "lightning-bolt", slot: 3, values: game.SceneAnswers{"inside": {"Bones"}}},
			{entry: "web", slot: 2, values: game.SceneAnswers{"inside": {"Bones"}, "anchor": {srd521.WebAnchored}}},
			{entry: "darkness", slot: 2, values: game.SceneAnswers{"inside": {"Rattle"}}},
			{entry: "alarm:audible", slot: 1, values: game.SceneAnswers{"size_feet": {"15"}}},
			{entry: "misty-step", slot: 2, values: game.SceneAnswers{"distance_feet": {"25"}}},
			{entry: "chain-lightning", slot: 6, values: game.SceneAnswers{"pairs": {"Bones/Rattle"}}, optional: true},
			{entry: "augury", slot: 2, values: game.SceneAnswers{"omen": {"weal"}}, blocked: "25"},
			{entry: "divination", slot: 4, values: game.SceneAnswers{"answer": {"Take the north road."}}, blocked: "25"},
			{entry: "find-familiar:owl.fey", slot: 1, values: game.SceneAnswers{"distance_feet": {"5"}}, blocked: "10"},
			{entry: "geas", slot: 5, values: game.SceneAnswers{"target": {"Bones"}, "command": {"Guard the bridge."}, "understands": {"yes"}, "suicidal": {"no"}}},
		}},
		{"cleric", 8, []sceneCase{
			{entry: "mass-cure-wounds", slot: 5, values: game.SceneAnswers{"inside": {"me"}}},
			{entry: "commune", slot: 5, values: game.SceneAnswers{"answer_1": {"Yes"}, "answer_3": {"Unclear"}}},
			{entry: "create-food-and-water", slot: 3, values: game.SceneAnswers{"distance_feet": {"10"}}},
			{entry: "purify-food-and-drink", slot: 1, values: game.SceneAnswers{"food_rot": {"3"}, "drink_poison": {"1"}}},
			{entry: "daylight", slot: 3, values: game.SceneAnswers{"distance_feet": {"30"}, "bright": {"me", "Bones"}, "dim": {}}},
			{entry: "meld-into-stone", slot: 3, values: game.SceneAnswers{"name": {"The quarry wall"}}},
			{entry: "guardian-of-faith", slot: 4, values: game.SceneAnswers{"distance_feet": {"15"}, "near": {"Bones"}}},
			{entry: "insect-plague", slot: 5, values: game.SceneAnswers{"inside": {"Bones", "Rattle"}}},
		}},
		{"druid", 8, []sceneCase{
			{entry: "druidcraft:weather", values: game.SceneAnswers{"forecast": {"rain"}}},
			{entry: "speak-with-plants", slot: 3, values: game.SceneAnswers{"event_1": {"A patrol passed."}, "hours_1": {"6"}}, optional: true},
			{entry: "plant-growth", slot: 3, values: game.SceneAnswers{"name_1": {"The hedge"}, "inside_1": {"Bones"}}},
			{entry: "plant-growth:enrichment", slot: 3, values: game.SceneAnswers{"name_1": {"The barley"}, "pounds_1": {"4000"}}},
			{entry: "wind-wall", slot: 3, values: game.SceneAnswers{"inside": {"Bones"}, "size_feet": {"50"}, "behind": {"Rattle"}}},
			{entry: "locate-animals-or-plants:wolf", slot: 2, values: game.SceneAnswers{"direction": {"north"}, "distance_feet": {"2000"}}, optional: true},
			{entry: "moonbeam", slot: 2, values: game.SceneAnswers{"inside": {"Bones"}}},
		}},
		{"paladin", 10, []sceneCase{
			{entry: "find-steed:fey", slot: 2, values: game.SceneAnswers{"distance_feet": {"10"}}},
		}},
	} {
		t.Run(class.id, func(t *testing.T) {
			s := newSceneTable(t, class.id, class.die, false, map[string]int{"Bones": 20, "Rattle": 25})
			for _, tc := range class.cases {
				id, _, _ := strings.Cut(tc.entry, ":")
				var before []byte
				s.must(testPool.QueryRow(t.Context(), `SELECT stats FROM player_characters WHERE id=$1`, s.actor).Scan(&before))
				s.hold(id)
				preview := s.previewIntent(castIntent(tc.entry, tc.slot))
				subject := game.SceneFormSubject(preview.Intent)
				form := s.form(subject)
				if form == nil || !tc.optional && (preview.Available || !form.Needed) {
					t.Errorf("%s before the ruling: available %t, form %+v", tc.entry, preview.Available, form)
					continue
				}
				if err := s.answer(form, tc.values); err != nil {
					t.Errorf("%s: %v (%s)", tc.entry, err, s.encode(form.Fields))
					continue
				}
				after := s.previewIntent(castIntent(tc.entry, tc.slot))
				if tc.blocked == "" && !after.Available || tc.blocked != "" && !strings.Contains(after.Reason, tc.blocked) {
					t.Errorf("%s after the ruling: %t %s", tc.entry, after.Available, after.Reason)
				}
				if again := s.form(subject); again.Needed {
					t.Errorf("%s still asks: %s", tc.entry, s.encode(again))
				}
				if s.answer(form, tc.values) == nil {
					t.Errorf("%s: an outdated form was accepted", tc.entry)
				}
				s.exec(`UPDATE player_characters SET stats=$2 WHERE id=$1`, s.actor, before)
			}
		})
	}
}

// In a fight with two creatures an area hits whoever the owner says stands in
// it, and a ruling holds only until someone moves.
func TestIntegrationSceneFormsInAFight(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, true, map[string]int{"Bones": 20, "Rattle": 25})
	bones, rattle := s.names["Bones"], s.names["Rattle"]
	for _, id := range []string{"fireball", "misty-step", "web"} {
		s.hold(id)
	}
	s.fight(bones)
	if n := len(s.encounter().Actors); n != 3 {
		t.Fatalf("%d actors", n)
	}

	fire := s.previewIntent(castIntent("fireball", 3))
	form := s.form(game.SceneFormSubject(fire.Intent))
	if fire.Available || form == nil || !form.Needed {
		t.Fatalf("fireball: %+v %+v", fire, form)
	}
	s.mustRefuse(form, game.SceneAnswers{"inside": {uuid.NewString()}}, "choose only from the offered list")
	s.mustRefuse(form, game.SceneAnswers{"inside": {"Bones"}, "half_cover": {"Bones"}, "three_quarters_cover": {"Bones"}}, "one kind of cover")
	s.mustRefuse(form, game.SceneAnswers{"speed": {"60"}}, "Answer only")
	s.must(s.answer(form, game.SceneAnswers{"inside": {"Bones", "Rattle"}, "half_cover": {"Rattle"}}))
	s.moves("Rattle", 30, "three-quarters")
	fire = s.previewIntent(castIntent("fireball", 3))
	if form = s.form(game.SceneFormSubject(fire.Intent)); fire.Available || !form.Needed {
		t.Fatalf("the ruling outlived a move: %+v %+v", fire, form)
	}
	s.must(s.answer(form, game.SceneAnswers{"inside": {"Bones", "Rattle"}}))
	hp := s.hp(rattle)
	s.confirm(s.area("fireball", 3), 2)
	if s.hp(rattle) >= hp || s.hp(bones) >= hp {
		t.Fatalf("the fire missed: %d and %d of %d", s.hp(bones), s.hp(rattle), hp)
	}

	// A teleport asks how far the space is from each creature.
	s = newSceneTable(t, "wizard", 6, true, map[string]int{"Bones": 20, "Rattle": 25})
	bones, rattle = s.names["Bones"], s.names["Rattle"]
	s.hold("misty-step")
	s.fight(bones)
	step := s.form(game.SceneSubject{Spell: game.SceneTeleport})
	s.mustRefuse(step, game.SceneAnswers{"distance_feet": {"30"}, "from:Bones": {"60"}, "from:Rattle": {"30"}}, "can't be 60 feet")
	s.mustRefuse(step, game.SceneAnswers{"distance_feet": {"30"}, "from:Bones": {"5"}, "from:Rattle": {"30"}}, "can't be 5 feet")
	s.mustRefuse(step, game.SceneAnswers{"distance_feet": {"30"}, "from:Bones": {"40"}}, "give a whole number")
	s.must(s.answer(step, game.SceneAnswers{"distance_feet": {"30"}, "from:Bones": {"50"}, "from:Rattle": {"40"}}))
	s.moves("Rattle", 15, "none")
	if step = s.form(game.SceneSubject{Spell: game.SceneTeleport}); !step.Needed || s.previewIntent(castIntent("misty-step", 2)).Available {
		t.Fatalf("the space outlived a move: %+v", step)
	}
	s.must(s.answer(step, game.SceneAnswers{"distance_feet": {"30"}, "from:Bones": {"50"}, "from:Rattle": {"40"}}))
	p := s.previewIntent(castIntent("misty-step", 2))
	result := s.confirm(s.request(p, p.Targets[0].ID), 2)
	if e := s.encounter(); e.DistanceTo(bones) != 50 || e.DistanceTo(rattle) != 40 || !strings.Contains(result.Narrative, "Bones is now 50 feet away and Rattle is now 40 feet away") {
		t.Fatalf("distances %d and %d: %s", e.DistanceTo(bones), e.DistanceTo(rattle), result.Narrative)
	}
	if again := s.form(game.SceneSubject{Spell: game.SceneTeleport}); !again.Needed {
		t.Fatal("the teleport's space was not spent")
	}
}

// Cloud's Jaunt uses the same question as Misty Step, in a fight with two
// creatures.
func TestIntegrationSceneFormsMoveEveryDistance(t *testing.T) {
	s := newSceneTable(t, "fighter", 10, true, map[string]int{"Bones": 20, "Rattle": 25})
	s.fight(s.names["Bones"])
	jaunt := s.previewIntent(game.ActionIntent{Kind: combat.EncounterCloudsJaunt})
	form := s.form(game.SceneFormSubject(jaunt.Intent))
	if jaunt.Available || form == nil || !form.Needed || len(form.Fields) != 3 {
		t.Fatalf("Cloud's Jaunt: %+v %+v", jaunt, form)
	}
	s.must(s.answer(form, game.SceneAnswers{"distance_feet": {"15"}, "from:Bones": {"5"}, "from:Rattle": {"40"}}))
	jaunt = s.previewIntent(game.ActionIntent{Kind: combat.EncounterCloudsJaunt})
	if !jaunt.Available || !strings.Contains(jaunt.Options[0], "Bones is then 5 feet away and Rattle is then 40 feet away") {
		t.Fatalf("Cloud's Jaunt: %+v", jaunt)
	}
	result := s.confirm(s.request(jaunt, uuid.Nil), 2)
	if e := s.encounter(); e.DistanceTo(s.names["Bones"]) != 5 || e.DistanceTo(s.names["Rattle"]) != 40 || !strings.Contains(result.Narrative, "Rattle is now 40 feet away") {
		t.Fatalf("%d and %d: %s", e.DistanceTo(s.names["Bones"]), e.DistanceTo(s.names["Rattle"]), result.Narrative)
	}
}

// live are the forms of the caster's own lasting effects, by subject.
func (s sceneTable) live() map[game.SceneSubject]*game.SceneForm {
	s.t.Helper()
	c, pc, err := game.ReadActionSnapshot(s.t.Context(), testPool, s.campaign, s.actor, testUserID, false)
	s.must(err)
	forms, err := game.LiveSceneForms(s.t.Context(), testPool, c, pc)
	s.must(err)
	out := map[game.SceneSubject]*game.SceneForm{}
	for i := range forms {
		out[forms[i].SceneSubject] = &forms[i]
	}
	return out
}

// cast answers a spell's form and casts it, and expects the form to ask again
// when the casting used the answer up.
func (s sceneTable) cast(entry string, slot int, values game.SceneAnswers, spent bool) {
	s.t.Helper()
	id, _, _ := strings.Cut(entry, ":")
	s.hold(id)
	subject := game.SceneFormSubject(s.previewIntent(castIntent(entry, slot)).Intent)
	s.must(s.answer(s.form(subject), values))
	p := s.previewIntent(castIntent(entry, slot))
	if !p.Available || len(p.Targets) == 0 {
		s.t.Fatalf("%s: %+v", entry, p)
	}
	request := s.request(p, p.Targets[0].ID)
	if p.MaxTargets > 1 {
		request.TargetID, request.TargetIDs = uuid.Nil, []uuid.UUID{p.Targets[0].ID}
	}
	s.confirm(request, 3)
	if form := s.form(subject); spent && (form == nil || !form.Needed) {
		s.t.Fatalf("%s kept its answer: %+v", entry, form)
	}
}

func chosen(form *game.SceneForm, field string) []string {
	return form.Fields[slices.IndexFunc(form.Fields, func(f game.SceneField) bool { return f.ID == field })].Value
}

// Creatures walk in and out of an effect that lasts, so its form stays open
// after the cast, among the caster's lasting effects.
func TestIntegrationSceneFormsFollowLastingEffects(t *testing.T) {
	s := newSceneTable(t, "cleric", 8, false, map[string]int{"Bones": 20, "Rattle": 25})
	rattle := []string{s.names["Rattle"].String()}
	if forms := s.live(); len(forms) != 0 {
		t.Fatalf("lasting effects before any cast: %+v", forms)
	}
	s.cast("create-food-and-water", 3, game.SceneAnswers{"distance_feet": {"10"}}, true)
	s.cast("mass-cure-wounds", 5, game.SceneAnswers{"inside": {"me"}}, true)

	s.cast("daylight", 3, game.SceneAnswers{"distance_feet": {"30"}, "bright": {"me", "Bones"}}, false)
	light := game.SceneSubject{Spell: srd521.DaylightSpell, Choice: "live"}
	s.mustRefuse(s.live()[light], game.SceneAnswers{"distance_feet": {"30"}, "bright": {"Bones"}, "dim": {"Bones"}}, "not both")
	s.must(s.answer(s.live()[light], game.SceneAnswers{"distance_feet": {"30"}, "bright": {"Rattle"}}))
	if got := chosen(s.live()[light], "bright"); !slices.Equal(got, rattle) {
		t.Fatalf("in the light: %v", got)
	}

	s.cast("guardian-of-faith", 4, game.SceneAnswers{"distance_feet": {"15"}, "near": {"Bones"}}, false)
	guard := game.SceneSubject{Spell: srd521.GuardianOfFaithSpell, Choice: "live"}
	s.must(s.answer(s.live()[guard], game.SceneAnswers{"near": {"Rattle"}}))
	if got := chosen(s.live()[guard], "near"); !slices.Equal(got, rattle) {
		t.Fatalf("near the guardian: %v", got)
	}

	s.cast("meld-into-stone", 3, game.SceneAnswers{"name": {"The quarry wall"}}, false)
	stone := s.live()[game.SceneSubject{Spell: srd521.MeldStoneSpell}]
	if stone == nil || stone.Needed || !strings.Contains(stone.Fields[0].Label, "The quarry wall") {
		t.Fatalf("stone: %+v", stone)
	}
	s.must(s.answer(stone, game.SceneAnswers{"state": {srd521.StoneDestroyed}, "exit": {"The road"}}))
	if len(s.live()) != 3 {
		t.Fatalf("lasting effects: %+v", s.live())
	}
}

// In a fight the webs can burn where the owner says, Chain Lightning leaps where
// the owner says, and a Druid's sanctuary covers whom the owner says.
func TestIntegrationSceneFormsFollowLastingEffectsInAFight(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, true, map[string]int{"Bones": 20, "Rattle": 25})
	bones, rattle := s.names["Bones"], s.names["Rattle"]
	s.hold("web")
	s.hold("chain-lightning")
	s.fight(bones)
	bolt := game.SceneFormSubject(castIntent("chain-lightning", 6))
	p := s.previewIntent(castIntent("chain-lightning", 6))
	if form := s.form(bolt); !p.Available || form == nil || form.Needed {
		t.Fatalf("lightning: %+v %+v", p, form)
	}
	s.must(s.answer(s.form(bolt), game.SceneAnswers{"pairs": {"Bones/Rattle"}}))
	before := map[uuid.UUID]int{bones: s.hp(bones), rattle: s.hp(rattle)}
	p = s.previewIntent(castIntent("chain-lightning", 6))
	request := s.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{bones, rattle}
	s.confirm(request, 1)
	for id, hp := range before {
		if s.hp(id) >= hp {
			t.Fatalf("the lightning missed %s", id)
		}
	}
	if s.number(`SELECT count(*) FROM player_characters WHERE id=$1 AND stats ? $2`, s.actor, game.SpentScene("chain-lightning", "")) != 0 {
		t.Fatal("the leaps were not used up")
	}

	s = newSceneTable(t, "wizard", 6, true, map[string]int{"Bones": 20, "Rattle": 25})
	s.hold("web")
	s.fight(s.names["Bones"])
	s.cast("web", 2, game.SceneAnswers{"inside": {"Bones"}, "anchor": {srd521.WebAnchored}}, false)
	fire := s.live()[game.SceneSubject{Spell: srd521.WebSpell, Choice: "fire"}]
	if fire == nil || fire.Needed || len(fire.Fields[0].Options) != 1 {
		t.Fatalf("web fire: %+v", fire)
	}
	s.mustRefuse(fire, game.SceneAnswers{"inside": {"Rattle"}}, "choose only from the offered list")
	s.must(s.answer(fire, game.SceneAnswers{"inside": {"Bones"}}))

	s = newSceneTable(t, "druid", 8, true, map[string]int{"Bones": 20, "Rattle": 25})
	s.fight(s.names["Bones"])
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,land}','"arid"') WHERE id=$1`, s.actor)
	raise := s.previewIntent(game.ActionIntent{Kind: combat.EncounterSanctuary})
	form := s.form(game.SceneFormSubject(raise.Intent))
	if raise.Available || form == nil || !form.Needed {
		t.Fatalf("sanctuary: %+v %+v", raise, form)
	}
	s.must(s.answer(form, game.SceneAnswers{"distance_feet": {"10"}, "inside": {"me"}}))
	raise = s.previewIntent(game.ActionIntent{Kind: combat.EncounterSanctuary})
	s.confirm(s.request(raise, uuid.Nil), 3)
	stands := s.live()[game.SceneSubject{Spell: game.SceneSanctuary, Choice: "live"}]
	if stands == nil || stands.Needed || !slices.Equal(chosen(stands, "inside"), []string{s.actor.String()}) {
		t.Fatalf("live sanctuary: %+v", stands)
	}
	s.must(s.answer(stands, game.SceneAnswers{}))
	move := s.previewIntent(game.ActionIntent{Kind: combat.EncounterSanctuaryMove})
	form = s.form(game.SceneFormSubject(move.Intent))
	if move.Available || form == nil || !form.Needed {
		t.Fatalf("moving the sanctuary: %+v %+v", move, form)
	}
	s.must(s.answer(form, game.SceneAnswers{"move_feet": {"30"}, "distance_feet": {"20"}, "inside": {}}))
	if move = s.previewIntent(game.ActionIntent{Kind: combat.EncounterSanctuaryMove}); !move.Available {
		t.Fatalf("moving the sanctuary: %+v", move)
	}
}

func TestIntegrationSceneFormHTTP(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, false, map[string]int{"Bones": 20, "Rattle": 25})
	s.hold("web")
	logger := log.New(io.Discard)
	queries := statedb.New(testPool)
	route := func(user uuid.UUID) http.Handler {
		owner := &handlers.CampaignHandlers{Queries: queries, Logger: logger}
		actions := &handlers.ActionHandlers{Engine: s.rulings(), Queries: queries, Logger: logger}
		characters := &handlers.CharacterHandlers{Queries: queries, Pool: testPool, Logger: logger}
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		r.Route("/campaigns/{id}", func(r chi.Router) {
			x := owner.CampaignRoutes(r)
			x.Get("/rulings/scene", actions.RulingScene)
			x.Post("/rulings/spell-scene", handlers.AnyRulesWrite, actions.DeclareScene)
			x.Get("/character/action-preview", characters.PreviewAction)
		})
		return r
	}
	call := func(router http.Handler, method, path, body string, want int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+s.campaign.String()+path, strings.NewReader(body)))
		if rec.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	owner := route(testUserID)
	cast := "/character/action-preview?kind=" + srd521.SpellCast + "&entry_id=web&slot_level=2&actor_id=" + s.actor.String()
	var preview game.ActionPreview
	s.must(json.Unmarshal([]byte(call(owner, "GET", cast, "", 200)), &preview))
	form := preview.SceneForm
	if preview.Available || form == nil || !form.Needed || form.Spell != "web" || form.SlotLevel != 2 {
		t.Fatalf("preview: %+v %+v", preview, form)
	}
	body := s.encode(map[string]any{"actor_id": form.Actor, "location_id": form.Location, "spell": form.Spell, "slot_level": form.SlotLevel, "revision": form.Revision,
		"values": map[string][]string{"inside": {s.names["Bones"].String()}, "anchor": {srd521.WebAnchored}}})
	before := campaignSnapshot(t, s.campaign)
	call(route(uuid.New()), "POST", "/rulings/spell-scene", body, 404)
	call(owner, "POST", "/rulings/spell-scene", strings.Replace(body, form.Revision, "invented", 1), 409)
	call(owner, "POST", "/rulings/spell-scene", strings.TrimSuffix(body, "}")+`,"speed":60}`, 422)
	call(owner, "POST", "/rulings/spell-scene", strings.Replace(body, `"web"`, `"wish"`, 1), 422)
	if campaignSnapshot(t, s.campaign) != before {
		t.Fatal("a refusal wrote")
	}
	call(owner, "POST", "/rulings/spell-scene", body, 204)
	s.must(json.Unmarshal([]byte(call(owner, "GET", cast, "", 200)), &preview))
	if !preview.Available || preview.SceneForm.Needed {
		t.Fatalf("after the ruling: %+v", preview)
	}

	// The webs stay, and the owner says who is in them later.
	s.confirm(s.area("web", 2), 2)
	var scene game.RulingScene
	s.must(json.Unmarshal([]byte(call(owner, "GET", "/rulings/scene?actor_id="+s.actor.String(), "", 200)), &scene))
	if len(scene.LiveAreas) != 1 || scene.LiveAreas[0].Spell != "web" {
		t.Fatalf("live areas: %+v", scene.LiveAreas)
	}
	s.must(s.answer(s.form(scene.LiveAreas[0].SceneSubject), game.SceneAnswers{"inside": {"Rattle"}, "anchor": {srd521.WebAnchored}}))
}
