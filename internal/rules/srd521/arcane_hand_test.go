package srd521

import "testing"

func TestArcaneHandChoices(t *testing.T) {
	spell, ok := CohortSpellByID(ArcaneHandSpell)
	if !ok || spell.Level != 5 || spell.Concentration != 60 || spell.RangeFeet != 120 || !spell.ChoiceRequired() {
		t.Fatalf("%+v", spell)
	}
	ids := map[string]bool{}
	for _, c := range spell.Choices() {
		ids[c.ID] = c.Slotless
		_, later, ok := HandChoice(c.ID)
		if !ok || later != c.Slotless || later != HandLater(c.ID) || later != FollowUp(c.ID) {
			t.Errorf("%s: later %t, known %t", c.ID, later, ok)
		}
		want := CastingAction
		if later {
			want = CastingBonusAction
		}
		if got := spell.CastingFor(c.ID); got != want {
			t.Errorf("%s takes %v", c.ID, got)
		}
		does, _, _ := HandChoice(c.ID)
		if _, attacks := AttacksWith(ArcaneHandSpell, c.ID); attacks != (does == HandFist) {
			t.Errorf("%s attacks: %t", c.ID, attacks)
		}
	}
	if len(ids) != 9 || ids[HandGrasp] || !ids[HandAgain+HandGrasp] || !ids[HandCrush] {
		t.Fatalf("%v", ids)
	}
	for _, unknown := range []string{"", "hand-again-", "hand-again-hand-crush", "repeat"} {
		if _, _, ok := HandChoice(unknown); ok || HandLater(unknown) {
			t.Errorf("%q is known", unknown)
		}
	}
	if _, attacks := AttacksWith(FireBoltSpell, ""); !attacks {
		t.Error("the other attack spells changed")
	}
}

func TestArcaneHandNumbers(t *testing.T) {
	for slot, want := range map[int][2]int{5: {5, 4}, 6: {7, 6}, 9: {13, 12}} {
		if HandFistDice(slot) != want[0] || HandCrushDice(slot) != want[1] {
			t.Errorf("level %d: %dd8 and %dd6", slot, HandFistDice(slot), HandCrushDice(slot))
		}
	}
	for modifier, want := range map[int]int{5: 30, 3: 20, 0: 5, -1: 0} {
		if got := HandPushFeet(modifier); got != want {
			t.Errorf("modifier %d: %d feet", modifier, got)
		}
	}
	for damage, want := range map[string]int{"slashing": 7, "force": 7, "Poison": 0, "psychic": 0} {
		if got := HandTakes(7, damage); got != want {
			t.Errorf("%s: %d", damage, got)
		}
	}
	grapple := HandGrapple("cast", "foe", 17)
	if grapple.Condition != ConditionGrappled || grapple.Creator != "cast" || grapple.EscapeDC != 17 || grapple.Validate() != nil {
		t.Errorf("%+v", grapple)
	}
}

func TestClenchedFistRollsMoreDiceWithAHigherSlot(t *testing.T) {
	spell, _ := CohortSpellByID(ArcaneHandSpell)
	sheet := arcaneWizard(t, 9, &WizardSpellbook{Cantrips: []string{FireBoltSpell, RayOfFrostSpell, AcidSplashSpell, ShockingGraspSpell}, Book: []string{ArcaneHandSpell}, Prepared: []string{ArcaneHandSpell}}).sheet()
	for slot, dice := range map[int]int{5: 5, 7: 9} {
		faces := goliathDice{15}
		for range dice {
			faces = append(faces, 4)
		}
		attack, err := ResolveChoiceSpellAttack(sheet, spell, 9, slot, "", 10, IncomingAttack{}, &faces)
		if err != nil || attack.Outcome != "hit" || attack.Damage != 4*dice || attack.DamageType != "force" || len(faces) != 0 {
			t.Errorf("slot %d: %+v, %v", slot, attack, err)
		}
	}
}

func TestArcaneHandCantHoldAGargantuanCreature(t *testing.T) {
	for _, does := range []string{HandFist, HandForce, HandGrasp, HandInterpose} {
		if HandTooBig(does, "huge") {
			t.Errorf("a Huge creature is too big for the %s", does)
		}
		if got, want := HandTooBig(does, "gargantuan"), does == HandForce || does == HandGrasp; got != want {
			t.Errorf("a Gargantuan creature is too big for the %s: %v", does, got)
		}
	}
}
