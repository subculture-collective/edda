//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// drained lists the Life Drains in the last action's receipt.
func (s sceneTable) drained() []srd521.LifeDrainReceipt {
	s.t.Helper()
	var p lifeDrains
	s.must(json.Unmarshal([]byte(s.word(`SELECT final_result#>>'{AppliedToolCalls,0,Result}' FROM turn_attempts WHERE campaign_id=$1 ORDER BY turn_number DESC LIMIT 1`, s.campaign)), &p))
	return p.Drains
}

// due is the campaign second a drained body rises.
func (s sceneTable) due(name string) int {
	s.t.Helper()
	return s.number(`SELECT COALESCE((properties#>>'{srd521_rises,at}')::int,0) FROM npcs WHERE id=$1`, s.names[name])
}

// breaksOff ends the fight with nobody defeated.
func (s sceneTable) breaksOff() {
	s.t.Helper()
	e := s.encounter()
	e.Status = "completed"
	s.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,tool_calls) SELECT $1,MAX(turn_number)+1,'The fight breaks off','meta','',$2 FROM session_logs WHERE campaign_id=$1`,
		s.campaign, s.encode([]map[string]any{{"Result": map[string]any{"encounter": e}}}))
}

// pauses takes a Short Rest that ends at campaign second until, and tells what came of it.
func (s sceneTable) pauses(until int) string {
	s.t.Helper()
	s.later(until - 3600 - s.clock())
	told := s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: srd521.ShortRest}), uuid.Nil), 3).Narrative
	if s.clock() != until {
		s.t.Fatalf("the rest ended %d seconds late", s.clock()-until)
	}
	return told
}

// #1706: a Wight that obeys the Wizard drains a foe beside it. The Humanoid it slays
// rises 24 hours later as a Zombie that obeys the Wight, and so the Wizard, for as long
// as the Wight does.
func TestIntegrationWightRaisesWhomItDrains(t *testing.T) {
	s := undeadTable(t, 2, "Ada")
	has(t, s.raises(createUndead+":"+srd521.RaiseWights, 8, "Ada"), "Ada: rises as a Wight with 82 Hit Points")
	s.besets("guard", 30, 20, 1, 10)
	s.stand("Ada")
	order := game.ActionIntent{Kind: combat.EncounterCommandUndead, EntryID: createUndead + ":attack"}
	s.featureTable.act(order.Kind, order.EntryID, uuid.Nil)
	// The Sword misses. The guard's save shows 2 and the d8 shows 4: 6 damage, off its
	// maximum too. Then it misses the Wizard or the Wight.
	told := s.ends(2, 2, 4, 2)
	has(t, told, "Ada (Wight) attacks Foe: Necrotic Sword: miss", "Ada (Wight) uses Life Drain: Foe fails a Constitution saving throw", "6 necrotic damage", "Its Hit Point maximum is reduced by 6")
	if d := s.drained(); len(d) != 1 || d[0].Target != "Foe" || d[0].Damage != 6 || d[0].Reduction != 6 || d[0].Rises || s.actor2(s.names["Foe"]).MaxHP != 5 {
		t.Fatalf("drained: %+v", d)
	}

	fell := func(hp int) {
		t.Helper()
		s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.names["Foe"], hp); return nil })
		s.exec(`UPDATE npcs SET hp=$2 WHERE id=$1`, s.names["Foe"], hp)
	}
	fell(5)
	end := s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil)
	s.featureTable.rollsBack(end, []int{2, 2, 4}, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"}, [2]string{"turn_attempts", "INSERT"})
	told = s.featureTable.roll(end, 2, 2, 4).Narrative
	has(t, told, "The body of Foe will rise as a Zombie in 24 hours, unless Foe is brought back to life or the body is destroyed.")
	if d := s.drained(); len(d) != 1 || !d[0].Rises || s.encounter().Status == "active" {
		t.Fatalf("slain: %+v", d)
	}
	due := s.due("Foe")
	s.mustTell("the body of Foe, whom a Wight's Life Drain killed, lies here and rises as a Zombie in ")

	// The Wizard keeps the Wight for another day.
	s.passes(22 * 3600)
	has(t, s.raises(createUndead+":"+srd521.CohortReassert, 7, "Ada"), "reasserted")
	if told = s.pauses(due - 1); strings.Contains(told, "rises") || s.due("Foe") != due {
		t.Fatalf("a second early: %s", told)
	}
	s.later(1)
	has(t, s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: srd521.ShortRest}), uuid.Nil), 3).Narrative, "Foe rises as a Zombie with 15 Hit Points, 24 hours after a Wight's Life Drain, and follows Ada (Wight).")
	zombie := s.named("Foe (Zombie)")
	if cause := s.word(`SELECT concat_ws(' ',properties#>>'{srd521_death,cause}',properties ? 'srd521_rises') FROM npcs WHERE id=$1`, s.names["Foe"]); cause != srd521.DeathRisen+" f" {
		t.Fatalf("the body: %s", cause)
	}
	if bond := s.summonOf(zombie); bond.Wight != s.names["Ada"].String() || bond.ControlledUntil != s.summonOf(s.names["Ada"]).ControlledUntil {
		t.Fatalf("the bond: %+v", bond)
	}
	has(t, s.tells(), "raised undead that obey it and fight on its side: ", "Foe (Zombie)")
	has(t, s.undead(), "Ada (Wight)", "Foe (Zombie)")

	// Only the Wight is the spell's own. Renewing its hold renews the Zombie's.
	s.hour(3, 18)
	s.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_summon,controlled_until}',to_jsonb($2::int)) WHERE campaign_id=$1 AND properties ? 'srd521_summon'`, s.campaign, s.clock()+3600)
	s.refill()
	if s.offers(createUndead+":"+srd521.CohortReassert, 7, "Foe (Zombie)") {
		t.Fatal("the spell holds the Zombie")
	}
	s.raises(createUndead+":"+srd521.CohortReassert, 7, "Ada")
	if got := s.summonOf(zombie).ControlledUntil; got != s.clock()+srd521.AnimateDeadControlSeconds {
		t.Fatalf("the Zombie obeys until %d at %d", got, s.clock())
	}

	// Both fight for the Wizard, on one command. A character must know one Foe from the other.
	s.exec(`UPDATE npcs SET name='The guard' WHERE id=$1`, s.names["Foe"])
	s.besets("brown-bear", 30, 20, 1, 1, 1)
	if n := len(s.encounter().Allies()); n != 2 {
		t.Fatalf("%d allies", n)
	}
	has(t, s.featureTable.act(order.Kind, order.EntryID, uuid.Nil).Narrative, "Ada (Wight)", "Foe (Zombie)")
	s.sturdy("Foe")
	s.stand("Ada", "Foe (Zombie)")
	has(t, s.round(3), "Foe (Zombie) attacks Foe: Slam")

	// Nobody controls the Zombie once the Wight is destroyed.
	s.breaksOff()
	s.exec(`UPDATE npcs SET hp=0,alive=false WHERE id=$1`, s.names["Ada"])
	has(t, s.pauses(s.clock()+3600), "With the Wight destroyed, nobody controls Foe (Zombie) any more.")
	s.mustTell("Foe (Zombie) is here: a Zombie that nobody controls, which can be a foe in a fight")
	if s.undead() != "" {
		t.Fatal(s.undead())
	}
}

// #1706: an enemy Wight drains whoever fights beside the character. The companion it
// slays comes back as its Zombie, and can be fought.
func TestIntegrationEnemyWightRaisesACompanion(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	s.meets("Bram", "Mara")
	s.befriends(map[string]string{"Mara": "guard"})
	s.against(30, map[string]string{"Bram": srd521.FoeWight})
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		space := *e.SpaceOf(s.names["Bram"])
		space.Near = []uuid.UUID{s.names["Mara"]}
		e.SetFoeSpace(s.names["Bram"], space)
		return nil
	})
	// Every attack misses, every save fails and every other die shows its best.
	has(t, s.round(3), "Bram attacks Mara: Necrotic Sword: miss", "Bram uses Life Drain: Mara fails a Constitution saving throw", "10 necrotic damage", "Its Hit Point maximum is reduced by 10")
	if mara := s.actor2(s.names["Mara"]); mara.HP != 1 || mara.MaxHP != 1 {
		t.Fatalf("Mara: %d of %d", mara.HP, mara.MaxHP)
	}
	has(t, s.round(3), "The body of Mara will rise as a Zombie in 24 hours")
	if len(s.encounter().Allies()) != 0 && s.hp(s.names["Mara"]) != 0 {
		t.Fatal("Mara lives")
	}
	s.breaksOff()
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	due := s.due("Mara")
	has(t, s.pauses(due), "Mara rises as a Zombie with 15 Hit Points, 24 hours after a Wight's Life Drain, and follows Bram.")
	mara := s.named("Mara (Zombie)")
	s.mustTell("Mara (Zombie) is here: a Zombie under the control of Bram, which can be a foe in a fight")
	s.trusted(func(tx pgx.Tx, _ *combat.Encounter) error {
		_, err := game.NewStoryService(tx).StageFight(t.Context(), s.campaign, s.actor, tools.FightPlan{Foes: []tools.PlannedFoe{{NPCID: mara, StatBlock: srd521.FoeZombie}}, DistanceFeet: 30, Light: "bright"})
		return err
	})
	s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterStart}), mara), 2)
	if e := s.encounter(); !e.IsFoe(mara) {
		t.Fatalf("%+v", e.Actors)
	}
}

// drainedBodies has these creatures lie dead since a Wight's Life Drain, which was 24
// hours ago less so many seconds.
func (s sceneTable) drainedBodies(wight uuid.UUID, left int, names ...string) {
	s.t.Helper()
	for _, name := range names {
		s.died(name, "npcs", "properties", 60)
		s.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_rises}',$2::jsonb) WHERE id=$1`, s.names[name], s.encode(srd521.Rises{Wight: wight.String(), At: s.clock() + left}))
	}
}

// #1706: a Wight controls twelve Zombies and no more, and a body rises only when it is
// still dead and still there.
func TestIntegrationWightZombieLimits(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	s.meets("Bram", "Ada", "Bo", "Cy", "Di", "Ed", "Flo")
	bram := s.names["Bram"]
	for i := range srd521.WightZombies - 1 {
		s.exec(`INSERT INTO npcs(campaign_id,name,hp,location_id,properties) VALUES($1,$2,15,(SELECT current_location_id FROM player_characters WHERE id=$3),jsonb_build_object('srd521_wight_zombie',$4::text))`, s.campaign, fmt.Sprintf("Husk %d", i), s.actor, bram.String())
	}
	s.drainedBodies(bram, 3600, "Bo", "Cy", "Di", "Ed")
	s.drainedBodies(bram, 3500, "Ada")
	s.drainedBodies(bram, 3601, "Flo")
	// Cy lives again, Di is dust, and Ed is under a Gentle Repose.
	s.exec(`UPDATE npcs SET alive=true,hp=5 WHERE id=$1`, s.names["Cy"])
	s.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_death,cause}',to_jsonb($2::text)) WHERE id=$1`, s.names["Di"], srd521.DeathByDust)
	s.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_gentle_repose}',$2::jsonb) WHERE id=$1`, s.names["Ed"], s.encode([]srd521.ReposeInterval{{StartedAt: 0, ExpiresAt: s.clock() + 864000}}))
	told := s.pauses(s.clock() + 3600)
	has(t, told, "Ada rises as a Zombie", "Bo doesn't rise: Bram already controls 12 Zombies.")
	if risen := s.word(`SELECT string_agg(name,', ' ORDER BY name) FROM npcs WHERE campaign_id=$1 AND name LIKE '%(Zombie)'`, s.campaign); risen != "Ada (Zombie)" {
		t.Fatalf("risen: %s; %s", risen, told)
	}
	if marked := s.word(`SELECT string_agg(name,', ' ORDER BY name) FROM npcs WHERE campaign_id=$1 AND properties ? 'srd521_rises'`, s.campaign); marked != "Flo" {
		t.Fatalf("still to rise: %s", marked)
	}
	// A destroyed Wight controls nobody, and what it slew still rises.
	s.exec(`UPDATE npcs SET hp=0,alive=false WHERE id=$1`, bram)
	told = s.pauses(s.clock() + 3600)
	has(t, told, "With the Wight destroyed, nobody controls Ada (Zombie), Husk 0,", "Flo rises as a Zombie with 15 Hit Points, 24 hours after a Wight's Life Drain, and follows nobody: the Wight that killed it is destroyed.")
	s.mustTell("Flo (Zombie) is here: a Zombie that nobody controls")
}

// The story can destroy a body before it rises, and lets it rise when its time comes.
func TestIntegrationStoryKnowsTheWightsDead(t *testing.T) {
	f := newStoryFixture(t)
	now, err := game.ReadSpellClock(t.Context(), testPool, f.campaign)
	f.must(err)
	encode := func(v any) string {
		out, err := json.Marshal(v)
		f.must(err)
		return string(out)
	}
	body := func(name string) (id uuid.UUID) {
		f.must(testPool.QueryRow(t.Context(), `INSERT INTO npcs(campaign_id,name,hp,alive,location_id,properties) VALUES($1,$2,0,false,(SELECT current_location_id FROM player_characters WHERE id=$3),jsonb_build_object('srd521_death',$4::jsonb,'srd521_rises',$5::jsonb)) RETURNING id`,
			f.campaign, name, f.actor, encode(srd521.NewDeathRecord(now, srd521.DeathByDamage)), encode(srd521.Rises{Wight: uuid.NewString(), At: now + srd521.WightZombieSeconds})).Scan(&id))
		return id
	}
	wat := body("Wat")
	body("Una")
	turn := f.say("I build a pyre for Wat.", tells("The fire takes Wat.", ends("Life Drain", "wat")))
	for _, want := range []string{"the body of Una, whom a Wight's Life Drain killed, lies here and rises as a Zombie in 24 hours", "call end_magic with the spell “Life Drain” and which “Wat”"} {
		if system := f.model.systems[0]; !strings.Contains(system, want) {
			t.Fatalf("the storyteller didn't read %q in:\n%s", want, system)
		}
	}
	if data := resultOf(t, turn, domain.EndMagicTool); data["body"] != "Wat" {
		t.Fatalf("burned: %v", data)
	}
	var cause string
	f.must(testPool.QueryRow(t.Context(), `SELECT concat_ws(' ',properties#>>'{srd521_death,cause}',properties ? 'srd521_rises') FROM npcs WHERE id=$1`, wat).Scan(&cause))
	if cause != srd521.DeathByDust+" f" {
		t.Fatalf("Wat: %s", cause)
	}
	turn = f.say("I keep watch for a day and a night.", tells("Something stirs.", uses("advance_time", map[string]any{"hours": 24})))
	if data := resultOf(t, turn, "advance_time"); !strings.Contains(fmt.Sprint(data["risen"]), "Una rises as a Zombie with 15 Hit Points") {
		t.Fatalf("a day passes: %v", data)
	}
	var met bool
	f.must(testPool.QueryRow(t.Context(), `SELECT EXISTS(SELECT 1 FROM session_logs l JOIN npcs n ON n.id=ANY(l.npcs_involved) WHERE l.campaign_id=$1 AND n.name='Una (Zombie)' AND l.player_input='I keep watch for a day and a night.')`, f.campaign).Scan(&met))
	if !met {
		t.Fatal("the turn didn't meet the Zombie")
	}
	f.refused(ends("Life Drain", ""))
}

// #1706: a character that Life Drain kills rises too, once another in the party has seen
// 24 hours pass. No spell that needs the body brings that character back afterwards.
func TestIntegrationWightRaisesACharacter(t *testing.T) {
	e := newCircleEnv(t, "Wight raises a character")
	wight := e.startRoster("Wight", srd521.FoeWight, 82, 5)
	e.lowerMaximum(7, 7)
	result, _ := e.endWith(2, 4, 5)
	has(t, result.Narrative, "The body of Mira will rise as a Zombie in 24 hours")
	if d := lifeDrainsOf(t, result); len(d) != 1 || !d[0].Rises {
		t.Fatalf("%+v", d)
	}
	due := e.scalar(`SELECT stats#>>'{srd521_rises,at}' FROM player_characters WHERE id=$1 AND stats#>>'{srd521_rises,wight}'=$2`, e.mira, wight.String())
	e.setClock(e.now() + srd521.WightZombieSeconds)
	bram := e.confirm(e.request(game.ActionIntent{ActorID: e.bram, Kind: srd521.SavingThrow, Ability: "wisdom"}, e.bram))
	has(t, bram.Narrative, "Mira rises as a Zombie with 15 Hit Points, 24 hours after a Wight's Life Drain, and follows Wight.")
	if got := e.scalar(`SELECT concat_ws(' ',stats#>>'{srd521_death,cause}',stats ? 'srd521_rises') FROM player_characters WHERE id=$1`, e.mira); got != srd521.DeathRisen+" f" || due == "" {
		t.Fatalf("Mira's body: %s, due %s", got, due)
	}
}
