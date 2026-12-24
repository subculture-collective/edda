package combat

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// The Advantage rider is one rule for every effect that gives attack rolls
// against a creature Advantage until a stated end.
func TestAdvantageRiderLastsOneRollOrItsSpan(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	round, turn := e.UntilTurnEndOf(p)
	// The player's next turn is in round 2; its end is as the foe's turn starts.
	if round != e.Round+1 || turn != 1 {
		t.Fatalf("end of the player's next turn: round %d turn %d from round %d turn %d", round, turn, e.Round, e.Turn)
	}
	if r, tn := e.UntilTurnStartOf(n); r != e.Round || tn != 1 {
		t.Fatalf("start of the foe's next turn: round %d turn %d", r, tn)
	}
	e.AddAdvantageRider(TurnEffect{ID: "once", Spell: "guiding-bolt", CasterID: p, TargetID: n, Choice: "glows", Amount: 1}, round, turn)
	e.AddAdvantageRider(TurnEffect{ID: "all", Spell: "faerie-fire", CasterID: p, TargetID: n, Choice: "outlined", Concentration: true}, e.Round+10, 0)
	facts, sources, err := e.PlayerAttack()
	if err != nil || !slices.Equal(facts.Advantage, []string{"glows", "outlined"}) || !slices.Contains(sources, srd521.SourceID("guiding-bolt")) {
		t.Fatalf("both riders: %+v %v %v", facts, sources, err)
	}
	// A roll spends the one-roll rider and keeps the other.
	e.SpendAdvantageAgainst(n, p)
	if facts, _, _ = e.PlayerAttack(); !slices.Equal(facts.Advantage, []string{"outlined"}) {
		t.Fatalf("after one roll: %+v", facts)
	}
	// The foe's attack on the player reads riders on the player, not on itself.
	if foe, err := e.IncomingAttack(); err != nil || slices.Contains(foe.Advantage, "outlined") {
		t.Fatalf("foe attack: %+v %v", foe, err)
	}
	e.AddAdvantageRider(TurnEffect{ID: "on-player", Spell: "guiding-bolt", CasterID: n, TargetID: p, Choice: "glows", Amount: 1}, e.Round+1, 0)
	if foe, err := e.IncomingAttack(); err != nil || !slices.Contains(foe.Advantage, "glows") {
		t.Fatalf("a rider on the player: %+v %v", foe, err)
	}
}

func TestAdvantageRiderThatNeedsSightIgnoresAnAttackerThatCannotSee(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	e.AddAdvantageRider(TurnEffect{ID: "ff", Spell: "faerie-fire", CasterID: p, TargetID: n, Choice: "outlined", Sighted: true, Unmask: true}, e.Round+10, 0)
	if !slices.Contains(e.AdvantageAgainst(n, p).Labels, "outlined") {
		t.Fatal("an attacker that sees it")
	}
	// A Blinded attacker sees nothing, so the rider's Advantage is not its own.
	addInstance(t, player(e), srd521.ConditionInstance{ID: "blind", Condition: srd521.ConditionBlinded})
	if len(e.AdvantageAgainst(n, p).Labels) != 0 {
		t.Fatalf("a Blinded attacker: %+v", e.AdvantageAgainst(n, p))
	}
	// A rider that needs sight and unmasks also strips Invisible.
	if !e.Shining(n) {
		t.Fatal("Faerie Fire does not unmask its target")
	}
	// The rider ends with the span, and a stored one with no flags loads.
	e.Advance()
	e.Advance()
	e.Round += 20
	if len(e.ExpireTurnEffects()) != 1 || e.Shining(n) {
		t.Fatalf("effects left: %+v", e.TurnEffects)
	}
}

func TestSlowHalvesSpeedTakesArmorAndDropsReactions(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	foe := e.actor(n)
	if e.Slowed(n) || e.ArmorPenalty(n) != 0 || !e.CanOpportunityAttack(n) || actorSpeed(*foe) != 30 {
		t.Fatal("a creature that isn't slowed is slowed")
	}
	foe.SlowSpell = true
	e.AddTurnEffect(TurnEffect{ID: "cast", Kind: TurnEffectSlow, Spell: srd521.SlowSpell, CasterID: p, TargetID: n, At: TurnEnd, Ability: "wisdom", DC: 15, Concentration: true}, 10)
	if !e.Slowed(n) || e.ArmorPenalty(n) != srd521.SlowArmorPenalty || e.CanOpportunityAttack(n) || actorSpeed(*foe) != 15 {
		t.Fatalf("slowed: %v %d %v %d", e.Slowed(n), e.ArmorPenalty(n), e.CanOpportunityAttack(n), actorSpeed(*foe))
	}
	// Magic can't reduce the Speed of a creature under Freedom of Movement or
	// with a Ring of Free Action on.
	foe.FreeMovement = true
	if actorSpeed(*foe) != 30 {
		t.Fatalf("unhindered, but at %d feet", actorSpeed(*foe))
	}
	foe.FreeMovement = false
	// The player is not slowed by a record on the foe.
	if e.Slowed(p) || e.ArmorPenalty(p) != 0 {
		t.Fatal("Slow leaked to the caster")
	}
	// Ending the effect restores everything it took.
	e.EndTurnEffect("cast", n)
	if e.Slowed(n) || foe.SlowSpell || actorSpeed(*foe) != 30 || !e.CanOpportunityAttack(n) {
		t.Fatalf("after: %+v", foe)
	}
}
