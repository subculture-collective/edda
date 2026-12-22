package srd521

import "fmt"

// Channel Divinity for the isolated Cleric and Paladin fixtures (SRD 5.2.1 PDF
// pp. 36-40 and 53-57; adapted, see Attribution). One pool is shared by every
// class effect, and each effect spends one use. They run only on the entitled
// class feature fixtures and grant no class eligibility or production access.
const (
	// ClericChannelDivinityLevel is the Cleric level that gives the pool.
	ClericChannelDivinityLevel = 2

	FeatureDivineSpark = "divine-spark"
	FeatureTurnUndead  = "turn-undead"
	FeatureSearUndead  = "sear-undead"

	// SearUndeadOption is the Turn Undead entry's option that adds Sear Undead.
	SearUndeadOption = "sear"

	// SearUndeadLevel is the Cleric level that adds Wisdom-modifier d8 Radiant
	// damage to Turn Undead.
	SearUndeadLevel = 5

	// ChannelDivinityFeet is the reach of Divine Spark, Turn Undead and Preserve
	// Life; Divine Sense and Abjure Foes use their own (DivineSenseFeet,
	// AbjureFoesFeet).
	DivineSparkFeet = 30
	TurnUndeadFeet  = 30
	PreserveFeet    = 30
	DivineSenseFeet = 60
	AbjureFoesFeet  = 60

	// Channel Divinity entries of the shared encounter action. A Divine Spark
	// entry is "divine-spark:heal" or "divine-spark:necrotic" or
	// "divine-spark:radiant", then the target.
	ChannelDivineSense = "divine-sense"
	ChannelAbjureFoes  = "abjure-foes"
	ChannelDivineSpark = "divine-spark"
	ChannelTurnUndead  = "turn-undead"
	ChannelPreserve    = "preserve-life"

	// AbjureFoesLevel and DivineSenseLevel are the Paladin levels of those
	// effects.
	AbjureFoesLevel  = 9
	DivineSenseLevel = 3

	// PreserveLifePerLevel is the Preserve Life pool's points per Cleric level.
	PreserveLifePerLevel = 5

	channelDivinitySrcPrefix = subclassCatalogue + "feature/"
	clericChannelSource      = channelDivinitySrcPrefix + "cleric/channel-divinity"
	divineSparkSource        = channelDivinitySrcPrefix + "cleric/divine-spark"
	turnUndeadSource         = channelDivinitySrcPrefix + "cleric/turn-undead"
	searUndeadSource         = channelDivinitySrcPrefix + "cleric/sear-undead"
	divineSenseSource        = channelDivinitySrcPrefix + "paladin/channel-divinity"
	abjureFoesSource         = channelDivinitySrcPrefix + "paladin/abjure-foes"
)

// ClericChannelDivinityUses is the Cleric's Channel Divinity uses at a class
// level: none at 1, two from 2, three from 6, four from 18 (PDF p. 36).
func ClericChannelDivinityUses(level int) int {
	switch {
	case level < ClericChannelDivinityLevel:
		return 0
	case level < 6:
		return 2
	case level < 18:
		return 3
	}
	return 4
}

// ChannelDivinityCapacity is the pool of a class fixture at level, or 0 for a
// class with none.
func ChannelDivinityCapacity(class string, level int) int {
	switch class {
	case "cleric":
		return ClericChannelDivinityUses(level)
	case "paladin":
		return ChannelDivinityUses(level)
	}
	return 0
}

// ChannelDivinityLeft is the uses the sheet's pool has left, or 0 without one.
func ChannelDivinityLeft(sheet *CharacterSheet) int {
	if sheet == nil {
		return 0
	}
	for _, r := range sheet.Resources {
		if r.ID == FeatureChannelDivinity {
			return r.Current
		}
	}
	return 0
}

// SpendChannelDivinity spends one use from the build's ledger, or refuses
// when the sheet's pool is empty. The build must be the one the sheet came
// from.
func SpendChannelDivinity(b *Build, sheet *CharacterSheet) error {
	if b == nil || b.Features == nil || !HasFeature(sheet, FeatureChannelDivinity) {
		return fmt.Errorf("Channel Divinity needs the isolated Cleric or Paladin.")
	}
	if ChannelDivinityLeft(sheet) < 1 {
		return fmt.Errorf("You have no Channel Divinity use left; a Short Rest regains one and a Long Rest all of them.")
	}
	b.Features.ChannelDivinitySpent++
	return nil
}

// ClericCapabilities adds the Cleric fixture's capability rows.
func clericCapabilities(level int, add func(int, string, string, string)) {
	add(ClericChannelDivinityLevel, FeatureChannelDivinity, "Channel Divinity (a shared pool of uses: Divine Spark, Turn Undead and your domain's effects)", clericChannelSource)
	add(ClericChannelDivinityLevel, FeatureDivineSpark, "Divine Spark (Magic action; Channel Divinity: heal or damage another creature)", divineSparkSource)
	add(ClericChannelDivinityLevel, FeatureTurnUndead, "Turn Undead (Magic action; Channel Divinity)", turnUndeadSource)
	add(SearUndeadLevel, FeatureSearUndead, "Sear Undead (Turn Undead also deals Radiant damage)", searUndeadSource)
	clericCastingCapabilities(level, add)
}

// DivineSparkDice is the number of d8 Divine Spark rolls: 1, 2 from level 7,
// 3 from 13 and 4 from 18 (PDF p. 37).
func DivineSparkDice(level int) int {
	switch {
	case level >= 18:
		return 4
	case level >= 13:
		return 3
	case level >= 7:
		return 2
	}
	return 1
}

// SearUndeadDice is the number of d8 Sear Undead rolls for a Wisdom modifier:
// that modifier, at least 1.
func SearUndeadDice(wisdom int) int { return max(1, wisdom) }

// PreserveLifePool is the Preserve Life pool in Hit Points: five per Cleric
// level.
func PreserveLifePool(level int) int { return PreserveLifePerLevel * level }

// ChannelSpellDC is the Channel Divinity save DC: the Cleric's spell save DC,
// 8 plus Proficiency Bonus plus Wisdom.
func ChannelSpellDC(sheet *CharacterSheet) int {
	return 8 + sheet.Proficiency.Value + sheet.Abilities["wisdom"].Modifier.Value
}

// IsChannelSubclass reports a subclass the Cleric or Paladin fixture may
// record: the Life Domain or the Oath of Devotion.
func IsChannelSubclass(class, subclass string) bool {
	return (class == "cleric" && subclass == LifeDomain) || (class == "paladin" && subclass == OathOfDevotion)
}

const (
	LifeDomain     = "life-domain"
	OathOfDevotion = "oath-of-devotion"
)

// ChannelEntryClass is the class whose fixture an entry belongs to.
func ChannelEntryClass(entry string) string {
	switch ChannelEntryBase(entry) {
	case ChannelDivineSense, ChannelAbjureFoes, ChannelSacredWeapon:
		return "paladin"
	case ChannelDivineSpark, ChannelTurnUndead, ChannelPreserve:
		return "cleric"
	}
	return ""
}

// ChannelEntryBase is the effect an entry names, before its first colon.
func ChannelEntryBase(entry string) string {
	for i := 0; i < len(entry); i++ {
		if entry[i] == ':' {
			return entry[:i]
		}
	}
	return entry
}

// channelSubclassPlayable are the subclass features with an action or effect
// the fixtures play; the rest are recorded but have no activation.
var channelSubclassPlayable = map[string]bool{"disciple-of-life": true, "preserve-life": true, "blessed-healer": true, "supreme-healing": true, "aura-of-devotion": true, "holy-nimbus": true, FeatureSacredWeapon: true, FeatureSmiteOfProtection: true}

// projectChannelSubclass adds the chosen Life Domain's or Oath of Devotion's
// capability rows at the class's own level.
func projectChannelSubclass(sheet *CharacterSheet, class string, level int, f *FeatureFixture) {
	if !IsChannelSubclass(class, f.Subclass) {
		return
	}
	subclass, ok := classSubclass(class)
	if !ok || subclass.ID != f.Subclass {
		return
	}
	sheet.Capabilities = append(sheet.Capabilities, Capability{subclass.ID, subclass.Name, subclass.SourceID(), false})
	for _, feature := range subclass.FeaturesAt(level) {
		sheet.Capabilities = append(sheet.Capabilities, Capability{feature.ID, feature.Name, subclass.FeatureSourceID(feature.ID), channelSubclassPlayable[feature.ID]})
	}
}
