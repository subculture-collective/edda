package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Create Undead (SRD 5.2.1 PDF pp. 121-122; adapted, see Attribution): a level 6
// spell of 1 minute, cast only at night, that raises corpses as Ghouls or, with a
// higher slot, Ghasts, Wights or Mummies. They are summons (summons.go) whose
// statistics are the foe roster's pinned stat blocks.
const (
	CreateUndeadSpell = "create-undead"

	CreateUndeadRangeFeet   = 10
	CreateUndeadCommandFeet = 120

	// BlackOnyxID is the stone the spell needs for each corpse and keeps.
	BlackOnyxID    = "black-onyx"
	BlackOnyxMinGP = 150

	// The creatures a casting raises in place of Ghouls.
	RaiseGhasts  = "raise-ghasts"
	RaiseWights  = "raise-wights"
	RaiseMummies = "raise-mummies"

	// Edda's night runs from 18:00 to 06:00, its dawn (docs/item-activation.md).
	nightStartHour = 18
	nightEndHour   = 6
)

// undeadRaised is how many of each creature one casting raises with a slot of
// level 6, 7, 8 and 9.
var undeadRaised = map[string][4]int{
	FoeGhoul: {3, 4, 5, 6},
	FoeGhast: {0, 0, 2, 3},
	FoeWight: {0, 0, 2, 3},
	FoeMummy: {0, 0, 0, 2},
}

// undeadChoices are the casting's choices besides Ghouls.
var undeadChoices = []SpellChoice{
	{ID: RaiseGhasts, Label: "Raise Ghasts (level 8 slot or higher)"},
	{ID: RaiseWights, Label: "Raise Wights (level 8 slot or higher)"},
	{ID: RaiseMummies, Label: "Raise Mummies (level 9 slot)"},
}

// UndeadKind is the creature a Create Undead choice raises.
func UndeadKind(choice string) string {
	switch choice {
	case RaiseGhasts:
		return FoeGhast
	case RaiseWights:
		return FoeWight
	case RaiseMummies:
		return FoeMummy
	}
	return FoeGhoul
}

// CreateUndeadCount is how many creatures of kind one casting raises. Zero is a
// slot that raises none.
func CreateUndeadCount(kind string, slot int) int {
	if slot < 6 || slot > 9 {
		return 0
	}
	return undeadRaised[kind][slot-6]
}

// CreateUndeadReasserts reports creatures one casting reasserts control over: up
// to three of any kind, or as many Ghouls as the slot raises.
func CreateUndeadReasserts(kinds []string, slot int) bool {
	n := len(kinds)
	return CreateUndeadCount(FoeGhoul, slot) > 0 && (n <= CreateUndeadCount(FoeGhoul, 6) ||
		n <= CreateUndeadCount(FoeGhoul, slot) && !slices.ContainsFunc(kinds, func(k string) bool { return k != FoeGhoul }))
}

// Night reports that campaign second now is at night.
func Night(now int) bool {
	hour := now / 3600 % 24
	return hour >= nightStartHour || hour < nightEndHour
}

// NewCreateUndeadSummon is the creature Create Undead makes of a corpse, under the
// caster's control for 24 hours from now, with its stat block.
func NewCreateUndeadSummon(r AnimateRemains, kind, caster, cast string, now int) (Summon, Monster, error) {
	if !r.Animatable() || r.Remains != "corpse" || caster == "" || cast == "" || now < 0 {
		return Summon{}, Monster{}, fmt.Errorf("Create Undead raises only the corpse of a Medium or Small Humanoid")
	}
	if _, ok := undeadRaised[kind]; !ok {
		return Summon{}, Monster{}, fmt.Errorf("unsupported summon")
	}
	_, version, err := FoeRecord(kind)
	if err != nil {
		return Summon{}, Monster{}, err
	}
	s := Summon{Profile: SummonProfile, Kind: kind, Version: version, Source: CreateUndeadSpell, CasterID: caster, CastID: cast, ControlledUntil: now + AnimateDeadControlSeconds}
	if kind == FoeMummy {
		s.Size = r.Size
	}
	m, err := s.Record()
	return s, m, err
}

// Roster is the foe roster's stat block of a creature that Create Undead made, or True
// Polymorph of an object, and of a servant (service_spells.go). It is nil for any other
// summon, a Wight's Zombie included.
func (s Summon) Roster() *FoeStatBlock {
	if s.Familiar() {
		return s.familiarBlock()
	}
	if s.Wight != "" || s.Source != CreateUndeadSpell && !s.Transformed() && !s.Serves() {
		return nil
	}
	p := &FoeStatBlock{Slug: s.Kind, Version: s.Version, Copy: s.MaxHP}
	if s.Kind == FoeMummy {
		p.Size = s.Size
	}
	return p
}

// Raised reports an undead its caster raised from remains and commands: with a Bonus
// Action, or for Finger of Death's Zombie with no action.
func (s Summon) Raised() bool {
	return s.Source == AnimateDeadSpell || s.Source == CreateUndeadSpell || s.Source == FingerOfDeathSpell
}

// CommandFeet is how far a spell's command reaches the creatures it made, or 0 for a
// spell that has none.
func CommandFeet(spell string) int {
	switch spell {
	case AnimateDeadSpell:
		return AnimateDeadCommandFeet
	case CreateUndeadSpell:
		return CreateUndeadCommandFeet
	case AnimateObjectsSpell:
		return AnimateObjectsCommandFeet
	case FingerOfDeathSpell:
		return FingerOfDeathCommandFeet
	case GiantInsectSpell:
		return InsectCommandFeet
	case SummonDragonSpell:
		return DragonCommandFeet
	case TruePolymorphSpell:
		return TrueCommandFeet
	case PlanarAllySpell, PlanarBindingSpell, SimulacrumSpell:
		return ServantCommandFeet
	}
	return 0
}

// SpokenOrder reports a spell whose creatures follow a spoken order, which costs no action.
func SpokenOrder(spell string) bool {
	return spell == FingerOfDeathSpell || spell == TruePolymorphSpell || spell == PlanarAllySpell || spell == PlanarBindingSpell || spell == SimulacrumSpell || spell == GiantInsectSpell || spell == SummonDragonSpell
}

// UndeadCommand reads the entry of the command to the creatures of one spell: "attack" for Animate Dead's, "create-undead:attack" for Create
// Undead's, "animate-objects:attack" for Animate Objects', and so on.
func UndeadCommand(entry string) (spell, command string, ok bool) {
	spell, command, named := strings.Cut(entry, ":")
	if !named {
		spell, command = AnimateDeadSpell, entry
	}
	return spell, command, CommandFeet(spell) > 0 && (named == (spell != AnimateDeadSpell)) && (command == SummonCommandAttack || command == SummonCommandDodge)
}
