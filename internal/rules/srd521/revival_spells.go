package srd521

import (
	"errors"
	"slices"
)

// Mass Heal, Regenerate, Resurrection and True Resurrection (SRD 5.2.1 PDF pp.
// 141 and 155-156, 173; adapted, see Attribution): the high-level healing and
// revival spells of the Bard, Cleric and Druid lists.
const (
	// MassHealSpell is a level 9 Action, range 60 feet. MassHealPool Hit Points
	// are shared among the creatures chosen.
	MassHealSpell = "mass-heal"
	MassHealPool  = 700
	massHealEnds  = prefix + "spells/mass-heal"

	// RegenerateSpell is a level 7 1 minute casting, touch, for 1 hour. After
	// its first healing the target regains 1 Hit Point each round.
	RegenerateSpell   = "regenerate"
	RegenerateSeconds = 3600
	// RegenerateKey holds a live Regenerate, in a character's stats or an NPC's
	// properties. The campaign clock and the turn start both read it.
	RegenerateKey = "srd521_regenerate"

	// ResurrectionSpell and TrueResurrectionSpell are 1 hour castings, touch,
	// that return a creature with all its Hit Points.
	ResurrectionSpell          = "resurrection"
	TrueResurrectionSpell      = "true-resurrection"
	ResurrectionMaxSeconds     = 100 * 365 * 86400
	TrueResurrectionMaxSeconds = 200 * 365 * 86400
	// ResurrectionTaxSeconds is the age of a death from which Resurrection
	// strains its caster. ResurrectionStrainKey holds that until its Long Rest.
	ResurrectionTaxSeconds       = 365 * 86400
	ResurrectionDiamondMinGP     = 1000
	TrueResurrectionDiamondMinGP = 25000
	ResurrectionStrainKey        = "srd521_resurrection_strain"
)

// ResurrectionStrain is what a Resurrection of the long dead left on its caster.
type ResurrectionStrain struct {
	CastID string `json:"cast_id"`
}

// applyStrain tells the sheet that such a Resurrection strains the character.
func applyStrain(sheet *CharacterSheet, stats []byte) error {
	var strain ResurrectionStrain
	found, err := strictKey(stats, ResurrectionStrainKey, &strain)
	if err == nil && found && strain.CastID == "" {
		err = errors.New("invalid Resurrection strain")
	}
	if found {
		sheet.Strain = "Raising a creature dead a year or longer strained you: until you finish a Long Rest you can't cast spells and have Disadvantage on every D20 Test."
	}
	return err
}

// strained is the strain as a reason for Disadvantage on every D20 Test.
func (s *CharacterSheet) strained() []string {
	if s == nil || s.Strain == "" {
		return nil
	}
	return []string{"the strain of Resurrection"}
}

// RegenerateRecord is one live Regenerate. PaidAt is the campaign second its
// healing has been given up to. MaxHP is an NPC's maximum, which its row does
// not hold.
type RegenerateRecord struct {
	CastID string `json:"cast_id"`
	EndsAt int    `json:"ends_at"`
	PaidAt int    `json:"paid_at"`
	MaxHP  int    `json:"max_hp,omitempty"`
}

// IsRevivalSpell reports Resurrection, True Resurrection or Reincarnate.
func IsRevivalSpell(id string) bool {
	return id == ResurrectionSpell || id == TrueResurrectionSpell || id == ReincarnateSpell
}

// IsRestorationSpell reports one of this file's four spells or Reincarnate.
func IsRestorationSpell(id string) bool {
	return id == MassHealSpell || id == RegenerateSpell || IsRevivalSpell(id)
}

// RegenerateRoll is Regenerate's first healing: 4d8 + 15, with no
// spellcasting modifier and nothing more from a higher slot.
func RegenerateRoll(dice Dice) ([]int, int, error) {
	rolls, total, err := RollCohortDice(4, 8, dice)
	return rolls, total + 15, err
}

// DeadSeconds is how long the creature whose stats or properties these are has
// been dead at campaign second now, and whether its death is recorded.
func DeadSeconds(data []byte, now int) (int, bool) {
	var death DeathRecord
	found, err := strictKey(data, DeathRecordKey, &death)
	if !found || err != nil || death.Profile != deathRecordProfile || death.DiedAt < 0 || death.DiedAt > now {
		return 0, false
	}
	return now - death.DiedAt, true
}

// LeftNoBody reports a creature that is dust, or whose body walks as a Zombie: no
// spell raises its remains.
func LeftNoBody(data []byte) bool {
	var death DeathRecord
	found, err := strictKey(data, DeathRecordKey, &death)
	return found && err == nil && bodiless(death.Cause)
}

func bodiless(cause string) bool { return cause == DeathByDust || cause == DeathRisen }

// Resurrectable reports whether spell can return the creature whose stats or
// properties these are at campaign second now. It needs a recorded death that
// was not from old age and the GM's ruling that the spirit is willing.
// Resurrection also needs a body and a creature that was not Undead; True
// Resurrection needs neither. Unlike Raise Dead, both restore missing parts.
func Resurrectable(data []byte, now int, spell string) bool {
	var death DeathRecord
	if found, err := strictKey(data, DeathRecordKey, &death); !found || err != nil {
		return false
	}
	var reposes []ReposeInterval
	if _, err := strictKey(data, "srd521_gentle_repose", &reposes); err != nil {
		return false
	}
	var facts Resurrection
	if found, err := strictKey(data, ResurrectionKey, &facts); !found || err != nil || facts.Profile != resurrectionProfile || facts.UndeadAtDeath == nil || facts.SpiritWilling == nil || facts.VitalParts == nil {
		return false
	}
	limit, cause := ResurrectionMaxSeconds, slices.Contains(revivableCauses, death.Cause) && !*facts.UndeadAtDeath
	if spell == TrueResurrectionSpell {
		limit, cause = TrueResurrectionMaxSeconds, slices.Contains(revivableCauses, death.Cause) || bodiless(death.Cause)
	}
	return cause && *facts.SpiritWilling && death.Profile == deathRecordProfile && death.DiedAt >= 0 && death.DiedAt <= now && RevivalElapsed(death.DiedAt, now, reposes) <= limit
}

func init() {
	cohortSpells = append(cohortSpells,
		CohortSpell{ID: MassHealSpell, Label: "Mass Heal", Level: 9, Casting: CastingAction, RangeFeet: 60, Somatic: true},
		CohortSpell{ID: RegenerateSpell, Label: "Regenerate", Level: 7, Casting: CastingMinute, RangeFeet: 5, Somatic: true, MaterialText: "a prayer wheel"},
		CohortSpell{ID: ResurrectionSpell, Label: "Resurrection", Level: 7, Casting: CastingHour, RangeFeet: 5, Somatic: true, MaterialText: "a diamond worth 1,000+ GP, consumed", Costly: true},
		CohortSpell{ID: TrueResurrectionSpell, Label: "True Resurrection", Level: 9, Casting: CastingHour, RangeFeet: 5, Somatic: true, MaterialText: "diamonds worth 25,000+ GP, consumed", Costly: true},
	)
	endingEffects[massHealEnds] = []string{ConditionBlinded, ConditionDeafened, ConditionPoisoned}
	endingEffects[SourceID(ResurrectionSpell)] = []string{ConditionPoisoned}
	endingEffects[SourceID(TrueResurrectionSpell)] = []string{ConditionPoisoned}
}
