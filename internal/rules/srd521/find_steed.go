package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Find Steed (SRD 5.2.1 PDF pp. 130-131 and, for Faithful Steed, p. 55;
// adapted, see Attribution; docs/summons.md). The steed is a summon bound to
// its caster, with the Otherworldly Steed stat block at the slot the cast
// spent.
const (
	FindSteedSpell = "find-steed"
	SteedKind      = "otherworldly-steed"
	// SteedRevision pins the stat block in steedBlock.
	SteedRevision = "otherworldly-steed-1"

	// SteedSceneKey and SteedSceneProfile name the GM's trusted ruling, in the
	// caster's stats, of the spaces and creatures around the caster and the
	// steed.
	SteedSceneKey     = "srd521_steed_scene"
	SteedSceneProfile = "steed-scene-v1"

	SteedRangeFeet    = 30
	SteedBonusFeet    = 60
	SteedTouchFeet    = 5
	SteedLifeBondFeet = 5

	// CohortSteedNew starts a choice that summons a different steed from the
	// one that disappeared; CohortSteedFaithful starts Faithful Steed's cast
	// without a slot; CohortSteedBonus uses the steed's Bonus Action.
	CohortSteedNew      = "new-"
	CohortSteedFaithful = "faithful-"
	CohortSteedBonus    = "steed-bonus"
)

// steedTypes are the creature types the caster chooses from.
var steedTypes = []string{"celestial", "fey", "fiend"}

// ParseSteedCast splits a casting choice into the creature type, whether a
// different steed is wanted and whether it is Faithful Steed's free cast.
func ParseSteedCast(choice string) (creatureType string, different, faithful, ok bool) {
	rest, faithful := strings.CutPrefix(choice, CohortSteedFaithful)
	rest, different = strings.CutPrefix(rest, CohortSteedNew)
	return rest, different, faithful, slices.Contains(steedTypes, rest)
}

// FaithfulSteedChoice reports Faithful Steed's cast without a slot.
func FaithfulSteedChoice(choice string) bool {
	_, _, faithful, ok := ParseSteedCast(choice)
	return ok && faithful
}

// SteedChoices lists the casts and the steed's Bonus Action.
func SteedChoices() []SpellChoice {
	var out []SpellChoice
	for _, free := range []string{"", CohortSteedFaithful} {
		for _, different := range []string{"", CohortSteedNew} {
			for _, t := range steedTypes {
				label := strings.ToUpper(t[:1]) + t[1:] + " steed"
				if different != "" {
					label += " (a different one)"
				}
				if free != "" {
					label = "Faithful Steed, no slot: " + label
				}
				out = append(out, SpellChoice{ID: free + different + t, Label: label, Slotless: free != ""})
			}
		}
	}
	return append(out, SpellChoice{ID: CohortSteedBonus, Label: "Use your steed's Bonus Action (once per Long Rest; no slot)", Slotless: true})
}

var findSteedSpells = []CohortSpell{{ID: FindSteedSpell, Label: "Find Steed", Level: 2, Casting: CastingAction, RangeFeet: SteedRangeFeet, Somatic: true}}

// FaithfulSteedAccessReason is why Faithful Steed's free cast is not
// available, or "".
func FaithfulSteedAccessReason(b *Build, level int, spell CohortSpell, slot int) string {
	switch {
	case spell.ID != FindSteedSpell || !isPaladinCaster(b) || level < FaithfulSteedLevel:
		return "Faithful Steed casts only Find Steed, from Paladin level 5."
	case slot != 0:
		return "Faithful Steed spends no spell slot."
	case b.Features.FaithfulSteedSpent != 0:
		return "You have used Faithful Steed since your last Long Rest."
	}
	return ""
}

// SteedScene is the GM's ruling around the caster and the steed. Space is an
// unoccupied space the caster can see, for a casting. Step is where Fey Step
// takes the steed: its distance from the steed and then from the caster.
// Creatures are what the steed can see, at their distance from it.
type SteedScene struct {
	Space     *FamiliarSpace
	Step      *SteedStep
	Creatures []SteedSighted
}

type SteedStep struct {
	Feet, CasterFeet int
	Unoccupied       bool
}

type SteedSighted struct {
	ID    string
	Feet  int
	Sight bool
}

// Legal reports a Fey Step destination within 60 feet.
func (s *SteedStep) Legal() bool {
	return s != nil && s.Unoccupied && s.Feet >= 0 && s.Feet <= SteedBonusFeet && s.CasterFeet >= 0
}

// Sighted reports a creature the steed can see within feet of it.
func (s SteedScene) Sighted(id string, feet int) bool {
	return slices.ContainsFunc(s.Creatures, func(c SteedSighted) bool { return c.ID == id && c.Sight && c.Feet >= 0 && c.Feet <= feet })
}

// NewSteed is the bond a cast makes at the spent slot level, with the
// caster's spell attack bonus and save DC.
func NewSteed(creatureType, caster, cast string, slot, attackBonus, saveDC int) (Summon, Monster, error) {
	s := Summon{Profile: SummonProfile, Kind: SteedKind, Version: SteedRevision, Source: FindSteedSpell, CasterID: caster, CastID: cast, Type: creatureType, Slot: slot, AttackBonus: attackBonus, SaveDC: saveDC}
	if err := s.Validate(); err != nil {
		return Summon{}, Monster{}, err
	}
	m, err := s.Record()
	return s, m, err
}

// Steed reports a Find Steed bond.
func (s Summon) Steed() bool { return s.Source == FindSteedSpell }

// SteedBonusAction is the one Bonus Action of the steed's creature type.
func (s Summon) SteedBonusAction() SteedBonus { return steedBlock().BonusActions[s.Type] }

// steedRecord is the Otherworldly Steed at the bond's slot level.
func steedRecord(s Summon) (Monster, error) {
	if s.Version != SteedRevision || s.Kind != SteedKind || s.Slot < 2 || s.Slot > 9 || !slices.Contains(steedTypes, s.Type) {
		return Monster{}, fmt.Errorf("unsupported summon")
	}
	b := steedBlock()
	speeds := map[string]int{"walk": b.WalkFeet}
	if s.Slot >= b.FlyMinLevel {
		speeds["fly"] = b.FlyFeet
	}
	return Monster{ID: SteedKind, Name: b.Name, Sizes: []string{b.Size}, Type: s.Type, Alignment: b.Alignment,
		AC: b.AC.Base + b.AC.PerSpellLevel*s.Slot, HP: MonsterHP{Average: b.HP.Base + b.HP.PerSpellLevel*s.Slot},
		Initiative: MonsterInitiative{Modifier: b.Abilities["dexterity"].Modifier}, Speeds: speeds, Abilities: b.Abilities, Senses: b.Senses}, nil
}

// resolveSteedSlam is Otherworldly Slam: the caster's spell attack, 1d8 plus
// the slot level, of the type the steed's creature type gives.
func resolveSteedSlam(s Summon, armorClass int, target IncomingAttack, dice Dice) (*AttackReceipt, error) {
	m, err := s.Record()
	if err != nil {
		return nil, err
	}
	if armorClass < 1 || dice == nil {
		return nil, fmt.Errorf("a steed attack needs an actual target")
	}
	slam := steedBlock().Slam
	r, err := resolveAttackRoll("srd-5.2.1", "Otherworldly Slam", derived(term("Otherworldly Slam (your spell attack)", s.AttackBonus, "spells/"+FindSteedSpell)), s.Slot, slam.DieSides, slam.DamageByType[s.Type], armorClass, target, dice)
	if err != nil {
		return nil, err
	}
	r.SourceIDs = targetSources(r, m.ID)
	return r, nil
}
