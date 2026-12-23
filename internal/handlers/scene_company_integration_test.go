//go:build integration

package handlers_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Outside a fight nothing but the owner's word says who is here. Two forms take
// it: who is with the caster, and whose remains lie here.

var (
	companySubject = game.SceneSubject{Spell: game.SceneCompany}
	bodiesSubject  = game.SceneSubject{Spell: game.SceneBodies}
)

// meets adds a living creature with no recorded facts that the caster knows.
func (s sceneTable) meets(names ...string) {
	s.t.Helper()
	for _, name := range names {
		s.names[name] = s.creature(name)
		s.disclose(name)
	}
}

// shown is a cast's preview as the player sees it, with what it asks the owner.
func (s sceneTable) shown(intent game.ActionIntent) *game.ActionPreview {
	s.t.Helper()
	c, pc, err := game.ReadActionSnapshot(s.t.Context(), testPool, s.campaign, s.actor, testUserID, false)
	s.must(err)
	intent.ActorID = s.actor
	a, err := game.PreviewStoredAction(s.t.Context(), testPool, c, pc, intent)
	s.must(err)
	return a.Preview
}

func (s sceneTable) block(name string) string { return "block:" + s.names[name].String() }

// at casts a spell on one named target.
func (s sceneTable) at(entry string, slot int, name string, face int) string {
	s.t.Helper()
	p := s.previewIntent(castIntent(entry, slot))
	if !p.Available || !slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == s.names[name] }) {
		s.t.Fatalf("%s at %s: %+v", entry, name, p)
	}
	request := s.request(p, s.names[name])
	if p.MaxTargets > 1 {
		request.TargetID, request.TargetIDs = uuid.Nil, []uuid.UUID{s.names[name]}
	}
	return s.confirm(request, face).Narrative
}

// offers says whether a spell's preview offers this target.
func (s sceneTable) offers(entry string, slot int, name string) bool {
	s.t.Helper()
	return slices.ContainsFunc(s.previewIntent(castIntent(entry, slot)).Targets, func(t game.ActionTarget) bool { return t.ID == s.names[name] })
}

func TestIntegrationCompanyFormOpensSpellsOutsideAFight(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, false, nil)
	s.meets("Tam", "Bones")
	for _, spell := range []string{"resilient-sphere", "ray-of-sickness", "fireball", "geas"} {
		s.hold(spell)
	}
	p := s.shown(castIntent("ray-of-sickness", 1))
	if p.Available || p.SceneForm == nil || !p.SceneForm.Needed || p.SceneForm.Title != "Who is with you" || !slices.Contains(p.SceneForm.StatBlocks, "Commoner") {
		t.Fatalf("before the ruling: %+v", p)
	}
	// Mage Armor looks for the owner's other characters, and there are none.
	s.hold("mage-armor")
	if p := s.shown(castIntent("mage-armor", 1)); p.SceneForm != nil {
		t.Fatalf("mage armor asks about creatures: %+v", p.SceneForm)
	}

	form := s.form(companySubject)
	here := game.SceneAnswers{"here": {"Tam", "Bones"}, "touch": {"Tam"}, "distance_feet": {"30"}, "willing": {"Tam"}, s.block("Tam"): {"commoner"}, s.block("Bones"): {"Skeleton"}}
	with := func(field string, values ...string) game.SceneAnswers {
		out := game.SceneAnswers{}
		for id, v := range here {
			out[id] = v
		}
		out[field] = values
		return out
	}
	s.mustRefuse(form, with(s.block("Tam"), "Dragonborn Accountant"), "no stat block called Dragonborn Accountant")
	s.mustRefuse(form, with(s.block("Tam")), "What Tam is")
	s.mustRefuse(form, with("distance_feet", "4"), "from 5 to 300")
	s.mustRefuse(form, game.SceneAnswers{"here": {"Bones"}, "touch": {"Tam"}, "distance_feet": {"30"}, s.block("Bones"): {"Skeleton"}}, "among those you can see")
	s.must(s.answer(form, here))
	if s.hp(s.names["Tam"]) != 4 || s.hp(s.names["Bones"]) != 13 {
		t.Fatalf("Hit Points: Tam %d, Bones %d", s.hp(s.names["Tam"]), s.hp(s.names["Bones"]))
	}
	form = s.form(companySubject)
	if tam := []string{s.names["Tam"].String()}; !slices.Equal(chosen(form, "touch"), tam) || !slices.Equal(chosen(form, "willing"), tam) || !slices.Equal(chosen(form, s.block("Bones")), []string{"Skeleton"}) {
		t.Fatalf("the form forgot its answers: %+v", form.Fields)
	}

	// Tam lets the caster do it and rolls no save. The stat block decides what
	// Poison does.
	if got := s.at("resilient-sphere", 4, "Tam", 20); !strings.Contains(got, "Tam: enclosed") {
		t.Fatal(got)
	}
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1 AND name='Spellbook'`, s.actor)
	s.at("ray-of-sickness", 1, "Bones", 19)
	if got := s.hp(s.names["Bones"]); got != 13 {
		t.Fatalf("Poison hurt a Skeleton: %d Hit Points", got)
	}
	// An area still asks who stands in it.
	if form := s.shown(castIntent("fireball", 3)).SceneForm; form == nil || !form.Needed || form.Title != "Who is in the area of Fireball" {
		t.Fatalf("Fireball: %+v", form)
	}
	s.cast("fireball", 3, game.SceneAnswers{"inside": {"Bones"}}, false)
	if n := s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND NOT alive`, s.names["Bones"]); n != 1 {
		t.Fatalf("Bones has %d Hit Points", s.hp(s.names["Bones"]))
	}
	if form := s.form(companySubject); len(form.Fields[0].Options) != 1 {
		t.Fatalf("the dead are still offered: %+v", form.Fields[0])
	}
	s.cast("geas", 5, game.SceneAnswers{"target": {"Tam"}, "command": {"Guard the bridge."}, "understands": {"yes"}, "suicidal": {"no"}}, true)

	// A Geas doesn't keep Tam out of a fight.
	s.disclose("Tam")
	s.admit("bandit", s.names["Tam"], 30, "none")

	// The ruling is about this scene. Leaving ends it, and Tam stays behind.
	s.exec(`UPDATE player_characters SET current_location_id=(SELECT id FROM locations WHERE campaign_id=$2 AND id<>current_location_id LIMIT 1) WHERE id=$1`, s.actor, s.campaign)
	if s.offers("ray-of-sickness", 1, "Tam") || s.form(companySubject) != nil {
		t.Fatal("Tam came along")
	}
}

func TestIntegrationCompanyRulingEndsWithAFight(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, false, nil)
	s.meets("Tam", "Bones")
	s.hold("ray-of-sickness")
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {"Tam"}, "distance_feet": {"30"}, s.block("Tam"): {"Commoner"}}))
	if !s.offers("ray-of-sickness", 1, "Tam") {
		t.Fatal("Tam isn't offered")
	}
	// What an earlier fight left on Bones doesn't keep it out of this one.
	s.exec(`UPDATE npcs SET properties=COALESCE(properties,'{}')||'{"srd521_conditions":{},"srd521_experience_awarded":"earlier"}' WHERE id=$1`, s.names["Bones"])
	s.disclose("Bones")
	s.admit("skeleton", s.names["Bones"], 30, "none")
	if got := chosen(s.form(companySubject), s.block("Bones")); !slices.Equal(got, []string{"Skeleton"}) {
		t.Fatalf("an admitted creature is asked about again: %v", got)
	}
	s.fight(s.names["Bones"])
	if s.form(companySubject) != nil || s.offers("ray-of-sickness", 1, "Tam") {
		t.Fatal("the ruling holds in a fight")
	}
	enc := s.encounter()
	enc.Status = "ended"
	s.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,tool_calls) SELECT $1,MAX(turn_number)+1,'Trusted state','meta','',$2 FROM session_logs WHERE campaign_id=$1`,
		s.campaign, []byte(s.encode([]map[string]any{{"Result": map[string]any{"encounter": enc}}})))
	if s.offers("ray-of-sickness", 1, "Tam") || !s.shown(castIntent("ray-of-sickness", 1)).SceneForm.Needed {
		t.Fatal("the ruling outlived a fight")
	}
}

// party adds another character of the owner's at the caster's side.
func (s sceneTable) party(name string, hp, maxHP int) {
	s.t.Helper()
	var id uuid.UUID
	s.must(testPool.QueryRow(s.t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,experience,status,abilities,current_location_id)
		SELECT campaign_id,user_id,$2,jsonb_build_object('srd521',stats->'srd521'),$3,$4,level,experience,status,abilities,current_location_id FROM player_characters WHERE id=$1 RETURNING id`, s.actor, name, hp, maxHP).Scan(&id))
	s.names[name] = id
}

func (s sceneTable) died(name, table, column string, secondsAgo int) {
	s.t.Helper()
	now, err := game.ReadSpellClock(s.t.Context(), testPool, s.campaign)
	s.must(err)
	s.exec(`UPDATE `+table+` SET hp=0,`+column+`=COALESCE(`+column+`,'{}'::jsonb)||jsonb_build_object('srd521_death',$2::jsonb) WHERE id=$1`, s.names[name], s.encode(srd521.NewDeathRecord(now-secondsAgo, srd521.DeathByDamage)))
	if table == "npcs" {
		s.exec(`UPDATE npcs SET alive=false WHERE id=$1`, s.names[name])
		return
	}
	s.exec(`UPDATE player_characters SET stats=stats||'{"srd521_death_saves":{"failures":3,"dead":true}}' WHERE id=$1`, s.names[name])
}

func (s sceneTable) diamond(gp int) {
	s.t.Helper()
	s.item("Diamond", `{"srd521_id":"diamond","value_gp":`+strconv.Itoa(gp)+`}`, false)
}

func (s sceneTable) characterHP(name string) int {
	s.t.Helper()
	return s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.names[name])
}

// The owner's other characters need no stat block and always let the caster cast
// on them.
func TestIntegrationCompanyFormReachesTheParty(t *testing.T) {
	s := newSceneTable(t, "cleric", 8, false, nil)
	s.party("Bram", 3, 40)
	s.hold("cure-wounds")
	if s.offers("cure-wounds", 1, "Bram") {
		t.Fatal("Bram is in reach before the ruling")
	}
	// The spell works on the caster, so nothing waits for the answer.
	p := s.shown(castIntent("cure-wounds", 1))
	if !p.Available || p.SceneForm == nil || p.SceneForm.Needed {
		t.Fatalf("cure wounds: %+v", p)
	}
	form := s.form(companySubject)
	if len(form.Fields) != 3 {
		t.Fatalf("questions about characters only: %+v", form.Fields)
	}
	s.must(s.answer(form, game.SceneAnswers{"here": {"Bram"}, "touch": {"Bram"}, "distance_feet": {"30"}}))
	s.at("cure-wounds", 1, "Bram", 3)
	if got := s.characterHP("Bram"); got <= 3 {
		t.Fatalf("Bram has %d Hit Points", got)
	}
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"distance_feet": {"30"}}))
	if s.offers("cure-wounds", 1, "Bram") {
		t.Fatal("Bram is still in reach")
	}

	// Dead, he is a body.
	s.died("Bram", "player_characters", "stats", 3600)
	s.hold(srd521.RaiseDeadSpell)
	s.diamond(500)
	form = s.shown(castIntent(srd521.RaiseDeadSpell, 5)).SceneForm
	if form == nil || !form.Needed || form.Title != "Whose remains you can touch" || form.Fields[0].Options[0].Detail != "died 1 hour ago" {
		t.Fatalf("raise dead: %+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"touch": {"Bram"}}))
	if s.offers(srd521.RaiseDeadSpell, 5, "Bram") {
		t.Fatal("an unwilling spirit returns")
	}
	form = s.form(game.SceneFormSubject(castIntent(srd521.RaiseDeadSpell, 5)))
	s.must(s.answer(form, game.SceneAnswers{"touch": {"Bram"}, "spirit": {"Bram"}}))
	s.at(srd521.RaiseDeadSpell, 5, "Bram", 3)
	if got := s.characterHP("Bram"); got != 1 {
		t.Fatalf("Bram has %d Hit Points", got)
	}
}

func TestIntegrationBodiesFormOpensSpellsOnTheDead(t *testing.T) {
	s := newSceneTable(t, "cleric", 8, false, nil)
	if s.form(bodiesSubject) != nil || len(s.live()) != 0 {
		t.Fatal("asked about bodies where there are none")
	}
	s.meets("Guard", "Stranger")
	s.died("Guard", "npcs", "properties", 30)
	// Nothing recorded how this one died.
	s.exec(`UPDATE npcs SET alive=false,hp=0 WHERE id=$1`, s.names["Stranger"])
	if live := s.live(); live[bodiesSubject] == nil || live[bodiesSubject].Needed || len(live[bodiesSubject].Fields[0].Options) != 2 {
		t.Fatalf("bodies among the live forms: %+v", live)
	}

	s.hold(srd521.RevivifySpell)
	s.diamond(300)
	revivify := s.shown(castIntent(srd521.RevivifySpell, 3)).SceneForm
	if revivify == nil || !revivify.Needed || len(revivify.Fields) != 1 || len(revivify.Fields[0].Options) != 1 {
		t.Fatalf("revivify: %+v", revivify)
	}
	s.must(s.answer(revivify, game.SceneAnswers{"touch": {"Guard"}}))
	s.at(srd521.RevivifySpell, 3, "Guard", 3)
	if n := s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND alive AND hp=1 AND NOT properties ?| ARRAY['srd521_remains','srd521_spell_target','srd521_death']`, s.names["Guard"]); n != 1 {
		t.Fatal("the Guard isn't back")
	}

	// A maximum comes from the stat block.
	s.died("Guard", "npcs", "properties", 3600)
	s.hold(srd521.ResurrectionSpell)
	s.diamond(1000)
	form := s.shown(castIntent(srd521.ResurrectionSpell, 7)).SceneForm
	s.must(s.answer(form, game.SceneAnswers{"touch": {"Guard"}, "spirit": {"Guard"}, s.block("Guard"): {"guard"}}))
	s.at(srd521.ResurrectionSpell, 7, "Guard", 3)
	if got := s.hp(s.names["Guard"]); got != 11 {
		t.Fatalf("the Guard has %d Hit Points", got)
	}

	// Animate Dead needs no record of the death.
	s.hold(srd521.AnimateDeadSpell)
	form = s.shown(castIntent(srd521.AnimateDeadSpell, 3)).SceneForm
	s.must(s.answer(form, game.SceneAnswers{"touch": {"Stranger"}, "bones": {"Stranger"}, s.block("Stranger"): {"Commoner"}}))
	s.at(srd521.AnimateDeadSpell, 3, "Stranger", 3)
	if n := s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND alive AND properties->'srd521_summon'->>'kind'='skeleton'`, s.names["Stranger"]); n != 1 {
		t.Fatal("no Skeleton rose")
	}
	if s.form(bodiesSubject) != nil {
		t.Fatal("a raised creature is still remains")
	}
}

func TestIntegrationDeadAnswersForm(t *testing.T) {
	s := newSceneTable(t, "cleric", 8, false, nil)
	s.meets("Guard")
	s.died("Guard", "npcs", "properties", 3600)
	s.hold(srd521.SpeakDeadSpell)
	cast := castIntent(srd521.SpeakDeadSpell, 3)
	form := s.shown(cast).SceneForm
	if form == nil || form.Title != "Whose remains you can touch" {
		t.Fatalf("first the body: %+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"touch": {"Guard"}, s.block("Guard"): {"guard"}}))
	p := s.shown(cast)
	form = p.SceneForm
	if p.Available || form == nil || !form.Needed || form.Title != "What the dead answer" {
		t.Fatalf("then its answers: %+v", p)
	}
	good := game.SceneAnswers{"corpse": {"Guard"}, "mouth": {"yes"}, "language": {"Common"}, "question_1": {"Who killed you?"}, "answer_1": {"A man with a red scarf."}, "question_2": {"Where is he now?"}}
	s.mustRefuse(form, game.SceneAnswers{"corpse": {"Guard"}, "mouth": {"yes"}, "language": {"Common"}, "question_1": {"Who killed you?"}, "answer_3": {"Nobody."}}, "Answer 3 has no question")
	s.mustRefuse(form, game.SceneAnswers{"corpse": {"Guard"}, "mouth": {"yes"}, "language": {"Common"}, "question_1": {"Who?"}, "answer_1": {strings.Repeat("a ", 40) + "man"}}, "35 words")
	s.must(s.answer(form, good))
	s.at(srd521.SpeakDeadSpell, 3, "Guard", 3)

	ask := func(question string) string {
		s.t.Helper()
		for _, spell := range s.sheet().Spellcasting.Spells {
			for _, c := range spell.Choices {
				if spell.ID == srd521.SpeakDeadSpell && strings.Contains(c.Label, question) {
					return s.at(srd521.SpeakDeadSpell+":"+c.ID, 0, "Guard", 3)
				}
			}
		}
		s.t.Fatalf("%q can't be asked", question)
		return ""
	}
	if got := ask("Who killed you?"); !strings.Contains(got, "A man with a red scarf.") {
		t.Fatal(got)
	}
	// While the session runs the owner can answer more, and what was asked stays.
	good["question_3"], good["answer_3"] = []string{"What did he want?"}, []string{"The key."}
	s.must(s.answer(s.form(game.SceneFormSubject(cast)), good))
	if got := ask("Where is he now?"); !strings.Contains(got, "does not know") {
		t.Fatal(got)
	}
	if got := ask("What did he want?"); !strings.Contains(got, "The key.") {
		t.Fatal(got)
	}
}
