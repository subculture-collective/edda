//go:build integration

package handlers_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// stagesBeside is a stage_fight call with allies.
func stagesBeside(allies []map[string]any, foes ...map[string]any) llm.ToolCall {
	call := stages(foes...)
	list := make([]any, len(allies))
	for i, ally := range allies {
		list[i] = ally
	}
	call.Arguments["allies"] = list
	return call
}

// The storyteller can put someone beside the character in a fight it stages. They join
// with it, stand near it and give no experience.
func TestIntegrationStoryStagesCompanions(t *testing.T) {
	f := newStoryFixture(t)
	mara := map[string]any{"name": "Mara", "description": "A ferry guard who likes you.", "stat_block": "guard"}
	f.refused(stagesBeside([]map[string]any{{"name": "Old Ember", "description": "A dragon.", "stat_block": "adult-red-dragon"}}, newFoe("Reed Wolf", "wolf")))
	turn := f.say("I step onto the bridge with Mara.", tells("Mara draws beside you.", stagesBeside([]map[string]any{mara}, newFoe("Reed Wolf", "wolf"))))
	data := resultOf(t, turn, domain.StageFightTool)
	if data["xp"] != 50.0 || data["difficulty"] != "low" || len(data["foes"].([]any)) != 1 {
		t.Fatalf("staged: %v", data)
	}
	ally := data["allies"].([]any)[0].(map[string]any)
	if _, worth := ally["xp"]; worth || ally["name"] != "Mara" || ally["stat_block"] != "guard" {
		t.Fatalf("ally: %v", ally)
	}
	character, _ := f.response(t)
	if fight := character.StagedFight; fight == nil || len(fight.Foes) != 1 || len(fight.Allies) != 1 || fight.Allies[0].Name != "Mara" || fight.DistanceFeet != 30 {
		t.Fatalf("character response: %+v", fight)
	}
	var disposition, met int
	f.must(testPool.QueryRow(t.Context(), `SELECT disposition,(SELECT count(*) FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved)) FROM npcs n WHERE id=$1`, ally["npc_id"]).Scan(&disposition, &met))
	if disposition != 50 || met != 1 {
		t.Errorf("disposition %d, met %d times", disposition, met)
	}

	// The storyteller reads who stands on which side.
	again := []map[string]any{{"npc_id": ally["npc_id"], "stat_block": "guard"}}
	wolf := f.staged().Foes[0].ID
	f.say("I wait for it to come.", tells("The wolf circles.", stagesBeside(again, map[string]any{"npc_id": wolf.String(), "stat_block": "wolf"})))
	if want := "stat block wolf)\nThese fight beside the character:\n- Mara (npc_id " + ally["npc_id"].(string) + ", stat block guard)"; !strings.Contains(f.model.systems[0], want) {
		t.Fatalf("want %q in: %s", want, f.model.systems[0])
	}

	preview, err := f.storyEngine().PreviewFight(t.Context(), f.campaign, game.ActionIntent{Kind: combat.EncounterStart})
	f.must(err)
	if !preview.Available || slices.ContainsFunc(preview.Targets, func(target game.ActionTarget) bool { return target.Label == "Mara" }) ||
		!strings.Contains(strings.Join(preview.Options, " "), "Mara") {
		t.Fatalf("start: %+v", preview)
	}
	f.faces.faces, f.faces.calls = []int{20, 5, 5}, 0
	_, err = f.storyEngine().ConfirmAction(t.Context(), f.campaign, engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: preview.ExpectedRevision, Intent: preview.Intent, TargetID: wolf})
	f.must(err)
	encounter, err := game.ReadEncounter(t.Context(), testPool, f.campaign)
	f.must(err)
	allies := encounter.Allies()
	if len(encounter.Actors) != 3 || len(allies) != 1 || allies[0].Name != "Mara" || allies[0].HP != 11 || encounter.DistanceTo(allies[0].ID) != 5 {
		t.Fatalf("encounter: %+v", encounter)
	}
	_, err = game.NewStoryService(testPool).AwardStoryExperience(t.Context(), f.campaign, f.actor, tools.ExperienceGrant{NPCIDs: []uuid.UUID{allies[0].ID}})
	if err == nil || !strings.Contains(err.Error(), "Mara never stood against the character") {
		t.Fatalf("experience for an ally: %v", err)
	}
}

// befriends puts creatures on the character's side in its next fight, 5 feet away.
func (s sceneTable) befriends(slugs map[string]string) {
	s.t.Helper()
	for _, name := range slices.Sorted(maps.Keys(slugs)) {
		s.disclose(name)
		d := s.declaration(slugs[name], s.names[name], 5, "none")
		d.Ally = true
		s.must(s.rulings().SetBanditAdmission(s.t.Context(), s.campaign, testUserID, d))
	}
}

// round ends the character's turn. Every d20 the others roll shows face.
func (s sceneTable) round(face int) string {
	s.t.Helper()
	return s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), face).Narrative
}

// The owner can put creatures on the character's side. They fight, can be healed, and at
// most three join.
func TestIntegrationCompanionsFightBesideTheCharacter(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	s.meets("Bram", "Mara", "Tom", "Una", "Wat")
	s.befriends(map[string]string{"Mara": "guard", "Tom": "guard", "Una": "commoner"})
	s.disclose("Wat")
	fourth := s.declaration("guard", s.names["Wat"], 5, "none")
	fourth.Ally = true
	if err := s.rulings().SetBanditAdmission(t.Context(), s.campaign, testUserID, fourth); err == nil || !strings.Contains(err.Error(), "3 creatures already fight beside this character. Remove one first.") {
		t.Fatalf("a fourth ally: %v", err)
	}
	// Allies alone are no fight.
	s.refused(game.ActionIntent{Kind: combat.EncounterStart}, "No legal target")

	s.against(30, map[string]string{"Bram": "guard"})
	e := s.encounter()
	if len(e.Actors) != 5 || len(e.Allies()) != 3 || !e.IsFoe(s.names["Bram"]) || !e.IsAlly(s.names["Mara"]) {
		t.Fatalf("%+v", e.Actors)
	}
	s.sturdy("Bram")
	round := s.round(3)
	has(t, round, "Mara attacks Bram: Spear", "Una attacks Bram: Club")

	// Healing reaches an ally in the fight.
	hurt := func() {
		s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			for _, name := range []string{"Mara", "Tom"} {
				s.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, s.names[name])
				e.SetHP(s.names[name], 1)
				e.Place(s.names[name], 5)
			}
			return nil
		})
	}
	allyHP := func(name string) int {
		e := s.encounter()
		allies := e.Allies()
		now := allies[slices.IndexFunc(allies, func(a combat.EncounterActor) bool { return a.Name == name })].HP
		if saved := s.hp(s.names[name]); saved != now {
			t.Fatalf("%s has %d Hit Points, %d in the fight", name, saved, now)
		}
		return now
	}
	for spell, slot := range map[string]int{srd521.CureWoundsSpell: 1, srd521.HealingWordSpell: 1, srd521.HealSpell: 6} {
		hurt()
		s.hold(spell)
		p := s.previewIntent(castIntent(spell, slot))
		for _, name := range []string{"Mara", "Tom", "Una"} {
			if !slices.ContainsFunc(p.Targets, func(x game.ActionTarget) bool { return x.ID == s.names[name] }) {
				t.Fatalf("%s can't reach %s: %+v", spell, name, p.Targets)
			}
		}
		s.confirm(s.request(p, s.names["Mara"]), 3)
		if allyHP("Mara") != 11 || allyHP("Tom") != 1 {
			t.Fatalf("%s left Mara with %d and Tom with %d", spell, allyHP("Mara"), allyHP("Tom"))
		}
		s.round(3)
	}
	hurt()
	s.hold(srd521.MassCureWoundsSpell)
	mass := castIntent(srd521.MassCureWoundsSpell, 5)
	s.must(s.answer(s.form(game.SceneFormSubject(mass)), game.SceneAnswers{"inside": {"Mara", "Tom"}}))
	p := s.previewIntent(mass)
	request := s.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{s.names["Mara"], s.names["Tom"]}
	s.confirm(request, 3)
	if allyHP("Mara") != 11 || allyHP("Tom") != 11 {
		t.Fatalf("Mass Cure Wounds left Mara with %d and Tom with %d", allyHP("Mara"), allyHP("Tom"))
	}

	// An ally's blow can end the fight. Its foe is worth the same experience.
	hurt()
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		s.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, s.names["Bram"])
		e.SetHP(s.names["Bram"], 1)
		return nil
	})
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,fate_spent}','true') WHERE id=$1`, s.actor)
	xp := s.number(`SELECT experience FROM player_characters WHERE id=$1`, s.actor)
	// Mara or Tom strikes it: their Initiative is the same.
	has(t, s.round(15), " attacks Bram: Spear: hit")
	if e := s.encounter(); e != nil && e.Status == "active" {
		t.Fatalf("the fight goes on: %+v", e)
	}
	if won := s.number(`SELECT experience FROM player_characters WHERE id=$1`, s.actor) - xp; won != 25 {
		t.Errorf("the fight gave %d XP", won)
	}

	// A Long Rest heals the company, and ends a lowered Hit Point maximum. The dead stay dead.
	s.exec(`UPDATE npcs SET properties=properties||jsonb_build_object($2::text,jsonb_build_array(jsonb_build_object('id',$3::text,'source',$4::text,'amount',3))) WHERE id=$1`, s.names["Tom"], srd521.HPMaxReductionsKey, uuid.NewString(), srd521.HarmSource)
	s.exec(`UPDATE npcs SET hp=0 WHERE id=$1`, s.names["Una"])
	has(t, s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: srd521.LongRest}), uuid.Nil), 3).Narrative, "The night's rest heals Mara and Tom too.")
	for name, want := range map[string]int{"Mara": 11, "Tom": 11, "Una": 0, "Bram": 0} {
		if got := s.hp(s.names[name]); got != want {
			t.Errorf("%s has %d Hit Points after the rest, not %d", name, got, want)
		}
	}
	if left := s.number(`SELECT count(*) FROM npcs WHERE campaign_id=$1 AND properties ? '`+srd521.HPMaxReductionsKey+`'`, s.campaign); left != 0 {
		t.Error("Tom's Hit Point maximum is still lowered")
	}
}

// Bless and Bardic Inspiration reach the company outside a fight and the allies in one.
// hides puts a creature of the fight behind total cover, or out in the open.
func (s sceneTable) hides(name string, hidden bool) {
	s.t.Helper()
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		space, seen := *e.SpaceOf(s.names[name]), !hidden
		space.Cover, space.LineOfSight = "none", &seen
		if hidden {
			space.Cover = "total"
		}
		e.SetFoeSpace(s.names[name], space)
		return nil
	})
}

// afflicts gives a creature of the fight exactly these conditions.
func (s sceneTable) afflicts(name string, conditions ...string) {
	s.t.Helper()
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		for i := range e.Actors {
			if e.Actors[i].ID == s.names[name] {
				e.Actors[i].Conditions = srd521.Conditions{Prone: slices.Contains(conditions, "unconscious")}
				for _, c := range conditions {
					e.Actors[i].Conditions.Instances = append(e.Actors[i].Conditions.Instances, srd521.ConditionInstance{ID: c, Condition: c, Source: srd521.StormSource})
				}
			}
		}
		return nil
	})
}

func TestIntegrationBlessReachesCompanions(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	bless := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.ClericBlessEntry, SlotLevel: 1}
	offered := func(p *game.ActionPreview, name string) bool {
		return slices.ContainsFunc(p.Targets, func(x game.ActionTarget) bool { return x.ID == s.names[name] })
	}
	s.meets("Bram", "Mara", "Tom", "Wat")
	if p := s.shown(bless); offered(p, "Wat") || p.SceneForm == nil {
		t.Fatalf("nobody was named yet: %+v", p)
	}
	s.near(25, "Wat")
	if p := s.previewIntent(bless); !offered(p, "Wat") || offered(p, "Tom") {
		t.Fatalf("company: %+v", p.Targets)
	}

	s.befriends(map[string]string{"Mara": "guard", "Tom": "guard"})
	s.against(30, map[string]string{"Bram": "guard"})
	s.sturdy("Bram")
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,fate_spent}','true') WHERE id=$1`, s.actor)
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.Place(s.names["Mara"], 30)
		e.Place(s.names["Tom"], 35)
		return nil
	})
	p := s.previewIntent(bless)
	if !p.Available || !offered(p, "Mara") || offered(p, "Tom") || offered(p, "Bram") {
		t.Fatalf("fight: %+v", p)
	}
	s.hides("Mara", true)
	if p := s.previewIntent(bless); offered(p, "Mara") {
		t.Fatalf("behind a wall: %+v", p.Targets)
	}
	s.hides("Mara", false)
	p = s.previewIntent(bless)
	request := s.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{s.names["Mara"]}
	s.confirm(request, 10)
	// 11 + 3 misses the guard's Armor Class of 16. Her d4 shows 4, and Tom has none.
	round := s.round(11)
	has(t, round, "Mara attacks Bram: Spear: hit (d20 11 + 3 = 18)", "Bless added 4 (1d4)", "Tom attacks Bram: Spear: miss")
}

func TestIntegrationBardicInspirationReachesCompanions(t *testing.T) {
	s := storyMagicTable(t, "bard")
	give := game.ActionIntent{Kind: srd521.BardicInspirationGive}
	holds := func(name string) bool {
		return s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND properties ? '`+srd521.HeldInspirationKey+`'`, s.names[name]) == 1
	}
	s.meets("Bram", "Mara", "Wat")
	if p := s.shown(give); p.Available || p.SceneForm == nil {
		t.Fatalf("nobody was named yet: %+v", p)
	}
	s.near(60, "Wat")
	s.confirm(s.request(s.previewIntent(give), s.names["Wat"]), 1)
	if !holds("Wat") {
		t.Fatal("Wat has no die")
	}
	s.refused(give, "Nobody else within 60 feet")
	// Wat fails the save by less than the die can add, and spends it.
	s.near(30, "Wat")
	s.hold(srd521.HoldMonsterSpell)
	has(t, s.confirm(s.request(s.previewIntent(castIntent(srd521.HoldMonsterSpell, 5)), s.names["Wat"]), 9).Narrative, "Wat adds a Bardic Inspiration die to a failed save: 12 (1d12).")
	if holds("Wat") {
		t.Fatal("Wat still has the die")
	}

	s.befriends(map[string]string{"Mara": "guard"})
	s.against(30, map[string]string{"Bram": "guard"})
	s.sturdy("Bram")
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,fate_spent}','true') WHERE id=$1`, s.actor)
	for _, conditions := range [][]string{{"unconscious"}, {"blinded", "deafened"}} {
		s.afflicts("Mara", conditions...)
		s.refused(give, "Nobody else within 60 feet")
	}
	s.afflicts("Mara", "blinded")
	if p := s.previewIntent(give); len(p.Targets) != 1 {
		t.Fatalf("Mara can hear: %+v", p)
	}
	s.afflicts("Mara")
	p := s.previewIntent(give)
	if len(p.Targets) != 1 || p.Targets[0].ID != s.names["Mara"] {
		t.Fatalf("fight: %+v", p.Targets)
	}
	s.confirm(s.request(p, s.names["Mara"]), 1)
	s.refused(give, "Your Bonus Action is already spent this turn.")
	has(t, s.round(1), "Mara attacks Bram: Spear: miss")
	if !holds("Mara") {
		t.Fatal("a natural 1 took the die")
	}
	has(t, s.round(6), "Mara attacks Bram: Spear: hit (d20 6 + 3 = 21)", "Bardic Inspiration added 12 (1d12)")
	if holds("Mara") {
		t.Fatal("Mara still has the die")
	}
	has(t, s.round(6), "Mara attacks Bram: Spear: miss")
}
