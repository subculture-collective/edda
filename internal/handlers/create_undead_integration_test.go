//go:build integration

package handlers_test

import (
	"fmt"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const createUndead = srd521.CreateUndeadSpell

// undeadTable is a level 20 Wizard with Create Undead, at 20:00, beside the
// corpses of these Humanoids.
func undeadTable(t *testing.T, stones int, corpses ...string) sceneTable {
	t.Helper()
	s := newSceneTable(t, "wizard", 4, false, nil)
	s.hold(createUndead)
	s.hour(1, 20)
	for range stones {
		s.component(srd521.BlackOnyxID, srd521.BlackOnyxMinGP)
	}
	s.buries(corpses...)
	return s
}

// hour sets the campaign's day and hour.
func (s sceneTable) hour(day, hour int) {
	s.t.Helper()
	s.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute) VALUES($1,$2,$3,0) ON CONFLICT (campaign_id) DO UPDATE SET day=$2,hour=$3,minute=0,second=0`, s.campaign, day, hour)
}

// buries has these Commoners lie dead at the caster's feet.
func (s sceneTable) buries(names ...string) {
	s.t.Helper()
	s.meets(names...)
	touch := game.SceneAnswers{"touch": names}
	for _, name := range names {
		s.died(name, "npcs", "properties", 60)
		touch[s.block(name)] = []string{"Commoner"}
	}
	s.must(s.answer(s.form(game.SceneFormSubject(castIntent(createUndead, 6))), touch))
}

// raises casts a spell on several creatures and names what became of each.
func (s sceneTable) raises(entry string, slot int, names ...string) string {
	s.t.Helper()
	p := s.previewIntent(castIntent(entry, slot))
	if !p.Available {
		s.t.Fatalf("%s: %s", entry, p.Reason)
	}
	request := s.request(p, uuid.Nil)
	for _, name := range names {
		request.TargetIDs = append(request.TargetIDs, s.names[name])
	}
	return outcomes(receiptAs[srd521.CohortCastReceipt](s.t, s.confirm(request, 3)))
}

// Create Undead (#1586, #1588) raises the corpses of up to three Humanoids at
// night as Ghouls, one for each black onyx stone, which it keeps. They obey for 24
// hours, or longer when the Wizard casts the spell again before that.
func TestIntegrationCreateUndeadRaisesGhouls(t *testing.T) {
	s := undeadTable(t, 0, "Ada", "Bo", "Cy", "Di", "Ogg", "Rex")
	form := s.form(game.SceneFormSubject(castIntent(createUndead, 6)))
	s.must(s.answer(form, game.SceneAnswers{"touch": {"Ada", "Bo", "Cy", "Di", "Ogg", "Rex"}, "bones": {"Di"},
		s.block("Ada"): {"Commoner"}, s.block("Bo"): {"Commoner"}, s.block("Cy"): {"Commoner"}, s.block("Di"): {"Commoner"}, s.block("Ogg"): {"Ogre"}, s.block("Rex"): {"Wolf"}}))

	s.refused(castIntent(createUndead, 6), "needs a black onyx stone worth 150 GP or more for each corpse")
	s.component(srd521.BlackOnyxID, 100)
	s.refused(castIntent(createUndead, 6), "needs a black onyx stone")
	s.component(srd521.BlackOnyxID, 150)
	s.component(srd521.BlackOnyxID, 200)
	s.hour(1, 12)
	s.refused(castIntent(createUndead, 6), "only at night, from 18:00 to 06:00")
	s.hour(1, 20)
	s.refused(castIntent(createUndead+":"+srd521.RaiseGhasts, 7), "A Ghast takes a level 8 slot")
	s.refused(castIntent(createUndead+":"+srd521.RaiseMummies, 8), "A Mummy takes a level 9 slot")
	p := s.previewIntent(castIntent(createUndead, 6))
	if !p.Available || p.MaxTargets != 2 {
		t.Fatalf("two stones: %+v", p)
	}
	s.component(srd521.BlackOnyxID, 150)
	// Bones, a Large Giant and a Beast aren't the corpses it raises.
	p = s.previewIntent(castIntent(createUndead, 6))
	if p.MaxTargets != 3 || len(p.Targets) != 3 || s.offers(createUndead, 6, "Di") || s.offers(createUndead, 6, "Ogg") || s.offers(createUndead, 6, "Rex") {
		t.Fatalf("three corpses: %+v", p.Targets)
	}

	before := s.clock()
	has(t, s.raises(createUndead, 6, "Ada", "Bo", "Cy"), "Ada: rises as a Ghoul with 22 Hit Points, under your control for 24 hours", "Bo: ", "Cy: ")
	if n := s.number(`SELECT count(*) FROM npcs WHERE campaign_id=$1 AND alive AND hp=22 AND name LIKE '%(Ghoul)' AND properties->'srd521_target'->'foe'->>'slug'='ghoul'`, s.campaign); n != 3 {
		t.Fatalf("%d Ghouls", n)
	}
	if n := s.number(`SELECT count(*) FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.BlackOnyxID); n != 4 {
		t.Fatalf("%d stones left", n)
	}
	if s.clock() != before+60 || s.summonOf(s.names["Ada"]).ControlledUntil != before+60+srd521.AnimateDeadControlSeconds {
		t.Fatalf("a minute, then 24 hours: %d", s.clock()-before)
	}
	s.mustTell("raised undead that obey it and fight on its side: Ada (Ghoul) (for another 24 hours), Bo (Ghoul)")
	if got := s.undead(); !strings.Contains(got, "Your undead from Create Undead: Ada (Ghoul) (24 hours left), Bo (Ghoul)") {
		t.Fatal(got)
	}

	// 23 hours and 59 minutes later the spell still renews its hold, without a
	// stone and without another corpse.
	s.exec(`DELETE FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.BlackOnyxID)
	s.passes(srd521.AnimateDeadControlSeconds - 60)
	has(t, s.raises(createUndead+":"+srd521.CohortReassert, 7, "Ada", "Bo"), "reasserted")
	if a, c := s.summonOf(s.names["Ada"]), s.summonOf(s.names["Cy"]); a.ControlledUntil != s.clock()+srd521.AnimateDeadControlSeconds || c.ControlledUntil != s.clock() {
		t.Fatalf("control: %+v %+v at %d", a, c, s.clock())
	}
	// Cy no longer obeys, and still walks.
	s.mustTell("raised undead that no longer obey it and act as such creatures do: Cy (Ghoul). They stay until something destroys them")
	if s.offers(createUndead+":"+srd521.CohortReassert, 7, "Cy") || s.hp(s.names["Cy"]) != 22 {
		t.Fatal("Cy can be brought back under control")
	}

	// The story can now set Cy against the character, with Ada and Bo beside it.
	story := game.NewStoryService(testPool)
	if _, err := story.StageFight(t.Context(), s.campaign, s.actor, tools.FightPlan{Foes: []tools.PlannedFoe{{NPCID: s.names["Ada"], StatBlock: "ghoul"}}, DistanceFeet: 20, Light: "bright"}); err == nil {
		t.Fatal("an undead that obeys became a foe")
	}
	_, err := story.StageFight(t.Context(), s.campaign, s.actor, tools.FightPlan{Foes: []tools.PlannedFoe{{NPCID: s.names["Cy"], StatBlock: "ghoul"}}, DistanceFeet: 20, Light: "bright"})
	s.must(err)
	p = s.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	if len(p.Targets) != 1 || p.Targets[0].ID != s.names["Cy"] || !strings.Contains(fmt.Sprint(p.Options), "you made with Create Undead") {
		t.Fatalf("start: %+v", p)
	}
}

// undead is what the sheet says of the undead that obey the character.
func (s sceneTable) undead() string {
	s.t.Helper()
	for _, c := range s.sheet().Capabilities {
		if strings.HasPrefix(c.ID, "undead:") {
			return c.Label
		}
	}
	return ""
}

// besets starts a fight against one new foe.
func (s sceneTable) besets(slug string, feet int, faces ...int) string {
	s.t.Helper()
	s.meets("Foe")
	s.admit(slug, s.names["Foe"], feet, "none")
	start := s.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	return s.featureTable.roll(s.request(start, s.names["Foe"]), faces...).Narrative
}

// stand rules the undead within 5 feet of the first foe.
func (s sceneTable) stand(undead ...string) {
	s.t.Helper()
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		space := *e.SpaceOf(s.names["Foe"])
		space.Near = nil
		for _, name := range undead {
			space.Near = append(space.Near, s.names[name])
		}
		e.SetFoeSpace(s.names["Foe"], space)
		return nil
	})
}

// order names two allies in the order of their turns.
func (s sceneTable) order(a, b string) (first, second string) {
	s.t.Helper()
	for _, actor := range s.encounter().Actors {
		switch actor.ID {
		case s.names[a]:
			return a, b
		case s.names[b]:
			return b, a
		}
	}
	s.t.Fatalf("neither %s nor %s fights", a, b)
	return "", ""
}

// The undead join the caster's fight with the stat blocks they rose with (#1589).
// A Bonus Action commands every one within 120 feet (#1587): it attacks a foe
// beside it, or dodges, as it does without a command. A Ghast's Stench reaches the
// foe, and its Claw leaves it Paralyzed for the other Ghast's Bite.
func TestIntegrationCreateUndeadGhastsObeyInAFight(t *testing.T) {
	s := undeadTable(t, 2, "Ada", "Bo")
	has(t, s.raises(createUndead+":"+srd521.RaiseGhasts, 8, "Ada", "Bo"), "Ada: rises as a Ghast with 36 Hit Points", "Bo: rises as a Ghast")
	// The Wizard starts beside the Ghasts and holds its breath twice.
	has(t, s.besets("brown-bear", 30, 20, 1, 10, 9, 15, 15), "Turn order: New Wizard (21), ", "You rolled 17 against Constitution save DC 10")
	first, second := s.order("Ada", "Bo")
	s.stand(first)
	has(t, s.ends(3, 2, 2, 2, 2), "Ada (Ghast) takes the Dodge action", "Bo (Ghast) takes the Dodge action", "Foe attacks "+first+" (Ghast): Bite: miss", "Ghast Stench: Foe rolled 5 against Constitution save DC 10. Failure: Poisoned")

	apart := func(feet int) {
		t.Helper()
		s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			for _, name := range []string{"Ada", "Bo"} {
				space := *e.SpaceOf(s.names[name])
				space.DistanceFeet = &feet
				e.SetFoeSpace(s.names[name], space)
			}
			return nil
		})
	}
	command := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: combat.EncounterCommandUndead, EntryID: entry}
	}
	apart(121)
	s.refused(command(createUndead+":attack"), "No creature you made with Create Undead is in this encounter within 120 feet of you")
	apart(120)
	s.refused(command("attack"), "No creature you made with Animate Dead is in this encounter within 60 feet of you")
	s.refused(command(createUndead+":guard"), "Choose the command: attack or dodge")
	s.featureTable.act(combat.EncounterCommandUndead, createUndead+":attack", uuid.Nil)
	s.refused(command(createUndead+":dodge"), "bonus action already spent")

	// The first claws for 2d6 + 3 and the second bites a Paralyzed creature: with
	// Advantage, and as a Critical Hit. Then the Foe bears the Stench of one.
	s.stand("Ada", "Bo")
	has(t, s.ends(15, 1, 1, 2, 14, 3, 1, 1, 1, 1, 1, 1, 15, 3), first+" (Ghast) attacks Foe: Claw: hit (d20 15 + 5 = 20), 5 slashing damage", "Foe has the paralyzed condition", second+" (Ghast) attacks Foe: Bite: critical-hit",
		"Foe rolled 17 against Constitution save DC 10. Success: immune to this Ghast's Stench for 24 hours", "Foe rolled 5 against Constitution save DC 10. Failure: Poisoned")
	if got := s.hp(s.names["Foe"]); got != 22-5-9 {
		t.Fatalf("the Foe has %d Hit Points", got)
	}
	// The command stands until the Wizard gives another.
	if a := s.actor2(s.names["Ada"]); a.Foe.Summon.Command != srd521.SummonCommandAttack || a.Foe.Foe.Slug != srd521.FoeGhast {
		t.Fatalf("Ada: %+v", a.Foe)
	}
}

// A level 9 slot raises two Mummies (#1589). A Mummy that obeys strikes twice with
// a Rotting Fist, which curses, and then glares at the foe. The foe its fist drops
// is dust.
func TestIntegrationCreateUndeadMummiesObeyInAFight(t *testing.T) {
	s := undeadTable(t, 3, "Ada", "Bo", "Cy")
	entry := createUndead + ":" + srd521.RaiseMummies
	if p := s.previewIntent(castIntent(entry, 9)); p.MaxTargets != 2 {
		t.Fatalf("a level 9 slot raises %d Mummies", p.MaxTargets)
	}
	has(t, s.raises(entry, 9, "Ada", "Bo"), "Ada: rises as a Mummy with 58 Hit Points", "Bo: rises as a Mummy")
	s.besets("brown-bear", 30, 20, 1, 10, 9)
	first, second := s.order("Ada", "Bo")
	s.stand(first)
	s.featureTable.act(combat.EncounterCommandUndead, createUndead+":attack", uuid.Nil)
	// The other shambles up to the foe and misses with both fists.
	has(t, s.ends(15, 1, 1, 1, 1, 15, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2, 2, 2), first+" (Mummy) attacks Foe: Rotting Fist: hit (d20 15 + 5 = 20), 7 damage total", "Foe is cursed by Rotting Fist", "Foe is already cursed by a Rotting Fist",
		second+" (Mummy) moves 20 feet to Foe", second+" (Mummy) attacks Foe: Rotting Fist: miss", "Dreadful Glare on Foe: Wisdom saving throw 3 against DC 11. Failure: Frightened until the end of the Mummy’s next turn", "Foe attacks "+first+" (Mummy): Bite: miss", "attacker is Frightened and can see the source of its fear")
	e := s.encounter()
	if !e.HealingBlocked(s.names["Foe"]) || s.hp(s.names["Foe"]) != 22-14 {
		t.Fatalf("the curse: %+v", e.TurnEffects)
	}
	if curses := s.word(`SELECT jsonb_path_query_array(properties,'$.srd521_curses[*].source')::text FROM npcs WHERE id=$1`, s.names["Foe"]); curses != `["`+srd521.RottingFistSource+`"]` {
		t.Fatalf("the saved curse: %s", curses)
	}
	has(t, s.ends(15, 1, 1, 1, 1, 15, 1, 1, 1, 1), "Foe dies and turns to dust")
	if e = s.encounter(); e.Status == "active" {
		t.Fatalf("the fight goes on: %+v", e.Actors)
	}
	// Dust is no corpse: only Cy lies here to raise.
	form := s.form(game.SceneFormSubject(castIntent(createUndead, 6)))
	if form == nil || len(form.Fields[0].Options) != 1 || form.Fields[0].Options[0].Label != "Cy" {
		t.Fatalf("whose remains: %+v", form)
	}

	// A Spell Scroll needs no stones.
	s.exec(`DELETE FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.BlackOnyxID)
	s.refused(castIntent(createUndead, 6), "needs a black onyx stone")
	p := s.previewIntent(scrollIntent(createUndead, s.scrollOf(createUndead, 6)))
	if !p.Available || p.MaxTargets != 3 {
		t.Fatalf("scroll: %+v", p)
	}
	request := s.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{s.names["Cy"]}
	has(t, s.confirm(request, 3).Narrative, "Cy: rises as a Ghoul")
}

// Nobody has to rule an ally beside a foe: on its turn it goes to the nearest one. A
// Ghast has 30 feet of Speed, so it needs the Dash action for 55. It reeks there, keeps
// its place when the Wizard steps back, and strikes on its next turn.
func TestIntegrationRaisedUndeadGoToTheFoe(t *testing.T) {
	s := undeadTable(t, 2, "Ada")
	has(t, s.raises(createUndead+":"+srd521.RaiseGhasts, 8, "Ada"), "Ada: rises as a Ghast")
	s.besets("brown-bear", 60, 20, 1, 10, 9)
	s.featureTable.act(combat.EncounterCommandUndead, createUndead+":attack", uuid.Nil)
	has(t, s.ends(3, 2, 2, 2, 2), "Ada (Ghast) dashes 50 feet to Foe.", "Ghast Stench: Foe rolled 5 against", "Foe attacks Ada (Ghast): Bite: miss")
	s.featureTable.act(combat.EncounterRetreat, "", uuid.Nil)
	if ada, foe := s.encounter().DistanceTo(s.names["Ada"]), s.encounter().DistanceTo(s.names["Foe"]); ada != 60 || foe != 65 {
		t.Fatalf("Ada stands at %d feet and the foe at %d", ada, foe)
	}
	told := s.ends(15, 1, 1, 1, 1)
	has(t, told, "Ada (Ghast) attacks Foe: Claw: hit (d20 15 + 5 = 20)", "Foe has the paralyzed condition")
	if strings.Contains(told, "Ada (Ghast) moves") {
		t.Fatal(told)
	}
}
