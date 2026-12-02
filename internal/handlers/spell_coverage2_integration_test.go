//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The second spell-coverage wave runs through the spell cohort path, so these
// tests entitle the isolated Cleric fixture to it. Mira is level 11 (spell save
// DC 15, spell attack +7; slots 4, 3, 3, 3, 2 and 1). A die shows min(face,
// sides): face 3 fails a save and misses Armor Class 14, face 15 hits.

// exposeWith puts an Advantage rider on a creature, as a trusted source would.
func (e *circleEnv) exposeWith(target uuid.UUID, effect combat.TurnEffect) {
	e.t.Helper()
	e.mutateEncounter(func(enc *combat.Encounter) {
		effect.TargetID = target
		enc.AddAdvantageRider(effect, enc.Round+10, enc.Turn)
	})
}

func TestIntegrationGuidingBolt(t *testing.T) {
	e := newCircleEnv(t, "Guiding Bolt")
	e.entitle(srd521.GuidingBoltSpell)
	e.unavailable("guiding-bolt", 0, "level 1")
	rival := startWaveEncounter(t, e, false)

	// A miss: no damage and no rider.
	miss := e.cast("guiding-bolt", 1, rival)
	if miss.Total != 0 || len(e.encounter().TurnEffectsOn(rival)) != 0 || !strings.Contains(miss.Results[0].Outcome, "no rider") {
		t.Fatalf("miss: %+v effects=%+v", miss.Results, e.encounter().TurnEffectsOn(rival))
	}
	// A hit: 4d6 Radiant (6 each at face 15, two more d6 for a level 3 slot),
	// and the next attack roll against it before the end of the caster's next
	// turn has Advantage.
	e.endTurnWith(3)
	e.refill()
	e.dice.face = 15
	hit := e.cast("guiding-bolt", 3, rival)
	e.dice.face = 3
	if hit.Total != 36 || len(hit.Dice) != 6 || e.hp(rival) != "164" || !strings.Contains(hit.Results[0].Outcome, "has Advantage") {
		t.Fatalf("hit: %+v hp=%s", hit, e.hp(rival))
	}
	rider := e.encounter().AdvantageAgainst(rival, e.mira)
	if !slices.Equal(rider.Labels, []string{srd521.GuidingBoltAdvantage}) || !slices.Contains(rider.Sources, srd521.SourceID(srd521.GuidingBoltSpell)) {
		t.Fatalf("rider: %+v", rider)
	}
	// It sheds no light that unmasks Invisible, and it is not a concentration.
	if e.encounter().Shining(rival) || e.concentrating() != "" {
		t.Fatal("Guiding Bolt unmasked its target or took Concentration")
	}
	// The next attack roll against it, whoever makes it, spends the rider.
	e.endTurnWith(3)
	e.dice.face = 15
	e.cast("ray-of-frost", 0, rival)
	e.dice.face = 3
	if left := e.encounter().AdvantageAgainst(rival, e.mira); len(left.Labels) != 0 {
		t.Fatalf("the roll did not spend it: %+v", left)
	}
}

func TestIntegrationGuidingBoltRiderEnds(t *testing.T) {
	e := newCircleEnv(t, "Guiding Bolt ends")
	e.entitle(srd521.GuidingBoltSpell)
	rival := startWaveEncounter(t, e, false)
	e.dice.face = 15
	e.cast("guiding-bolt", 1, rival)
	e.dice.face = 3
	// The rider lasts through the foe's turn and the caster's next turn, and
	// ends as the turn after that starts.
	e.endTurnWith(3)
	if len(e.encounter().AdvantageAgainst(rival, e.mira).Labels) != 1 {
		t.Fatal("the rider ended before the caster's next turn")
	}
	e.endTurnWith(3)
	if len(e.encounter().AdvantageAgainst(rival, e.mira).Labels) != 0 {
		t.Fatal("the rider outlived the caster's next turn")
	}
}

func TestIntegrationFaerieFire(t *testing.T) {
	e := newCircleEnv(t, "Faerie Fire")
	e.entitle(srd521.FaerieFireSpell)
	rival := startWaveEncounter(t, e, false)
	other := e.creature("Bystander", 200, 5, "none")
	crate := e.object("Crate", 30, false, false)
	e.area("faerie-fire", areaOptions{distance: 30, size: 20, creatures: []uuid.UUID{rival, other}, objects: []uuid.UUID{crate}})
	// An Invisible foe is attacked with Disadvantage until it is outlined.
	e.mutateEncounter(func(enc *combat.Encounter) {
		for i := range enc.Actors {
			if enc.Actors[i].ID == rival {
				enc.Actors[i].Instances = append(enc.Actors[i].Instances, srd521.ConditionInstance{ID: "invisibility-1", Condition: srd521.ConditionInvisible})
			}
		}
	})
	if hidden, _, err := e.encounter().PlayerAttack(); err != nil || len(hidden.Disadvantage) == 0 {
		t.Fatalf("an Invisible foe: %+v %v", hidden, err)
	}
	// The foe fails its Dexterity save (d20 3 + 1 against DC 15): outlined. The
	// bystander is not in the encounter, so only the receipt says so.
	cast := e.cast("faerie-fire", 1, e.mira)
	if e.concentrating() != "faerie-fire" || len(cast.Results) != 3 || !strings.Contains(cast.Results[0].Outcome, "attack rolls against it have Advantage") || !strings.Contains(cast.Results[2].Outcome, "outlined") {
		t.Fatalf("cast: %+v", cast.Results)
	}
	shown, sources, err := e.encounter().PlayerAttack()
	if err != nil || !slices.Contains(shown.Advantage, srd521.FaerieFireAdvantage) || len(shown.Disadvantage) != 0 || !slices.Contains(sources, srd521.SourceID(srd521.FaerieFireSpell)) || !e.actorOf(rival).Has(srd521.ConditionInvisible) {
		t.Fatalf("outlined: %+v %v %v", shown, sources, err)
	}
	// The rider stays through attack rolls, and ends with the Concentration.
	e.endTurnWith(3)
	e.dice.face = 15
	e.cast("ray-of-frost", 0, rival)
	e.dice.face = 3
	if len(e.encounter().AdvantageAgainst(rival, e.mira).Labels) != 1 {
		t.Fatal("an attack roll spent Faerie Fire")
	}
	e.action(srd521.EndConcentration)
	if after, _, _ := e.encounter().PlayerAttack(); slices.Contains(after.Advantage, srd521.FaerieFireAdvantage) || len(after.Disadvantage) == 0 {
		t.Fatalf("after the Concentration: %+v", after)
	}
	// A creature that succeeds is not outlined.
	e.endTurnWith(3)
	e.refill()
	e.dice.face = 20
	if saved := e.cast("faerie-fire", 1, e.mira); !strings.Contains(saved.Results[0].Outcome, "no effect") || len(e.encounter().AdvantageAgainst(rival, e.mira).Labels) != 0 {
		t.Fatalf("saved: %+v", saved.Results)
	}
	e.dice.face = 3
}

func TestIntegrationAdvantageRiderOnTheFoesAttackAndTheAllies(t *testing.T) {
	e := newCircleEnv(t, "Rider against the player")
	e.entitle(srd521.GuidingBoltSpell)
	rival := startWaveEncounter(t, e, false)
	// A rider on the player gives a foe's attack roll Advantage, once, and a
	// rider that sees only works for an attacker that can see the player.
	e.exposeWith(e.mira, combat.TurnEffect{ID: "trusted-1", Spell: srd521.GuidingBoltSpell, CasterID: rival, Choice: srd521.GuidingBoltAdvantage, Amount: 1})
	turn := e.endTurnWith(15)
	if a := turn.NPC[0]; len(a.D20s) != 2 || !slices.Contains(a.Advantage, srd521.GuidingBoltAdvantage) {
		t.Fatalf("its attack: %+v", a)
	}
	if turn := e.endTurnWith(15); len(turn.NPC[0].D20s) != 0 || len(turn.NPC[0].Advantage) != 0 {
		t.Fatalf("a later attack: %+v", turn.NPC[0])
	}
}

// #1395 and #1428: See Invisibility and True Seeing are sight the shared rule
// reads in an encounter. Mira stands 5 feet from the Rival, which is Invisible.
func TestIntegrationSeeInvisibilityAndTrueSeeingAreSight(t *testing.T) {
	e := newCircleEnv(t, "Real sight")
	e.entitle("see-invisibility", "true-seeing")
	e.setClock(1000)
	e.mushroomPowder(25)
	rival := startWaveEncounter(t, e, false)
	invisible := func(on bool) {
		e.mutateEncounter(func(enc *combat.Encounter) {
			for i := range enc.Actors {
				if enc.Actors[i].ID == rival {
					enc.Actors[i].Instances = nil
					if on {
						enc.Actors[i].Instances = []srd521.ConditionInstance{{ID: "invisibility-1", Condition: srd521.ConditionInvisible}}
					}
				}
			}
		})
	}
	disadvantage := func() []string {
		e.t.Helper()
		e.endTurnWith(3)
		facts, _, err := e.encounter().PlayerAttack()
		if err != nil {
			e.t.Fatal(err)
		}
		return facts.Disadvantage
	}
	invisible(true)
	if got := disadvantage(); len(got) == 0 {
		t.Fatalf("without a sense, an Invisible foe: %v", got)
	}
	// The spells are cast outside the encounter, whose clock the fixture keeps.
	e.mutateEncounter(func(enc *combat.Encounter) { enc.Status = "completed" })
	e.cast("see-invisibility", 2, e.mira)
	e.mutateEncounter(func(enc *combat.Encounter) { enc.Status = "active" })
	got := disadvantage()
	if len(got) != 0 || !e.actorOf(rival).Has(srd521.ConditionInvisible) {
		t.Fatalf("with See Invisibility: %v, Invisible left: %v", got, e.actorOf(rival).Has(srd521.ConditionInvisible))
	}
}

func TestIntegrationTrueSeeingRangeAndDarkness(t *testing.T) {
	e := newCircleEnv(t, "Truesight")
	e.entitle("true-seeing")
	e.setClock(1000)
	e.mushroomPowder(25)
	rival := startWaveEncounter(t, e, false)
	e.mutateEncounter(func(enc *combat.Encounter) { enc.Status = "completed" })
	e.cast("true-seeing", 6, e.mira)
	e.mutateEncounter(func(enc *combat.Encounter) {
		enc.Status = "active"
		for i := range enc.Actors {
			if enc.Actors[i].ID == rival {
				enc.Actors[i].Instances = []srd521.ConditionInstance{{ID: "invisibility-1", Condition: srd521.ConditionInvisible}}
			}
		}
	})
	e.endTurnWith(3)
	disadvantage := func(feet int) []string {
		e.t.Helper()
		enc := e.encounter()
		*enc.Space.DistanceFeet = feet
		enc.Light = &combat.SceneLight{Levels: map[uuid.UUID]string{}, Truesight: map[uuid.UUID]int{e.mira: 120}}
		facts, _, err := enc.PlayerAttack()
		if err != nil {
			e.t.Fatal(err)
		}
		return facts.Disadvantage
	}
	// Truesight 120 feet: the Invisible foe is seen at 120 and not at 125.
	if got := disadvantage(120); len(got) != 0 {
		t.Fatalf("at 120 feet: %v", got)
	}
	if got := disadvantage(125); len(got) == 0 {
		t.Fatalf("at 125 feet: %v", got)
	}
	// The sense is on the sheet, and Darkness doesn't hide a creature in range.
	if !slices.ContainsFunc(e.sheetOf(e.mira).Senses, func(s srd521.SheetSense) bool { return s.ID == "truesight" && s.Feet == 120 }) {
		t.Fatalf("senses: %+v", e.sheetOf(e.mira).Senses)
	}
}

func TestIntegrationHarm(t *testing.T) {
	e := newCircleEnv(t, "Harm")
	e.entitle(srd521.HarmSpell)
	e.unavailable("harm", 5, "level 6")
	rival := startWaveEncounter(t, e, false)
	reductions := func() string {
		return e.scalar(`SELECT COALESCE(properties->>'srd521_hp_max_reductions','') FROM npcs WHERE id=$1`, rival)
	}
	// A success takes half of 14d6 (6 each at face 20: 84, so 42) and keeps the
	// maximum.
	e.dice.face = 20
	saved := e.cast("harm", 6, rival)
	e.dice.face = 3
	if saved.Total != 84 || e.hp(rival) != "158" || reductions() != "" || e.actorOf(rival).MaxHP != 200 || !strings.Contains(saved.Results[0].Outcome, "succeeds") || strings.Contains(saved.Results[0].Outcome, "maximum") {
		t.Fatalf("success: %+v hp=%s %q", saved, e.hp(rival), reductions())
	}
	// A failure takes all 42 (14d6 of 3s) and the maximum falls by 42, with the
	// current Hit Points capped at it.
	e.endTurnWith(3)
	e.refill()
	failed := e.cast("harm", 6, rival)
	outcome := failed.Results[0].Outcome
	if failed.Total != 42 || e.hp(rival) != "116" || e.actorOf(rival).MaxHP != 158 || !strings.Contains(outcome, "maximum is reduced by 42") || !strings.Contains(reductions(), srd521.HarmSource) {
		t.Fatalf("failure: %+v hp=%s %q max=%d", failed, e.hp(rival), reductions(), e.actorOf(rival).MaxHP)
	}
	// A creature the damage kills keeps no reduction to take.
	e.endTurnWith(3)
	e.refill()
	e.exec(`UPDATE npcs SET hp=30 WHERE id=$1`, rival)
	e.mutateEncounter(func(enc *combat.Encounter) { enc.SetHP(rival, 30) })
	e.cast("harm", 6, rival)
	if e.scalar(`SELECT alive::text FROM npcs WHERE id=$1`, rival) != "false" || strings.Count(reductions(), srd521.HarmSource) != 1 {
		t.Fatalf("a killed creature: %q", reductions())
	}
}
