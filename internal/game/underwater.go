package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// FightWater is the water that a fight of these creatures takes place in, or "". The
// storyteller chose it when it staged the fight (docs/underwater-combat.md).
func FightWater(creatures []MartialTarget) string {
	for _, c := range creatures {
		if c.BanditAdmission != nil && c.BanditAdmission.Water != "" {
			return c.BanditAdmission.Water
		}
	}
	return ""
}

// waterRules says what a fight underwater changes, or nothing for one on land.
func waterRules(water string) []string {
	if water == "" {
		return nil
	}
	return []string{
		"This fight is underwater. A creature without a Swim Speed spends 1 extra foot of movement for each foot it swims, and has Disadvantage on attack rolls with a melee weapon that doesn't deal Piercing damage. Ranged attacks with weapons have Disadvantage and always miss beyond the weapon's normal range. Everything has Resistance to Fire damage, and nobody can fly.",
	}
}

// InkNote says that an Octopus released its ink and how far it swam.
func InkNote(name string, feet int) string {
	return fmt.Sprintf("%s releases a cloud of ink (Ink Cloud) and swims %d feet away. You can't see it through the ink, nor it you, until one of you moves.", name, feet)
}

// inkRules says what a creature with an Ink Cloud does in this water, or "".
func inkRules(m srd521.Monster, water string) string {
	if water != srd521.CalmWater || !m.ReleasesInk() {
		return ""
	}
	return "Ink Cloud (1/Day): when an enemy ends its turn within 5 feet of it, it uses its Reaction to release ink and swim up to its Swim Speed away. It stays away while the ink lasts, for 1 minute."
}

// inkForecast says which Octopuses release their ink when the player ends the turn here.
func inkForecast(encounter *combat.Encounter, options, sources []string) ([]string, []string) {
	due := encounter.InkDue()
	if len(due) == 0 {
		return options, sources
	}
	turn := turnCopy(encounter)
	for _, id := range due {
		options = append(options, InkNote(encounterActorName(encounter, id), turn.ReleaseInk(id)))
	}
	return options, append(sources, srd521.InkCloudSource)
}

// pace is the Speed a creature closes in with, in water its Swim Speed.
func pace(m srd521.Monster, water string) int {
	if water == "" {
		return m.Pace()
	}
	if swim := m.Speeds["swim"]; swim > 0 {
		return swim
	}
	return m.Speeds["walk"]
}

// swimNote says why a step costs more in a fight underwater, or "".
func swimNote(encounter *combat.Encounter) string {
	if !encounter.Underwater() || encounter.Swims(encounter.Active().ID) {
		return ""
	}
	return "Without a Swim Speed, each foot you swim costs 1 extra foot of movement."
}
