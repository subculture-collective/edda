package combat

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const testSource = "srd-5.2.1:content/spells/test-source"

func npcActor(e *Encounter) *EncounterActor {
	for i := range e.Actors {
		if !e.Actors[i].Player {
			return &e.Actors[i]
		}
	}
	return nil
}

func addInstance(t *testing.T, a *EncounterActor, i srd521.ConditionInstance) {
	t.Helper()
	if i.Source == "" {
		i.Source = testSource
	}
	after, err := a.WithInstance(i)
	if err != nil {
		t.Fatal(err)
	}
	a.Conditions = after
}

func grapple(creator uuid.UUID, id, hand string) srd521.ConditionInstance {
	return srd521.ConditionInstance{ID: id, Condition: srd521.ConditionGrappled, Source: testSource, Creator: creator.String(), Hand: hand, ReachFeet: 5, EscapeDC: 13}
}

func TestEncounterAttackRollsReadSourceBoundConditions(t *testing.T) {
	e, _, n := meleeEncounter(t, 30)
	addInstance(t, npcActor(e), srd521.ConditionInstance{ID: "b", Condition: srd521.ConditionBlinded})
	attack, sources, err := e.PlayerAttack()
	if err != nil || !slices.Equal(attack.Advantage, []string{srd521.TargetBlinded}) || !slices.Contains(sources, "srd-5.2.1:content/rules-glossary/blinded") {
		t.Fatalf("attack on a Blinded NPC %+v %v", attack, err)
	}
	e.Advance()
	if e.Active().ID != n {
		t.Fatal("not the NPC's turn")
	}
	incoming, err := e.IncomingAttack()
	if err != nil || !slices.Equal(incoming.Disadvantage, []string{srd521.AttackerBlinded}) {
		t.Fatalf("Blinded NPC attack %+v %v", incoming, err)
	}
}

func TestDodgeNeedsToSeeTheAttacker(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	if err := e.Spend(p, EncounterDodge); err != nil {
		t.Fatal(err)
	}
	addInstance(t, npcActor(e), srd521.ConditionInstance{ID: "i", Condition: srd521.ConditionInvisible})
	e.Advance()
	incoming, _ := e.IncomingAttack()
	if slices.Contains(incoming.Disadvantage, DodgeDisadvantage) || !slices.Equal(incoming.Advantage, []string{srd521.AttackerInvisible}) {
		t.Fatalf("Dodge against an unseen attacker %+v", incoming)
	}
}

func TestFrightenedPlayerCannotApproachItsSource(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	ten := 10
	e.Space.DistanceFeet = &ten
	addInstance(t, player(e), srd521.ConditionInstance{ID: "f", Condition: srd521.ConditionFrightened, Creator: n.String()})
	if err := e.Spend(p, EncounterApproach); err == nil {
		t.Fatal("Frightened player approached its source")
	}
	if err := e.Spend(p, EncounterRetreat); err != nil {
		t.Fatalf("retreat refused: %v", err)
	}
	attack, _, err := e.PlayerAttack()
	if err != nil || !slices.Equal(attack.Disadvantage, []string{srd521.AttackerFrightened}) {
		t.Fatalf("frightened attack %+v %v", attack, err)
	}
	// Out of sight, the fear gives no Disadvantage.
	blocked := false
	e.Space.LineOfSight = &blocked
	if attack, _, _ = e.PlayerAttack(); len(attack.Disadvantage) != 0 {
		t.Fatalf("fear applied out of sight %+v", attack)
	}
}

func TestCharmedCreaturesCannotAttackTheirCharmer(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	addInstance(t, player(e), srd521.ConditionInstance{ID: "c", Condition: srd521.ConditionCharmed, Creator: n.String()})
	if _, _, err := e.PlayerAttack(); err == nil {
		t.Fatal("charmed player attacked its charmer")
	}
	if e.NPCCharmed() {
		t.Fatal("NPC reported Charmed")
	}
	addInstance(t, npcActor(e), srd521.ConditionInstance{ID: "c", Condition: srd521.ConditionCharmed, Creator: p.String()})
	if !e.NPCCharmed() {
		t.Fatal("NPC Charmed by the player not reported")
	}
}

func TestGrappledPlayerSpeedEscapeAndEnding(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if err := e.Grapple(n, grapple(n, "g", srd521.GrappleHandMain)); err != nil {
		t.Fatal(err)
	}
	if err := e.Grapple(n, grapple(n, "h", srd521.GrappleHandMain)); err == nil {
		t.Fatal("one hand held two grapples")
	}
	forged := grapple(p, "x", srd521.GrappleHandOff)
	if err := e.Grapple(n, forged); err == nil {
		t.Fatal("forged creator accepted")
	}
	e.ResetBudget()
	if e.Budget.Movement != 0 || e.Spend(p, EncounterMove) == nil {
		t.Fatalf("grappled player moved: %+v", e.Budget)
	}
	if err := e.Spend(p, EncounterDash); err != nil || e.Budget.Movement != 0 {
		t.Fatalf("Dash increased a Speed of 0: %+v %v", e.Budget, err)
	}
	player(e).Prone = true
	e.Budget.Movement = 30
	if err := e.Spend(p, EncounterStand); err == nil {
		t.Fatal("stood up at Speed 0")
	}
	player(e).Prone = false
	// Attacking the grappler has no Grappled Disadvantage.
	if attack, _, _ := e.PlayerAttack(); len(attack.Disadvantage) != 0 {
		t.Fatalf("attack on the grappler %+v", attack)
	}
	if e.Escapable() == nil || e.Escapable().EscapeDC != 13 {
		t.Fatal("no grapple to escape")
	}
	e.Escape("g")
	if player(e).Has(srd521.ConditionGrappled) {
		t.Fatal("escape left the grapple")
	}
	// The escape took the action, and the Speed is back on the same turn.
	if e.Budget.Movement != 30 {
		t.Fatalf("free with %d feet of movement", e.Budget.Movement)
	}
	if err := e.Spend(p, EncounterEscape); err == nil {
		t.Fatal("escape without a grapple accepted")
	}

	// The grapple ends when its grappler becomes Incapacitated or the
	// distance exceeds its reach; ending one leaves no other condition.
	e, _, n = meleeEncounter(t, 30)
	if err := e.Grapple(n, grapple(n, "g", srd521.GrappleHandMain)); err != nil {
		t.Fatal(err)
	}
	addInstance(t, npcActor(e), srd521.ConditionInstance{ID: "s", Condition: srd521.ConditionStunned})
	if ended := e.EndGrapples(); len(ended) != 1 || player(e).Has(srd521.ConditionGrappled) || player(e).Prone {
		t.Fatalf("grapple by a Stunned grappler: %+v", ended)
	}
	e, _, n = meleeEncounter(t, 30)
	if err := e.Grapple(n, grapple(n, "g", srd521.GrappleHandMain)); err != nil {
		t.Fatal(err)
	}
	ten := 10
	e.Space.DistanceFeet = &ten
	e.Advance()
	if player(e).Has(srd521.ConditionGrappled) {
		t.Fatal("grapple held beyond reach")
	}
}

func TestGrapplerDragsItsTarget(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	player(e).Size = "medium"
	if err := e.Grapple(p, grapple(p, "g", srd521.GrappleHandMain)); err != nil {
		t.Fatal(err)
	}
	// Unknown sizes refuse the move.
	if err := e.Spend(p, EncounterRetreat); err == nil {
		t.Fatal("dragged a creature of unknown size")
	}
	npcActor(e).Size = "medium"
	if e.MoveCost() != 10 {
		t.Fatalf("drag cost %d", e.MoveCost())
	}
	if err := e.Spend(p, EncounterRetreat); err != nil || e.Budget.Movement != 20 || *e.Space.DistanceFeet != 5 || !npcActor(e).HasFrom(srd521.ConditionGrappled, p.String()) {
		t.Fatalf("drag: budget %+v distance %d err %v", e.Budget, *e.Space.DistanceFeet, err)
	}
	npcActor(e).Size = "tiny"
	if e.MoveCost() != 5 {
		t.Fatalf("tiny drag cost %d", e.MoveCost())
	}
}

// Aura of Courage (#872): the Paladin's Frightened instance has no effect while
// it is not Incapacitated, is kept, and takes effect again when the aura ends.
func TestAuraOfCourageSuppressesTheFrightenedInstanceWithoutDeletingIt(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	ten := 10
	e.Space.DistanceFeet = &ten
	player(e).Courage = true
	addInstance(t, player(e), srd521.ConditionInstance{ID: "f", Condition: srd521.ConditionFrightened, Creator: n.String()})
	if err := e.Spend(p, EncounterApproach); err != nil {
		t.Fatalf("a Paladin in its aura could not approach: %v", err)
	}
	attack, _, err := e.PlayerAttack()
	if err != nil || len(attack.Disadvantage) != 0 {
		t.Fatalf("attack %+v %v", attack, err)
	}
	if !player(e).Has(srd521.ConditionFrightened) {
		t.Fatal("the instance was deleted")
	}
	// An Incapacitated Paladin's aura is inactive: the instance applies again.
	player(e).Incapacitated = true
	if reason := player(e).CanApproach(n.String()); reason == "" {
		t.Error("an Incapacitated Paladin is still immune")
	}
	player(e).Incapacitated = false
	// Without the feature the same instance applies.
	player(e).Courage = false
	if attack, _, _ = e.PlayerAttack(); !slices.Equal(attack.Disadvantage, []string{srd521.AttackerFrightened}) {
		t.Fatalf("without Aura of Courage %+v", attack)
	}
}

// The smite window (#911) opens at a hit on the player's own turn, names the
// creature hit, and closes with anything but a Bonus Action spell.
func TestSmiteWindowOpensAtAHitAndClosesWithAnythingElse(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if e.SmiteWindowOpen() != nil {
		t.Fatal("a window before any hit")
	}
	e.OpenSmite(p, srd521.StrikeUnarmed)
	e.OpenSmite(uuid.New(), srd521.StrikeUnarmed)
	if w := e.SmiteWindowOpen(); w != nil {
		t.Fatalf("a window on the player or a stranger: %+v", w)
	}
	e.OpenSmite(n, srd521.StrikeUnarmed)
	w := e.SmiteWindowOpen()
	if w == nil || w.TargetID != n || w.Kind != srd521.StrikeUnarmed {
		t.Fatalf("window %+v", w)
	}
	// A Bonus Action spell keeps it for the smite that follows; the smite closes it.
	if err := e.Spend(p, srd521.ConsumableUse); err != nil {
		t.Fatal(err)
	}
	if e.SmiteWindowOpen() == nil {
		t.Fatal("a Bonus Action closed the window before its own smite")
	}
	e.CloseSmite()
	if e.SmiteWindowOpen() != nil {
		t.Fatal("the smite did not close it")
	}
	// Another attack, movement and the turn's end each close it.
	for _, kind := range []string{EncounterUnarmed, EncounterMove, EncounterEndTurn} {
		e, p, n := meleeEncounter(t, 30)
		e.OpenSmite(n, srd521.StrikeMeleeWeapon)
		if err := e.Spend(p, kind); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if e.SmiteWindowOpen() != nil {
			t.Errorf("%s left the window open", kind)
		}
	}
	// A window from an earlier turn is stale.
	e, p, n = meleeEncounter(t, 30)
	e.OpenSmite(n, srd521.StrikeUnarmed)
	e.Round++
	if e.SmiteWindowOpen() != nil {
		t.Error("a window outlived its turn")
	}
	// On the NPC's turn the player has no window, and nothing opens one.
	e, _, n = meleeEncounter(t, 30)
	e.OpenSmite(n, srd521.StrikeUnarmed)
	e.Advance()
	if e.SmiteWindowOpen() != nil {
		t.Error("a window on another creature's turn")
	}
	player(e).Smite = nil
	e.OpenSmite(n, srd521.StrikeUnarmed)
	if player(e).Smite != nil {
		t.Errorf("opened on the NPC's turn: %+v", player(e).Smite)
	}
}

// #390: Fast Wrestler drags a creature the grappler's size or smaller for
// free; a larger one still costs the extra foot. Attack Advantage needs the
// grapple to be the player's own.
func TestGrapplerFeatDragAndAdvantage(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	player(e).Size, player(e).Grappler = "medium", true
	if err := e.Grapple(p, grapple(p, "g", srd521.GrappleHandMain)); err != nil {
		t.Fatal(err)
	}
	for size, cost := range map[string]int{"medium": 5, "small": 5, "large": 10} {
		npcActor(e).Size = size
		if e.MoveCost() != cost {
			t.Errorf("%s drag cost %d", size, e.MoveCost())
		}
	}
	five := 5
	e.Space.DistanceFeet = &five
	facts, sources, err := e.PlayerAttack()
	if err != nil || !slices.Contains(facts.Advantage, srd521.GrapplerAdvantage) || !slices.Contains(sources, srd521.GrapplerSource) {
		t.Fatalf("advantage: %+v %v %v", facts, sources, err)
	}
	// Without the feat, or against a creature another grappler holds, none.
	player(e).Grappler = false
	if facts, _, _ := e.PlayerAttack(); slices.Contains(facts.Advantage, srd521.GrapplerAdvantage) {
		t.Fatal("advantage without the feat")
	}
	e, _, n = meleeEncounter(t, 5)
	player(e).Grappler = true
	other := uuid.New()
	npcActor(e).Conditions.Instances = append(npcActor(e).Conditions.Instances, grapple(other, "o", srd521.GrappleHandMain))
	if facts, _, _ := e.PlayerAttack(); slices.Contains(facts.Advantage, srd521.GrapplerAdvantage) {
		t.Fatalf("advantage from another grappler: %v", n)
	}
}
