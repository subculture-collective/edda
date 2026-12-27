package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The isolated class feature fixtures (SRD 5.2.1 PDF pp. 28-30 and 51;
// adapted, see Attribution): an explicitly entitled level 2, 7 or 18
// Barbarian and level 7 Monk. They exist to play Danger Sense, Feral Instinct,
// Evasion, Rage, Reckless Attack, Primal Knowledge, Instinctive Pounce, Brutal
// Strike, Indomitable Might, a chosen Berserker's Frenzy and the Short and
// Long Rests. They grant no other class feature and no
// production class admission.
const (
	FeatureDangerSense   = "danger-sense"
	FeatureFeralInstinct = "feral-instinct"
	FeatureEvasion       = "evasion"
	// FeatureRage is Rage's entry, extension and ending only (rage.go).
	FeatureRage = "rage"
	// FeatureIndomitableMight is the level 18 Barbarian feature.
	FeatureIndomitableMight = "indomitable-might"
	// FeatureRecklessAttack is the level 2 Barbarian feature (reckless.go).
	FeatureRecklessAttack = "reckless-attack"
	// FeatureInstinctivePounce is the level 7 Barbarian feature (rage.go).
	FeatureInstinctivePounce = "instinctive-pounce"

	// FeatureFixtureProfile names the only stored builds that have them.
	FeatureFixtureProfile = "class-features-isolated-v1"

	featureScopeSuffix = "-features-isolated-fixture"
	// IsolatedArmorClassSource marks the Armor Class the entitlement binds.
	IsolatedArmorClassSource = "edda:fixture/isolated-armor-class"
)

// FeatureFixture is the isolated entitlement. With no ArmorClass, Armor Class
// is derived from the build's armor and Shield (featureArmorClass). A bound
// ArmorClass is used as it stands, except for a progressing Fighter, the
// Barbarian and the Warlock, who always derive theirs.
type FeatureFixture struct {
	PaladinStyle string `json:"paladin_style,omitempty"`
	// BlessedCantrips are the two Cleric cantrips of Blessed Warrior, and
	// BlessedCantripReplacedAt the Paladin level of the latest choice.
	BlessedCantrips          []string `json:"blessed_cantrips,omitempty"`
	BlessedCantripReplacedAt int      `json:"blessed_cantrip_replaced_at,omitempty"`
	ClassFeats
	FighterChoices   *FighterChoices   `json:"fighter_choices,omitempty"`
	BarbarianChoices *BarbarianChoices `json:"barbarian_choices,omitempty"`
	Profile          string            `json:"profile"`
	Entitled         bool              `json:"isolated_entitlement"`
	ArmorClass       int               `json:"armor_class,omitempty"`
	// DruidUnarmored derives ordinary armor class for an admitted Druid, rather than a hand-authored fixture AC.
	DruidUnarmored bool `json:"druid_unarmored,omitempty"`
	// RageSpent counts the Barbarian's expended Rage uses.
	RageSpent int `json:"rage_spent,omitempty"`
	// LastLongRest is the campaign second the last completed Long Rest
	// finished.
	LastLongRest *int `json:"last_long_rest,omitempty"`
	// Language is the language a Rogue knows besides Thieves’ Cant (rogue_choices.go).
	Language string `json:"language,omitempty"`
	// Subclass is the Barbarian's Path of the Berserker, the Bard's College of
	// Lore, the Sorcerer's Draconic Sorcery, the Wizard's Evoker, the Ranger's
	// Hunter, the Druid's Circle of the Land or the Rogue's Thief, chosen at level 3 or later, or
	// "".
	Subclass string `json:"subclass,omitempty"`
	// The spent counters of the Fighter, Bard, Cleric and Druid fixtures
	// (class_resources.go). SlotsSpent is the spent slots of levels 1 to 9.
	SecondWindSpent  int   `json:"second_wind_spent,omitempty"`
	ActionSurgeSpent int   `json:"action_surge_spent,omitempty"`
	IndomitableSpent int   `json:"indomitable_spent,omitempty"`
	InspirationSpent int   `json:"inspiration_spent,omitempty"`
	WildShapeSpent   int   `json:"wild_shape_spent,omitempty"`
	SlotsSpent       []int `json:"slots_spent,omitempty"`
	// LayOnHandsSpent counts the Paladin's spent Lay On Hands pool points
	// (paladin.go).
	LayOnHandsSpent int `json:"lay_on_hands_spent,omitempty"`
	// ChannelDivinitySpent counts the spent Channel Divinity uses of the Paladin
	// and the Cleric.
	ChannelDivinitySpent int `json:"channel_divinity_spent,omitempty"`
	// OathChannelSpent counts the Paladin's uses for a character that is also a
	// Cleric, whose own uses ChannelDivinitySpent then counts.
	OathChannelSpent int `json:"oath_channel_spent,omitempty"`
	// PaladinSmiteSpent and FaithfulSteedSpent are 1 once that slot-free cast
	// is used, until a Long Rest.
	PaladinSmiteSpent  int `json:"paladins_smite_spent,omitempty"`
	FaithfulSteedSpent int `json:"faithful_steed_spent,omitempty"`
	// PaladinPreparedRest is the LastLongRest at which the Paladin last
	// replaced a prepared spell.
	PaladinPreparedRest *int `json:"paladin_prepared_rest,omitempty"`
	// HolyNimbusSpent is 1 once the level 20 Oath of Devotion Paladin used its
	// Holy Nimbus since the last Long Rest or restoration, and HolyNimbusUntil
	// the campaign second the nimbus ends (holy_nimbus.go).
	HolyNimbusSpent int  `json:"holy_nimbus_spent,omitempty"`
	HolyNimbusUntil *int `json:"holy_nimbus_until,omitempty"`
	// DivineSenseUntil is the campaign second a Paladin's Divine Sense ends
	// (divine_sense.go).
	DivineSenseUntil *int `json:"divine_sense_until,omitempty"`
	// RelentlessUses counts Relentless Rage saving throws since the last
	// rest; each raises the next DC by 5. PersistentRageUsed says Persistent
	// Rage regained Rage uses since the last Long Rest.
	RelentlessUses     int  `json:"relentless_uses,omitempty"`
	PersistentRageUsed bool `json:"persistent_rage_used,omitempty"`
	// IntimidatingPresenceSpent is 1 once the level 14 Berserker used its
	// Intimidating Presence since the last Long Rest or Rage restoration
	// (intimidating_presence.go).
	IntimidatingPresenceSpent int `json:"intimidating_presence_spent,omitempty"`
	// The Sorcerer fixture's spent Sorcery Points and Innate Sorcery uses, and
	// the campaign second its active Innate Sorcery ends (arcane_fixtures.go).
	SorceryPointsSpent int  `json:"sorcery_points_spent,omitempty"`
	InnateSorcerySpent int  `json:"innate_sorcery_spent,omitempty"`
	InnateSorceryUntil *int `json:"innate_sorcery_until,omitempty"`
	// Metamagic is the Sorcerer's chosen options, RestorationSpent says
	// Sorcerous Restoration was used since the last Long Rest, ElementalAffinity
	// is the Draconic Sorcerer's chosen damage type, and DragonWingsSpent and
	// DragonWingsUntil are the wings' spent use and the campaign second they end
	// (sorcerer_features.go).
	SorcererTraining     bool     `json:"sorcerer_training,omitempty"`
	DraconicHP           bool     `json:"draconic_hp,omitempty"`
	Metamagic            []string `json:"metamagic,omitempty"`
	RestorationSpent     int      `json:"restoration_spent,omitempty"`
	ElementalAffinity    string   `json:"elemental_affinity,omitempty"`
	DragonCompanionSpent int      `json:"dragon_companion_spent,omitempty"`
	DragonWingsSpent     int      `json:"dragon_wings_spent,omitempty"`
	DragonWingsUntil     *int     `json:"dragon_wings_until,omitempty"`
	// LuckSpent is 1 once the Rogue's Stroke of Luck was used since the last
	// Short or Long Rest (rogue.go).
	LuckSpent int `json:"luck_spent,omitempty"`
	// WizardTraining marks a Wizard admitted with its first-class proficiencies.
	WizardTraining bool `json:"wizard_training,omitempty"`
	// Spellbook is the Wizard fixture's saved spells.
	Spellbook *WizardSpellbook `json:"spellbook,omitempty"`
	// CreatedSlots counts the Sorcerer's unexpended slots of levels 1 to 5
	// that Flexible Casting created; a Long Rest takes them away. The
	// Signature counters are the level 20 Wizard's spent free casts of its
	// first and second Signature Spell (arcane_casting.go).
	CreatedSlots         []int `json:"created_slots,omitempty"`
	SignatureFirstSpent  int   `json:"signature_first_spent,omitempty"`
	SignatureSecondSpent int   `json:"signature_second_spent,omitempty"`
	// BlessedStrikes is the level 7 or higher Cleric's recorded Blessed
	// Strikes option: "divine-strike" or "potent-spellcasting".
	BlessedStrikes string `json:"blessed_strikes,omitempty"`
	// HuntersPrey is the chosen Hunter's one Hunter's Prey option: "colossus-slayer"
	// or "horde-breaker" (hunter.go).
	HuntersPrey string `json:"hunters_prey,omitempty"`
	// TirelessSpent counts the level 10 Ranger's spent Tireless uses
	// (buff_state.go).
	TirelessSpent int `json:"tireless_spent,omitempty"`
	// NaturesVeilSpent counts the level 14 Ranger's spent Nature's Veil uses.
	NaturesVeilSpent int `json:"natures_veil_spent,omitempty"`
	// DefensiveTactics is the level 7 Hunter's one chosen option: "escape-the-horde"
	// or "multiattack-defense" (ranger_features.go).
	DefensiveTactics string `json:"defensive_tactics,omitempty"`
	// DeftLanguages are the two languages Deft Explorer gave the Ranger.
	DeftLanguages []string `json:"deft_languages,omitempty"`
	// LoreSkills are the three skills a College of Lore Bard of level 3 or
	// more chose for Bonus Proficiencies (bard_skills.go). They stay apart
	// from the build's other skills so each keeps its one source.
	LoreSkills []string `json:"lore_skills,omitempty"`
	// KnownForms are the Druid's known Wild Shape Beast forms, and WildShape
	// the form it took last (wild_shape.go).
	KnownForms []string        `json:"known_forms,omitempty"`
	WildShape  *WildShapeState `json:"wild_shape,omitempty"`
	// WildResurgenceSpent and NatureMagicianSpent are 1 once the Druid's
	// use-to-slot conversions were made since the last Long Rest
	// (wild_resurgence.go).
	WildResurgenceSpent int `json:"wild_resurgence_spent,omitempty"`
	NatureMagicianSpent int `json:"nature_magician_spent,omitempty"`
	// ElementalFury is the level 7 or higher Druid's recorded Elemental Fury
	// option: "potent-spellcasting" or "primal-strike" (elemental_fury.go).
	ElementalFury string `json:"elemental_fury,omitempty"`
	// NaturalRecoverySpent is 1 once the level 6 Circle of the Land Druid cast
	// a Circle spell without a slot since the last Long Rest (druid_circle.go).
	NaturalRecoverySpent int `json:"natural_recovery_spent,omitempty"`
	// NaturalRecoverySlotsSpent is 1 once the Druid recovered spell slots with
	// Natural Recovery on a Short Rest since the last Long Rest. It is apart
	// from NaturalRecoverySpent (druid_natural_recovery.go).
	NaturalRecoverySlotsSpent int `json:"natural_recovery_slots_spent,omitempty"`
	// ArcaneRecoverySpent records the Wizard's single use until Long Rest.
	ArcaneRecoverySpent int `json:"arcane_recovery_spent,omitempty"`
	// OverchannelSpent is 1 once the level 14 Evoker used Overchannel's free use
	// since the last Long Rest, and OverchannelRepeats counts the uses after it
	// (evoker_features.go).
	OverchannelSpent   int `json:"overchannel_spent,omitempty"`
	OverchannelRepeats int `json:"overchannel_repeats,omitempty"`
	// DivineInterventionSpent is 1 once the level 10 Cleric used Divine
	// Intervention since the last Long Rest (cleric_features.go).
	DivineInterventionSpent int `json:"divine_intervention_spent,omitempty"`
	// InterventionRests is how many more Long Rests a level 20 Cleric who cast Wish with
	// Divine Intervention finishes before it comes back (cleric_wish.go).
	InterventionRests int `json:"intervention_rests,omitempty"`
	// SpellsPreparedRest is the campaign second of the completed Long Rest after
	// which a Cleric last prepared its spells for it (cleric_prepare.go).
	SpellsPreparedRest *int `json:"spells_prepared_rest,omitempty"`
	// ClericCantripReplacedAt is the Cleric level at which it last replaced a
	// cantrip.
	ClericCantripReplacedAt int `json:"cleric_cantrip_replaced_at,omitempty"`
	// DruidCantripReplacedAt is the Druid level at which it last replaced a
	// cantrip, and DruidPreparedRest the campaign second of the completed Long
	// Rest after which it last replaced its prepared spells (druid_prepare.go).
	DruidCantripReplacedAt int  `json:"druid_cantrip_replaced_at,omitempty"`
	DruidPreparedRest      *int `json:"druid_prepared_rest,omitempty"`
	// DivineOrder is the Cleric's Divine Order, "protector" or "thaumaturge"
	// (cleric_features.go).
	DivineOrder string `json:"divine_order,omitempty"`
	// PrimalOrder is the Druid's Primal Order, "magician" or "warden"
	// (druid_casting.go).
	PrimalOrder string `json:"primal_order,omitempty"`
	// BardInstruments records the three first-class tool proficiencies.
	// Neither an equipment grant nor casting alone establishes training.
	BardInstruments []string `json:"bard_instruments,omitempty"`
	// BardCantripReplacedAt, BardSpellReplacedAt and BardDiscoveryReplacedAt are
	// the Bard level at which it last replaced a cantrip, a prepared spell and
	// a Magical Discoveries spell (bard_prepare.go).
	BardCantripReplacedAt   int `json:"bard_cantrip_replaced_at,omitempty"`
	BardSpellReplacedAt     int `json:"bard_spell_replaced_at,omitempty"`
	BardDiscoveryReplacedAt int `json:"bard_discovery_replaced_at,omitempty"`
	// SorcererCantripReplacedAt and SorcererSpellReplacedAt are the Sorcerer
	// level at which it last replaced a cantrip and a prepared spell
	// (sorcerer_prepare.go).
	SorcererCantripReplacedAt int `json:"sorcerer_cantrip_replaced_at,omitempty"`
	SorcererSpellReplacedAt   int `json:"sorcerer_spell_replaced_at,omitempty"`
	// Discoveries are the College of Lore Bard's two Magical Discoveries
	// spells from the Cleric, Druid and Wizard lists (bard_casting.go).
	Discoveries []string `json:"discoveries,omitempty"`
	// Land is the Circle of the Land Druid's chosen land, set as a Long Rest
	// finishes (druid_circle.go).
	Land string `json:"land,omitempty"`
	// Resilience is the Fiend Patron Warlock's Fiendish Resilience damage
	// type, chosen as a Short or Long Rest finishes (warlock_core.go).
	Resilience string `json:"resilience,omitempty"`
	// PactSlotsSpent counts the Warlock's spent Pact Magic slots, all of one
	// level. Invocations are its Eldritch Invocations ("armor-of-shadows",
	// "agonizing-blast:<cantrip>"), MysticArcanum its spells of levels 6, 7, 8
	// and 9 in order, and the Arcanum counters are 1 once that level's spell
	// was cast since the last Long Rest (warlock.go).
	PactSlotsSpent    int      `json:"pact_slots_spent,omitempty"`
	Invocations       []string `json:"invocations,omitempty"`
	MysticArcanum     []string `json:"mystic_arcanum,omitempty"`
	ArcanumSixSpent   int      `json:"arcanum_6_spent,omitempty"`
	ArcanumSevenSpent int      `json:"arcanum_7_spent,omitempty"`
	ArcanumEightSpent int      `json:"arcanum_8_spent,omitempty"`
	ArcanumNineSpent  int      `json:"arcanum_9_spent,omitempty"`
	// OwnLuckSpent counts the Fiend Patron Warlock's spent Dark One's Own
	// Luck uses (warlock.go).
	OwnLuckSpent int `json:"own_luck_spent,omitempty"`
	// MagicalCunningSpent is 1 once the Warlock performed Magical Cunning's
	// rite since the last Long Rest (warlock.go).
	MagicalCunningSpent int `json:"magical_cunning_spent,omitempty"`
	// HurlSpent is 1 once the Fiend Patron used Hurl Through Hell since the
	// last Long Rest or the Pact Magic slot that restored it (warlock_hurl.go).
	HurlSpent int `json:"hurl_spent,omitempty"`
	// The Warlock levels at which it last replaced an invocation, a cantrip
	// and a prepared spell: one of each per level gained (warlock_grants.go).
	InvocationReplacedAt int `json:"invocation_replaced_at,omitempty"`
	CantripReplacedAt    int `json:"cantrip_replaced_at,omitempty"`
	SpellReplacedAt      int `json:"spell_replaced_at,omitempty"`
	// ArcanumReplacedAt is the last own Warlock level at which a Mystic Arcanum was replaced. Replacing the spell does not restore its spent resource.
	ArcanumReplacedAt int `json:"arcanum_replaced_at,omitempty"`
	// PactWeapon is the weapon the Pact of the Blade bonds, and PactMagic says that
	// it is a magic weapon and not a conjured one (pact_blade.go).
	PactWeapon string `json:"pact_weapon,omitempty"`
	PactMagic  bool   `json:"pact_magic,omitempty"`
	// ContactPatronSpent is the once-per-Long-Rest own-patron casting.
	ContactPatronSpent int `json:"contact_patron_spent,omitempty"`
	// DepthsSpent is 1 once Gift of the Depths cast Water Breathing without a
	// slot since the last Long Rest, and ProtectorsSpent 1 once Gift of the
	// Protectors rescued a named creature since then (warlock_book.go).
	DepthsSpent     int `json:"depths_spent,omitempty"`
	ProtectorsSpent int `json:"protectors_spent,omitempty"`
	// BookGone is 1 once the Book of Shadows disappeared (its Warlock died) and
	// no other was conjured since. BookNames are the characters whose names
	// stand on Gift of the Protectors' page, one for each character ID
	// (warlock_book.go).
	BookGone  int      `json:"book_gone,omitempty"`
	BookNames []string `json:"book_names,omitempty"`
}

type fixtureFeature struct{ id, label, source string }

type featureFixtureLevel struct {
	hitDie, fixedHP, proficiency, xp, nextXP int
	saves                                    []string
	features                                 []fixtureFeature
}

var (
	dangerSense   = fixtureFeature{FeatureDangerSense, "Danger Sense", "barbarian/danger-sense"}
	feralInstinct = fixtureFeature{FeatureFeralInstinct, "Feral Instinct", "barbarian/feral-instinct"}
	evasion       = fixtureFeature{FeatureEvasion, "Evasion", "monk/evasion"}
	rage          = fixtureFeature{FeatureRage, "Rage", "barbarian/rage"}
	indomitable   = fixtureFeature{FeatureIndomitableMight, "Indomitable Might", "barbarian/indomitable-might"}
	reckless      = fixtureFeature{FeatureRecklessAttack, "Reckless Attack", "barbarian/reckless-attack"}
	pounce        = fixtureFeature{FeatureInstinctivePounce, "Instinctive Pounce", "barbarian/instinctive-pounce"}
	primal        = fixtureFeature{FeaturePrimalKnowledge, "Primal Knowledge", "barbarian/primal-knowledge"}
	brutal        = fixtureFeature{FeatureBrutalStrike, "Brutal Strike", "barbarian/brutal-strike"}
	relentless    = fixtureFeature{FeatureRelentlessRage, "Relentless Rage", "barbarian/relentless-rage"}
	improved      = fixtureFeature{FeatureImprovedBrutalStrike, "Improved Brutal Strike", "barbarian/improved-brutal-strike"}
	persistent    = fixtureFeature{FeaturePersistentRage, "Persistent Rage", "barbarian/persistent-rage"}
	improved17    = fixtureFeature{FeatureImprovedBrutalStrike17, "Improved Brutal Strike (level 17: Brutal Strike deals 2d10; two different effects on one attack)", "barbarian/improved-brutal-strike-17"}
	extraAttack   = fixtureFeature{FeatureExtraAttack, "Extra Attack (two attacks with the Attack action)", "barbarian/extra-attack"}
)

var featureFixtureLevels = map[string]map[int]featureFixtureLevel{
	"barbarian": {
		2:  {12, 7, 2, 300, 900, []string{"strength", "constitution"}, []fixtureFeature{rage, dangerSense, reckless}},
		7:  {12, 7, 3, 23000, 34000, []string{"strength", "constitution"}, []fixtureFeature{rage, dangerSense, reckless, primal, extraAttack, feralInstinct, pounce}},
		18: {12, 7, 6, 265000, 305000, []string{"strength", "constitution"}, []fixtureFeature{rage, dangerSense, reckless, primal, extraAttack, feralInstinct, pounce, brutal, relentless, improved, improved17, persistent, indomitable}},
	},
	"monk": {
		7: {8, 5, 3, 23000, 34000, []string{"strength", "dexterity"}, []fixtureFeature{evasion}},
	},
}

var featureClassLabels = map[string]string{"barbarian": "Barbarian", "monk": "Monk", "fighter": "Fighter", "bard": "Bard", "cleric": "Cleric", "druid": "Druid", "wizard": "Wizard", "sorcerer": "Sorcerer", "ranger": "Ranger", "paladin": "Paladin", "rogue": "Rogue", "warlock": "Warlock"}

// The Fighter, Bard, Cleric, Druid, Wizard, Sorcerer, Paladin and Rogue fixtures exist at every
// level from 1 to 20. Proficiency Bonus and Experience Points follow the shared level table.
func init() {
	for class, spec := range map[string]struct {
		hitDie, fixedHP int
		saves           []string
	}{
		"fighter":  {10, 6, []string{"strength", "constitution"}},
		"bard":     {8, 5, []string{"dexterity", "charisma"}},
		"cleric":   {8, 5, []string{"wisdom", "charisma"}},
		"druid":    {8, 5, []string{"intelligence", "wisdom"}},
		"wizard":   {6, 4, []string{"intelligence", "wisdom"}},
		"sorcerer": {6, 4, []string{"constitution", "charisma"}},
		"ranger":   {10, 6, []string{"strength", "dexterity"}},
		"paladin":  {10, 6, []string{"wisdom", "charisma"}},
		"rogue":    {8, 5, []string{"dexterity", "intelligence"}},
		"warlock":  {8, 5, []string{"wisdom", "charisma"}},
	} {
		featureFixtureLevels[class] = map[int]featureFixtureLevel{}
		for level := 1; level <= 20; level++ {
			next := 0
			if level < 20 {
				next = clericLevelXP[level+1]
			}
			featureFixtureLevels[class][level] = featureFixtureLevel{spec.hitDie, spec.fixedHP, 2 + (level-1)/4, clericLevelXP[level], next, spec.saves, classCapabilities(class, level)}
		}
	}
}

// classCapabilities are the capability rows the Fighter, Bard, Cleric, Druid,
// Wizard and Sorcerer fixtures list at level.
func classCapabilities(class string, level int) []fixtureFeature {
	var out []fixtureFeature
	add := func(minLevel int, id, label, source string) {
		if level >= minLevel {
			out = append(out, fixtureFeature{id, label, source[len(prefix):]})
		}
	}
	switch class {
	case "fighter":
		add(1, FeatureSecondWind, "Second Wind", secondWindSource)
		add(2, ActionSurge, "Action Surge", actionSurgeSource)
		add(2, FeatureTacticalMind, "Tactical Mind (a failed ability check you can see may add 1d10; Second Wind is spent only on a success)", tacticalMindSource)
		add(5, FeatureExtraAttack, "Extra Attack", extraAttackFighterSrc)
		add(5, FeatureTacticalShift, "Tactical Shift", tacticalShiftSource)
		add(9, FeatureIndomitable, "Indomitable", indomitableSource)
		add(studiedAttacksLevel, FeatureStudiedAttacks, "Studied Attacks (a miss gives Advantage on your next attack roll against that creature)", studiedAttacksSource)
	case "bard":
		add(1, FeatureBardicInspiration, "Bardic Inspiration (give a die; Bonus Action)", bardicInspirationSource)
		add(bardExpertiseLevel, FeatureBardExpertise, "Expertise (two proficient skills; two more at level 9)", bardExpertiseSource)
		add(fontOfInspirationLevelMin, FeatureFontOfInspiration, "Font of Inspiration (slot for a use; no action)", fontOfInspirationSource)
		add(superiorInspirationLevel, FeatureSuperiorInspiration, "Superior Inspiration (Initiative regains uses)", superiorInspirationSource)
		bardCastingCapabilities(level, add)
	case "wizard":
		add(1, ResourceArcaneRecovery, "Arcane Recovery (study your spellbook on a Short Rest)", arcaneRecoverySource)
		add(1, FeatureWizardSpellcasting, "Spellcasting (Wizard list and spellbook; casting is not playable)", wizardSpellcastingSource)
		add(scholarLevelMin, FeatureScholar, "Scholar (Expertise in one proficient knowledge skill)", scholarSource)
		add(MemorizeLevelMin, FeatureMemorizeSpell, "Memorize Spell (Short Rest: swap one prepared spell for another from the book)", memorizeSpellSource)
	case "sorcerer":
		add(1, FeatureSorcererSpellcasting, "Spellcasting (slots only; casting is not playable)", sorcererSpellcastingSource)
		add(1, FeatureInnateSorcery, "Innate Sorcery (Bonus Action; 1 minute)", innateSorcerySource)
		add(SorceryPointsLevelMin, FeatureFontOfMagic, "Font of Magic (Sorcery Points; Flexible Casting)", fontOfMagicSource)
		add(SorceryPointsLevelMin, FeatureMetamagic, "Metamagic (options chosen through the Sorcerer choice, applied on a cast)", metamagicSource)
		add(SorcerousRestorationLevelMin, FeatureSorcerousRestoration, "Sorcerous Restoration (Short Rest: regain Sorcery Points)", sorcerousRestorationSource)
		add(20, FeatureArcaneApotheosis, "Arcane Apotheosis (one Metamagic cost waived per own turn while Innate Sorcery is active)", apotheosisSource)
		add(SorceryIncarnateLevelMin, FeatureSorceryIncarnate, "Sorcery Incarnate (2 Sorcery Points activate Innate Sorcery with no use left)", sorceryIncarnateSource)
	case "ranger":
		add(1, FeatureRangerSpellcasting, "Spellcasting (slots only; casting is not playable)", rangerSpellcastingSource)
		add(deftExplorerLevelMin, FeatureDeftExplorer, "Deft Explorer (Expertise in one proficient skill and two languages)", deftExplorerSource)
		add(extraAttackLevelMin, FeatureExtraAttack, "Extra Attack (two attacks with the Attack action on your turn)", rangerExtraAttackSource)
		add(rovingLevelMin, FeatureRoving, "Roving (+10 feet Speed; Climb and Swim Speeds equal Speed)", rovingSource)
		add(expertiseLevelMin, FeatureRangerExpertise, "Expertise (Expertise in two more proficient skills)", rangerExpertiseSource)
		add(TirelessLevel, FeatureTireless, "Tireless (Magic action: 1d8 + Wisdom Temporary Hit Points)", tirelessSource)
		add(RelentlessHunterLevel, FeatureRelentlessHunter, "Relentless Hunter (damage can't break your Concentration on Hunter's Mark)", relentlessHunterSource)
		add(NaturesVeilLevel, FeatureNaturesVeil, "Nature's Veil (Bonus Action: Invisible until the end of your next turn)", naturesVeilSource)
		add(FeralSensesLevel, FeatureFeralSenses, "Feral Senses (Blindsight 30 feet)", feralSensesSource)
		add(PreciseHunterLevel, FeaturePreciseHunter, preciseHunterLabel, preciseHunterSource)
		add(ForeSlayerLevel, FeatureForeSlayer, foeSlayerLabel, foeSlayerSource)
	case "cleric":
		clericCapabilities(level, add)
	case "paladin":
		add(1, FeatureLayOnHands, "Lay On Hands (Bonus Action; touch)", layOnHandsSource)
		add(1, FeaturePaladinSpellcasting, "Spellcasting (Charisma)", paladinSpellcastingSrc)
		add(PaladinExtraAttackLevel, FeatureExtraAttack, "Extra Attack", paladinExtraAttackSource)
		add(ChannelDivinityLevel, FeatureChannelDivinity, "Channel Divinity (a shared pool of uses: Divine Sense and Abjure Foes, and your oath's effects)", channelDivinitySource)
		add(AuraOfProtectionLevel, FeatureAuraOfProtection, "Aura of Protection (saving throws)", auraOfProtectionSource)
		add(AuraOfCourageLevel, FeatureAuraOfCourage, "Aura of Courage (you and allies in your aura are immune to Frightened)", auraOfCourageSource)
		add(RadiantStrikesLevel, FeatureRadiantStrikes, "Radiant Strikes (+1d8 Radiant)", radiantStrikesSource)
		add(RestoringTouchLevel, FeatureRestoringTouch, "Restoring Touch (Lay On Hands also ends conditions, 5 points each)", restoringTouchSource)
		add(AuraExpansionLevel, FeatureAuraExpansion, "Aura Expansion (your auras reach 30 feet)", auraExpansionSource)
		paladinRows(add)
	case "rogue":
		rogueCapabilities(level, add)
	case "warlock":
		warlockCapabilities(level, add)
	case "druid":
		add(1, FeatureDruidSpellcasting, "Spellcasting (Wisdom)", druidSpellcastingSource)
		add(2, FeatureWildShape, "Wild Shape (capacity and recovery only)", wildShapeSource)
		add(2, FeatureWildCompanion, "Wild Companion (Magic action: Find Familiar with no Material component, for a spell slot or a Wild Shape use; a Fey familiar until a Long Rest)", WildCompanionSource)
		add(WildResurgenceLevel, FeatureWildResurgence, "Wild Resurgence (with no Wild Shape use, a slot for a use; a use for a level 1 slot once per Long Rest; no action)", wildResurgenceSource)
		add(BeastSpellsLevel, FeatureBeastSpells, "Beast Spells (cast spells in a Wild Shape form, except any with a costly or consumed Material component)", beastSpellsSource)
		add(NatureMagicianLevel, FeatureNatureMagician, "Nature Magician (Wild Shape uses for one slot, 2 levels each; no action)", archdruidSource)
		add(20, FeatureArchdruid, "Archdruid (Evergreen Wild Shape)", archdruidSource)
	}
	return out
}

// clone copies f with its own slot ledger.
func (f *FeatureFixture) clone() FeatureFixture {
	c := *f
	c.FighterChoices = cloneFighterChoices(f.FighterChoices)
	c.Feats = slices.Clone(f.Feats)
	if f.BarbarianChoices != nil {
		choices := *f.BarbarianChoices
		choices.Masteries = slices.Clone(choices.Masteries)
		c.BarbarianChoices = &choices
	}
	c.SlotsSpent = slices.Clone(f.SlotsSpent)
	c.CreatedSlots = slices.Clone(f.CreatedSlots)
	c.Spellbook = f.Spellbook.clone()
	c.Metamagic = slices.Clone(f.Metamagic)
	c.LoreSkills = slices.Clone(f.LoreSkills)
	c.Discoveries = slices.Clone(f.Discoveries)
	c.BardInstruments = slices.Clone(f.BardInstruments)
	c.KnownForms = slices.Clone(f.KnownForms)
	c.Invocations = slices.Clone(f.Invocations)
	c.MysticArcanum = slices.Clone(f.MysticArcanum)
	c.BookNames = slices.Clone(f.BookNames)
	c.DeftLanguages = slices.Clone(f.DeftLanguages)
	if f.WildShape != nil {
		shape := *f.WildShape
		c.WildShape = &shape
	}
	if f.DragonWingsUntil != nil {
		until := *f.DragonWingsUntil
		c.DragonWingsUntil = &until
	}
	if f.HolyNimbusUntil != nil {
		until := *f.HolyNimbusUntil
		c.HolyNimbusUntil = &until
	}
	if f.DivineSenseUntil != nil {
		until := *f.DivineSenseUntil
		c.DivineSenseUntil = &until
	}
	if f.InnateSorceryUntil != nil {
		until := *f.InnateSorceryUntil
		c.InnateSorceryUntil = &until
	}
	return c
}

// capacityOnlyFeatures are capability rows whose capacity and recovery are
// playable but whose activation is not yet.
var capacityOnlyFeatures = map[string]bool{FeatureMetamagic: true, FeatureWildShape: true, FeatureWizardSpellcasting: true, FeatureSorcererSpellcasting: true, FeatureRangerSpellcasting: true, FeaturePaladinSpellcasting: true, FeatureDruidSpellcasting: true, FeatureClericSpellcasting: true, FeatureBardSpellcasting: true, FeatureMagicalSecrets: true, FeatureWordsOfCreation: true, FeaturePactMagic: true, FeatureContactPatron: true, FeatureEldritchInvocations: true, FeatureMysticArcanum: true, FeatureDeftExplorer: true, FeatureRelentlessHunter: true, FeatureFeralSenses: true, FeatureWildCompanion: true, FeaturePreciseHunter: true, FeatureForeSlayer: true, FeatureRangerExpertise: true, FeatureRoving: true, FeatureRogueExpertise: true, FeatureThievesCant: true,
	FeaturePaladinsSmite: true, FeatureFaithfulSteed: true, FeaturePaladinOath: true, "ability-score-improvement-4": true, "ability-score-improvement-8": true, "ability-score-improvement-12": true, "ability-score-improvement-16": true, "epic-boon": true}

// IsClassFeatureFixture reports a sheet projected from one of these fixtures.
func IsClassFeatureFixture(sheet *CharacterSheet) bool {
	return sheet != nil && strings.HasSuffix(sheet.Scope, featureScopeSuffix)
}

// HasFeature reports a class feature the isolated fixture's projection gave
// the sheet. Catalogue records and capabilities of other sheets grant nothing.
func HasFeature(sheet *CharacterSheet, id string) bool {
	return IsClassFeatureFixture(sheet) && slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == id && c.Playable })
}

// projectFeatureFixture derives the isolated sheet. Every field another
// fixture owns must be empty.
func projectFeatureFixture(sheet *CharacterSheet, b *Build, level, hp, maxHP, xp int) (*CharacterSheet, error) {
	f := b.Features
	table, supported := featureFixtureLevels[b.Class][level]
	if choices := f.BarbarianChoices; choices != nil {
		if !choices.valid(b, level) {
			return nil, fmt.Errorf("invalid Barbarian choices for this level")
		}
		table, supported = barbarianLevelTable(level), true
	}
	fighter := f.FighterChoices != nil
	if fighter && !validFighterRow(b, level) {
		return nil, fmt.Errorf("invalid Fighter choices for this level")
	}
	if f.DruidUnarmored && (!isDruidCaster(b) || f.ArmorClass != 0) {
		return nil, fmt.Errorf("invalid admitted Druid unarmored state")
	}
	// A record with no bound Armor Class derives it from what it wears.
	derivedAC := fighter || f.ArmorClass == 0 || b.Class == "barbarian" || b.Class == "warlock"
	validSubclass := f.Subclass == "" || fighter && f.Subclass == "champion" || level >= subclassLevel && (b.Class == "barbarian" && f.Subclass == Berserker ||
		b.Class == "bard" && f.Subclass == CollegeOfLore ||
		b.Class == "sorcerer" && f.Subclass == DraconicSorcery ||
		b.Class == "wizard" && f.Subclass == Evoker ||
		b.Class == "ranger" && f.Subclass == Hunter ||
		b.Class == "druid" && f.Subclass == CircleOfTheLand ||
		b.Class == "warlock" && f.Subclass == FiendPatron ||
		b.Class == "rogue" && f.Subclass == Thief ||
		IsChannelSubclass(b.Class, f.Subclass))
	if !supported || f.Profile != FeatureFixtureProfile || !f.Entitled || !validSubclass ||
		(!derivedAC && (f.ArmorClass < 10 || f.ArmorClass > 30 || b.Armor != "none" || b.Shield)) ||
		(b.Casting != nil && !isClassCaster(b) && !isInitiateCaster(b)) || b.Wizard != nil ||
		(b.Advancement != nil && b.Class == "barbarian" && f.BarbarianChoices == nil) ||
		b.FightingStyle != "" || b.SecondWind != 0 || b.ActionSurgeSpent || b.LastFighterLongRest != nil ||
		(b.Class != "wizard" && b.Class != "ranger" && b.Class != "bard" && b.Class != "rogue" && len(b.Expertise) != 0) {
		return nil, fmt.Errorf("supported class feature projection: the entitled isolated class feature fixture only")
	}
	if (b.Class == "wizard") != (f.Spellbook != nil) || (b.Class != "wizard" && f.WizardTraining) || (b.Class != "sorcerer" && !sorcererFieldsEmpty(f)) {
		return nil, fmt.Errorf("the saved class resources don’t match the class level")
	}
	if err := validateBlessedCantrips(f, level); err != nil {
		return nil, err
	}
	if err := validatePaladinStyle(b.Class, level, f.PaladinStyle); err != nil {
		return nil, err
	}
	if f.BlessedStrikes != "" && (b.Class != "cleric" || level < DivineStrikeLevel || (f.BlessedStrikes != BlessedStrikesDivine && f.BlessedStrikes != "potent-spellcasting")) {
		return nil, fmt.Errorf("Blessed Strikes is a Cleric's level 7 choice of Divine Strike or Potent Spellcasting")
	}
	if err := validateElementalFury(b.Class, level, f); err != nil {
		return nil, err
	}
	if err := validateClericFields(b, level); err != nil {
		return nil, err
	}
	if err := validatePaladinPreparation(b); err != nil {
		return nil, err
	}
	if err := validateDruidPreparation(b, level); err != nil {
		return nil, err
	}
	if err := validateBardFields(b, level); err != nil {
		return nil, err
	}
	if b.Class == "druid" {
		if err := validateDruidConversions(level, f); err != nil {
			return nil, err
		}
	} else if b.Class != "sorcerer" && len(f.CreatedSlots) != 0 {
		return nil, fmt.Errorf("the saved class resources don’t match the class level")
	}
	if b.Class == "sorcerer" {
		if b.Advancement != nil && (!supportedSorcererLevel(level) || !completeSorcererRow(b, level)) {
			return nil, fmt.Errorf("invalid saved Sorcerer advancement")
		}
		if err := validateSorcererFeatures(level, f); err != nil {
			return nil, err
		}
		if err := validateCreatedSlots(f); err != nil {
			return nil, err
		}
	}
	if b.Class == "ranger" {
		if err := validateRangerExpertise(level, b); err != nil {
			return nil, err
		}
	}
	if err := validateHuntersPrey(b.Class, level, f.Subclass, f.HuntersPrey); err != nil {
		return nil, err
	}
	if err := validateDefensiveTactics(b.Class, level, f.Subclass, f.DefensiveTactics); err != nil {
		return nil, err
	}
	if err := validateDeftLanguages(b.Class, level, f.DeftLanguages); err != nil {
		return nil, err
	}
	if err := validateBardSkills(level, b); err != nil {
		return nil, err
	}
	if err := validateRogueFields(level, b); err != nil {
		return nil, err
	}
	if err := validateHolyNimbus(b.Class, level, f); err != nil {
		return nil, err
	}
	if err := validateDivineSense(b.Class, level, f); err != nil {
		return nil, err
	}
	if err := validateWildShape(b.Class, level, f); err != nil {
		return nil, err
	}
	if err := validateCircleLand(b.Class, level, f); err != nil {
		return nil, err
	}
	if err := validateWarlockFeatures(b, level); err != nil {
		return nil, err
	}
	if b.Class == "wizard" {
		if err := validateWizardSpellbook(level, f.Subclass, f.Spellbook); err != nil {
			return nil, err
		}
		if b.Advancement != nil && !completeWizardRow(b, level) {
			return nil, fmt.Errorf("invalid saved Wizard advancement")
		}
		if err := validateScholar(level, b); err != nil {
			return nil, err
		}
	}
	label := featureClassLabels[b.Class]
	sheet.Scope = fmt.Sprintf("%s-%d%s", b.Class, level, featureScopeSuffix)
	sheet.Proficiency = b.proficiency(level, table.proficiency)
	// A Lore Bard's Bonus Proficiencies are proficiencies like its own skills,
	// each with its own source.
	var raise func(string, int) int
	if f.BarbarianChoices != nil && level == 20 {
		raise = primalChampion
	}
	if err := projectAbilitiesWith(sheet, withLoreSkills(b), raise, label, b.Class+"/core-traits", b.saves(table.saves)...); err != nil {
		return nil, err
	}
	labelLoreSkills(sheet, b)
	if b.Class == "ranger" && len(f.DeftLanguages) == 2 && len(b.Expertise) > 0 {
		skill := b.Expertise[0]
		value := sheet.Skills[skill]
		for i := range value.Derivation {
			if value.Derivation[i].SourceID == prefix+"character/expertise" {
				value.Derivation[i].Label = "Deft Explorer Expertise (2 × proficiency)"
				value.Derivation[i].SourceID = deftExplorerSource
			}
		}
		sheet.Skills[skill] = value
		sheet.PassivePerception = ProjectPassivePerception(sheet.Skills["perception"])
	}
	// Slippery Mind adds Wisdom and Charisma save proficiency once, at the
	// live Proficiency Bonus.
	if b.Class == "rogue" && level >= SlipperyMindLevel {
		for _, name := range []string{"wisdom", "charisma"} {
			save := sheet.Saves[name]
			sheet.Saves[name] = derived(append(slices.Clone(save.Derivation), Term{Label: "Slippery Mind saving throw proficiency", Value: sheet.Proficiency.Value, SourceID: slipperyMindSource})...)
		}
	}
	constitution := sheet.Abilities["constitution"].Modifier.Value
	maximum, err := classFixture{class: b.Class, label: label, hitDie: table.hitDie, perLevel: table.fixedHP}.maxHP(b, level, constitution)
	if err != nil {
		return nil, err
	}
	sheet.MaxHP = maximum
	rages := 0
	if b.Class == "barbarian" {
		rages = rageByLevel[level].uses
		sheet.RageDamage = rageByLevel[level].damage
	}
	if maxHP != sheet.MaxHP.Value || hp < 0 || hp > maxHP || xp < table.xp || b.HitDice < 0 || b.HitDice > level || f.RageSpent < 0 || f.RageSpent > rages || f.RelentlessUses < 0 || f.RelentlessUses > 0 && (b.Class != "barbarian" || level < 11) || f.PersistentRageUsed && (b.Class != "barbarian" || level < 15) {
		return nil, fmt.Errorf("the saved Hit Points or resources don’t match the class level")
	}
	sheet.HP = derived(term("Current hit points", hp, "character/hit-points"))
	dexterity := sheet.Abilities["dexterity"].Modifier.Value
	sheet.Defenses["armor-class"] = derived(Term{Label: "Armor Class set on the saved record", Value: f.ArmorClass, SourceID: IsolatedArmorClassSource})
	// projectFighterProgression derives the chosen Fighter's below.
	if derivedAC && !fighter {
		ac, err := featureArmorClass(sheet, b, level)
		if err != nil {
			return nil, err
		}
		sheet.Defenses["armor-class"] = ac
	}
	sheet.Defenses["initiative"] = derived(term("dexterity", dexterity, "combat/initiative"))
	if b.Class == "sorcerer" && b.Armor == "none" && hasDraconicFeature(level, f.Subclass, "draconic-resilience") {
		sheet.Defenses["armor-class"] = draconicResilienceAC(sheet)
	}
	if b.Class == "ranger" && level >= rovingLevelMin {
		sheet.Speed = rangerSpeed(b, level, hp)
		sheet.ClimbSpeed, sheet.SwimSpeed = sheet.Speed.Value, sheet.Speed.Value
	}
	if b.Class == "rogue" && f.Subclass == Thief && level >= SecondStoryWorkLevel {
		sheet.Speed = thiefSpeed(b, hp)
		sheet.ClimbSpeed = sheet.Speed.Value
	}
	sheet.Resources = []Resource{{"hit-dice", fmt.Sprintf("Hit Dice (d%d)", table.hitDie), b.HitDice, level, prefix + "character/hit-dice"}}
	if rages > 0 {
		sheet.Resources = append(sheet.Resources, Resource{FeatureRage, "Rage", rages - f.RageSpent, rages, rageSource})
	}
	if err := validateClassResources(b.Class, level, sheet.Abilities["charisma"].Modifier.Value, sheet.Abilities["wisdom"].Modifier.Value, f); err != nil {
		return nil, err
	}
	resources := f.clone()
	for _, r := range classResources(b.Class, level, sheet.Abilities["charisma"].Modifier.Value, sheet.Abilities["wisdom"].Modifier.Value, &resources) {
		sheet.Resources = append(sheet.Resources, Resource{r.id, r.label, r.maximum - *r.spent, r.maximum, r.source})
	}
	sheet.Capabilities = []Capability{}
	for _, feature := range table.features {
		playable := !capacityOnlyFeatures[feature.id]
		if feature.id == FeatureDeftExplorer {
			playable = (len(b.Expertise) > 0 && len(f.DeftLanguages) == 2) || len(DeftChoiceOptions(b, sheet)) > 0
		}
		sheet.Capabilities = append(sheet.Capabilities, Capability{feature.id, feature.label, prefix + feature.source, playable})
	}
	if fighter {
		if err := projectFighterProgression(sheet, b, level, hp); err != nil {
			return nil, err
		}
	}
	if f.BarbarianChoices != nil {
		projectBarbarianProgression(sheet, b, level, hp, xp)
	}
	projectWildShape(sheet, f, level)
	// Every fixture level is 3 or more, so a chosen Berserker has Frenzy.
	if f.Subclass == Berserker {
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureFrenzy, "Frenzy (Path of the Berserker)", frenzySource, true})
		if level >= MindlessRageLevel {
			sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureMindlessRage, "Mindless Rage (Path of the Berserker; while Raging you are immune to Charmed and Frightened, and entering a Rage ends them)", MindlessRageSource, true})
		}
		if level >= IntimidatingPresenceLevel {
			sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureIntimidatingPresence, "Intimidating Presence (Path of the Berserker; Bonus Action: creatures of your choice within 30 feet make a Wisdom save or are Frightened for 1 minute; once until a Long Rest, or expend a Rage use to regain it)", IntimidatingPresenceSource, true})
		}
		if level >= RetaliationLevel {
			sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureRetaliation, "Retaliation (Path of the Berserker; Reaction: one melee attack against a creature within 5 feet that damages you)", RetaliationSource, true})
		}
	}
	if f.Subclass == CollegeOfLore {
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureCuttingWords, "Cutting Words (Reaction; College of Lore)", cuttingWordsSource, true})
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureLoreProficiencies, "Bonus Proficiencies (College of Lore: three chosen skills)", loreProficienciesSource, true})
		if level >= MagicalDiscoveriesLevel {
			sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureMagicalDiscoveries, "Magical Discoveries (two always-prepared Cleric, Druid or Wizard spells; casting is not playable)", magicalDiscoveriesSource, false})
		}
		if level >= PeerlessSkillLevel {
			sheet.Capabilities = append(sheet.Capabilities, Capability{FeaturePeerlessSkill, "Peerless Skill (College of Lore: a failed ability check or attack roll you can see may add your Bardic Inspiration die; the use is spent only on a success)", peerlessSkillSource, true})
		}
	}
	if subclass, ok := classSubclass(b.Class); ok && f.Subclass == subclass.ID && (b.Class == "sorcerer" || b.Class == "wizard" || b.Class == "ranger" || b.Class == "druid" || b.Class == "rogue") {
		// The subclass and its features at the class's own level. The
		// Draconic features come from running the catalogue's predicates.
		sheet.Capabilities = append(sheet.Capabilities, Capability{subclass.ID, subclass.Name, subclass.SourceID(), false})
		granted := subclass.FeaturesAt(level)
		if b.Class == "sorcerer" {
			var err error
			if granted, err = DraconicGrants(ClassStanding{Class: b.Class, Level: level}, f.Subclass); err != nil {
				return nil, err
			}
		}
		if b.Class == "ranger" {
			// The chosen Hunter's identity runs the catalogue's class-level predicate.
			if met, err := HunterIdentity(ClassStanding{Class: b.Class, Level: level}, f.Subclass); err != nil || !met {
				return nil, fmt.Errorf("a Hunter needs Ranger level %d", subclassLevel)
			}
		}
		if b.Class == "rogue" {
			var err error
			if granted, err = ThiefGrants(ClassStanding{Class: b.Class, Level: level}, f.Subclass); err != nil {
				return nil, err
			}
		}
		for _, feature := range granted {
			if b.Class == "wizard" && feature.ID == "potent-cantrip" {
				sheet.Capabilities = append(sheet.Capabilities, Capability{EvokerPotentAttack, "Potent Cantrip (failed attack only)", EvokerPotentAttackSource, true})
				sheet.Capabilities = append(sheet.Capabilities, Capability{EvokerPotentSave, "Potent Cantrip (successful save against a cantrip)", EvokerPotentAttackSource, true})
			}
			// Dragon Wings has an encounter action, Natural Recovery is a choice
			// of a Short Rest, Supreme Sneak is a Cunning Strike option, and Elemental Affinity and three Evoker features
			// change a cast; the other subclass features have no activation.
			sheet.Capabilities = append(sheet.Capabilities, Capability{feature.ID, feature.Name, subclass.FeatureSourceID(feature.ID), b.Class == "sorcerer" && (feature.ID == FeatureDragonWings || feature.ID == "elemental-affinity") || b.Class == "rogue" && feature.ID == FeatureSupremeSneak || b.Class == "druid" && (feature.ID == FeatureLandsAid || feature.ID == FeatureNaturesSanctuary || feature.ID == FeatureNaturalRecovery) || b.Class == "wizard" && slices.Contains([]string{FeatureSculptSpells, FeatureEmpoweredEvocation, FeatureOverchannel}, feature.ID)})
		}
	}
	projectHuntersPrey(sheet, b.Class, f.Subclass, f.HuntersPrey)
	projectDefensiveTactics(sheet, b.Class, level, f.Subclass, f.DefensiveTactics)
	if CanTacticalMaster(sheet) {
		sheet.Capabilities = append(sheet.Capabilities, Capability{TacticalMaster, "Tactical Master (replace mastery for this attack)", TacticalMasterSource, true})
	}
	if b.Class == "paladin" {
		projectPaladinStyle(sheet, level, f, wishedAway(b, fightingStyleGrant))
		projectPaladinOathChoice(sheet, b.Class, level, f)
	}
	if PaladinMasteryCount(sheet) > 0 {
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureWeaponMastery, "Weapon Mastery (choose two Paladin weapon kinds)", PaladinMasterySource, false})
	}
	if count := FighterMasteryCount(sheet); count > 0 && !fighter {
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureWeaponMastery, fmt.Sprintf("Weapon Mastery (choose %d Fighter weapon kinds)", count), FighterMasterySource, false})
	}
	if b.Class == "ranger" {
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureWeaponMastery, "Weapon Mastery (choose two weapon kinds)", RangerMasterySource, false})
		projectFeralSenses(sheet, level)
	}
	if b.Class == "rogue" {
		projectRogueChoices(sheet, b, level)
	}
	projectChannelSubclass(sheet, b.Class, level, f)
	projectCircleLand(sheet, level, f)
	projectWarlockFeatures(sheet, b, level, f)
	projectNaturesWard(sheet, level, f)
	projectElementalFury(sheet, level, f)
	if b.Class == "cleric" {
		projectClericPotent(sheet, level, f)
		projectDivineOrder(sheet, f)
	}
	if b.Class == "druid" {
		projectPrimalOrder(sheet, f)
	}
	if f.BlessedStrikes == BlessedStrikesDivine {
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeatureDivineStrike, fmt.Sprintf("Divine Strike (Blessed Strikes; once per turn, +%dd8 Necrotic or Radiant on a weapon hit)", DivineStrikeDice(level)), divineStrikeSource, true})
	}
	if len(f.Metamagic) > 0 {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"metamagic-options", "Metamagic options: " + strings.Join(f.Metamagic, ", "), metamagicSource, false})
	}
	if f.ElementalAffinity != "" {
		sheet.Resistances = append(sheet.Resistances, elementalAffinityResistance(f.ElementalAffinity))
	}
	if b.Class == "wizard" {
		if f.WizardTraining {
			sheet.Capabilities = append(sheet.Capabilities, Capability{wizardTraining, "Simple weapons", prefix + "wizard/core-traits", false})
		}
		sheet.Spellbook = newSheetSpellbook(level, f.Spellbook)
		projectWizardProgression(sheet, b, level, xp)
	}
	for i, n := range f.CreatedSlots {
		if n > 0 {
			source := fontOfMagicSource
			if b.Class == "druid" {
				source = wildResurgenceSource
			}
			sheet.Resources = append(sheet.Resources, Resource{fmt.Sprintf("created-slot-%d", i+1), fmt.Sprintf("Created level %d spell slots (gone after a Long Rest)", i+1), n, n, source})
		}
	}
	if isArcaneCaster(b) {
		if err := projectArcaneCasting(sheet, b, level); err != nil {
			return nil, err
		}
	}
	if isPaladinCaster(b) {
		if err := projectPaladinCasting(sheet, b, level); err != nil {
			return nil, err
		}
	}
	if isDruidCaster(b) {
		if err := projectDruidCasting(sheet, b, level); err != nil {
			return nil, err
		}
	}
	if isClericCaster(b) {
		if err := projectClericCasting(sheet, b, level); err != nil {
			return nil, err
		}
		projectClericProgression(sheet, b, level, xp)
	}
	if isSorcererCaster(b) {
		projectSorcererProgression(sheet, b, level, xp)
	}
	if isBardCaster(b) {
		if err := projectBardCasting(sheet, b, level); err != nil {
			return nil, err
		}
		projectBardProgression(sheet, b, level, xp)
	}
	if isRangerCaster(b) {
		if err := projectRangerCasting(sheet, b, level); err != nil {
			return nil, err
		}
		projectRangerProgression(sheet, b, level, xp)
	}
	if isWarlockCaster(b) {
		if err := projectWarlockCasting(sheet, b, level); err != nil {
			return nil, err
		}
		projectWarlockProgression(sheet, b, level, xp)
	}
	if isDruidCaster(b) {
		projectDruidProgression(sheet, b, level, xp)
	}
	if b.Class == "warlock" {
		sheet.CreationChoices = warlockOpenChoices(b, level)
	}
	if err := projectClassFeats(sheet, b, level); err != nil {
		return nil, err
	}
	sheet.Progression = Progression{xp, table.xp, table.nextXP, prefix + "character/level-advancement"}
	return sheet, nil
}

const (
	dangerSenseSource   = prefix + "barbarian/danger-sense"
	feralInstinctSource = prefix + "barbarian/feral-instinct"
	evasionSource       = prefix + "monk/evasion"
	incapacitatedSource = prefix + "rules-glossary/incapacitated"
)

// Circumstance labels shown with a roll.
const (
	DangerSenseAdvantage      = "Danger Sense"
	FeralInstinctAdvantage    = "Feral Instinct"
	IncapacitatedDisadvantage = "Incapacitated"
)

// DangerSenseApplies reports Advantage on a Dexterity saving throw: the sheet
// has Danger Sense and its holder is known not to be Incapacitated. Unknown
// conditions (nil) give nothing. Neither sight nor Rage matters.
func DangerSenseApplies(sheet *CharacterSheet, check Check) bool {
	return check.Kind == SavingThrow && check.Ability == "dexterity" && HasFeature(sheet, FeatureDangerSense) && check.Conditions != nil && !check.Conditions.IsIncapacitated()
}
