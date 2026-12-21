package srd521

// Beacon of Hope (SRD 5.2.1 PDF p. 112; adapted): a Magic action, V S,
// Concentration up to 1 minute. Any number of creatures within 30 feet have
// Advantage on Wisdom saving throws and Death Saving Throws and regain the
// most Hit Points possible from any healing.
const (
	BeaconOfHopeSpell   = "beacon-of-hope"
	BeaconOfHopeSeconds = 60
	// BeaconOfHopeAdvantage labels the Advantage the spell gives.
	BeaconOfHopeAdvantage = "Beacon of Hope"
	// BeaconOfHopeNote tells a recipient what the live spell does.
	BeaconOfHopeNote = "Beacon of Hope: Advantage on Wisdom saving throws and Death Saving Throws, and maximum Hit Points from healing."
)

func init() {
	paladinWave3Spells = append(paladinWave3Spells, CohortSpell{ID: BeaconOfHopeSpell, Label: "Beacon of Hope", Level: 3, Casting: CastingAction, Concentration: BeaconOfHopeSeconds, RangeFeet: 30, Somatic: true})
}

// BeaconOfHopeAppliesTo reports Advantage on a Wisdom saving throw, and on no
// other check or save.
func BeaconOfHopeAppliesTo(live bool, check Check) bool {
	return live && check.Kind == SavingThrow && check.Ability == "wisdom"
}

// BeaconDice is the dice source for a healing roll of a creature with the
// given Beacon of Hope state: under it every healing die shows its largest
// face. Damage dice and saving throws never use it.
func BeaconDice(live bool, dice Dice) Dice {
	if live {
		return maximizedDice{}
	}
	return dice
}
