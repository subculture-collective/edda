package srd521

import "slices"

// Gaseous Form (SRD 5.2.1 PDF pp. 134-135; adapted, see Attribution): its
// target is a cloud of mist. The spell is a buff spell held by the caster's
// Concentration (buff_state.go), a Potion of Gaseous Form gives the same without
// Concentration (potions.go), and Wards.Mist names the live one.
const (
	GaseousFormSpell   = "gaseous-form"
	GaseousFormSeconds = 3600
	// GaseousFormFlyFeet is the mist's Fly Speed, its only way to move.
	GaseousFormFlyFeet = 10
	// GaseousFormAdvantage labels the Advantage the mist gives saving throws.
	GaseousFormAdvantage = "Gaseous Form"

	// EndGaseousForm is a target's own way out: a Magic action for the spell and
	// a Bonus Action for the potion.
	EndGaseousForm = "end-gaseous-form"
	// EndGaseousFormBonus is what ending the potion spends in a fight.
	EndGaseousFormBonus = "end-gaseous-form-bonus"

	// GaseousFormReason is why the mist can't take an action.
	GaseousFormReason = "You are a cloud of mist: you can't talk, use or drop anything you carry, attack or cast a spell. Take your own shape again first."
	// GaseousFormMoveReason is why the mist can't move another way.
	GaseousFormMoveReason = "You are a cloud of mist: your only way to move is to drift at a Fly Speed of 10 feet, and you can't be Prone. Take your own shape again first."
)

// gaseousFormSaves are the saving throws the mist has Advantage on.
var gaseousFormSaves = []string{"strength", "dexterity", "constitution"}

// GaseousFormResistances are the mist's: weapons do half damage to it.
func GaseousFormResistances(cast string) []ResistanceSource {
	return weaponResistances(GaseousFormSpell, "Gaseous Form", cast)
}

// weaponResistances are the Resistances a spell gives against weapons.
func weaponResistances(spell, name, cast string) []ResistanceSource {
	out := make([]ResistanceSource, 0, 3)
	for _, kind := range []string{"bludgeoning", "piercing", "slashing"} {
		out = append(out, ResistanceSource{ID: spell + ":" + cast + ":" + kind, DamageType: kind, Name: name, Origin: SourceID(spell), Ends: "when " + name + " ends"})
	}
	return out
}

// gaseousFormSave reports a saving throw of ability the mist has Advantage on.
func gaseousFormSave(kind, ability string) bool {
	return kind == SavingThrow && slices.Contains(gaseousFormSaves, ability)
}

// FlightSpell reports a spell that keeps its target in the air.
func FlightSpell(spell string) bool { return spell == FlySpell || spell == GaseousFormSpell }

// OwnShapeReceipt is the record of a target ending Gaseous Form or Animal Shapes on
// itself.
type OwnShapeReceipt struct {
	RulesVersion string   `json:"rules_version"`
	Kind         string   `json:"kind"`
	Potion       bool     `json:"potion,omitempty"`
	Reason       string   `json:"reason"`
	SourceIDs    []string `json:"source_ids"`
}
