package srd521

import "fmt"

const (
	TacticalMaster       = "tactical-master"
	TacticalMasterSource = "srd-5.2.1:character/feature/fighter/tactical-master"
)

func CanTacticalMaster(sheet *CharacterSheet) bool {
	return IsClassFeatureFixture(sheet) && fixtureClassLevel(sheet, "fighter") >= 9
}

// WeaponMasteryForStrike returns the single property this attack may use and
// its recorded source. It never writes back to the actor's mastery choices.
func WeaponMasteryForStrike(sheet *CharacterSheet, stats []byte, weapon, tactical string) (property, original string, err error) {
	original, err = WeaponMastery(sheet, stats, weapon)
	if err != nil || tactical == "" {
		return original, original, err
	}
	if !CanTacticalMaster(sheet) || original == "" {
		return "", "", fmt.Errorf("Tactical Master needs an isolated Fighter at class level 9 or higher and one of your mastered weapons.")
	}
	if tactical != MasteryPush && tactical != MasterySap && tactical != MasterySlow {
		return "", "", fmt.Errorf("Tactical Master can only use Push, Sap or Slow.")
	}
	if tactical == original {
		return "", "", fmt.Errorf("That is this weapon's original mastery; omit the substitution to use it.")
	}
	return tactical, original, nil
}
