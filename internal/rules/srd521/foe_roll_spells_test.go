package srd521

import (
	"slices"
	"testing"
)

// #1581: Bane's d4 comes off a foe's attack roll and saving throw: a d20 of 15
// with +2 and a d4 of 3 totals 14, and a save of 14 + 1 against DC 15 that
// would succeed fails.
func TestBaneSubtractsFromAttacksAndSaves(t *testing.T) {
	r, err := ResolveFixtureUnarmedAgainst(12, IncomingAttack{AttackerBane: "cast"}, &attackDice{values: []int{14, 2}})
	if err != nil || r.Bane == nil || r.Bane.Die != 3 || r.Total != 14 || r.Outcome != "hit" || !slices.Contains(r.SourceIDs, BaneSource) {
		t.Fatalf("attack: %+v %v", r, err)
	}
	if note := r.RollNote(); note != "Bane subtracted 3 (1d4)." {
		t.Fatalf("note %q", note)
	}
	// A natural 20 still hits whatever Bane takes.
	if r, _ := ResolveFixtureUnarmedAgainst(30, IncomingAttack{AttackerBane: "cast"}, &attackDice{values: []int{19, 3}}); r.Outcome != "critical-hit" {
		t.Fatalf("natural 20: %+v", r)
	}
	save := AreaSave{DC: 15, Modifier: 1}
	if ok, _ := save.Resolve(&attackDice{values: []int{13}}); !ok {
		t.Fatal("the save without Bane failed")
	}
	save.Bane = "cast"
	if ok, _ := save.Resolve(&attackDice{values: []int{13, 2}}); ok {
		t.Fatal("Bane's d4 did not come off the save")
	}
}

// #1632: Ray of Enfeeblement's d8 comes off each damage roll of a hit: 12 - 4
// is 8, and it never goes below 0; a miss rolls nothing.
func TestEnfeeblementSubtractsFromDamage(t *testing.T) {
	r := &AttackReceipt{Outcome: "hit", Damage: 12}
	if err := ApplyEnfeeblement(r, &attackDice{values: []int{3}}); err != nil || r.Damage != 8 || r.Enfeebled == nil || r.Enfeebled.Die != 4 || r.Enfeebled.Before != 12 {
		t.Fatalf("hit: %+v %v", r, err)
	}
	small := &AttackReceipt{Outcome: "hit", Damage: 1}
	if err := ApplyEnfeeblement(small, &attackDice{values: []int{7}}); err != nil || small.Damage != 0 {
		t.Fatalf("floor: %+v", small)
	}
	miss := &AttackReceipt{Outcome: "miss"}
	dice := &attackDice{}
	if err := ApplyEnfeeblement(miss, dice); err != nil || miss.Enfeebled != nil || dice.calls != 0 {
		t.Fatalf("miss: %+v", miss)
	}
}

// A stat block melee attack is Strength-based when Strength explains its
// bonus: the Brown Bear's Bite is, the Bandit's Scimitar (Dexterity) isn't.
func TestMonsterStrengthAttack(t *testing.T) {
	if !BeastStrengthAttack(beastProfile(t, "brown-bear-v1", "medium"), "bite") {
		t.Fatal("the Brown Bear's Bite is a Strength attack")
	}
	if BanditStrengthAttack(BanditProfile{Version: banditTestVersion(t), ActionID: "scimitar"}) {
		t.Fatal("the Bandit's Scimitar uses Dexterity")
	}
	if BanditStrengthAttack(BanditProfile{Version: banditTestVersion(t), ActionID: "light-crossbow"}) {
		t.Fatal("a ranged attack is not Strength-based")
	}
}

// #1607: Hellish Rebuke rolls 2d10 at level 1 and one more for each slot level
// above: four at level 3.
func TestHellishRebukeDice(t *testing.T) {
	if HellishRebukeDice(1) != 2 || HellishRebukeDice(3) != 4 {
		t.Fatalf("dice %d %d", HellishRebukeDice(1), HellishRebukeDice(3))
	}
	if _, _, err := RollHellishRebuke(0, &attackDice{}); err == nil {
		t.Fatal("no slot rolled")
	}
	spell, ok := CohortSpellByID(HellishRebukeSpell)
	if !ok || spell.Casting != CastingReaction || spell.Concentration != 0 || spell.RangeFeet != 60 {
		t.Fatalf("spell: %+v", spell)
	}
}
