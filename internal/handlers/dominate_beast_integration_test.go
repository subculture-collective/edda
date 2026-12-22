//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// dominateBeast is a Ranger facing a rival ruled to be a Beast, ruled not one
// (false), or with no statement (nil).
func dominateBeast(t *testing.T, name string, beast *bool) (*circleEnv, uuid.UUID) {
	t.Helper()
	e := newRangerEnv(t, name, srd521.DominateBeastSpell, "starry-wisp")
	rival := startWaveEncounter(t, e, false)
	if beast != nil {
		e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,beast}',$2::jsonb) WHERE id=$1`, rival, e.encode(*beast))
	}
	return e, rival
}

// #1047: Dominate Beast. Only a creature ruled a Beast is charmed, it saves
// with Advantage in a fight, and it repeats the save each time it takes damage.
func TestIntegrationDominateBeastCharm(t *testing.T) {
	yes, no := true, false
	t.Run("an unstated creature is not offered", func(t *testing.T) {
		e, rival := dominateBeast(t, "Dominate unstated", nil)
		p := e.prepare(e.spell(srd521.DominateBeastSpell, 4))
		if p.Available || len(p.Targets) != 0 {
			t.Fatalf("rival %s", rival)
		}
		if len(e.encounter().Afflictions) != 0 {
			t.Fatalf("offered %+v", p)
		}
	})
	t.Run("a creature ruled not a Beast spends the slot and seems to save", func(t *testing.T) {
		e, rival := dominateBeast(t, "Dominate non-Beast", &no)
		r := e.cast(srd521.DominateBeastSpell, 4, rival)
		if !strings.Contains(r.Results[0].Outcome, "no effect") || len(e.encounter().Afflictions) != 0 || e.actorOf(rival).HasFromSource(srd521.ConditionCharmed, srd521.DominateBeastSource) {
			t.Fatalf("%+v", r)
		}
	})
	t.Run("Advantage saves it", func(t *testing.T) {
		e, rival := dominateBeast(t, "Dominate resisted", &yes)
		e.dice.queue = []int{2, 19}
		r := e.cast(srd521.DominateBeastSpell, 4, rival)
		if !strings.Contains(r.Results[0].Outcome, "no effect") || len(e.encounter().Afflictions) != 0 {
			t.Fatalf("%+v", r)
		}
	})
	t.Run("charm, then damage saves", func(t *testing.T) {
		e, rival := dominateBeast(t, "Dominate charm", &yes)
		req := e.request(e.spell(srd521.DominateBeastSpell, 4), rival)
		first := e.confirm(req)
		if !sameTurnResult(first, e.confirm(req)) {
			t.Fatal("the retry returned another receipt")
		}
		enc := e.encounter()
		if len(enc.Afflictions) != 1 || enc.Afflictions[0].DamageSave != "wisdom" || !e.actorOf(rival).HasFromSource(srd521.ConditionCharmed, srd521.DominateBeastSource) || e.concentrating() != srd521.DominateBeastSpell {
			t.Fatalf("%+v", enc.Afflictions)
		}
		// No save at the end of its turn: only damage repeats it.
		if p := e.endTurnWith(19); len(p.Saves) != 0 || len(e.encounter().Afflictions) != 1 {
			t.Fatalf("turn end %+v", p.Saves)
		}
		damage := func(save int) []srd521.AreaSaveReceipt {
			e.dice.queue = []int{18, 18, 4, 4, 4, save, save} // two d20s (in melee), 3d8, two d20s
			p := payloadOf(t, e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: e.spell("starry-wisp", 0).Kind, EntryID: e.spell("starry-wisp", 0).EntryID}, rival)))
			return p.Saves
		}
		saves := damage(2)
		if len(saves) != 1 || saves[0].Trigger != "damage" || saves[0].Success || len(e.encounter().Afflictions) != 1 || e.encounter().Afflictions[0].Damaged {
			t.Fatalf("failed save %+v", saves)
		}
		e.endTurnWith(3)
		saves = damage(19)
		if len(saves) != 1 || !saves[0].Success || len(e.encounter().Afflictions) != 0 || e.actorOf(rival).HasFromSource(srd521.ConditionCharmed, srd521.DominateBeastSource) {
			t.Fatalf("passed save %+v", saves)
		}
	})
}

// #1048: the caster's commands. A movement command is followed on the Beast's
// own turn, then it protects itself; a blow takes both Reactions.
func TestIntegrationDominateBeastControl(t *testing.T) {
	yes := true
	entry := func(choice string) string { return srd521.DominateBeastSpell + ":" + choice }
	charm := func(t *testing.T, name string) (*circleEnv, uuid.UUID) {
		t.Helper()
		e, rival := dominateBeast(t, name, &yes)
		e.cast(srd521.DominateBeastSpell, 4, rival)
		e.endTurnWith(3)
		return e, rival
	}

	t.Run("no command without the charm", func(t *testing.T) {
		e, rival := dominateBeast(t, "Dominate no thrall", &yes)
		e.unavailable(entry(srd521.DominateHalt), 0, "no creature to command")
		e.dice.face = 19
		e.cast(srd521.DominateBeastSpell, 4, rival)
		e.unavailable(entry(srd521.DominateHalt), 0, "no creature to command")
	})

	t.Run("halt, then it protects itself", func(t *testing.T) {
		e, rival := charm(t, "Dominate halt")
		p := e.prepare(e.spell(entry(srd521.DominateHalt), 0))
		if !p.Available || len(p.Costs) != 0 || len(p.Targets) != 1 {
			t.Fatalf("command: %+v", p)
		}
		req := e.request(e.spell(entry(srd521.DominateHalt), 0), rival)
		first := e.confirm(req)
		if !sameTurnResult(first, e.confirm(req)) {
			t.Fatal("replay changed the command")
		}
		if enc := e.encounter(); !enc.Budget.Action || !enc.Budget.BonusAction || enc.Afflictions[0].Order != srd521.DominateHalt {
			t.Fatalf("%+v %+v", enc.Budget, enc.Afflictions)
		}
		turn := e.endTurnWith(19)
		if len(turn.NPC) != 0 || e.actorOf(rival).Dodging || e.encounter().Afflictions[0].Order != combat.OrderSelfDefense {
			t.Fatalf("halt: %+v", turn.NPC)
		}
		e.endTurnWith(19)
		if !e.actorOf(rival).Dodging {
			t.Fatal("it did not protect itself")
		}
	})

	t.Run("come to you", func(t *testing.T) {
		e, rival := charm(t, "Dominate approach")
		e.mutateEncounter(func(enc *combat.Encounter) { d := 20; enc.Space.DistanceFeet = &d })
		e.cast(entry(srd521.DominateApproach), 0, rival)
		turn := e.endTurnWith(19)
		if len(turn.NPC) != 0 || *e.encounter().Space.DistanceFeet != 5 {
			t.Fatalf("approach: %d feet %+v", *e.encounter().Space.DistanceFeet, turn.NPC)
		}
	})

	t.Run("attack and Reaction", func(t *testing.T) {
		e := newRangerEnv(t, "Dominate attack", srd521.DominateBeastSpell)
		beast, prey := e.creature("Rival", 200, 5, "none"), e.creature("Prey", 200, 5, "none")
		e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,beast}','true')||jsonb_build_object('srd521_target',jsonb_build_object('profile','unarmored-fixture-v1','actor_id',$2::text,'distance_feet',5,'encounter_group','pack','within_5_feet',jsonb_build_array($3::text))) WHERE id=$1`, beast, e.mira.String(), prey.String())
		e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',jsonb_build_object('profile','unarmored-fixture-v1','actor_id',$2::text,'distance_feet',5,'encounter_group','pack')) WHERE id=$1`, prey, e.mira.String())
		e.dice.queue = []int{18, 1, 1}
		e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, beast))
		e.cast(srd521.DominateBeastSpell, 4, beast)

		p := e.prepare(e.spell(entry(srd521.DominateReaction), 0))
		if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != prey || len(p.Costs) != 1 || p.Costs[0].ResourceID != "reaction" {
			t.Fatalf("reaction: %+v", p)
		}
		e.dice.face = 19
		req := e.request(e.spell(entry(srd521.DominateReaction), 0), prey)
		first := e.confirm(req)
		r := receiptAs[srd521.CohortCastReceipt](t, first)
		enc := e.encounter()
		if len(r.CommandedAttacks) != 1 || r.CommandedAttacks[0].TargetID != prey.String() || enc.Reaction.Available || !e.actorOf(beast).ReactionSpent || e.actorOf(prey).HP >= 200 {
			t.Fatalf("struck: %+v %+v", r, enc.Reaction)
		}
		hp := e.hp(prey)
		if !sameTurnResult(first, e.confirm(req)) || e.hp(prey) != hp {
			t.Fatal("replay struck twice")
		}
		if p := e.prepare(e.spell(entry(srd521.DominateReaction), 0)); p.Available {
			t.Fatalf("a second Reaction: %+v", p)
		}
		e.cast(entry(srd521.DominateAttack), 0, prey)
		turn := e.endTurnWith(19)
		struck := slices.ContainsFunc(turn.NPC, func(a srd521.AttackReceipt) bool { return a.TargetID == prey.String() })
		if !struck || e.hp(prey) == hp {
			t.Fatalf("commanded attack: %+v", turn.NPC)
		}
	})
}
