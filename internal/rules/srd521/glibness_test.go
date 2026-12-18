package srd521

import (
	"github.com/google/uuid"
	"testing"
)

func TestGlibnessReplacementKeptNumber(t *testing.T) {
	r := CheckReceipt{Kind: AbilityCheck, Ability: "charisma", Outcome: "unknown", Guidance: &BlessRoll{CastID: "actual-guidance", Die: 3}, Dice: []CheckDie{{Sides: 20, Value: 16}, {Sides: 20, Value: 4, Kept: true}}, Modifier: Value{Value: 3}, Total: 10}
	w := GlibnessWindow{CheckID: uuid.New(), CastID: uuid.New(), Turn: 1, Receipt: r}
	x, err := ResolveGlibness(w, GlibnessReplace)
	if err != nil || x.Replacement.Rolled != 4 || x.Replacement.Used != 15 || x.Final.Total != 21 || x.Final.Guidance.Die != 3 || x.Original.Dice[1].Value != 4 || x.Final.Dice[0].Value != 16 {
		t.Fatalf("%+v %v", x, err)
	}
	w.Receipt.Ability = "dexterity"
	if _, err := ResolveGlibness(w, GlibnessReplace); err == nil {
		t.Fatal("dexterity")
	}
	w.Receipt.Ability = "charisma"
	w.Receipt.Kind = SavingThrow
	if _, err := ResolveGlibness(w, GlibnessReplace); err == nil {
		t.Fatal("Charisma save")
	}
	w.Receipt = r
	w.Receipt.Dice[1].Value = 20
	w.Receipt.Total = 26
	x, err = ResolveGlibness(w, GlibnessKeep)
	if err != nil || x.Final.Total != 26 || x.Replacement != nil {
		t.Fatal("forced replacement")
	}
}
