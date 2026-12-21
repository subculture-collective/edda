package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func wantSpecial(t *testing.T, e *Encounter, want string) {
	t.Helper()
	_, got, err := e.FoeSpecial()
	if err != nil || got != want {
		t.Fatalf("special %q, want %q: %v", got, want, err)
	}
}

func setFeet(e *Encounter, feet int) { e.Space.DistanceFeet = &feet }

func TestPseudodragonStingsOnlyInReachAndOnce(t *testing.T) {
	e, _, _ := rosterStart(t, srd521.FoePseudodragon, 6)
	_, got, err := e.FoeSpecial()
	if err != nil || got != srd521.FoeSting || *e.Space.DistanceFeet > 5 {
		t.Fatalf("it walks into reach first: %q %d %v", got, *e.Space.DistanceFeet, err)
	}
	e.Budget.Movement = 0
	setFeet(e, 6)
	wantSpecial(t, e, "")
	setFeet(e, 5)
	wantSpecial(t, e, srd521.FoeSting)
	poisoned, _ := srd521.StingInstances("x", 100)
	e.player().Conditions = srd521.Conditions{Instances: []srd521.ConditionInstance{poisoned}}
	wantSpecial(t, e, "") // it bites instead
}

func TestQuasitTacticsChooseOneSpecialAction(t *testing.T) {
	e, _, foe := rosterStart(t, srd521.FoeQuasit, 20)
	wantSpecial(t, e, "") // no tactic declared
	e.Budget.Movement = 0
	e.NPCTactic = srd521.FoeTacticScare
	wantSpecial(t, e, srd521.FoeTacticScare)
	setFeet(e, 21)
	wantSpecial(t, e, "")
	setFeet(e, 20)
	e.Active().SpentUses = []string{srd521.FoeTacticScare}
	wantSpecial(t, e, "") // 1/Day

	e.NPCTactic = srd521.FoeTacticInvisibility
	wantSpecial(t, e, srd521.FoeTacticInvisibility)
	e.Active().FoeInvisibility = &srd521.Concentration{ID: "i", Spell: srd521.InvisibilitySpell}
	wantSpecial(t, e, "")
	if !e.Active().effectiveConditions().Has(srd521.ConditionInvisible) {
		t.Fatal("not Invisible")
	}
	e.SetHP(foe, 12)
	if hits := e.Active().FoeInvisibilityHits; len(hits) != 1 || hits[0] != 8 {
		t.Fatalf("damage to keep Concentration against: %v", hits)
	}
	if !e.RevealFoe(foe) || e.RevealFoe(foe) || e.Active().effectiveConditions().Has(srd521.ConditionInvisible) {
		t.Fatal("reveal")
	}

	e.NPCTactic = srd521.FoeShapeShiftPrefix + "bat"
	wantSpecial(t, e, srd521.FoeShapeShift)
	if err := e.SpendFoeSpecial(); err != nil || e.Budget.Action {
		t.Fatal("shape-shift takes the Action", err)
	}
	if err := e.ShapeShiftFoe("bat"); err != nil || e.Active().Speed != 10 || e.Foe.Form != "bat" {
		t.Fatalf("bat %+v %v", e.Foe, err)
	}
	e.Budget.Action = true
	wantSpecial(t, e, "") // already a bat: it attacks
}

func TestSpriteHeartSightRangeAndUse(t *testing.T) {
	e, _, _ := rosterStart(t, srd521.FoeSprite, 6)
	e.Budget.Movement = 0
	e.NPCTactic = srd521.FoeTacticHeartSight
	wantSpecial(t, e, "")
	setFeet(e, 5)
	wantSpecial(t, e, srd521.FoeTacticHeartSight)
	e.Space.Cover = "total"
	wantSpecial(t, e, "")
	e.Space.Cover = "none"
	e.Active().SpentUses = []string{srd521.FoeTacticHeartSight}
	wantSpecial(t, e, "")
}

func TestSettleStungWithoutAnAlly(t *testing.T) {
	e, _, _ := rosterStart(t, srd521.FoePseudodragon, 5)
	poisoned, sleep := srd521.StingInstances("x", 30000)
	e.player().Conditions = srd521.Conditions{Instances: []srd521.ConditionInstance{poisoned, sleep}}
	e.player().Prone = true
	if until, woken := e.SettleStung(); until != 0 || woken {
		t.Fatal("settled while the encounter runs")
	}
	e.Status = "completed"
	until, woken := e.SettleStung()
	if until != 30000 || woken || len(e.player().Instances) != 0 || !e.player().Prone {
		t.Fatalf("until %d woken %t %+v", until, woken, e.player().Conditions)
	}
}
