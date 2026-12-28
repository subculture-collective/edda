package srd521

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The Channel Divinity effects a Cleric and Paladin play (SRD 5.2.1
// PDF pp. 37, 40 and 55; adapted, see Attribution). Each spends one use of the
// class's pool. The Holy Symbol that most of them present has to be carried
// (PresentsSymbol).
const (
	// ChannelReceiptKind labels the receipt.
	ChannelReceiptKind = "channel-divinity"

	// Divine Spark's choices.
	SparkHeal     = "heal"
	SparkNecrotic = "necrotic"
	SparkRadiant  = "radiant"

	// FrightenedMinute is how long the fear of Turn Undead and Abjure Foes
	// lasts in rounds: one minute.
	ChannelFearRounds = EncounterRoundsPerMinute
)

// ChannelFearSource is the source of the conditions Turn Undead gives, and
// AbjureFoesSource of the Frightened condition Abjure Foes gives.
const (
	TurnUndeadConditionSource = turnUndeadSource
	AbjureFoesConditionSource = abjureFoesSource
	TurnUndeadSpell           = "turn-undead"
	AbjureFoesSpell           = "abjure-foes"
	DivineSenseTypeCelestial  = "celestial"
	DivineSenseTypeFiend      = "fiend"
	DivineSenseTypeUndead     = "undead"
)

// DivineSenseTypes are the creature types Divine Sense locates.
var DivineSenseTypes = []string{DivineSenseTypeCelestial, DivineSenseTypeFiend, DivineSenseTypeUndead}

// ChannelResult is what one effect did to one creature. A creature's Hit
// Points are never disclosed here: Healing and Damage are the amounts the
// effect dealt.
type ChannelResult struct {
	TargetID string `json:"target_id"`
	Target   string `json:"target"`
	Outcome  string `json:"outcome"`
	Healing  int    `json:"healing,omitempty"`
	Damage   int    `json:"damage,omitempty"`
	// Saved is the creature's saving throw: true succeeded, false failed, nil
	// no save.
	Saved *bool `json:"saved,omitempty"`
	// Type and DistanceFeet are what Divine Sense located.
	Type         string `json:"type,omitempty"`
	DistanceFeet *int   `json:"distance_feet,omitempty"`
}

// ChannelReceipt records one Channel Divinity use.
type ChannelReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	// Effect is the entry's effect (divine-spark, turn-undead, ...); Mode is
	// Divine Spark's choice.
	Effect     string `json:"effect"`
	Mode       string `json:"mode,omitempty"`
	UsesBefore int    `json:"uses_before"`
	UsesAfter  int    `json:"uses_after"`
	// Dice are the rolled faces and Total the sum with any modifier.
	Dice    []int           `json:"dice,omitempty"`
	Total   int             `json:"total,omitempty"`
	Results []ChannelResult `json:"results"`
	// Note says what the effect does not track.
	Note      string   `json:"note,omitempty"`
	SourceIDs []string `json:"source_ids"`
}

// TurnUndeadSear reports a Turn Undead entry that also uses Sear Undead:
// "turn-undead:sear".
func TurnUndeadSear(entry string) bool { return entry == ChannelTurnUndead+":"+SearUndeadOption }

// TurnUndeadEntryValid reports the plain Turn Undead entry or the Sear Undead
// one.
func TurnUndeadEntryValid(entry string) bool {
	return entry == ChannelTurnUndead || TurnUndeadSear(entry)
}

// SparkMode reads a Divine Spark entry such as "divine-spark:heal".
func SparkMode(entry string) (string, bool) {
	base, mode, found := strings.Cut(entry, ":")
	if !found || base != ChannelDivineSpark || !slices.Contains([]string{SparkHeal, SparkNecrotic, SparkRadiant}, mode) {
		return "", false
	}
	return mode, true
}

// ResolveDivineSpark rolls Divine Spark's d8s, the Cleric's level setting how
// many, and adds the Wisdom modifier (PDF p. 37). The total is never below 0.
func ResolveDivineSpark(level, wisdom int, dice Dice) ([]int, int, error) {
	rolls, total, err := RollCohortDice(DivineSparkDice(level), 8, dice)
	if err != nil {
		return nil, 0, err
	}
	return rolls, max(0, total+wisdom), nil
}

// SparkDamage is the damage a Divine Spark save leaves: all of it on a failed
// save and half, rounded down, on a success.
func SparkDamage(total int, saved bool) int {
	if saved {
		return total / 2
	}
	return total
}

// ChannelTargetCount is how many creatures Abjure Foes affects: the Charisma
// modifier, at least one.
func ChannelTargetCount(charisma int) int { return max(1, charisma) }

// ChannelSaveDC is the save DC of the class's Channel Divinity effects: 8 plus
// the Proficiency Bonus plus the spellcasting ability modifier, Wisdom for the
// Cleric and Charisma for the Paladin.
func ChannelSaveDC(sheet *CharacterSheet, ability string) int {
	return 8 + sheet.Proficiency.Value + sheet.Abilities[ability].Modifier.Value + SpellDCBonus(sheet)
}

// IsDivineSenseType reports a creature type Divine Sense locates.
func IsDivineSenseType(creatureType string) bool {
	return slices.Contains(DivineSenseTypes, creatureType)
}

// IsUndead reports the Undead creature type Turn Undead affects.
func IsUndead(creatureType string) bool { return creatureType == DivineSenseTypeUndead }

// BloodiedAtOrBelowHalf reports a creature at half its maximum Hit Points or
// fewer, which is Bloodied (PDF p. 40).
func BloodiedAtOrBelowHalf(hp, maxHP int) bool { return maxHP > 0 && hp >= 0 && hp*2 <= maxHP }

// PreserveAllocation is one creature's share of Preserve Life.
type PreserveAllocation struct {
	ID     string
	Amount int
}

// ParsePreserveEntry reads "preserve-life:<id>=<n>,<id>=<n>": each creature at
// most once, each amount a positive whole number.
func ParsePreserveEntry(entry string) ([]PreserveAllocation, error) {
	base, list, found := strings.Cut(entry, ":")
	if !found || base != ChannelPreserve || list == "" {
		return nil, fmt.Errorf("Preserve Life names each creature and the Hit Points it gets: preserve-life:<creature>=<points>,...")
	}
	var out []PreserveAllocation
	for _, part := range strings.Split(list, ",") {
		id, amount, ok := strings.Cut(part, "=")
		n, err := strconv.Atoi(amount)
		if !ok || id == "" || err != nil || n < 1 || strconv.Itoa(n) != amount {
			return nil, fmt.Errorf("Preserve Life names each creature and the Hit Points it gets: preserve-life:<creature>=<points>,...")
		}
		if slices.ContainsFunc(out, func(a PreserveAllocation) bool { return a.ID == id }) {
			return nil, fmt.Errorf("Preserve Life gives each creature one share")
		}
		out = append(out, PreserveAllocation{id, n})
	}
	return out, nil
}

// PreserveHealing is the Hit Points a share of Preserve Life restores to a
// creature: it may not exceed half the creature's maximum, and a creature
// already above half has no share (PDF p. 40). The creature's Hit Points are
// not raised past its maximum.
func PreserveHealing(hp, maxHP, share int) (int, error) {
	switch {
	case !BloodiedAtOrBelowHalf(hp, maxHP):
		return 0, fmt.Errorf("only a Bloodied creature (at half its Hit Points or fewer) can be healed")
	case share > maxHP/2:
		return 0, fmt.Errorf("a share can't exceed half the creature's maximum Hit Points")
	}
	return min(share, maxHP-hp), nil
}

// ChannelPreserveWithin reports whether the allocations stay within the pool.
func ChannelPreserveWithin(level int, allocations []PreserveAllocation) bool {
	total := 0
	for _, a := range allocations {
		total += a.Amount
	}
	return total >= 1 && total <= PreserveLifePool(level)
}

// ChannelUnavailableReason explains why a sheet can't use an effect at all,
// or "".
func ChannelUnavailableReason(sheet *CharacterSheet, entry string) string {
	class := ChannelEntryClass(entry)
	level := fixtureClassLevel(sheet, class)
	switch {
	case class == "":
		return "Choose a Channel Divinity effect."
	case level == 0 || !HasFeature(sheet, FeatureChannelDivinity):
		return "Channel Divinity needs a " + strings.ToUpper(class[:1]) + class[1:] + "."
	case ChannelDivinityLeft(sheet) < 1 && !ChannelFree(entry):
		return "You have no Channel Divinity use left. A Short Rest regains one and a Long Rest all of them."
	}
	switch ChannelEntryBase(entry) {
	case ChannelDivineSense:
		switch {
		case level < DivineSenseLevel:
			return fmt.Sprintf("Divine Sense needs Paladin level %d.", DivineSenseLevel)
		case entry != ChannelDivineSense && entry != DivineSenseLook:
			return "Choose divine-sense or divine-sense:look."
		}
	case ChannelSacredWeapon:
		if !HasFeature(sheet, FeatureSacredWeapon) {
			return "Sacred Weapon needs the Oath of Devotion."
		}
		if _, ok := SacredWeaponItem(entry); !ok {
			return "Choose sacred-weapon:<weapon item id>."
		}
	case ChannelAbjureFoes:
		if level < AbjureFoesLevel {
			return fmt.Sprintf("Abjure Foes needs Paladin level %d.", AbjureFoesLevel)
		}
	case ChannelDivineSpark, ChannelTurnUndead:
		if ChannelEntryBase(entry) == ChannelTurnUndead && !TurnUndeadEntryValid(entry) {
			return "Choose turn-undead or turn-undead:sear."
		}
		if TurnUndeadSear(entry) && level < SearUndeadLevel {
			return fmt.Sprintf("Sear Undead needs Cleric level %d.", SearUndeadLevel)
		}
		if level < ClericChannelDivinityLevel {
			return fmt.Sprintf("%s needs Cleric level %d.", map[string]string{ChannelDivineSpark: "Divine Spark", ChannelTurnUndead: "Turn Undead"}[ChannelEntryBase(entry)], ClericChannelDivinityLevel)
		}
	case ChannelPreserve:
		if !HasFeature(sheet, "preserve-life") {
			return "Preserve Life needs the Life Domain."
		}
	}
	return ""
}

// ChannelBonusAction says what an effect costs: a Bonus Action for Divine
// Sense, otherwise a Magic action.
func ChannelBonusAction(entry string) bool { return entry == ChannelDivineSense }

// ChannelFree reports the entries that spend neither a use nor an action: looking
// again with a live Divine Sense, and ending a Sacred Weapon.
func ChannelFree(entry string) bool { return entry == DivineSenseLook || entry == SacredWeaponEnd }

// PresentsSymbol says whether an effect has the character present its Holy Symbol, and
// whether a weapon serves instead, as for Abjure Foes.
func PresentsSymbol(entry string) (symbol, weapon bool) {
	switch ChannelEntryBase(entry) {
	case ChannelDivineSpark, ChannelTurnUndead, ChannelPreserve:
		return true, false
	case ChannelAbjureFoes:
		return true, true
	}
	return false, false
}
