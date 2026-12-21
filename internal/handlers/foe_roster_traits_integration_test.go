//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// startRoster is rosterFoe for a foe whose initiative bonus would beat Mira's:
// the player rolls 18 and the foe 1.
func (e *circleEnv) startRoster(name, slug string, hp, distance int) uuid.UUID {
	e.t.Helper()
	id := e.creature(name, hp, distance, "none")
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, id, rosterRuling(e.t, e.mira, slug, distance))
	e.dice.queue = []int{18, 1}
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, id))
	if !e.encounter().Active().Player {
		e.t.Fatal("the foe went first")
	}
	return id
}

// turnWith ends the player's turn with the next dice showing faces, then
// every die showing face.
func (e *circleEnv) turnWith(face int, faces ...int) (*circlePayload, string) {
	e.t.Helper()
	e.dice.queue, e.dice.face = faces, face
	defer func() { e.dice.queue, e.dice.face = nil, 3 }()
	result := e.action(combat.EncounterEndTurn)
	p := payloadOf(e.t, result)
	return &p, result.Narrative
}

func (e *circleEnv) mira2() combat.EncounterActor { return e.actorOf(e.mira) }

// The Ghoul's Claw (+4, 1d4 + 2 Slashing) forces a Constitution saving
// throw, DC 10: Mira's is +2.
func TestIntegrationGhoulClawParalyzes(t *testing.T) {
	e := newCircleEnv(t, "Ghoul claw")
	ghoul := e.startRoster("Ghoul", srd521.FoeGhoul, 22, 5)
	hp := e.playerHP()
	// d20 15 + 4 = 19 hits Armor Class 11; the d4 shows 3, for 5. The save
	// shows 4 + 2 = 6 and fails.
	turn, narrative := e.turnWith(3, 15, 3, 4)
	if len(turn.NPC) != 1 || turn.NPC[0].Weapon != "Claw" || turn.NPC[0].Outcome != "hit" || turn.NPC[0].Damage != 5 || e.playerHP() != hp-5 {
		t.Fatalf("claw: %+v hp %d", turn.NPC, e.playerHP())
	}
	rider := turn.NPC[0].SaveRider
	if rider == nil || rider.Outcome != "failure" || rider.DC != 10 || rider.Roll == nil || rider.Roll.Total != 6 || !strings.Contains(narrative, "has the paralyzed condition until the end of its next turn") {
		t.Fatalf("rider: %+v; %s", rider, narrative)
	}
	if enc := e.encounter(); !e.mira2().Conditions.Has(srd521.ConditionParalyzed) || len(enc.Afflictions) != 0 || len(enc.Timed) != 1 || enc.Timed[0].EndsOn != e.mira || !enc.Active().Player {
		t.Fatalf("paralyzed: %+v", enc.Afflictions)
	}
	// Paralyzed until the end of its next turn: the span runs out as the
	// Ghoul's next turn starts, which claws again; a success (15 + 2) leaves no
	// condition.
	turn, narrative = e.turnWith(3, 15, 3, 15)
	if len(turn.NPC) != 1 || turn.NPC[0].Weapon != "Claw" || turn.NPC[0].SaveRider == nil || turn.NPC[0].SaveRider.Outcome != "success" || e.mira2().Conditions.Has(srd521.ConditionParalyzed) {
		t.Fatalf("second claw: %+v; %s", turn.NPC, narrative)
	}
	if enc := e.encounter(); len(enc.Timed) != 0 || e.npcHP(ghoul) != 22 {
		t.Fatalf("after: %+v", enc.Timed)
	}
	// A miss forces no save.
	if turn, _ = e.turnWith(3, 2); len(turn.NPC) != 1 || turn.NPC[0].Outcome != "miss" || turn.NPC[0].SaveRider != nil {
		t.Fatalf("miss: %+v", turn.NPC)
	}
}

// The Ghoul's Bite (+4, 1d6 + 2 Piercing plus 1d6 Necrotic) is one damage
// instance of two types, and an Animated Armor's Multiattack is two Slams.
func TestIntegrationFoeHitsDealTwoDamageTypesAndMultiattack(t *testing.T) {
	e := newCircleEnv(t, "Two damage types")
	imp := e.startRoster("Imp", srd521.FoeImp, 21, 5)
	hp := e.playerHP()
	// Sting +5: d20 15 hits; the d6 shows 3 (+3 = 6) and the 2d6 shows 4 and 5
	// (9). Mira has no Resistance: she takes 15 in all.
	turn, narrative := e.turnWith(3, 15, 3, 4, 5)
	if len(turn.NPC) != 1 || turn.NPC[0].Weapon != "Sting" || turn.NPC[0].Damage != 15 || len(turn.NPC[0].FoeExtra) != 1 || turn.NPC[0].FoeExtra[0].DamageType != "poison" || turn.NPC[0].FoeExtra[0].Damage != 9 || e.playerHP() != hp-15 {
		t.Fatalf("Sting: %+v hp %d; %s", turn.NPC, e.playerHP(), narrative)
	}
	if !strings.Contains(narrative, "15 damage total (6 piercing + 9 poison rolled)") {
		t.Fatal(narrative)
	}
	_ = imp

	// Animated Armor: two Slams (+4, 1d6 + 2) at Armor Class 11.
	e = newCircleEnv(t, "Animated armor")
	armor := e.startRoster("Armor", srd521.FoeAnimatedArmor, 33, 5)
	hp = e.playerHP()
	turn, _ = e.turnWith(3, 15, 3, 15, 4)
	if len(turn.NPC) != 2 || turn.NPC[0].Damage != 5 || turn.NPC[1].Damage != 6 || e.playerHP() != hp-11 {
		t.Fatalf("Multiattack: %+v hp %d", turn.NPC, e.playerHP())
	}
	_ = armor
}

// The Zombie's Undead Fortitude (#1445, #1446) against a player's damage.
func TestIntegrationZombieUndeadFortitude(t *testing.T) {
	e := newCircleEnv(t, "Undead Fortitude")
	zombie := e.startRoster("Zombie", srd521.FoeZombie, 8, 30)
	// Fire Bolt: d20 15 + 7 hits Armor Class 8; 3d10 shows 3, 3 and 3: 9
	// damage against 8 Hit Points. Undead Fortitude: DC 5 + 9 = 14; the save
	// shows 12 + 3 = 15: it drops to 1 Hit Point instead.
	e.dice.queue = []int{15, 3, 3, 3, 12}
	e.cast("fire-bolt", 0, zombie)
	e.dice.queue = nil
	if hp := e.npcHP(zombie); hp != 1 {
		t.Fatalf("Zombie HP %d", hp)
	}
	// Radiant damage ignores the trait: Sacred Flame's failed save (3 + -2 against
	// DC 15) deals 3d8 and the Zombie falls.
	e.turnWith(3)
	cast := e.confirm(e.request(e.spell("sacred-flame", 0), zombie))
	if hp := e.npcHP(zombie); hp != 0 || !strings.Contains(cast.Narrative, "Undead Fortitude does not apply: Radiant damage") {
		t.Fatalf("Radiant: hp %d; %s", hp, cast.Narrative)
	}
}

// A failed Undead Fortitude save leaves the Zombie down.
func TestIntegrationZombieUndeadFortitudeFails(t *testing.T) {
	e := newCircleEnv(t, "Undead Fortitude fails")
	zombie := e.startRoster("Zombie", srd521.FoeZombie, 8, 30)
	// The save shows 6 + 3 = 9 against 14.
	e.dice.queue = []int{15, 3, 3, 3, 6}
	result := e.confirm(e.request(e.spell("fire-bolt", 0), zombie))
	e.dice.queue = nil
	if hp := e.npcHP(zombie); hp != 0 || !strings.Contains(result.Narrative, "Undead Fortitude: Constitution saving throw (d20 6 +3 = 9 against DC 14) fails") {
		t.Fatalf("Zombie HP %d; %s", hp, result.Narrative)
	}
}

// The Imp's Magic Resistance (#1411): Blight's Constitution save (DC 15) rolls
// twice. Without the trait the first die is the only one.
func TestIntegrationImpMagicResistance(t *testing.T) {
	e := newCircleEnv(t, "Magic Resistance")
	e.startRoster("Imp", srd521.FoeImp, 21, 30)
	imp := e.known[len(e.known)-1]
	// The damage dice (8d8 of 3) come first. The save's 3 and 15 + 1 = 16
	// succeeds.
	e.dice.queue = []int{3, 3, 3, 3, 3, 3, 3, 3, 3, 15}
	cast := e.cast("blight", 4, imp)
	e.dice.queue = nil
	if !strings.Contains(cast.Results[0].Outcome, "succeeds") {
		t.Fatalf("Imp: %+v", cast)
	}

	// A Lemure has no Magic Resistance: the first die (3 + 0) fails.
	e = newCircleEnv(t, "No Magic Resistance")
	e.startRoster("Lemure", srd521.FoeLemure, 21, 30)
	lemure := e.known[len(e.known)-1]
	e.dice.queue = []int{3, 3, 3, 3, 3, 3, 3, 3, 3, 15}
	cast = e.cast("blight", 4, lemure)
	e.dice.queue = nil
	if !strings.Contains(cast.Results[0].Outcome, "fails") {
		t.Fatalf("Lemure: %+v", cast)
	}
}

// #1398: Shatter's Constitution save has Disadvantage for an Animated Armor,
// a Construct, and not for a Lemure.
func TestIntegrationShatterOnAConstructFoe(t *testing.T) {
	e := newCircleEnv(t, "Shatter construct")
	e.entitle("shatter")
	armor := e.startRoster("Armor", srd521.FoeAnimatedArmor, 33, 30)
	e.area("shatter", areaOptions{distance: 60, size: 10, creatures: []uuid.UUID{armor}})
	// The damage dice (3d8 of 3) come first. The save's 15 and 3: Disadvantage
	// keeps 3; 3 + 1 fails DC 15.
	e.dice.queue = []int{3, 3, 3, 15, 3}
	cast := e.cast("shatter", 2, e.mira)
	e.dice.queue = nil
	if !strings.Contains(cast.Results[0].Outcome, "a Construct, with Disadvantage") || !strings.Contains(cast.Results[0].Outcome, "fails") {
		t.Fatalf("Armor: %+v", cast.Results)
	}

	e = newCircleEnv(t, "Shatter fiend")
	e.entitle("shatter")
	lemure := e.startRoster("Lemure", srd521.FoeLemure, 20, 30)
	e.area("shatter", areaOptions{distance: 60, size: 10, creatures: []uuid.UUID{lemure}})
	e.dice.queue = []int{3, 3, 3, 15}
	cast = e.cast("shatter", 2, e.mira)
	e.dice.queue = nil
	if strings.Contains(cast.Results[0].Outcome, "Construct") || !strings.Contains(cast.Results[0].Outcome, "succeeds") {
		t.Fatalf("Lemure: %+v", cast.Results)
	}
}

// The Cultist Fanatic casts Hold Person on Mira as its Action (DC 12 against
// Mira's Wisdom save of +7).
func TestIntegrationFoeCastsHoldPerson(t *testing.T) {
	e := newCircleEnv(t, "Foe Hold Person")
	cultist := e.startRoster("Cultist", srd521.FoeCultistFanatic, 44, 30)
	// d20 3 + 7 = 10 fails: Paralyzed, and no attack follows the cast.
	turn, narrative := e.turnWith(3)
	enc := e.encounter()
	if len(turn.NPC) != 0 || !e.mira2().Conditions.Has(srd521.ConditionParalyzed) || !strings.Contains(narrative, "Cultist casts Hold Person on Mira (Action).") || !strings.Contains(narrative, "has the Paralyzed condition") || !enc.Active().Player || !e.actorOf(cultist).UseSpent(srd521.FoeHoldPerson) {
		t.Fatalf("held: %+v; %s", turn.NPC, narrative)
	}
	if len(enc.AfflictionsOn(e.mira)) != 1 || enc.AfflictionsOn(e.mira)[0].DC != 12 || !enc.AfflictionsOn(e.mira)[0].FoeCast {
		t.Fatalf("afflictions: %+v", enc.Afflictions)
	}
	// At the end of Mira's turn she saves again; 15 + 7 succeeds and the spell
	// ends. The Cultist, with Hold Person spent, closes and strikes.
	turn, _ = e.turnWith(15)
	if e.mira2().Conditions.Has(srd521.ConditionParalyzed) || len(e.encounter().Afflictions) != 0 || len(turn.Saves) != 1 || turn.Saves[0].Trigger != "repeat" || !turn.Saves[0].Success {
		t.Fatalf("repeat: %+v", turn.Saves)
	}
	if len(turn.NPC) != 1 || turn.NPC[0].Weapon != "Pact Blade" || len(turn.NPC[0].FoeExtra) != 1 || turn.NPC[0].FoeExtra[0].DamageType != "necrotic" {
		t.Fatalf("Pact Blade: %+v", turn.NPC)
	}
}

// A held Mira that fails the repeated save stays Paralyzed, and the Cultist's
// Pact Blade is an automatic Critical Hit within 5 feet.
func TestIntegrationFoeHoldPersonLastsUntilItIsSaved(t *testing.T) {
	e := newCircleEnv(t, "Foe Hold Person lasts")
	e.startRoster("Cultist", srd521.FoeCultistFanatic, 44, 30)
	e.turnWith(3)
	// The repeated save fails (3 + 7 = 10); the Cultist closes 25 feet and
	// hits the Paralyzed Mira: an automatic Critical Hit doubles both parts.
	turn, _ := e.turnWith(3, 3, 15)
	if !e.mira2().Conditions.Has(srd521.ConditionParalyzed) || len(turn.NPC) != 1 || turn.NPC[0].Outcome != "critical-hit" || turn.NPC[0].AutoCritical == "" || len(turn.NPC[0].FoeExtra[0].Dice) != 4 {
		t.Fatalf("critical: %+v", turn.NPC)
	}
}

// The player answers a foe's Hold Person with Counterspell: a failed
// Constitution save (3 + 1 against DC 15) wastes the Action.
func TestIntegrationCounterspellAgainstFoeHoldPerson(t *testing.T) {
	e := newCircleEnv(t, "Counterspell Hold Person")
	e.entitle(srd521.CounterspellSpell)
	cultist := e.startRoster("Cultist", srd521.FoeCultistFanatic, 44, 30)
	turn, narrative := e.turnWith(3)
	enc := e.encounter()
	if len(turn.NPC) != 0 || !enc.FoeSpellPending() || enc.Reaction.Pending.FoeSpell.Spell != srd521.HoldPersonSpell || e.mira2().Conditions.Has(srd521.ConditionParalyzed) || !strings.Contains(narrative, "is casting Hold Person on you") {
		t.Fatalf("window: %+v; %s", enc.Reaction, narrative)
	}
	if p := e.prepare(e.counterspell(3)); !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Hold Person on you") {
		t.Fatalf("preview: %+v", p)
	}
	e.dice.face = 3
	result := e.confirm(e.request(e.counterspell(3)))
	npc := payloadOf(t, result).NPC
	if e.mira2().Conditions.Has(srd521.ConditionParalyzed) || len(npc) != 0 || !strings.Contains(result.Narrative, "The spell dissipates with no effect; its Action is wasted.") || !e.encounter().Active().Player || !e.actorOf(cultist).UseSpent(srd521.FoeHoldPerson) {
		t.Fatalf("countered: %+v; %s", npc, result.Narrative)
	}

	// Declined: the spell takes effect and Mira's save (3 + 7) fails.
	e = newCircleEnv(t, "Decline Hold Person")
	e.entitle(srd521.CounterspellSpell)
	e.startRoster("Cultist", srd521.FoeCultistFanatic, 44, 30)
	e.turnWith(3)
	declined := e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDecline}))
	if !e.mira2().Conditions.Has(srd521.ConditionParalyzed) || !strings.Contains(declined.Narrative, "Counterspell declined") || e.slotsLeft() != "[4, 3, 3, 3, 2, 1, 0, 0, 0]" {
		t.Fatalf("declined: %s", declined.Narrative)
	}
}

// #882: Holy Ward gives the level 20 Oath of Devotion Paladin Advantage on a
// save a Fiend or an Undead forces while the nimbus shines.
func TestIntegrationHolyWardAgainstAGhoulsClaw(t *testing.T) {
	f := newResourceTable(t, "paladin", 20, 16)
	f.spend(map[string]any{"subclass": srd521.OathOfDevotion})
	f.rosterFoe(srd521.FoeGhoul)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.act(combat.EncounterHolyNimbus, "", uuid.Nil)
	// With the nimbus the Claw's save is two dice, the higher kept: 2 and 15
	// (+5) succeeds against DC 10.
	claw := npcReceipts(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 19, 3, 2, 15))
	if len(claw) != 1 || claw[0].SaveRider == nil || claw[0].SaveRider.Roll == nil || len(claw[0].SaveRider.Roll.Dice) != 2 || claw[0].SaveRider.Roll.Die != 15 || claw[0].SaveRider.Outcome != "success" || !slices.Contains(claw[0].SaveRider.AdvantageFrom, srd521.HolyWardAdvantage) {
		t.Fatalf("nimbus: %+v", claw)
	}
	// Once the nimbus ends the save is a single die.
	f.act(combat.EncounterHolyNimbus, "dismiss", uuid.Nil)
	claw = npcReceipts(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 19, 3, 2))
	if len(claw) != 1 || claw[0].SaveRider == nil || claw[0].SaveRider.Roll == nil || len(claw[0].SaveRider.Roll.Dice) != 1 || len(claw[0].SaveRider.AdvantageFrom) != 0 || claw[0].SaveRider.Outcome != "failure" {
		t.Fatalf("no nimbus: %+v", claw)
	}
}

// Holy Ward is not Advantage on a save a Humanoid forces: the Cultist's Hold
// Person.
func TestIntegrationHolyWardIgnoresAHumanoidsSave(t *testing.T) {
	f := newResourceTable(t, "paladin", 20, 16)
	f.spend(map[string]any{"subclass": srd521.OathOfDevotion})
	f.rosterFoe(srd521.FoeCultistFanatic)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.act(combat.EncounterHolyNimbus, "", uuid.Nil)
	// The Wisdom save (DC 12) is one die: 3 + 1 fails.
	turn := f.act(combat.EncounterEndTurn, "", uuid.Nil, 3)
	spells := payloadSpells(t, turn)
	if len(spells) != 1 || spells[0].TargetSave == nil || len(spells[0].TargetSave.Dice) != 1 || len(spells[0].AdvantageFrom) != 0 {
		t.Fatalf("Hold Person: %+v", spells)
	}
}

// payloadSpells are the foe spells a confirmation resolved.
func payloadSpells(t *testing.T, r *engine.TurnResult) []srd521.FoeSpellReceipt {
	t.Helper()
	var p struct {
		Spells []srd521.FoeSpellReceipt `json:"foe_spells"`
	}
	if err := json.Unmarshal(r.AppliedToolCalls[0].Result, &p); err != nil {
		t.Fatal(err)
	}
	return p.Spells
}
