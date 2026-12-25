//go:build integration

package handlers_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Banishment, Divine Word, Contagion, Compulsion, Heat Metal and Calm Emotions.
// Mira's spell save DC is 15 at level 11 and 16 from level 13. Every die shows 3
// unless a test says otherwise, so a creature fails unless its die is queued.

// startSaveSpell starts a fight with one roster foe of 100 Hit Points. Edda's
// Priest Acolyte fights only with Radiant Flame, so not from 5 feet away.
func startSaveSpell(t *testing.T, name, foe string, distance int, spells ...string) (*circleEnv, uuid.UUID) {
	t.Helper()
	e := newCircleEnv(t, name)
	e.entitle(spells...)
	return e, e.startRoster("Foe", foe, 100, distance)
}

// startSavePair starts a fight with two such foes.
func startSavePair(t *testing.T, name, foe string, distance int, spells ...string) (*circleEnv, [2]uuid.UUID) {
	t.Helper()
	e := newCircleEnv(t, name)
	e.entitle(spells...)
	var pair [2]uuid.UUID
	for i, who := range []string{"First", "Second"} {
		pair[i] = e.creature(who, 100, distance, "none")
		e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb||'{"encounter_group":"pair"}'::jsonb) WHERE id=$1`, pair[i], rosterRuling(t, e.mira, foe, distance))
	}
	e.dice.queue = []int{18, 1, 1}
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, pair[0]))
	if enc := e.encounter(); len(enc.Actors) != 3 || !enc.Active().Player {
		t.Fatalf("the fight: %+v", enc.Actors)
	}
	return e, pair
}

func (e *circleEnv) endConcentration() {
	e.t.Helper()
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.EndConcentration}))
}

func (e *circleEnv) gone(id uuid.UUID) bool {
	return e.scalar(`SELECT (alive AND location_id IS NULL)::text FROM npcs WHERE id=$1`, id) == "true"
}

func TestIntegrationBanishment(t *testing.T) {
	e, rival := newListSpellEnv(t, "Banishment", srd521.BanishmentSpell)
	// Nothing states the Rival's Charisma save, so nobody can banish it.
	if ids := e.offered(srd521.BanishmentSpell, 4); len(ids) != 0 {
		t.Fatalf("offered %v", ids)
	}
	e.defense(rival, "charisma_save_modifier", 0)
	cast := e.cast(srd521.BanishmentSpell, 4, rival)
	if !strings.Contains(cast.Results[0].Outcome, "banished to a harmless demiplane") || e.concentrating() != srd521.BanishmentSpell || !e.encounter().Away(rival) || !e.actorOf(rival).IsIncapacitated() {
		t.Fatalf("cast: %+v", cast)
	}
	if p := e.prepare(e.spell("fire-bolt", 0)); p.Available {
		t.Fatalf("a banished creature is offered: %+v", p.Targets)
	}
	// It has no turn there, and nothing happens to it.
	if turn := e.endTurnWith(3); len(turn.NPC) != 0 {
		t.Fatalf("it acted from the demiplane: %+v", turn.NPC)
	}
	e.endConcentration()
	if e.encounter().Away(rival) || e.actorOf(rival).IsIncapacitated() || e.encounter().DistanceTo(rival) != 5 {
		t.Fatalf("it did not come back: %+v", e.actorOf(rival))
	}
	if turn := e.endTurnWith(3); len(turn.NPC) != 1 {
		t.Fatalf("it doesn't fight: %+v", turn.NPC)
	}

	// Held the whole minute it comes back all the same: it is at home here.
	e.cast(srd521.BanishmentSpell, 4, rival)
	for range 10 {
		if !e.encounter().Away(rival) {
			t.Fatal("back early")
		}
		e.endTurnWith(3)
	}
	if e.encounter().Away(rival) || e.concentrating() != "" || e.gone(rival) {
		t.Fatalf("after a minute: %+v", e.actorOf(rival))
	}
}

func TestIntegrationBanishmentSendsAFiendHome(t *testing.T) {
	e, lemure := startSaveSpell(t, "Banish a Fiend", srd521.FoeLemure, 5, srd521.BanishmentSpell)
	cast := e.cast(srd521.BanishmentSpell, 4, lemure)
	if !strings.Contains(cast.Results[0].Outcome, "banished") {
		t.Fatalf("cast: %+v", cast)
	}
	var last *engine.TurnResult
	for range 10 {
		if e.gone(lemure) {
			t.Fatal("home early")
		}
		last = e.action(combat.EncounterEndTurn)
	}
	if !e.gone(lemure) || !strings.Contains(last.Narrative, "doesn't come back") {
		t.Fatalf("after a minute: %s", last.Narrative)
	}
	// It was the only foe: the fight is over, and the campaign goes on.
	if enc := e.encounter(); enc.Status == "active" || len(enc.Actors) != 1 {
		t.Fatalf("the fight: %s %+v", enc.Status, enc.Actors)
	}
	if e.concentrating() != "" {
		t.Fatal("still concentrating")
	}
	e.checkOf(e.mira, srd521.AbilityCheck, "wisdom", "insight")
}

func TestIntegrationBanishmentOfTwo(t *testing.T) {
	e, pair := startSavePair(t, "Banish two", srd521.FoePriestAcolyte, 30, srd521.BanishmentSpell)
	if p := e.prepare(e.spell(srd521.BanishmentSpell, 4)); p.MaxTargets > 1 {
		t.Fatalf("level 4 takes %d", p.MaxTargets)
	}
	if cast := e.cast(srd521.BanishmentSpell, 5, pair[:]...); len(cast.Results) != 2 || !e.encounter().Away(pair[0]) || !e.encounter().Away(pair[1]) {
		t.Fatalf("cast: %+v", cast)
	}
	if turn := e.endTurnWith(3); len(turn.NPC) != 0 || !e.encounter().Active().Player {
		t.Fatalf("turns: %+v", turn.NPC)
	}
}

func TestIntegrationMaze(t *testing.T) {
	e := newCircleEnv(t, "Maze")
	e.entitle(srd521.MazeSpell)
	e.promoteTo(15)
	foe := e.startRoster("Foe", srd521.FoePriestAcolyte, 100, 30)
	plan := e.prepare(e.spell(srd521.MazeSpell, 8))
	if !plan.Available || !strings.Contains(strings.Join(plan.Options, " "), "DC 20 Intelligence (Investigation)") {
		t.Fatalf("preview: %+v", plan)
	}
	// No saving throw keeps it out, whatever it would roll.
	e.dice.face = 20
	cast := e.cast(srd521.MazeSpell, 8, foe)
	if !strings.Contains(cast.Results[0].Outcome, "needs no saving throw: it is banished to a labyrinth") || len(e.actorOf(foe).Instances) != 0 || !e.encounter().Away(foe) || e.concentrating() != srd521.MazeSpell {
		t.Fatalf("cast: %+v", cast)
	}
	if p := e.prepare(e.spell("fire-bolt", 0)); p.Available {
		t.Fatalf("a creature in the maze is offered: %+v", p.Targets)
	}
	// Its Intelligence modifier is +0: a 19 is not enough.
	turn := e.endTurnWith(19)
	if len(turn.NPC) != 0 || len(turn.Saves) != 1 || turn.Saves[0].Success || !strings.Contains(turn.Saves[0].Reason, "Study action") || !e.encounter().Away(foe) {
		t.Fatalf("a failed way out: %+v", turn)
	}
	turn = e.endTurnWith(20)
	if len(turn.NPC) != 0 || len(turn.Saves) != 1 || !turn.Saves[0].Success || !strings.Contains(turn.Saves[0].Reason, "back in the space it left") {
		t.Fatalf("the way out: %+v", turn)
	}
	if e.encounter().Away(foe) || e.concentrating() != "" || e.encounter().DistanceTo(foe) != 30 || len(e.encounter().Afflictions) != 0 {
		t.Fatalf("it is still away: %+v", e.actorOf(foe))
	}
	if turn = e.endTurnWith(3); len(turn.NPC) != 1 {
		t.Fatalf("it doesn't fight: %+v", turn)
	}

	// A caster who stops concentrating lets it out too.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,slots,7}','1') WHERE id=$1`, e.mira)
	e.cast(srd521.MazeSpell, 8, foe)
	e.endConcentration()
	if e.encounter().Away(foe) {
		t.Fatal("still in the maze")
	}
}

func TestIntegrationDivineWord(t *testing.T) {
	for _, c := range []struct {
		hp         int
		dies       bool
		conditions []string
		rounds     int
	}{
		{hp: 20, dies: true},
		{hp: 30, conditions: []string{srd521.ConditionBlinded, srd521.ConditionDeafened, srd521.ConditionStunned}},
		{hp: 40, conditions: []string{srd521.ConditionBlinded, srd521.ConditionDeafened}},
		{hp: 50, conditions: []string{srd521.ConditionDeafened}, rounds: 10},
		{hp: 51},
	} {
		t.Run(fmt.Sprint(c.hp), func(t *testing.T) {
			e := newCircleEnv(t, "Divine Word")
			e.entitle(srd521.DivineWordSpell)
			e.promoteTo(13)
			foe := e.startRoster("Foe", srd521.FoePriestAcolyte, c.hp, 5)
			cast := e.cast(srd521.DivineWordSpell, 7, foe)
			if !e.encounterOver() && (e.encounter().Budget.BonusAction || !e.encounter().Budget.Action) {
				t.Fatalf("not a Bonus Action: %+v", e.encounter().Budget)
			}
			if c.dies {
				if e.scalar(`SELECT alive::text FROM npcs WHERE id=$1`, foe) != "false" || !strings.Contains(cast.Results[0].Outcome, "it dies") {
					t.Fatalf("cast: %+v", cast)
				}
				return
			}
			for _, condition := range []string{srd521.ConditionBlinded, srd521.ConditionDeafened, srd521.ConditionStunned} {
				if e.actorOf(foe).Has(condition) != slices.Contains(c.conditions, condition) {
					t.Fatalf("%s: %+v", condition, cast)
				}
			}
			for range c.rounds {
				e.endTurnWith(3)
			}
			if c.rounds > 0 && e.actorOf(foe).Has(srd521.ConditionDeafened) {
				t.Fatal("Deafened past its minute")
			}
		})
	}
}

func (e *circleEnv) encounterOver() bool { return e.encounter().Status != "active" }

func TestIntegrationDivineWordForcesAFiendHome(t *testing.T) {
	e, pair := startSavePair(t, "Divine Word on Fiends", srd521.FoeLemure, 5, srd521.DivineWordSpell)
	e.promoteTo(13)
	// The first fails and goes home whatever its Hit Points; the second saves.
	e.dice.queue = []int{3, 20}
	cast := e.cast(srd521.DivineWordSpell, 7, pair[:]...)
	e.dice.queue = nil
	if !strings.Contains(cast.Results[0].Outcome, "forced back to its plane") || !strings.Contains(cast.Results[1].Outcome, "no effect") || !e.gone(pair[0]) || e.gone(pair[1]) {
		t.Fatalf("cast: %+v", cast)
	}
	if turn := e.endTurnWith(3); len(turn.NPC) != 1 {
		t.Fatalf("the one that stayed: %+v", turn.NPC)
	}
}

func TestIntegrationContagion(t *testing.T) {
	e, rival := newListSpellEnv(t, "Contagion", srd521.ContagionSpell, srd521.DissonantWhispersSpell)
	e.unavailable(srd521.ContagionSpell, 5, "")
	cast := e.cast(srd521.ContagionSpell+":wisdom", 5, rival)
	if cast.Total != 33 || !strings.Contains(cast.Results[0].Outcome, "Disadvantage on Wisdom saving throws") || !e.actorOf(rival).Has(srd521.ConditionPoisoned) || e.concentrating() != "" {
		t.Fatalf("cast: %+v", cast)
	}
	e.wantHP(rival, "167")
	// It saves as each of its turns ends. A success doesn't end the spell yet.
	turn := e.endTurnWith(20)
	if len(turn.Saves) != 1 || !strings.Contains(turn.Saves[0].Reason, "1 successes, 0 failures") {
		t.Fatalf("first save: %+v", turn.Saves)
	}
	// A Wisdom save takes the lower die: 20 and 3.
	e.dice.queue = []int{20, 3}
	if cast := e.cast(srd521.DissonantWhispersSpell, 1, rival); !strings.Contains(cast.Results[0].Outcome, "fails") {
		t.Fatalf("no Disadvantage: %+v", cast)
	}
	e.dice.queue = nil
	e.mutateEncounter(func(enc *combat.Encounter) {
		near, space := 5, *enc.SpaceOf(rival)
		space.DistanceFeet = &near
		enc.SetFoeSpace(rival, space)
	})
	for range 2 {
		e.endTurnWith(20)
	}
	if e.actorOf(rival).Has(srd521.ConditionPoisoned) || len(e.encounter().Afflictions) != 0 {
		t.Fatalf("three successes: %+v", e.encounter().Afflictions)
	}

	e.cast(srd521.ContagionSpell+":strength", 5, rival)
	for range 3 {
		turn = e.endTurnWith(3)
	}
	if len(turn.Saves) != 1 || !strings.Contains(turn.Saves[0].Reason, "lasts its whole 7 days") {
		t.Fatalf("three failures: %+v", turn.Saves)
	}
	if turn = e.endTurnWith(20); len(turn.Saves) != 0 || !e.actorOf(rival).Has(srd521.ConditionPoisoned) {
		t.Fatalf("it still saves: %+v", turn.Saves)
	}
}

func TestIntegrationCompulsion(t *testing.T) {
	e, rival := newListSpellEnv(t, "Compulsion", srd521.CompulsionSpell)
	e.unavailable("compulsion:compel-away", 0, "holds no creature")
	at := e.encounter().DistanceTo(rival)
	cast := e.cast(srd521.CompulsionSpell, 4, rival)
	if !strings.Contains(cast.Results[0].Outcome, "Charmed") || !e.actorOf(rival).Has(srd521.ConditionCharmed) || e.concentrating() != srd521.CompulsionSpell {
		t.Fatalf("cast: %+v", cast)
	}
	away := e.cast("compulsion:compel-away", 0, e.mira)
	if len(away.Results) != 1 || away.SlotsBefore != away.SlotsAfter || e.encounter().Budget.BonusAction {
		t.Fatalf("direction: %+v", away)
	}
	e.unavailable("compulsion:compel-away", 0, "")
	turn := e.action(combat.EncounterEndTurn)
	if !e.encounter().Active().Player {
		// Leaving the caster's reach waits for its Opportunity Attack.
		turn = e.action(combat.EncounterDecline)
	}
	saves := payloadOf(t, turn).Saves
	if e.encounter().DistanceTo(rival) <= at || len(saves) != 1 || !e.actorOf(rival).Has(srd521.ConditionCharmed) {
		t.Fatalf("at %d, saves %+v: %s", e.encounter().DistanceTo(rival), saves, turn.Narrative)
	}
	// It moves back, saves, and is free to fight in the same turn.
	e.cast("compulsion:compel-toward", 0, e.mira)
	back := e.endTurnWith(20)
	if e.encounter().DistanceTo(rival) != at || e.actorOf(rival).Has(srd521.ConditionCharmed) || len(back.Saves) != 1 || len(back.NPC) != 1 {
		t.Fatalf("at %d: %+v %+v", e.encounter().DistanceTo(rival), back.Saves, back.NPC)
	}
	e.unavailable("compulsion:compel-away", 0, "holds no creature")
}

func TestIntegrationCompulsionToOneSide(t *testing.T) {
	e, rival := newListSpellEnv(t, "Compulsion aside", srd521.CompulsionSpell)
	e.rangerWeapon("shortsword", "Shortsword")
	e.cast(srd521.CompulsionSpell, 4, rival)
	e.cast("compulsion:compel-aside", 0, e.mira)
	// Its first 5 feet keep it within reach. The next 5 don't, and wait for the
	// caster's Opportunity Attack.
	turn := e.action(combat.EncounterEndTurn)
	if e.encounter().Active().Player || e.encounter().DistanceTo(rival) != 5 || !strings.Contains(turn.Narrative, "is compelled to one side of you") {
		t.Fatalf("at %d: %s", e.encounter().DistanceTo(rival), turn.Narrative)
	}
	turn = e.action(combat.EncounterDecline)
	// 30 feet across, from 5 feet away.
	if at := e.encounter().DistanceTo(rival); at != 30 || !e.encounter().Active().Player || len(payloadOf(t, turn).Saves) != 1 {
		t.Fatalf("at %d: %s", at, turn.Narrative)
	}
	// From there the way across hardly takes it farther, and nothing waits.
	e.cast("compulsion:compel-aside", 0, e.mira)
	if e.endTurnWith(3); e.encounter().DistanceTo(rival) != 40 {
		t.Fatalf("at %d", e.encounter().DistanceTo(rival))
	}
}

func TestIntegrationHeatMetal(t *testing.T) {
	e, skeleton := startSaveSpell(t, "Heat Metal", srd521.FoeSkeleton, 5, srd521.HeatMetalSpell)
	e.unavailable(srd521.HeatMetalSpell, 2, "")
	e.unavailable("heat-metal:heat-armor", 2, "No creature in range has metal of this kind")
	// Constitution 3 + 2 fails: it lets go of the Shortsword.
	cast := e.cast("heat-metal:heat-weapon", 3, skeleton)
	if cast.Total != 9 || !strings.Contains(cast.Results[0].Outcome, "Shortsword glows red-hot") || !strings.Contains(cast.Results[0].Outcome, "drops the weapon") || !e.encounter().Dropped(skeleton) {
		t.Fatalf("cast: %+v", cast)
	}
	e.wantHP(skeleton, "91")
	e.unavailable("heat-metal:repeat", 0, "")
	turn := e.action(combat.EncounterEndTurn)
	if !strings.Contains(turn.Narrative, "picks its red-hot weapon up again") || len(payloadOf(t, turn).NPC) != 1 || e.encounter().Dropped(skeleton) {
		t.Fatalf("its turn: %s", turn.Narrative)
	}
	// 20 holds on: Disadvantage until the caster's next turn starts. The dice
	// keep the cast's level.
	e.dice.queue = []int{3, 3, 3, 20}
	again := e.cast("heat-metal:repeat", 0, skeleton)
	e.dice.queue = nil
	if again.Total != 9 || again.SlotsBefore != again.SlotsAfter || e.encounter().Budget.BonusAction || !e.encounter().Budget.Action || !e.encounter().Seared(skeleton) {
		t.Fatalf("repeat: %+v", again)
	}
	// Its attack takes the lower of 15 and 2.
	if hit, _ := e.turnWith(3, 15, 2); len(hit.NPC) != 1 || hit.NPC[0].Die != 2 || hit.NPC[0].Outcome != "miss" {
		t.Fatalf("its attack: %+v", hit.NPC)
	}
	if e.encounter().Seared(skeleton) {
		t.Fatal("Disadvantage past the caster's turn")
	}
	e.endConcentration()
	if e.encounter().HeatedOn(skeleton) != nil {
		t.Fatal("the metal still glows")
	}
}

func TestIntegrationHeatMetalArmor(t *testing.T) {
	e, priest := startSaveSpell(t, "Heat armor", srd521.FoePriestAcolyte, 30, srd521.HeatMetalSpell)
	// Armor can't be dropped, so the creature makes no save.
	armor := e.cast("heat-metal:heat-armor", 2, priest)
	if armor.Total != 6 || !strings.Contains(armor.Results[0].Outcome, "Chain Shirt") || !strings.Contains(armor.Results[0].Outcome, "can't drop its armor") || !e.encounter().Seared(priest) {
		t.Fatalf("armor: %+v", armor)
	}
}

// frighten tries to frighten id during the fight and reports whether it took.
func (e *circleEnv) frighten(id uuid.UUID, by uuid.UUID) bool {
	e.t.Helper()
	applied := false
	enc := e.encounter()
	e.must(e.inTx(func(tx pgx.Tx) error {
		r, err := engine.ApplyConditionInstance(context.Background(), tx, e.campaign, id, enc, srd521.ConditionInstance{ID: "scare-1", Condition: srd521.ConditionFrightened, Source: "srd-5.2.1:content/test", Creator: by.String()}, e.dice)
		applied = err == nil && r.Applied
		return err
	}))
	return applied
}

func TestIntegrationCalmEmotions(t *testing.T) {
	e, pair := startSavePair(t, "Calm Emotions", srd521.FoePriestAcolyte, 30, srd521.CalmEmotionsSpell)
	e.unavailable(srd521.CalmEmotionsSpell, 2, "")
	e.area(srd521.CalmEmotionsSpell, areaOptions{distance: 30, size: 20, creatures: pair[:]})
	cast := e.cast(srd521.CalmEmotionsSpell, 2, e.mira)
	if len(cast.Results) != 2 || !strings.Contains(cast.Results[0].Outcome, "Indifferent") || e.concentrating() != srd521.CalmEmotionsSpell {
		t.Fatalf("cast: %+v", cast)
	}
	if turn := e.endTurnWith(3); len(turn.NPC) != 0 {
		t.Fatalf("an Indifferent creature attacked: %+v", turn.NPC)
	}
	// Hurting one frees it and its companion, who sees it.
	e.dice.face = 15
	e.cast("fire-bolt", 0, pair[0])
	e.dice.face = 3
	if turn := e.endTurnWith(3); len(turn.NPC) != 2 {
		t.Fatalf("they still stand down: %+v", turn.NPC)
	}
}

func TestIntegrationCalmEmotionsAroundTheCaster(t *testing.T) {
	e, foe := startSaveSpell(t, "Calm Emotions for yourself", srd521.FoePriestAcolyte, 30, srd521.CalmEmotionsSpell)
	cast := e.cast("calm-emotions:calm-ward", 2, e.mira)
	if len(cast.Results) != 1 || !e.encounter().Calmed(e.mira) || e.encounter().Calmed(foe) {
		t.Fatalf("cast: %+v", cast)
	}
	if e.frighten(e.mira, foe) {
		t.Fatal("Frightened in spite of the calm")
	}
	if turn := e.endTurnWith(3); len(turn.NPC) != 1 {
		t.Fatalf("the foe stood down: %+v", turn.NPC)
	}
	e.endConcentration()
	if !e.frighten(e.mira, foe) {
		t.Fatal("the immunity outlived Concentration")
	}
}

func TestIntegrationCalmEmotionsForEach(t *testing.T) {
	e, pair := startSavePair(t, "Calm Emotions for each", srd521.FoePriestAcolyte, 30, srd521.CalmEmotionsSpell)
	e.area(srd521.CalmEmotionsSpell, areaOptions{distance: 30, size: 20, creatures: []uuid.UUID{pair[0], pair[1], e.mira}, calmed: []uuid.UUID{pair[0]}})
	cast := e.cast(srd521.CalmEmotionsSpell, 2, e.mira)
	said := map[string]string{}
	for _, r := range cast.Results {
		said[r.TargetID] = r.Outcome
	}
	if !strings.Contains(said[pair[0].String()], "it is immune to the Charmed and Frightened conditions") || !strings.Contains(said[pair[1].String()], "it is Indifferent and stands down") || !strings.Contains(said[e.mira.String()], "how you show it is yours to decide") {
		t.Fatalf("cast: %+v", said)
	}
	if !e.encounter().Calmed(pair[0]) || e.encounter().Calmed(pair[1]) || e.encounter().Calmed(e.mira) {
		t.Fatalf("calmed: %+v", e.encounter().TurnEffects)
	}
	// Only the one that stands down doesn't attack.
	e.dice.face = 1
	if turn := e.action(combat.EncounterEndTurn); len(payloadOf(t, turn).NPC) != 1 || !strings.Contains(turn.Narrative, e.actorOf(pair[1]).Name+" is Indifferent and stands down") {
		t.Fatalf("attacks: %s", turn.Narrative)
	}
}

// The caster says in the form which effect each creature gets. Until then the
// spell protects the caster's side.
func TestIntegrationCalmEmotionsAsksWhomItCalms(t *testing.T) {
	s := travelTable(t, "cleric", srd521.CalmEmotionsSpell)
	s.meets("Rex")
	s.against(30, map[string]string{"Bram": srd521.FoePriestAcolyte, "Rex": srd521.FoePriestAcolyte})
	form := s.shown(castIntent(srd521.CalmEmotionsSpell, 2)).SceneForm
	if form == nil || form.Fields[0].ID != "calmed" || !form.Fields[0].Player || len(form.Fields[0].Value) != 1 || form.Fields[0].Value[0] != s.actor.String() {
		t.Fatalf("%+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"inside": {"Bram", "Rex"}, "calmed": {"Rex"}}))
	p := s.previewIntent(castIntent(srd521.CalmEmotionsSpell, 2))
	told := outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID), 1, 1)))
	has(t, told, "Bram: fails the Charisma save: it is Indifferent and stands down", "Rex: fails the Charisma save: it is immune to the Charmed and Frightened conditions")
}
