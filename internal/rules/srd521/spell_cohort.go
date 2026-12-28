package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The isolated spell cohort fixture (SRD 5.2.1 PDF pp. 104-107, 111, 121-123,
// 135, 137-138, 145-148, 158-159, 163 and 173; adapted, see Attribution): one explicitly
// entitled Cleric of any total level casts the listed cohort spells. The
// entitlement stands for eligibility and preparation, so it grants no
// production Cleric or Paladin spell access.
const (
	SpellCohortProfile = "cleric-spell-cohort-isolated-v1"
	// RangerCohortProfile is a Ranger caster's entitlement.
	RangerCohortProfile = "ranger-spell-cohort-isolated-v1"

	SacredFlameSpell    = "sacred-flame"
	SpareTheDyingSpell  = "spare-the-dying"
	AidSpell            = "aid"
	MassHealingWord     = "mass-healing-word"
	DetectEvilGoodSpell = "detect-evil-and-good"
	DetectPoisonSpell   = "detect-poison-and-disease"
	GentleReposeSpell   = "gentle-repose"
	LocateObjectSpell   = "locate-object"
	MagicWeaponSpell    = "magic-weapon"
	WardingBondSpell    = "warding-bond"
	GuidanceSpell       = "guidance"
	MendingSpell        = "mending"
	ResistanceSpell     = "resistance"
	CureWoundsSpell     = "cure-wounds"
	RevivifySpell       = "revivify"
	AuraOfLifeSpell     = "aura-of-life"
	DeathWardSpell      = "death-ward"
	MassCureWoundsSpell = "mass-cure-wounds"
	GreaterRestoration  = "greater-restoration"

	// Cohort choices. A spell entry is the spell ID, or "ID:choice".
	CohortRitual = "ritual"
	// CohortRitualPrefix starts a choice that is a Ritual casting of a spell with
	// a mode of its own: "ritual-audible" for Alarm.
	CohortRitualPrefix = "ritual-"
	CohortSense        = "sense"
	// CohortStudyAura looks at one aura that Detect Magic shows.
	CohortStudyAura = "study-aura"
	CohortEnd       = "end"
	// RestoreHPMaximum is Greater Restoration ending one reduction to a Hit
	// Point maximum.
	RestoreHPMaximum = "hit-point-maximum"

	CastingAction      = "action"
	CastingBonusAction = "bonus-action"
	CastingMinute      = "minute"
	CastingHour        = "hour"

	AidDurationSeconds         = 8 * 3600
	MagicWeaponDurationSeconds = 3600
	WardingBondDurationSeconds = 3600
	WardingBondRangeFeet       = 60
	GentleReposeSeconds        = 10 * 86400
	GentleReposeCopper         = 2
	LocateObjectRangeFeet      = 1000
	MendingMaxInches           = 12
	PlatinumRingID             = "platinum-ring"
	PlatinumRingMinGP          = 50

	cohortScopeSuffix = "-spell-cohort-isolated-fixture"
)

// cohortClass is one class the isolated spell cohort fixture can cast for.
type cohortClass struct {
	id, label, profile string
	hitDie, hitFixed   int
	slots              func(level int) [9]int
	saves              []string
}

var cohortClasses = map[string]cohortClass{
	"cleric": {"cleric", "Cleric", SpellCohortProfile, 8, 5, func(level int) [9]int { return clericSlots[level-1] }, []string{"wisdom", "charisma"}},
	"ranger": {"ranger", "Ranger", RangerCohortProfile, 10, 6, RangerSlots, []string{"strength", "dexterity"}},
}

// isCohortBuild reports a detached build that holds a spell cohort entitlement
// of a class the fixture supports. Projection checks the profile.
func isCohortBuild(b *Build) bool {
	if b == nil || b.Casting == nil || b.Casting.SpellCohort == nil {
		return false
	}
	_, ok := cohortClasses[b.Class]
	return ok
}

// cohortClassOf is the class of a stored cohort build whose profile is the
// class's own, or false.
func cohortClassOf(b *Build) (cohortClass, bool) {
	if !isCohortBuild(b) {
		return cohortClass{}, false
	}
	c := cohortClasses[b.Class]
	profile := b.Casting.SpellCohort.Profile
	return c, profile == c.profile || isRangerCaster(b) && profile == RangerCastProfile
}

// CohortClass is the class of a projected cohort sheet ("cleric" or "ranger"), or
// "".
func CohortClass(sheet *CharacterSheet) string {
	if sheet == nil || !strings.HasSuffix(sheet.Scope, cohortScopeSuffix) {
		return ""
	}
	for id := range cohortClasses {
		if strings.HasPrefix(sheet.Scope, id+"-") {
			return id
		}
	}
	return ""
}

// CohortSpell is one cohort spell's source casting contract.
type CohortSpell struct {
	ID    string
	Label string
	// Level is the spell level; 0 is a cantrip.
	Level int
	// Casting is the normal casting time: an action, a Bonus Action or a minute.
	Casting string
	// Ritual marks the source Ritual tag.
	Ritual bool
	// Concentration is the effect's duration in seconds, or 0.
	Concentration int
	RangeFeet     int
	// Somatic and Material mark the components besides Verbal. MaterialText is
	// empty without a Material component.
	Somatic      bool
	MaterialText string
	// Costly Material components are checked as owned things; a focus cannot
	// replace them.
	Costly     bool
	MaxTargets int
	// NoVerbal marks a spell with no Verbal component (Mind Spike).
	NoVerbal bool
	// AreaFeet is the size of the spell's area when an item casts a larger one,
	// or 0 for the spell's own.
	AreaFeet int
	// Wished marks a spell that a Wish duplicates, whose casting time is the Wish's.
	Wished bool
	// Utilize marks an item's power that takes a Utilize action and not a Magic action, and
	// NoAction one that takes none.
	Utilize, NoAction bool
}

const DispelMagicLow = "dispel-magic"
const ResilientSphereSpell = "resilient-sphere"
const TrueStrikeSpell = "true-strike"

var cohortSpells = []CohortSpell{
	{ID: ResilientSphereSpell, Label: "Resilient Sphere", Level: 4, Casting: CastingAction, Concentration: 60, RangeFeet: 30, Somatic: true, MaterialText: "a glass sphere"},
	{ID: TrueStrikeSpell, Label: "True Strike", Casting: CastingAction, Somatic: true, NoVerbal: true, MaterialText: "the proficient weapon used in the attack, worth at least 1 CP", Costly: true},
	{ID: SummonDragonSpell, Label: "Summon Dragon", Level: 5, Casting: CastingAction, RangeFeet: 60, Concentration: SummonDragonSeconds, Somatic: true, Costly: true, MaterialText: "a dragon-engraved object worth 500+ GP (retained)"},
	{ID: MagicAuraSpell, Label: "Arcanist’s Magic Aura", Level: 2, Casting: CastingAction, RangeFeet: 5, Somatic: true, MaterialText: "a small square of silk"},
	{ID: DispelMagicLow, Label: "Dispel Magic", Level: 3, Casting: CastingAction, Somatic: true, RangeFeet: 120},
	{ID: SacredFlameSpell, Label: "Sacred Flame", Casting: CastingAction, RangeFeet: 60, Somatic: true},
	{ID: SpareTheDyingSpell, Label: "Spare the Dying", Casting: CastingAction, RangeFeet: 15, Somatic: true},
	{ID: AidSpell, Label: "Aid", Level: 2, Casting: CastingAction, RangeFeet: 30, Somatic: true, MaterialText: "a strip of white cloth", MaxTargets: 3},
	{ID: MassHealingWord, Label: "Mass Healing Word", Level: 3, Casting: CastingBonusAction, RangeFeet: 60, MaxTargets: 6},
	{ID: DetectMagicID, Label: "Detect Magic", Level: 1, Casting: CastingAction, Ritual: true, Concentration: detectMagicSeconds, RangeFeet: DetectMagicRadiusFeet, Somatic: true},
	{ID: DetectEvilGoodSpell, Label: "Detect Evil and Good", Level: 1, Casting: CastingAction, Concentration: 600, RangeFeet: 30, Somatic: true},
	{ID: DetectPoisonSpell, Label: "Detect Poison and Disease", Level: 1, Casting: CastingAction, Ritual: true, Concentration: 600, RangeFeet: 30, Somatic: true, MaterialText: "a yew leaf"},
	{ID: GentleReposeSpell, Label: "Gentle Repose", Level: 2, Casting: CastingAction, Ritual: true, RangeFeet: 5, Somatic: true, MaterialText: "2 Copper Pieces, consumed", Costly: true},
	{ID: LocateObjectSpell, Label: "Locate Object", Level: 2, Casting: CastingAction, Concentration: 600, RangeFeet: LocateObjectRangeFeet, Somatic: true, MaterialText: "a forked twig"},
	{ID: MagicWeaponSpell, Label: "Magic Weapon", Level: 2, Casting: CastingBonusAction, RangeFeet: 5, Somatic: true},
	{ID: WardingBondSpell, Label: "Warding Bond", Level: 2, Casting: CastingAction, RangeFeet: 5, Somatic: true, MaterialText: "a pair of platinum rings worth 50+ GP each, worn by you and the target", Costly: true},
	{ID: SendingSpell, Label: "Sending", Level: 3, Casting: CastingAction, Somatic: true, MaterialText: "a copper wire"},
	{ID: GuidanceSpell, Label: "Guidance", Casting: CastingAction, Concentration: 60, RangeFeet: 5, Somatic: true},
	{ID: MendingSpell, Label: "Mending", Casting: CastingMinute, RangeFeet: 5, Somatic: true, MaterialText: "two lodestones"},
	{ID: ResistanceSpell, Label: "Resistance", Casting: CastingAction, Concentration: 60, RangeFeet: 5, Somatic: true},
	{ID: CureWoundsSpell, Label: "Cure Wounds", Level: 1, Casting: CastingAction, RangeFeet: 5, Somatic: true},
	{ID: RevivifySpell, Label: "Revivify", Level: 3, Casting: CastingAction, RangeFeet: 5, Somatic: true, MaterialText: "a diamond worth 300+ GP, consumed", Costly: true},
	{ID: AuraOfLifeSpell, Label: "Aura of Life", Level: 4, Casting: CastingAction, Concentration: 600, RangeFeet: AuraOfLifeRadiusFeet},
	{ID: DeathWardSpell, Label: "Death Ward", Level: 4, Casting: CastingAction, RangeFeet: 5, Somatic: true},
	{ID: MassCureWoundsSpell, Label: "Mass Cure Wounds", Level: 5, Casting: CastingAction, RangeFeet: 60, Somatic: true, MaxTargets: 6},
	{ID: ShieldOfFaithSpell, Label: "Shield of Faith", Level: 1, Casting: CastingBonusAction, Concentration: 600, RangeFeet: 60, Somatic: true, MaterialText: "a prayer scroll"},
	{ID: DivineSmiteSpell, Label: "Divine Smite", Level: 1, Casting: CastingBonusAction, RangeFeet: 0},
	{ID: DivineFavorSpell, Label: "Divine Favor", Level: 1, Casting: CastingBonusAction, RangeFeet: 0, Somatic: true},
	{ID: SearingSmiteSpell, Label: "Searing Smite", Level: 1, Casting: CastingBonusAction, RangeFeet: 0},
	{ID: ShiningSmiteSpell, Label: "Shining Smite", Level: 2, Casting: CastingBonusAction, Concentration: 60, RangeFeet: 0},
	{ID: HeroismSpell, Label: "Heroism", Level: 1, Casting: CastingAction, Concentration: 60, RangeFeet: 5, Somatic: true},
	{ID: AnimateDeadSpell, Label: "Animate Dead", Level: 3, Casting: CastingMinute, RangeFeet: AnimateDeadRangeFeet, Somatic: true, MaterialText: "a drop of blood, a piece of flesh, and a pinch of bone dust"},
	{ID: CreateUndeadSpell, Label: "Create Undead", Level: 6, Casting: CastingMinute, RangeFeet: CreateUndeadRangeFeet, Somatic: true, MaterialText: "one black onyx stone worth 150+ GP for each corpse", Costly: true},
	{ID: FindFamiliarSpell, Label: "Find Familiar", Level: 1, Casting: CastingHour, Ritual: true, RangeFeet: FamiliarRangeFeet, Somatic: true, MaterialText: "burning incense worth 10+ GP, consumed", Costly: true},
	{ID: GreaterRestoration, Label: "Greater Restoration", Level: 5, Casting: CastingAction, RangeFeet: 5, Somatic: true, MaterialText: "diamond dust worth 100+ GP, consumed", Costly: true},
}

// resistanceChoices are the damage types Resistance offers: not Force or
// Psychic.
var resistanceChoices = strings.Fields("acid bludgeoning cold fire lightning necrotic piercing poison radiant slashing thunder")

// LocateObjectKinds are the kinds a "nearest of a kind" search can name.
var LocateObjectKinds = strings.Fields("book coin document jewelry key ring tool weapon")

func cohortSpellContracts() []CohortSpell {
	return slices.Concat(cohortSpells, arcaneEyeSpells, eyebiteSpells, circleSpells, arcaneWave2Spells, arcaneWave3Spells, rangerCohortSpells, rangerWave2Spells, rangerWave3Spells, buffSpells, paladinWave3Spells, warlockCohortSpells, warlockAreaSpells, warlockReactionSpells, reactionSpells, bardCohortSpells, bardAreaSpells, coverageAreaSpells, coverageHealSpells, coverageEffectSpells, coverage2Spells(), coverage3Spells, coverage3AreaSpells, storySpellContracts(), coverage4Spells(), coverage5Spells, coverage6Spells, coverage6AreaSpells, coverage7AreaSpells, waitingSpells, gravitySpells, windSpells, movingSpells, conjuredSpirits, wishSpells, giantInsectSpells, quakeSpells, stormSpells, polymorphSpells, listCircleSpells, listSelfSpells, list2Spells, saveSpells, findSteedSpells, guardianSpells, heldContracts, animateObjectsSpells, arcaneHandSpells)
}

// CohortSpellByID returns a cohort spell's contract.
func CohortSpellByID(id string) (CohortSpell, bool) {
	if power, ok := itemPowers[id]; ok {
		return power, true
	}
	for _, s := range cohortSpellContracts() {
		if s.ID == id {
			return s, true
		}
	}
	return CohortSpell{}, false
}

// SpellChoice is one explicit option of a cohort spell. Slotless choices spend
// no spell slot, so no slot level is chosen with them.
type SpellChoice struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Slotless bool   `json:"slotless,omitempty"`
}

// Choices lists the spell's options. When Required, one must be chosen.
func (s CohortSpell) Choices() []SpellChoice {
	out := append(append(circleChoices(s.ID), rangerChoices(s.ID)...), paladinWave3Choices(s.ID)...)
	out = append(out, coverage3Choices(s.ID)...)
	out = append(out, coverage4Choices(s.ID)...)
	out = append(out, coverage5Choices(s.ID)...)
	out = append(out, coverage6Choices(s.ID)...)
	out = append(out, coverage7Choices(s.ID)...)
	out = append(out, listChoices(s.ID)...)
	out = append(out, saveChoices(s.ID)...)
	out = append(out, warlockSpellChoices(s.ID)...)
	out = append(out, storyChoices(s.ID)...)
	out = append(out, heldChoices(s.ID)...)
	out = append(out, waitingChoices(s.ID)...)
	out = append(out, moveChoices(s.ID)...)
	out = append(out, stormChoices(s.ID)...)
	out = append(out, spiritChoices(s.ID)...)
	out = append(out, globeChoices(s.ID)...)
	out = append(out, arcaneHandChoices(s.ID)...)
	out = append(out, polymorphChoices(s.ID)...)
	out = append(out, wishChoices(s.ID)...)
	// A Ritual with a mode of its own lists each mode as a Ritual in its choices.
	if s.Ritual && s.ID != AlarmSpell && s.ID != LocateAnimalsOrPlants && s.ID != FindFamiliarSpell && s.ID != CommuneNatureSpell {
		out = append(out, SpellChoice{CohortRitual, "Cast as a Ritual (10 minutes longer; no slot)", true})
	}
	switch s.ID {
	case MagicAuraSpell:
		out = append(out, FalseAuraChoices()...)
		out = append(out, MagicMaskChoices()...)
	case DetectMagicID:
		out = append(out, SpellChoice{CohortSense, "Sense the magic around you (no action)", true}, SpellChoice{CohortStudyAura, "See the aura of one creature or object (Magic action)", true})
	case DetectEvilGoodSpell, DetectPoisonSpell:
		out = append(out, SpellChoice{CohortSense, "Sense again (no action)", true})
	case LocateCreatureSpell:
		out = append(out, SpellChoice{ID: "specific", Label: "A specific creature familiar to you"})
		for _, kind := range LocateCreatureKinds {
			out = append(out, SpellChoice{ID: "nearest-" + kind, Label: "The nearest creature of type " + kind})
		}
		out = append(out, SpellChoice{CohortSense, "Sense again (no action)", true})
	case LocateObjectSpell:
		out = append(out, SpellChoice{ID: "specific", Label: "A specific object you have seen within 30 feet"})
		for _, kind := range LocateObjectKinds {
			out = append(out, SpellChoice{ID: "nearest-" + kind, Label: "The nearest " + kind})
		}
		out = append(out, SpellChoice{CohortSense, "Sense again (no action)", true})
	case DispelEvilAndGoodSpell:
		out = append(out,
			SpellChoice{CohortBreak, "Break Enchantment: no Celestial, Elemental, Fey, Fiend or Undead possesses a creature you touch any longer, or has it Charmed or Frightened (Magic action; ends the spell)", true},
			SpellChoice{CohortDismiss, "Dismissal: send a Celestial, Elemental, Fey, Fiend or Undead within 5 feet back to its home plane, unless it succeeds on a Charisma save (Magic action; ends the spell)", true})
	case GeasSpell:
		out = append(out, SpellChoice{GeasDisobeyed, "Resolve a declared act against your Geas (no action; 5d10 Psychic damage, once a day)", true})
	case WardingBondSpell:
		out = append(out, SpellChoice{CohortEnd, "Dismiss your Warding Bond (no action)", true})
	case CreateUndeadSpell, AnimateDeadSpell:
		if s.ID == CreateUndeadSpell {
			out = append(out, undeadChoices...)
		}
		out = append(out, SpellChoice{ID: CohortReassert, Label: "Reassert control over creatures you animated with this spell"})
	case FindSteedSpell:
		out = append(out, SteedChoices()...)
	case GiantInsectSpell:
		out = append(out, insectChoices...)
	case FindFamiliarSpell:
		out = append(out, FamiliarChoices()...)
		out = append(out, SpellChoice{CohortFamiliarSenses, "See and hear through your familiar (Bonus Action; no cost)", true},
			SpellChoice{CohortFamiliarDismiss, "Dismiss your familiar to a pocket dimension (Magic action; no cost)", true},
			SpellChoice{CohortFamiliarDismissForever, "Dismiss your familiar forever (Magic action; no cost)", true},
			SpellChoice{CohortFamiliarReappear, "Have your dismissed familiar reappear within 30 feet (Magic action; no cost)", true})
	case SendingSpell:
		out = append(out, SpellChoice{ID: MessageReadReply, Label: "Read the private reply receipt (no action)", Slotless: true})
	case MessageSpell:
		out = append(out, SpellChoice{ID: MessageReadReply, Label: "Read the private reply receipt (no action)", Slotless: true}, SpellChoice{ID: MessageDismiss, Label: "Dismiss the current Message (no action)", Slotless: true})
	case PowerWordHealSpell:
		out = append(out, SpellChoice{ID: PowerWordHealStand, Label: "Also let a Prone target spend its Reaction to stand up (encounter only)"})
	case GreaterRestoration:
		out = append(out, SpellChoice{ID: ConditionCharmed, Label: "The Charmed condition"}, SpellChoice{ID: ConditionPetrified, Label: "The Petrified condition"}, SpellChoice{ID: GreaterRestorationExhaustion, Label: "One Exhaustion level"}, SpellChoice{ID: RestoreHPMaximum, Label: "One reduction to the Hit Point maximum"}, SpellChoice{ID: GreaterRestorationCurse, Label: "One curse, or an Attunement to a cursed magic item"}, SpellChoice{ID: GreaterRestorationAbility, Label: "Every reduction to one ability score"}, SpellChoice{ID: GreaterRestorationMemory, Label: "What Modify Memory changed"}, SpellChoice{ID: GreaterRestorationMind, Label: "A Befuddlement"})
	case GuidanceSpell:
		skills := make([]string, 0, len(skillAbilities))
		for skill := range skillAbilities {
			skills = append(skills, skill)
		}
		slices.Sort(skills)
		for _, skill := range skills {
			out = append(out, SpellChoice{ID: skill, Label: damageLabel(skill)})
		}
	case ResistanceSpell:
		for _, damageType := range resistanceChoices {
			out = append(out, SpellChoice{ID: damageType, Label: damageLabel(damageType)})
		}
	case SummonDragonSpell:
		out = append(out, SummonDragonChoices()...)
	case AlterSelfSpell:
		out = append(out, AlterSelfSpellChoices()...)
	case ArcaneEyeSpell:
		out = append(out, SpellChoice{ID: ArcaneEyeMove, Label: "Move your eye up to 30 feet (Bonus Action)", Slotless: true}, SpellChoice{ID: ArcaneEyePerceive, Label: "Perceive through the live Arcane Eye", Slotless: true})
	}
	return out
}

// ChoiceRequired reports a spell that cannot be cast without a choice.
func (s CohortSpell) ChoiceRequired() bool {
	return s.ID == CommuneNatureSpell || s.ID == LocateObjectSpell || s.ID == LocateCreatureSpell || s.ID == GuidanceSpell || s.ID == ResistanceSpell || s.ID == GreaterRestoration || s.ID == LesserRestoration || s.ID == EnhanceAbilitySpell || s.ID == AlarmSpell || s.ID == SummonDragonSpell || s.ID == AlterSelfSpell || wave2ChoiceRequired(s.ID) || arcaneWave3ChoiceRequired(s.ID) || s.ID == ChromaticOrbSpell || s.ID == BlindnessDeafnessSpell || s.ID == SorcerousBurstSpell || s.ID == CommandSpell || s.ID == FindFamiliarSpell || s.ID == FindSteedSpell || paladinWave3ChoiceRequired(s.ID) || s.ID == HexSpell || s.ID == FireShieldSpell || s.ID == BestowCurseSpell || s.ID == EnlargeReduceSpell || s.ID == DragonsBreathSpell || s.ID == EyebiteSpell || s.ID == SuggestionSpell || s.ID == MassSuggestionSpell || s.ID == ModifyMemorySpell || s.ID == ImprisonmentSpell || s.ID == ConjureElementalSpell || s.ID == GiantInsectSpell || saveChoiceRequired(s.ID) || storyChoiceRequired(s.ID) || s.ID == ArcaneHandSpell || s.ID == PolymorphSpell || s.ID == WishSpell
}

// ParseCohortEntry splits a spell entry and accepts only a listed choice.
// Metamagic options after a "+" are split off first (SplitMetamagicEntry).
func ParseCohortEntry(entry string) (CohortSpell, string, bool) {
	entry, _, valid := SplitMetamagicEntry(entry)
	if !valid {
		return CohortSpell{}, "", false
	}
	id, choice, chosen := strings.Cut(entry, ":")
	spell, ok := CohortSpellByID(id)
	if !ok || (chosen && choice == "") {
		return CohortSpell{}, "", false
	}
	if id == ProtectionFromEnergySpell {
		if normal, via := strings.CutPrefix(choice, FamiliarTouchChoicePrefix); via {
			choice = normal
			if strings.Contains(entry, "+") || choice == "" {
				return spell, choice, false
			}
		}
	}
	if choice == "" {
		return spell, "", true
	}
	if id == SummonDragonSpell {
		dragon, valid := ParseDragonCast(choice)
		if dragon.Brief {
			spell.Concentration = 0
		}
		return spell, choice, valid
	}
	if id == AlterSelfSpell {
		if _, changing := AlterSelfChange(choice); changing {
			return spell, choice, true
		}
		return spell, choice, AlterSelfChoice(choice)
	}
	if id == GlibnessSpell && GlibnessFollowUp(choice) {
		return spell, choice, true
	}
	if id == WishSpell && choice == WishRestDay {
		return spell, choice, true
	}
	if id == SpeakDeadSpell && DeadFollowUp(choice) {
		return spell, choice, true
	}
	if id == FreezingSphereSpell && GlobeUse(choice) {
		return spell, choice, true
	}
	if id == ArcaneEyeSpell && (choice == ArcaneEyeMove || choice == ArcaneEyePerceive) {
		return spell, choice, true
	}
	if id == EyebiteSpell {
		_, retarget := EyebiteRetargetChoice(choice)
		return spell, choice, EyebiteChoice(choice) || retarget || choice == CohortShake
	}
	if id == ContactOtherPlaneSpell {
		if _, valid := ContactQuestion(choice); valid || choice == ContactDismiss {
			return spell, choice, true
		}
	}
	if id == LegendLoreSpell {
		_, valid := LegendLoreChoice(choice)
		return spell, choice, valid
	}
	if ChainCast(choice) || WildCompanionCast(choice) {
		if id != FindFamiliarSpell {
			return spell, choice, false
		}
		spell.Casting = CastingAction
		return spell, choice, true
	}
	// A later use is listed only while the spell is live (StorySpell.Uses).
	if StoryUse(choice) {
		return spell, choice, storyUseOf(id, choice)
	}
	if IsToldItem(id) {
		return spell, choice, ToldUse(id, choice) || slices.ContainsFunc(toldPowerChoices(id), func(c SpellChoice) bool { return c.ID == choice })
	}
	// The caster's own access decides a free casting (CohortAccessReason).
	if FreeCast(choice) {
		return spell, choice, spell.Level > 0
	}
	return spell, choice, slices.ContainsFunc(append(spell.Choices(), ImprovedPotentChoices(spell.ID)...), func(c SpellChoice) bool { return c.ID == choice })
}

// FollowUp reports a choice that only reads or ends a live effect: no slot,
// component or new effect.
func FollowUp(choice string) bool {
	_, contactQuestion := ContactQuestion(choice)
	_, alterSelfChange := AlterSelfChange(choice)
	_, eyebiteRetarget := EyebiteRetargetChoice(choice)
	_, elementals := ElementalStrike(choice)
	return elementals || IsPowerUse(choice) || choice == TeleportCircleStudy || choice == GeasDisobeyed || alterSelfChange || MovesArea(choice) || choice == NextTurn || GlobeUse(choice) || choice == DancingLightsMove || choice == MageHandControl || choice == HallucinatoryWitness || choice == ScryingObserve || ClairvoyanceFollowUp(choice) || choice == ArcaneEyeMove || eyebiteRetarget || choice == ProgrammedIllusionTrigger || choice == ProgrammedIllusionStatus || choice == ScriptDismiss || choice == MagicMouthTrigger || MisleadFollowUp(choice) || choice == SilentImageMove || choice == MajorImageMove || GlibnessFollowUp(choice) || DeadFollowUp(choice) || contactQuestion || choice == ContactDismiss || FamiliarFollowUp(choice) || choice == CohortSense || choice == CohortStudyAura || choice == CohortReadThoughtsAgain || choice == CohortProbeThoughts || choice == MessageReadReply || choice == MessageDismiss || choice == CohortEnd || choice == CohortShake || choice == CohortSteedBonus || choice == CohortDisperse || choice == CohortMove || choice == CohortExtinguish || choice == CohortRelease || choice == CohortReinvoke || DispelEvilUse(choice) || ConjuredChoice(choice) || DominateOrder(choice) || Compels(choice) || MeldChoice(choice) || choice == MessengerJourney || PlantTerrainChoice(choice) || BeadChoice(choice) || HandLater(choice) || choice == WishRestDay || StoryUse(choice)
}

// SpellCohortFixture stores the isolated caster's entitlement, its entitled
// spells, its spell slots by level (index 0 is level 1) and its Warding Bond.
type SpellCohortFixture struct {
	Profile  string           `json:"profile"`
	Entitled bool             `json:"isolated_entitlement"`
	Spells   []string         `json:"spells"`
	Slots    [9]int           `json:"slots"`
	Bond     *WardingBondLink `json:"warding_bond"`
	// Locate is what the live Locate Object concentration searches for.
	Locate *LocateSearch `json:"locate"`
	// Area is the slot of the live concentration area.
	Area *AreaCast `json:"area,omitempty"`
	// DruidicWarrior marks a Ranger who chose the Druidic Warrior Fighting
	// Style, so Druid cantrips are on its list.
	DruidicWarrior bool `json:"druidic_warrior,omitempty"`
	// FightingStyle is the Ranger's saved Fighting Style choice, and
	// CantripReplacedAt the Ranger level of its latest cantrip choice
	// (ranger_style.go).
	FightingStyle     string `json:"fighting_style,omitempty"`
	CantripReplacedAt int    `json:"cantrip_replaced_at,omitempty"`
	// Subclass is the Ranger's chosen Hunter and HuntersPrey its one Hunter's
	// Prey option (hunter.go); both are empty for a Cleric.
	Subclass    string `json:"subclass,omitempty"`
	HuntersPrey string `json:"hunters_prey,omitempty"`
	// DefensiveTactics is the level 7 Hunter's one chosen option, and
	// FavoredEnemySpent the Ranger's spent Favored Enemy uses
	// (ranger_features.go).
	DefensiveTactics  string `json:"defensive_tactics,omitempty"`
	FavoredEnemySpent int    `json:"favored_enemy_spent,omitempty"`
	// Alarms are the caster's live Alarm wards.
	Alarms []AlarmWard `json:"alarms,omitempty"`
	// PreparedRest is the campaign second of the completed Long Rest after
	// which a class feature Ranger last replaced a spell (ranger_casting.go).
	PreparedRest *int `json:"prepared_rest,omitempty"`
	// ItemEffects are the live spells items cast that no concentration holds
	// (item_casting.go).
	ItemEffects []ItemEffect `json:"item_effects,omitempty"`
	// Flame is the flame the caster's Produce Flame holds.
	Flame *FlameEffect `json:"flame,omitempty"`
	// Daylight is the caster's latest Daylight.
	Daylight *DaylightEffect `json:"daylight,omitempty"`
	// Prestidigitation lists the caster's live noninstantaneous effects, and
	// Divinations counts its Augury and Divination castings since a Long Rest.
	Prestidigitation []PrestidigitationEffect `json:"prestidigitation,omitempty"`
	Divinations      *DivinationLedger        `json:"divinations,omitempty"`
	// Eyebite records the one live casting and only creatures that succeeded
	// against it. A failed target may be chosen again, as the spell permits.
	Eyebite *EyebiteLedger `json:"eyebite,omitempty"`
	// Globe is the caster's Freezing Sphere that waits to be thrown.
	Globe *HeldGlobe `json:"globe,omitempty"`
}

type EyebiteLedger struct {
	CastID    string   `json:"cast_id"`
	StartedAt int      `json:"started_at"`
	ExpiresAt int      `json:"expires_at"`
	Succeeded []string `json:"succeeded,omitempty"`
}

func (e *EyebiteLedger) Live(c *Concentration, now int) bool {
	return e != nil && e.CastID != "" && e.StartedAt >= 0 && e.ExpiresAt-e.StartedAt == EyebiteSeconds &&
		c != nil && c.ID == e.CastID && c.Spell == EyebiteSpell && c.StartedAt == e.StartedAt && c.ExpiresAt == e.ExpiresAt &&
		now >= e.StartedAt && now < e.ExpiresAt
}

// WardingBondLink is the caster's one live Warding Bond.
type WardingBondLink struct {
	CastID    string `json:"cast_id"`
	TargetID  string `json:"target_id"`
	StartedAt int    `json:"started_at"`
	ExpiresAt int    `json:"expires_at"`
}

// LocateSearch names one specific known object, or a kind.
type LocateSearch struct {
	ObjectID string `json:"object_id,omitempty"`
	Kind     string `json:"kind,omitempty"`
	// Creature marks Locate Creature's search: a creature, not an object.
	Creature bool `json:"creature,omitempty"`
}

// clericSlots is the Cleric table's spell slots by level (PDF p. 36).
var clericSlots = [20][9]int{
	{2}, {3}, {4, 2}, {4, 3}, {4, 3, 2}, {4, 3, 3}, {4, 3, 3, 1}, {4, 3, 3, 2}, {4, 3, 3, 3, 1}, {4, 3, 3, 3, 2},
	{4, 3, 3, 3, 2, 1}, {4, 3, 3, 3, 2, 1}, {4, 3, 3, 3, 2, 1, 1}, {4, 3, 3, 3, 2, 1, 1}, {4, 3, 3, 3, 2, 1, 1, 1},
	{4, 3, 3, 3, 2, 1, 1, 1}, {4, 3, 3, 3, 2, 1, 1, 1, 1}, {4, 3, 3, 3, 3, 1, 1, 1, 1}, {4, 3, 3, 3, 3, 2, 1, 1, 1}, {4, 3, 3, 3, 3, 2, 2, 1, 1},
}

// clericLevelXP is the experience each total level needs.
var clericLevelXP = [21]int{0, 0, 300, 900, 2700, 6500, 14000, 23000, 34000, 48000, 64000, 85000, 100000, 120000, 140000, 165000, 195000, 225000, 265000, 305000, 355000}

// SlotsLeft is the total of the fixture's remaining slots.
func (f *SpellCohortFixture) slotsLeft() int {
	total := 0
	for _, n := range f.Slots {
		total += n
	}
	return total
}

// IsSpellCohortFixture reports a sheet that casts through the cohort path:
// the cohort Cleric, or a class feature Sorcerer, Wizard or Paladin with the
// cast entitlement (arcane_casting.go, paladin_casting.go).
func IsSpellCohortFixture(sheet *CharacterSheet) bool {
	if sheet == nil {
		return false
	}
	if IsMulticlassFixture(sheet) {
		return sheet.Spellcasting != nil && sheet.Spellbook != nil
	}
	if IsFeatSelectionFixture(sheet) {
		return sheet.Spellcasting != nil
	}
	if IsClassFeatureFixture(sheet) && sheet.Spellcasting != nil {
		// A class without Spellcasting has it only from Magic Initiate.
		return slices.ContainsFunc([]string{"fighter-", "rogue-", "monk-", "barbarian-"}, func(p string) bool { return strings.HasPrefix(sheet.Scope, p) }) || strings.HasPrefix(sheet.Scope, "sorcerer-") || strings.HasPrefix(sheet.Scope, "wizard-") || strings.HasPrefix(sheet.Scope, "paladin-") || strings.HasPrefix(sheet.Scope, "druid-") || strings.HasPrefix(sheet.Scope, "warlock-") || strings.HasPrefix(sheet.Scope, "cleric-") || strings.HasPrefix(sheet.Scope, "bard-") || strings.HasPrefix(sheet.Scope, "ranger-")
	}
	return CohortClass(sheet) != ""
}

// projectSpellCohortFixture derives a Cleric's or Ranger's sheet. Every
// field another fixture owns must be empty. Proficiency and cantrips follow the
// total character level; a Ranger's total level is its Ranger level.
func projectSpellCohortFixture(sheet *CharacterSheet, b *Build, level, hp, maxHP, xp int) (*CharacterSheet, error) {
	c := b.Casting
	f := c.SpellCohort
	other := otherCasting(c)
	class, ok := cohortClassOf(b)
	if !ok || level < 1 || level > 20 || !f.Entitled || len(f.Spells) == 0 || other != (CastingBuild{}) || (f.DruidicWarrior && (class.id != "ranger" || level < 2)) || len(f.Alarms) > 16 || slices.ContainsFunc(f.Alarms, func(w AlarmWard) bool { return !w.valid() }) || (f.Flame != nil && !f.Flame.valid()) || (f.Daylight != nil && !f.Daylight.valid()) || (f.Globe != nil && !f.Globe.valid()) || !f.validWave3() || b.Wizard != nil || b.Bard != nil || b.Barbarian != nil || b.Features != nil || b.Advancement != nil || b.FightingStyle != "" || b.Armor != "none" || b.Shield || b.SecondWind != 0 || b.ActionSurgeSpent || b.LastFighterLongRest != nil {
		return nil, fmt.Errorf("supported spell cohort projection: the entitled isolated Cleric or Ranger fixture of total level 1 to 20 only")
	}
	sheet.Scope = fmt.Sprintf("%s-%d%s", class.id, level, cohortScopeSuffix)
	sheet.Proficiency = derived(term(fmt.Sprintf("Level %d proficiency", level), 2+(level-1)/4, "character/proficiency"))
	if err := projectAbilities(sheet, b, class.label, class.id+"/core-traits", class.saves...); err != nil {
		return nil, err
	}
	constitution := sheet.Abilities["constitution"].Modifier.Value
	terms := []Term{term(class.label+" first-level Hit Die", class.hitDie, class.id+"/core-traits"), term("constitution", constitution, "character/hit-points")}
	if level > 1 {
		terms = append(terms, term(fmt.Sprintf("Levels 2 to %d (fixed %d + Constitution each)", level, class.hitFixed), (level-1)*max(1, class.hitFixed+constitution), "character/level-advancement"))
	}
	sheet.MaxHP = derived(terms...)
	if maxHP != sheet.MaxHP.Value || hp < 0 || hp > maxHP || xp < clericLevelXP[level] || b.HitDice < 0 || b.HitDice > level {
		return nil, fmt.Errorf("invalid spell cohort fixture vitals or resources")
	}
	sheet.HP = derived(term("Current hit points", hp, "character/hit-points"))
	dexterity := sheet.Abilities["dexterity"].Modifier.Value
	sheet.Defenses["armor-class"] = derived(term("Unarmored", 10, "armor/unarmored"), term("dexterity", dexterity, "character/ability-modifiers"))
	sheet.Defenses["initiative"] = derived(term("dexterity", dexterity, "combat/initiative"))
	sheet.Resources = []Resource{}
	table := class.slots(level)
	for i, maximum := range table {
		if f.Slots[i] < 0 || f.Slots[i] > maximum {
			return nil, fmt.Errorf("invalid spell cohort fixture slots")
		}
		if maximum > 0 {
			sheet.Resources = append(sheet.Resources, Resource{fmt.Sprintf("spell-slot-%d", i+1), fmt.Sprintf("Level %d spell slots", i+1), f.Slots[i], maximum, prefix + class.id + "/spellcasting"})
		}
	}
	sheet.Resources = append(sheet.Resources, Resource{"hit-dice", fmt.Sprintf("Hit Dice (d%d)", class.hitDie), b.HitDice, level, prefix + "character/hit-dice"})
	sheet.Capabilities = []Capability{}
	sheet.Spellcasting = &Spellcasting{Ability: "wisdom", Modifier: sheet.Abilities["wisdom"].Modifier, Spells: []Spell{}}
	for i, id := range f.Spells {
		spell, ok := CohortSpellByID(id)
		if !ok || slices.Contains(f.Spells[:i], id) || (class.id == "ranger" && RangerSpellAccess(id, f.DruidicWarrior) != nil) {
			return nil, fmt.Errorf("invalid spell cohort fixture spell")
		}
		slots := []int{}
		for l := max(1, spell.Level); spell.Level > 0 && l <= 9; l++ {
			if table[l-1] > 0 {
				slots = append(slots, l)
			}
		}
		components := verbalComponents(spell)
		if spell.Somatic {
			components = append(components, "somatic")
		}
		if spell.MaterialText != "" {
			components = append(components, "material ("+spell.MaterialText+")")
		}
		sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, Spell{ID: id, Label: spell.Label, Known: true, Prepared: true, Playable: true, Components: components, ComponentsAvailable: c.CohortComponents(spell) == "", SlotLevels: slots, SourceID: prefix + "spells/" + id, Choices: spell.Choices(), ChoiceRequired: spell.ChoiceRequired()})
	}
	if err := validateRangerStyle(class.id, level, f); err != nil {
		return nil, err
	}
	if err := validateFavoredEnemy(class.id, level, f); err != nil {
		return nil, err
	}
	if class.id == "ranger" {
		projectFavoredEnemy(sheet, level, f)
		projectRangerStyle(sheet, level, f, wishedAway(b, fightingStyleGrant))
	}
	if err := projectCohortHunter(sheet, class.id, level, f); err != nil {
		return nil, err
	}
	if concentration := c.Concentration; concentration != nil {
		if !validConcentration(concentration, c) {
			return nil, fmt.Errorf("invalid saved concentration")
		}
		sheet.Concentration = concentration
	}
	sheet.Progression = Progression{xp, clericLevelXP[level], 0, prefix + "character/level-advancement"}
	if level < 20 {
		sheet.Progression.NextLevelXP = clericLevelXP[level+1]
	}
	return sheet, nil
}

// validCohortConcentration accepts the cohort's concentration spells with
// their exact durations and choices.
func validCohortConcentration(c *Concentration) bool {
	// An item or a Wish casts Bless for a class that doesn't have it.
	if c.Spell == BlessSpell && c.ItemDC > 0 {
		return validClassBless(c, [9]int{}, nil)
	}
	// Extended Spell doubled the duration it was cast with. Only Find the Path
	// lasts over 12 hours, and its day is already the 24 hour cap.
	if c.Extended && c.Spell != FindThePathSpell {
		plain := *c
		duration := c.ExpiresAt - c.StartedAt
		plain.Extended, plain.ExpiresAt = false, c.StartedAt+duration/2
		return duration%2 == 0 && validCohortConcentration(&plain)
	}
	spell, ok := CohortSpellByID(c.Spell)
	if !ok || spell.Concentration == 0 || c.RecipientID != "" && c.Spell != ShieldOfFaithSpell {
		return false
	}
	if c.Spell == HexSpell {
		return validHexConcentration(c)
	}
	if duration := c.ExpiresAt - c.StartedAt; c.Spell == HuntersMarkSpell {
		if !slices.Contains([]int{HuntersMarkSeconds(1), HuntersMarkSeconds(3), HuntersMarkSeconds(5)}, duration) || len(c.RecipientIDs) != 1 || c.Choice != "" {
			return false
		}
		return true
	} else if c.Spell == ConjureMinorElementalsSpell {
		// 10 minutes, with the slot level it was cast with.
		return duration == MinorElementalsSeconds && MinorElementalsSlot(&Concentration{Spell: c.Spell, StartedAt: c.StartedAt, ExpiresAt: c.ExpiresAt, Choice: c.Choice}, c.StartedAt) > 0 && len(c.RecipientIDs) == 0
	} else if IsDominateSpell(c.Spell) {
		// The span its slot gave; the charmed creatures are in the encounter.
		return slices.ContainsFunc([]int{4, 5, 6, 7, 8, 9}, func(slot int) bool { return DominateSeconds(c.Spell, slot) == duration }) && c.Choice == "" && len(c.RecipientIDs) == 0
	} else if c.Spell == BestowCurseSpell {
		// 1 minute, or 10 minutes with a level 4 slot; the curse is in the encounter.
		return (duration == BestowCurseSeconds(3) || duration == BestowCurseSeconds(4)) && c.Choice == "" && len(c.RecipientIDs) == 0
	} else if duration != spell.Concentration {
		return false
	}
	switch c.Spell {
	case EnthrallSpell:
		return validEnthrallRecipients(c)
	case GuidanceSpell:
		_, known := skillAbilities[c.Choice]
		return known && len(c.RecipientIDs) == 1
	case ResistanceSpell:
		return slices.Contains(resistanceChoices, c.Choice) && len(c.RecipientIDs) == 1
	case EnhanceAbilitySpell:
		return slices.Contains(EnhanceAbilities, c.Choice) && len(c.RecipientIDs) >= 1 && len(c.RecipientIDs) <= EnhanceAbilityTargets(9)
	case EnlargeReduceSpell:
		if ResizesObject(c.Choice) {
			return len(c.RecipientIDs) == 0
		}
		return (c.Choice == EnlargeChoice || c.Choice == ReduceChoice) && len(c.RecipientIDs) == 1
	case DragonsBreathSpell:
		return slices.Contains(DragonsBreathTypes, c.Choice) && len(c.RecipientIDs) == 1
	case AlterSelfSpell:
		return AlterSelfChoice(c.Choice) && len(c.RecipientIDs) == 1
	case StoneskinSpell:
		return c.Choice == "" && len(c.RecipientIDs) == 1
	case ProtectionFromEnergySpell:
		return slices.Contains(ProtectionTypes, c.Choice) && len(c.RecipientIDs) == 1
	case PassWithoutTrace:
		return c.Choice == "" && len(c.RecipientIDs) >= 1 && len(c.RecipientIDs) <= PassWithoutTraceMaxTargets
	case BeaconOfHopeSpell, HolyAuraSpell:
		return c.Choice == "" && len(c.RecipientIDs) >= 1
	case MisleadSpell, MindSpikeSpell:
		return c.Choice == "" && len(c.RecipientIDs) <= 1
	case InvisibilitySpell, GreaterInvisibilitySpell, FlySpell, GaseousFormSpell, SpiderClimbSpell:
		return c.Choice == "" && len(c.RecipientIDs) >= 1 && len(c.RecipientIDs) <= BuffTargets(c.Spell, 9)
	case ConjureElementalSpell:
		return ElementalDamage(c.Choice) != "" && len(c.RecipientIDs) == 0
	case PolymorphSpell:
		_, err := BeastFormRecord(c.Choice)
		return err == nil && len(c.RecipientIDs) == 1
	case SummonDragonSpell:
		cast, ok := ParseDragonCast(c.Choice)
		return ok && !cast.Brief && len(c.RecipientIDs) == 0
	case ProtectionFromEvilAndGoodSpell, ResilientSphereSpell:
		return c.Choice == "" && len(c.RecipientIDs) == 1
	}
	return c.Choice == "" && len(c.RecipientIDs) == 0
}

// ComponentNeed is the spell's components for the shared component adapter.
// Every cohort spell has a Verbal component.
func (s CohortSpell) ComponentNeed() ComponentNeed {
	return ComponentNeed{Label: s.Label, Verbal: !s.NoVerbal, Somatic: s.Somatic, Material: s.MaterialText, Costly: s.Costly, Consumed: strings.Contains(s.MaterialText, "consumed")}
}

// CohortComponents names the missing component through the shared component
// adapter, or returns "". The fixture is an unarmored class caster; its priced
// or consumed materials are found by the cast's own material check at
// preparation and consumed in the confirmation, so a focus never replaces them.
func (c *CastingBuild) CohortComponents(spell CohortSpell) string {
	return ResolveCastComponents(spell.ComponentNeed(), ComponentAccess{Source: CastFromClass, Voice: c.Verbal, FreeHand: c.Somatic, Focus: c.Focus, MaterialOwned: true})
}

// CastTiming resolves the cast's casting time through the shared Ritual and
// longer-casting adapter. The entitlement stands for preparation.
func (s CohortSpell) CastTiming(choice string, slot int) (CastTiming, error) {
	normal := 6
	switch s.Casting {
	case CastingMinute:
		normal = 60
	case CastingTenMinutes:
		normal = 600
	case CastingHour:
		normal = 3600
	case CastingEightHours:
		normal = EnrichmentCastSeconds
	case CastingTwelveHours:
		normal = 12 * storyHour
	case CastingDay:
		normal = storyDay
	default:
		normal = max(normal, WorkDays(s.Casting)*storyDay)
	}
	if s.ID == PlantGrowthSpell && choice == PlantEnrichment && !s.Wished {
		normal = EnrichmentCastSeconds
	}
	return ResolveCastTiming(s.Label, normal, s.Ritual, true, IsRitualChoice(choice), slot)
}

// WardingBondDismissal checks a dismissal of the caster's own Warding Bond
// through the shared dismissal adapter; it costs no action. It returns "" when
// the bond can be dismissed.
func WardingBondDismissal(bond *WardingBondLink, casterID string, incapacitated bool, now int) string {
	if bond == nil {
		return "No Warding Bond to dismiss."
	}
	span := EffectSpan{CastID: bond.CastID, CasterID: casterID, Spell: WardingBondSpell, RecipientID: bond.TargetID, StartedAt: bond.StartedAt, ExpiresAt: bond.ExpiresAt}
	if _, err := DismissSpan([]EffectSpan{span}, bond.CastID, casterID, incapacitated, now); err != nil {
		if bond.ExpiresAt <= now {
			return "No Warding Bond to dismiss."
		}
		return strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + "."
	}
	return ""
}

// CantripTier is 1, plus one at total character levels 5, 11 and 17.
func CantripTier(level int) int {
	tier := 1
	for _, threshold := range []int{5, 11, 17} {
		if level >= threshold {
			tier++
		}
	}
	return tier
}

// CohortRange is the spell's range for a caster of this total level. Spare the
// Dying's range doubles at each cantrip tier.
func CohortRange(spell CohortSpell, level int) int {
	// Flame Blade is a self spell whose blade strikes a creature within reach.
	if spell.ID == FlameBladeSpell {
		return 5
	}
	if spell.ID == SpareTheDyingSpell {
		return spell.RangeFeet << (CantripTier(level) - 1)
	}
	return spell.RangeFeet
}

// AidBonus is 5, plus 5 for each slot level above two.
func AidBonus(slot int) int { return 5 * (slot - 1) }

// MagicWeaponBonus is +1 with a level 2 slot, +2 with level 3 to 5 and +3 with
// level 6 or higher.
func MagicWeaponBonus(slot int) int {
	switch {
	case slot >= 6:
		return 3
	case slot >= 3:
		return 2
	}
	return 1
}

// WardingBondTerm is the fixed +1 Warding Bond adds to AC and saving throws.
func WardingBondTerm() Term { return term("Warding Bond", 1, "spells/warding-bond") }

// WardingBondResistances is Resistance to every damage type, from one cast.
func WardingBondResistances(castID string) []ResistanceSource {
	var out []ResistanceSource
	for _, damageType := range strings.Fields(damageTypeNames) {
		out = append(out, ResistanceSource{ID: WardingBondSpell + "-" + castID + "-" + damageType, DamageType: damageType, Name: "Warding Bond", Origin: "Warding Bond", Ends: "when the spell ends"})
	}
	return out
}

// RollCohortDice rolls count dice of sides and returns them with their total.
func RollCohortDice(count, sides int, dice Dice) ([]int, int, error) {
	if dice == nil {
		return nil, 0, fmt.Errorf("dice source required")
	}
	rolls, total := make([]int, 0, count), 0
	for range count {
		v := dice.Intn(sides)
		if v < 0 || v >= sides {
			return nil, 0, fmt.Errorf("invalid d%d", sides)
		}
		rolls = append(rolls, v+1)
		total += v + 1
	}
	return rolls, total, nil
}

// MassHealingWordRoll rolls the one healing result every recipient regains:
// 2d4, plus 1d4 for each slot level above three, plus the casting modifier.
func MassHealingWordRoll(slot, modifier int, dice Dice) ([]int, int, error) {
	if slot < 3 || slot > 9 {
		return nil, 0, fmt.Errorf("Mass Healing Word takes a level 3 or higher slot")
	}
	rolls, total, err := RollCohortDice(2+slot-3, 4, dice)
	return rolls, max(0, total+modifier), err
}

// SacredFlameResult is one Dexterity save and its damage. A target gains no
// bonus from Half or Three-Quarters Cover, and a success deals no damage.
type SacredFlameResult struct {
	SaveDie   int
	SaveBless *BlessRoll
	// SaveBane is the d4 a Bane on the creature took off its save.
	SaveBane *BlessRoll
	Success  bool
	Dice     []int
	Damage   int
}

// ResolveSacredFlame rolls the save against dc, then one d8 per cantrip tier
// on a failure.
func ResolveSacredFlame(level, dc, saveModifier int, bless, bane string, dice Dice) (*SacredFlameResult, error) {
	rolls, _, err := RollCohortDice(1, 20, dice)
	if err != nil {
		return nil, err
	}
	r := &SacredFlameResult{SaveDie: rolls[0], Dice: []int{}}
	if r.SaveBless, err = rollBless(bless, dice); err != nil {
		return nil, err
	}
	if r.SaveBane, err = rollBane(bane, dice); err != nil {
		return nil, err
	}
	if r.Success = r.SaveDie+saveModifier+r.SaveBless.Bonus()-r.SaveBane.Bonus() >= dc; r.Success {
		return r, nil
	}
	r.Dice, r.Damage, err = RollCohortDice(CantripTier(level), 8, dice)
	return r, err
}

// ReposeInterval is one Gentle Repose on remains, in campaign seconds.
type ReposeInterval struct {
	CastID    string `json:"cast_id"`
	StartedAt int    `json:"started_at"`
	ExpiresAt int    `json:"expires_at"`
}

// RevivalElapsed is the time since death that counts against a revival
// deadline: time under any Gentle Repose does not count, and overlapping casts
// are never subtracted twice.
func RevivalElapsed(diedAt, now int, reposes []ReposeInterval) int {
	sorted := slices.Clone(reposes)
	slices.SortFunc(sorted, func(a, b ReposeInterval) int { return a.StartedAt - b.StartedAt })
	elapsed, covered := max(0, now-diedAt), diedAt
	for _, r := range sorted {
		start, end := max(r.StartedAt, covered), min(r.ExpiresAt, now)
		if end > start {
			elapsed -= end - start
			covered = end
		}
	}
	return elapsed
}

// CohortCastReceipt is the saved, public account of one cohort cast or its
// follow-up. It never holds another creature's saving throw modifier or DC, and
// holds Hit Points only for the player's own characters.
// BefuddlementSaveReceipt holds only the rolled save dice and outcome, not
// the target's hidden save modifier, total, or private defense facts.
type BefuddlementSaveReceipt struct {
	Dice      []int `json:"dice,omitempty"`
	Success   bool  `json:"success"`
	Automatic bool  `json:"automatic,omitempty"`
}
type DispelledLink struct {
	CastID      string `json:"cast_id"`
	Spell       string `json:"spell"`
	RecipientID string `json:"recipient_id"`
}

type DispelCheck struct {
	CastID string       `json:"cast_id"`
	Spell  string       `json:"spell"`
	Check  CheckReceipt `json:"check"`
}

type CohortCastReceipt struct {
	// BreathDamageDealt is private transaction state for the recipient’s slotless exhalation.
	BreathDamageDealt    bool                      `json:"-"`
	EnthrallSaves        []EnthrallSaveReceipt     `json:"enthrall_saves,omitempty"`
	ReduceSave           *SaveRoll                 `json:"reduce_save,omitempty"`
	BefuddlementSave     *BefuddlementSaveReceipt  `json:"befuddlement_save,omitempty"`
	RulesVersion         string                    `json:"rules_version"`
	Kind                 string                    `json:"kind"`
	Spell                string                    `json:"spell"`
	Label                string                    `json:"label"`
	Choice               string                    `json:"choice,omitempty"`
	SlotLevel            int                       `json:"slot_level"`
	SlotsBefore          int                       `json:"slots_before"`
	SlotsAfter           int                       `json:"slots_after"`
	TimeBefore           int                       `json:"time_before"`
	TimeAfter            int                       `json:"time_after"`
	Before               *Concentration            `json:"before,omitempty"`
	After                *Concentration            `json:"after,omitempty"`
	DispelChecks         []DispelCheck             `json:"dispel_checks,omitempty"`
	Dispelled            []DispelledLink           `json:"dispelled,omitempty"`
	MinorIllusion        *MinorIllusionCastReceipt `json:"minor_illusion,omitempty"`
	MajorImage           *MajorImageCastReceipt    `json:"major_image,omitempty"`
	MisleadDouble        *MisleadDouble            `json:"mislead_double,omitempty"`
	MisleadBehavior      *MisleadBehavior          `json:"mislead_behavior,omitempty"`
	MisleadPerception    *MisleadPerception        `json:"mislead_perception,omitempty"`
	SilentImage          *MajorImageCastReceipt    `json:"silent_image,omitempty"`
	DisguiseSelf         *MajorImageCastReceipt    `json:"disguise_self,omitempty"`
	Seeming              *SeemingCastReceipt       `json:"seeming,omitempty"`
	HallucinatoryTerrain *HallucinatoryMark        `json:"hallucinatory_terrain,omitempty"`
	TerrainPresentation  *TerrainPresentation      `json:"terrain_presentation,omitempty"`
	DancingLights        *DancingLightsReceipt     `json:"dancing_lights,omitempty"`
	MageHand             *MageHandReceipt          `json:"mage_hand,omitempty"`
	ArcaneEye            *ArcaneEyeSensor          `json:"arcane_eye,omitempty"`
	AlterSelfAppearance  *AlterSelfAppearanceState `json:"alter_self_appearance,omitempty"`
	// Dice is the one effect roll: Sacred Flame damage or Mass Healing Word.
	Dice  []int `json:"dice,omitempty"`
	Total int   `json:"total,omitempty"`
	// Recall is the Boon of Spell Recall's die, when the cast rolled it.
	Recall *SpellRecallRoll `json:"spell_recall,omitempty"`
	// Metamagic is the Sorcerer's Metamagic on the cast and the points it
	// spent.
	Metamagic *MetamagicPlan `json:"metamagic,omitempty"`
	// Power is what the Evoker's features or Elemental Affinity changed.
	Power *PowerReceipt `json:"power,omitempty"`
	// Scroll is the reading of the Spell Scroll the spell was cast from. A
	// failed reading casts nothing.
	Scroll *ScrollReceipt `json:"scroll,omitempty"`
	// Charges is what the cast took from the charged item it was cast from.
	Charges *SpellItemUse `json:"charges,omitempty"`
	// Wish says that a Wish duplicated the spell. WishStress is what one of its other
	// uses did to the caster, and StressDamage what this spell cost a caster under it.
	Wish bool `json:"wish,omitempty"`
	// Intervention is what a Wish cast with Divine Intervention cost.
	Intervention *InterventionLock `json:"intervention,omitempty"`
	WishStress   *WishStress       `json:"wish_stress,omitempty"`
	StressDamage *StressDamage     `json:"stress_damage,omitempty"`
	// SlowCast is the Somatic-failure draw of a Slowed caster's spell.
	SlowCast       *SlowCastReceipt    `json:"slow_cast,omitempty"`
	Identified     *IdentifiedObject   `json:"identified,omitempty"`
	Scrying        *ScryingReceipt     `json:"scrying,omitempty"`
	MouthPlayback  *MagicMouthPlayback `json:"magic_mouth_playback,omitempty"`
	MagicMouth     *MagicMouthMark     `json:"magic_mouth,omitempty"`
	InstantSummons *InstantSummonsMark `json:"instant_summons,omitempty"`
	Glibness       *GlibnessReceipt    `json:"glibness,omitempty"`
	Dead           *DeadReceipt        `json:"dead,omitempty"`
	Contact        *ContactReceipt     `json:"contact,omitempty"`
	// CommandedAttacks are the blows a dominated creature struck with its
	// Reaction.
	CommandedAttacks   []*AttackReceipt    `json:"commanded_attacks,omitempty"`
	Results            []CohortResult      `json:"results"`
	Reason             string              `json:"reason"`
	SourceIDs          []string            `json:"source_ids"`
	ProgrammedIllusion *ProgrammedPlayback `json:"programmed_illusion,omitempty"`
}

// CohortResult is the cast's outcome for one target.
type CohortResult struct {
	Prismatic     *PrismaticRoll       `json:"prismatic,omitempty"`
	TargetID      string               `json:"target_id,omitempty"`
	Target        string               `json:"target"`
	Outcome       string               `json:"outcome"`
	HPBefore      *int                 `json:"hp_before,omitempty"`
	HPAfter       *int                 `json:"hp_after,omitempty"`
	Heightened    bool                 `json:"heightened,omitempty"`
	DamageDice    []int                `json:"damage_dice,omitempty"`
	PrayerHitDice *PrayerHitDiceResult `json:"prayer_hit_dice,omitempty"`
}

// BeginCohortCast validates the caster, spends the slot, advances casting time
// and starts or ends concentration on the detached build. Target effects belong
// to the caller's transaction. A Ritual spends no slot and takes 10 more
// minutes; it and a one-minute casting are confirmed uninterrupted, and a
// longer casting takes the caster's concentration.
func BeginCohortCast(b *Build, sheet *CharacterSheet, entry string, slot int, actionID string, now int) (*CohortCastReceipt, error) {
	return BeginCohortCastWithImage(b, sheet, entry, slot, actionID, now, false)
}

// BeginCohortCastWithImage is BeginCohortCast for the later use of a spell that needs no
// Concentration, when permanent says that the caller found it live: a Major Image of a high
// slot, or a potion's spell.
func BeginCohortCastWithImage(b *Build, sheet *CharacterSheet, entry string, slot int, actionID string, now int, permanent bool) (*CohortCastReceipt, error) {
	spell, choice, ok := ParseCohortEntry(entry)
	if !ok || b == nil || b.Casting == nil || b.Casting.SpellCohort == nil || (!isCohortBuild(b) && !isClassCaster(b) && !isInitiateCaster(b)) || !IsSpellCohortFixture(sheet) || sheet.HP.Value <= 0 && !contingent(b, spell.ID, choice) || actionID == "" || now < 0 {
		return nil, fmt.Errorf("spell cohort cast unavailable")
	}
	c, f := b.Casting, b.Casting.SpellCohort
	picks := MetamagicPicks(entry)
	if HasMetamagic(picks, "quickened-spell") {
		spell.Casting = CastingBonusAction
	}
	if (choice == "" && spell.ChoiceRequired()) || CohortAccessReasonAt(b, CasterClassLevel(sheet), spell, choice, slot) != "" {
		return nil, fmt.Errorf("this character can’t cast that spell, or it needs a choice")
	}
	item := itemCastingOf(b, spell.ID)
	if item != nil && !item.Later {
		if len(picks) > 0 {
			return nil, fmt.Errorf("Metamagic can’t change a spell cast from an item")
		}
		spell = item.Supplied(spell)
	}
	arcanumCast := item == nil && ArcanumCast(b, spell, choice)
	r := &CohortCastReceipt{RulesVersion: "srd-5.2.1", Kind: SpellCast, Spell: spell.ID, Label: spell.Label, Choice: choice, SlotsBefore: totalCastSlots(sheet), TimeBefore: now, TimeAfter: now, Before: c.Concentration, Results: []CohortResult{}, SourceIDs: []string{SourceID(spell.ID)}}
	var dragon DragonCast
	if spell.ID == SummonDragonSpell && HasDragonCompanion(b, SorcererLevel(sheet)) {
		dragon, _ = ParseDragonCast(choice)
		spell.MaterialText, spell.Costly = "", false
		r.SourceIDs = append(r.SourceIDs, DragonCompanionSource())
	}
	if spell.ID == SpeakWithAnimalsSpell && isDruidCaster(b) {
		r.SourceIDs = append(r.SourceIDs, DruidicSource)
	}
	switch {
	case FollowUp(choice):
		if slot != 0 {
			return nil, fmt.Errorf("no slot is spent")
		}
		if (choice == ScryingObserve || ClairvoyanceFollowUp(choice) || choice == ArcaneEyeMove || choice == CohortSense || choice == CohortStudyAura || choice == CohortReadThoughtsAgain || choice == CohortProbeThoughts || DispelEvilUse(choice)) && !permanent && (c.Concentration == nil || c.Concentration.Spell != spell.ID || c.Concentration.ExpiresAt <= now) {
			return nil, fmt.Errorf("%s concentration required", spell.Label)
		}
		if spell.ID == EyebiteSpell && !f.Eyebite.Live(c.Concentration, now) {
			return nil, fmt.Errorf("live Eyebite concentration required")
		}
		permanentMove := spell.ID == MajorImageSpell && choice == MajorImageMove && permanent
		if (choice == SilentImageMove || choice == MajorImageMove) && !permanentMove && (choice != DepictionMoveChoice(spell.ID) || c.Concentration == nil || c.Concentration.Spell != spell.ID || c.Concentration.StartedAt > now || c.Concentration.ExpiresAt <= now) {
			return nil, fmt.Errorf("live Major Image concentration required")
		}
		if choice == CohortEnd {
			if f.Bond == nil || f.Bond.ExpiresAt <= now {
				return nil, fmt.Errorf("no Warding Bond to dismiss")
			}
			f.Bond = nil
		}
		if (choice == CohortShake || choice == CohortDisperse) && (c.Concentration == nil || c.Concentration.Spell != spell.ID || c.Concentration.ExpiresAt <= now) {
			return nil, fmt.Errorf("%s concentration required", spell.Label)
		}
		if replacement, changing := AlterSelfChange(choice); changing {
			if c.Concentration == nil || c.Concentration.Spell != AlterSelfSpell || c.Concentration.StartedAt > now || c.Concentration.ExpiresAt <= now {
				return nil, fmt.Errorf("live Alter Self concentration required")
			}
			c.Concentration.Choice = replacement
			r.Reason = "Alter Self: change form (Magic action; no slot)."
		}
		if spell.ID == EyebiteSpell {
			r.Reason = "Target a creature with Eyebite using a Magic action without spending another slot."
			if choice == CohortShake {
				r.Reason = "Spend an action to shake the sleeping creature awake."
			}
		}
		if choice == CohortDisperse {
			c.Concentration, f.Area = nil, nil
		}
		if choice == DancingLightsMove && (c.Concentration == nil || c.Concentration.Spell != DancingLightsSpell || c.Concentration.StartedAt > now || c.Concentration.ExpiresAt <= now) {
			return nil, fmt.Errorf("live Dancing Lights concentration required")
		}
		if choice == CohortMove && (!IsMarkSpell(spell.ID) || c.Concentration == nil || c.Concentration.Spell != spell.ID || c.Concentration.StartedAt > now || c.Concentration.ExpiresAt <= now || len(c.Concentration.RecipientIDs) != 1) {
			return nil, fmt.Errorf("a live %s is required", spell.Label)
		}
		if (choice == CohortRelease || choice == CohortReinvoke) && (spell.ID != FlameBladeSpell || c.Concentration == nil || c.Concentration.Spell != spell.ID || c.Concentration.StartedAt > now || c.Concentration.ExpiresAt <= now) {
			return nil, fmt.Errorf("a live %s is required", spell.Label)
		}
		if DominateOrder(choice) && (!IsDominateSpell(spell.ID) || c.Concentration == nil || c.Concentration.Spell != spell.ID || c.Concentration.StartedAt > now || c.Concentration.ExpiresAt <= now) {
			return nil, fmt.Errorf("a live %s is required", spell.Label)
		}
		if Compels(choice) && (spell.ID != CompulsionSpell || c.Concentration == nil || c.Concentration.Spell != spell.ID || c.Concentration.StartedAt > now || c.Concentration.ExpiresAt <= now) {
			return nil, fmt.Errorf("a live %s is required", spell.Label)
		}
		if ConjuredChoice(choice) && (c.Concentration == nil || c.Concentration.Spell != spell.ID || c.Concentration.StartedAt > now || c.Concentration.ExpiresAt <= now) {
			return nil, fmt.Errorf("a live %s is required", spell.Label)
		}
		if HandLater(choice) {
			if spell.ID != ArcaneHandSpell || c.Concentration == nil || c.Concentration.Spell != spell.ID || c.Concentration.StartedAt > now || c.Concentration.ExpiresAt <= now {
				return nil, fmt.Errorf("a live %s is required", spell.Label)
			}
			r.Reason = "Arcane Hand: use the hand again (Bonus Action; no slot)."
		}
		if BeadChoice(choice) {
			if spell.ID != DelayedBlastSpell || c.Concentration == nil || c.Concentration.Spell != spell.ID || c.Concentration.StartedAt > now || c.Concentration.ExpiresAt <= now {
				return nil, fmt.Errorf("a live %s is required", spell.Label)
			}
			// A touched bead explodes only when the save says so (EndBead).
			if choice == BeadExplode {
				b.EndBead()
			}
		}
		if GlobeUse(choice) {
			if spell.ID != FreezingSphereSpell || !f.Globe.Live(now) {
				return nil, fmt.Errorf("a live globe of Freezing Sphere is required")
			}
			r.Reason = map[string]string{ThrowGlobe: "Freezing Sphere: throw the globe (no slot).", GiveGlobe: "Freezing Sphere: hand the globe over (no action; no slot).", DropGlobe: "Freezing Sphere: set the globe down (no action; no slot).", TakeGlobe: "Freezing Sphere: take the globe (no action; no slot)."}[choice]
		}
		if MovesArea(choice) {
			move, ok := AreaMoveOf(spell.ID)
			if !ok || choice != move.Choice || c.Concentration == nil || c.Concentration.Spell != spell.ID || c.Concentration.StartedAt > now || c.Concentration.ExpiresAt <= now {
				return nil, fmt.Errorf("a live %s is required", spell.Label)
			}
			r.Reason = fmt.Sprintf("%s: %s (%s; no slot).", spell.Label, move.Does, move.CostName())
		}
		if damageType, ok := ElementalStrike(choice); ok {
			next, err := chooseElemental(c.Concentration, damageType, now)
			if err != nil {
				return nil, err
			}
			c.Concentration = next
			r.Reason = fmt.Sprintf("%s: your attacks add %s damage (no action; no slot).", spell.Label, damageType)
		}
		if choice == WishRestDay {
			r.TimeAfter = now + wishRestDay
			if c.Concentration != nil && c.Concentration.ExpiresAt <= r.TimeAfter {
				c.Concentration, f.Locate, f.Area = nil, nil, nil
			}
			r.Reason = "You rest for a day and do nothing more than light activity."
		}
		if choice == NextTurn {
			after, err := passTurn(spell, c.Concentration, now)
			if err != nil {
				return nil, err
			}
			r.TimeAfter = after
			r.Reason = spell.Label + ": 6 seconds pass (no action; no slot)."
		}
		if StoryAgain(choice) && (c.Concentration == nil || c.Concentration.Spell != spell.ID || c.Concentration.StartedAt > now || c.Concentration.ExpiresAt <= now) {
			return nil, fmt.Errorf("a live %s is required", spell.Label)
		}
		if choice == CohortExtinguish {
			if !f.Flame.Live(now) {
				return nil, fmt.Errorf("no flame to dismiss")
			}
			f.Flame = nil
		}
		r.SlotsAfter, r.After = r.SlotsBefore, c.Concentration
		return r, nil
	case choice == CohortRepeat:
		// Using a live Vampiric Touch or Sunbeam again casts nothing: no slot, no
		// component and no change to the concentration.
		if slot != 0 || !IsRepeatSpell(spell.ID) || c.Concentration == nil || c.Concentration.Spell != spell.ID || c.Concentration.StartedAt > now || c.Concentration.ExpiresAt <= now {
			return nil, fmt.Errorf("a live %s is required", spell.Label)
		}
		r.SlotsAfter, r.After = r.SlotsBefore, c.Concentration
		r.Reason = spell.Label + ": use it again (Magic action; no slot)."
		if spell.CastingFor(choice) == CastingBonusAction {
			r.Reason = spell.Label + ": use it again (Bonus Action; no slot)."
		}
		return r, nil
	case spell.ID == ProduceFlameSpell && choice == FlameAttack:
		// Hurling the flame casts nothing: no slot, no component and no
		// concentration changes, and the flame stays in the hand.
		if slot != 0 || !f.Flame.Live(now) {
			return nil, fmt.Errorf("no flame to hurl")
		}
		r.SlotsAfter, r.After = r.SlotsBefore, c.Concentration
		r.Reason = "Produce Flame: hurl the flame (Magic action; the flame stays in your hand)."
		return r, nil
	case IsRitualChoice(choice):
		// The timing adapter below refuses a slot.
	case spell.Level == 0 && (item == nil || item.PaidSlot == 0):
		if slot != 0 {
			return nil, fmt.Errorf("a cantrip spends no slot")
		}
	case item != nil:
		// CohortAccessReason fixed the item's level; the item pays for it, and the
		// caster's own slot for a Wish.
		if item.PaidSlot > 0 && CastSlotsLeft(sheet, item.PaidSlot) < 1 {
			return nil, fmt.Errorf("slot unavailable")
		}
	case arcanumCast || dragon.Free || FreeCast(choice) || MyriadFormsCast(b, CasterClassLevel(sheet), spell, choice):
		// CohortAccessReason fixed the level and checked the free use.
	default:
		if slot < spell.Level || slot > 9 || CastSlotsLeft(sheet, slot) < 1 {
			return nil, fmt.Errorf("slot unavailable")
		}
	}
	timing, err := spell.CastTiming(choice, slot)
	if err != nil {
		return nil, err
	}
	if reason := MetamagicComponentsFor(b, spell, choice, picks); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	// A confirmation outside an encounter is the whole casting, uninterrupted:
	// a Magic action each turn while concentrating. An encounter refuses a
	// longer casting (LongCastEncounterReason). The slot is spent only once
	// the casting is complete.
	long := LongCast{Timing: timing}
	long.Uninterrupted()
	if timing.MagicActionTurns > 0 {
		r.TimeAfter += timing.Seconds
	}
	// The guests eat for an hour before a Heroes' Feast does anything.
	if spell.ID == HeroesFeastSpell {
		r.TimeAfter += HeroesFeastMeal
	}
	spent := 0
	pay := func(slot int) {
		spendSlot(b, sheet, slot)
		spent = 1
	}
	if item != nil && !item.Later {
		if r.Wish = item.Wish; item.PaidSlot > 0 {
			pay(item.PaidSlot)
		}
	}
	switch {
	case IsRitualChoice(choice) || spell.Level == 0:
	case item != nil:
		r.SlotLevel = slot
	case dragon.Free:
		b.Features.DragonCompanionSpent = 1
		r.SlotLevel = spell.Level
	case FaithfulSteedChoice(choice):
		b.Features.FaithfulSteedSpent = 1
		r.SlotLevel = spell.Level
	case choice == CohortSignature:
		*signatureSpent(b.Features, slices.Index(b.Features.Spellbook.Signature, spell.ID)) = 1
		r.SlotLevel = slot
	case choice == CohortPaladinSmite:
		b.Features.PaladinSmiteSpent = 1
		r.SlotLevel = slot
	case choice == CohortFavoredEnemy:
		f.FavoredEnemySpent++
		r.SlotLevel = slot
	case choice == CohortMastery:
		r.SlotLevel = slot
	case choice == CohortNatural:
		b.Features.NaturalRecoverySpent = 1
		r.SlotLevel = slot
	case choice == CohortIntervention:
		b.Features.DivineInterventionSpent = 1
		r.SlotLevel = slot
	case arcanumCast:
		*arcanumSpent(b.Features, slot) = 1
		r.SlotLevel = slot
	case choice == CohortShadows || choice == CohortVigor || choice == CohortOneShadows:
		r.SlotLevel = slot
	case ChainCast(choice):
		r.SlotLevel = spell.Level
	case WildCompanionShapeCast(choice):
		b.Features.WildShapeSpent++
		r.SlotLevel = spell.Level
	case MyriadFormsCast(b, CasterClassLevel(sheet), spell, choice) || choice == CohortDistantRealms || choice == CohortMistyVisions || choice == CohortMaskOfManyFaces || choice == CohortWhispersGrave || choice == CohortOtherworldlyLeap || choice == CohortAscendantStep:
		r.SlotLevel = spell.Level
	case choice == ContactPatronChoice:
		b.Features.ContactPatronSpent = 1
		r.SlotLevel = spell.Level
	case choice == CohortDepths:
		b.Features.DepthsSpent = 1
		r.SlotLevel = slot
	case isInitiateChoice(choice):
		if err := spendInitiate(b, CasterClassLevel(sheet), spell.ID, choice); err != nil {
			return nil, err
		}
		r.SlotLevel = slot
	default:
		pay(slot)
		r.SlotLevel = slot
	}
	if r.TimeAfter != now || spell.Concentrates(slot) {
		c.Concentration = nil
		f.Locate, f.Area = nil, nil
	}
	if spell.Concentrates(slot) {
		c.Concentration = &Concentration{ID: actionID, Spell: spell.ID, StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + spell.ConcentrationFor(slot)}
		// Extended Spell doubles the duration, to 24 hours at most.
		if spell.ID == GreaterInvisibilitySpell || spell.ID == StoneskinSpell || spell.ID == EyebiteSpell || spell.ID == FlamingSphereSpell || spell.ID == PolymorphSpell || spell.ID == ShieldOfFaithSpell || spell.ID == MindSpikeSpell {
			c.Concentration.CastSlotLevel = r.SlotLevel
		}
		if HasMetamagic(picks, "extended-spell") {
			c.Concentration.ExpiresAt = r.TimeAfter + min(metamagicDayCap, 2*spell.ConcentrationFor(slot))
			c.Concentration.Extended = true
		}
		if spell.ID == ConjureMinorElementalsSpell {
			c.Concentration.Choice = strconv.Itoa(slot)
		}
		if spell.ID == GuidanceSpell || spell.ID == ResistanceSpell || spell.ID == EnhanceAbilitySpell || spell.ID == ProtectionFromEnergySpell || spell.ID == HexSpell || spell.ID == EnlargeReduceSpell || spell.ID == DragonsBreathSpell || spell.ID == AlterSelfSpell || spell.ID == ConjureElementalSpell || spell.ID == PolymorphSpell || spell.ID == SummonDragonSpell {
			c.Concentration.Choice = choice
		}
		if item != nil {
			c.Concentration.ItemDC, c.Concentration.ItemAttack, c.Concentration.ItemStored = item.SaveDC, item.Attack, item.Stored
		}
		if _, area := AreaSpellByID(spell.ID); (area || IsRepeatSpell(spell.ID)) && spell.Concentrates(slot) {
			f.Area = &AreaCast{CastID: actionID, SlotLevel: r.SlotLevel}
		}
		r.SourceIDs = append(r.SourceIDs, prefix+"rules-glossary/concentration")
	}
	if c.Concentration != nil && c.Concentration.ExpiresAt <= r.TimeAfter {
		c.Concentration = nil
	}
	f.keepItemEffect(spell, item, r.TimeAfter)
	r.SlotsAfter, r.After = r.SlotsBefore-spent, c.Concentration
	cost := "Magic action"
	switch {
	case IsRitualChoice(choice):
		cost = fmt.Sprintf("Ritual, 10 minutes longer, uninterrupted: a Magic action on each of %d turns while concentrating; no spell slot", timing.MagicActionTurns)
	case spell.NoAction:
		cost = "no action"
	case spell.Utilize:
		cost = "Utilize action"
	case spell.CastingFor(choice) == CastingBonusAction:
		cost = "Bonus Action"
	case spell.Casting == CastingMinute && IsItemPower(spell.ID):
		cost = "one uninterrupted minute"
	case spell.Casting == CastingMinute:
		cost = fmt.Sprintf("one uninterrupted minute: a Magic action on each of %d turns while concentrating", timing.MagicActionTurns)
	case spell.Casting == CastingTenMinutes:
		cost = fmt.Sprintf("ten uninterrupted minutes: a Magic action on each of %d turns while concentrating", timing.MagicActionTurns)
	case spell.ID == PlantGrowthSpell && choice == PlantEnrichment && !spell.Wished || spell.Casting == CastingEightHours:
		cost = fmt.Sprintf("eight uninterrupted hours: a Magic action on each of %d turns while concentrating", timing.MagicActionTurns)
	case spell.Casting == CastingTwelveHours:
		cost = fmt.Sprintf("twelve uninterrupted hours: a Magic action on each of %d turns while concentrating", timing.MagicActionTurns)
	case spell.Casting == CastingDay:
		cost = fmt.Sprintf("24 uninterrupted hours: a Magic action on each of %d turns while concentrating", timing.MagicActionTurns)
	case WorkDays(spell.Casting) > 0:
		cost = fmt.Sprintf("%d days of uninterrupted work", WorkDays(spell.Casting))
	case spell.Casting == CastingHour:
		cost = fmt.Sprintf("one uninterrupted hour: a Magic action on each of %d turns while concentrating", timing.MagicActionTurns)
	}
	switch {
	case item != nil && item.Contingent:
		cost = "no action" + item.costLine()
		r.SourceIDs = append(r.SourceIDs, item.Source)
	case item != nil:
		cost += item.costLine()
		r.SourceIDs = append(r.SourceIDs, item.Source)
	case dragon.Free:
		cost += "; Dragon Companion at level 5, no spell slot, once per Long Rest"
	case choice == CohortSpecies:
		cost += fmt.Sprintf("; %s at level %d, no spell slot", b.species().Label(), r.SlotLevel)
		r.SourceIDs = append(r.SourceIDs, b.species().source())
	case isInitiateChoice(choice):
		cost += fmt.Sprintf("; Magic Initiate at level %d, no spell slot, until a Long Rest", r.SlotLevel)
		r.SourceIDs = append(r.SourceIDs, initiateSource)
	case FaithfulSteedChoice(choice):
		cost += "; Faithful Steed at level 2, no spell slot, until a Long Rest"
		r.SourceIDs = append(r.SourceIDs, faithfulSteedSource)
	case choice == CohortMastery:
		cost += fmt.Sprintf("; Spell Mastery at level %d, no spell slot", r.SlotLevel)
		r.SourceIDs = append(r.SourceIDs, spellMasterySource)
	case choice == CohortNatural:
		cost += fmt.Sprintf("; Natural Recovery at level %d, no spell slot, until a Long Rest", r.SlotLevel)
		r.SourceIDs = append(r.SourceIDs, naturalRecoverySource)
	case choice == CohortIntervention:
		cost += fmt.Sprintf("; Divine Intervention at level %d, no spell slot or Material component, until a Long Rest", r.SlotLevel)
		r.SourceIDs = append(r.SourceIDs, divineInterventionSource)
	case arcanumCast:
		cost += fmt.Sprintf("; Mystic Arcanum at level %d, no spell slot, until a Long Rest", r.SlotLevel)
		r.SourceIDs = append(r.SourceIDs, mysticArcanumSource)
	case choice == CohortOtherworldlyLeap:
		cost += "; Otherworldly Leap, on yourself, no spell slot"
		r.SourceIDs = append(r.SourceIDs, OtherworldlyLeapSource)
	case choice == CohortAscendantStep:
		cost += "; Ascendant Step, on yourself, no spell slot"
		r.SourceIDs = append(r.SourceIDs, AscendantStepSource)
	case choice == CohortShadows:
		cost += "; Armor of Shadows, on yourself, no spell slot"
		r.SourceIDs = append(r.SourceIDs, armorOfShadowsSource)
	case choice == CohortVigor:
		cost += "; Fiendish Vigor, on yourself, no spell slot, the dice at their maximum"
		r.SourceIDs = append(r.SourceIDs, fiendishVigorSource)
	case choice == CohortOneShadows:
		cost += "; One with Shadows, on yourself in Dim Light or Darkness, no spell slot"
		r.SourceIDs = append(r.SourceIDs, oneWithShadowsSource)
	case ChainCast(choice):
		cost += "; Pact of the Chain, no spell slot"
		r.SourceIDs = append(r.SourceIDs, PactOfTheChainSource)
	case WildCompanionCast(choice):
		if WildCompanionShapeCast(choice) {
			cost += "; Wild Companion, one Wild Shape use, no spell slot or Material component"
		} else {
			cost += fmt.Sprintf("; Wild Companion, level %d spell slot, no Material component", r.SlotLevel)
		}
		r.SourceIDs = append(r.SourceIDs, WildCompanionSource)
	case MyriadFormsCast(b, CasterClassLevel(sheet), spell, choice):
		cost += "; Master of Myriad Forms, no spell slot"
		r.SourceIDs = append(r.SourceIDs, MyriadFormsSource)
	case choice == CohortDistantRealms:
		cost += "; Visions of Distant Realms, no spell slot"
		r.SourceIDs = append(r.SourceIDs, DistantRealmsSource)
	case choice == CohortMistyVisions:
		cost += "; Misty Visions, no spell slot"
		r.SourceIDs = append(r.SourceIDs, MistyVisionsSource)
	case choice == CohortMaskOfManyFaces:
		cost += "; Mask of Many Faces, no spell slot"
		r.SourceIDs = append(r.SourceIDs, MaskOfManyFacesSource)
	case choice == CohortWhispersGrave:
		cost += "; Whispers of the Grave, no spell slot"
		r.SourceIDs = append(r.SourceIDs, WhispersGraveSource)
	case choice == ContactPatronChoice:
		cost += "; Contact Patron, no spell slot, until a Long Rest"
		r.SourceIDs = append(r.SourceIDs, ContactPatronSource)
	case choice == CohortDepths:
		cost += "; Gift of the Depths at level 3, no spell slot, until a Long Rest"
		r.SourceIDs = append(r.SourceIDs, giftOfTheDepthsSource)
	case spell.Level == 0 && isWarlockCaster(b) && slices.Contains(b.Casting.SpellCohort.Spells, spell.ID):
		cost += "; native Pact Magic cantrip, no spell slot"
		r.SourceIDs = append(r.SourceIDs, pactMagicSource)
	case r.SlotLevel > 0 && PactSlot(sheet, r.SlotLevel):
		cost += fmt.Sprintf("; one level %d Pact Magic slot", r.SlotLevel)
		r.SourceIDs = append(r.SourceIDs, pactMagicSource)
	case choice == CohortFavoredEnemy:
		cost += fmt.Sprintf("; Favored Enemy at level %d, no spell slot, until a Long Rest", r.SlotLevel)
		r.SourceIDs = append(r.SourceIDs, favoredEnemySource)
	case choice == CohortPaladinSmite:
		cost += fmt.Sprintf("; Paladin's Smite at level %d, no spell slot, until a Long Rest", r.SlotLevel)
		r.SourceIDs = append(r.SourceIDs, paladinsSmiteSource)
	case choice == CohortSignature:
		cost += "; Signature Spells at level 3, no spell slot, until a Short or Long Rest"
		r.SourceIDs = append(r.SourceIDs, signatureSource)
	case (choice == CohortRitual || (spell.ID == FindFamiliarSpell && IsRitualChoice(choice))) && b.Is("wizard"):
		r.SourceIDs = append(r.SourceIDs, ritualAdeptSource)
	case r.SlotLevel > 0:
		cost += fmt.Sprintf("; one level %d slot", r.SlotLevel)
	}
	if dragon.Brief {
		cost += "; 1 minute without Concentration"
	}
	r.Reason = spell.Label + " (" + cost + ")."
	if r.Before != nil && (r.After == nil || r.After.ID != r.Before.ID) {
		r.Reason += " " + ConcentrationLabel(r.Before.Spell) + " concentration ended."
	}
	return r, nil
}

// AidKey holds a live Aid in a character's stats. While it is there, the saved
// Hit Point maximum includes its bonus.
const AidKey = "srd521_aid"

// AidEffect is one Aid on one character. The stored one is the Aid that
// applies; Suppressed holds the character's other live Aid casts, which don't
// combine with it (see StackAid).
type AidEffect struct {
	CastID     string      `json:"cast_id"`
	CasterID   string      `json:"caster_id"`
	Bonus      int         `json:"bonus"`
	StartedAt  int         `json:"started_at,omitempty"`
	ExpiresAt  int         `json:"expires_at"`
	Suppressed []AidEffect `json:"suppressed,omitempty"`
}

// FeastKey holds a live Heroes' Feast in a character's stats, as an AidEffect
// whose bonus is the feast's 2d10. The saved Hit Point maximum includes it, and
// it adds to Aid's: they are different spells.
const FeastKey = "srd521_feast"

func (a AidEffect) valid(key string) bool {
	bonus := a.Bonus >= AidBonus(2) && a.Bonus <= AidBonus(9) && a.Bonus%5 == 0
	if key == FeastKey {
		bonus = a.Bonus >= 2 && a.Bonus <= 20
	}
	return a.CastID != "" && a.CasterID != "" && bonus && a.ExpiresAt > a.StartedAt && a.StartedAt >= 0
}

// StackAid adds one Aid cast to a character's stored Aid through the shared
// time-span adapter: the most potent live Aid applies, the latest of equal
// ones, and the others wait on their own clocks. gain is the change to the
// Hit Point maximum and current Hit Points. db.ExpireAid applies the same
// choice when the applying Aid ends.
func StackAid(stored *AidEffect, cast AidEffect, recipient string, now int) (AidEffect, int) {
	return stackHPBonus(AidSpell, stored, cast, recipient, now)
}

// StackFeast is StackAid for Heroes' Feast.
func StackFeast(stored *AidEffect, cast AidEffect, recipient string, now int) (AidEffect, int) {
	return stackHPBonus(HeroesFeastSpell, stored, cast, recipient, now)
}

func stackHPBonus(spell string, stored *AidEffect, cast AidEffect, recipient string, now int) (AidEffect, int) {
	var spans []EffectSpan
	casts := map[string]AidEffect{}
	add := func(a AidEffect) {
		a.Suppressed = nil
		casts[a.CastID] = a
		spans = append(spans, EffectSpan{CastID: a.CastID, CasterID: a.CasterID, Spell: spell, RecipientID: recipient, Potency: a.Bonus, StartedAt: a.StartedAt, ExpiresAt: a.ExpiresAt, Order: len(spans)})
	}
	before := 0
	if stored != nil {
		// The applying Aid won every earlier tie, so it orders after the rest.
		for _, s := range stored.Suppressed {
			add(s)
		}
		add(*stored)
		before = stored.Bonus
	}
	add(cast)
	governing, _ := GoverningSpan(spans, spell, recipient, now)
	next := casts[governing.CastID]
	for _, s := range spans {
		if s.CastID != governing.CastID && s.Live(now) {
			next.Suppressed = append(next.Suppressed, casts[s.CastID])
		}
	}
	return next, next.Bonus - before
}

// DecodeAid strictly reads a stored Aid; missing is none.
func DecodeAid(stats []byte) (*AidEffect, error) {
	aid, err := decodeHPBonus(stats, AidKey)
	if err != nil {
		return nil, fmt.Errorf("invalid saved Aid effect")
	}
	return aid, nil
}

// DecodeFeast strictly reads a stored Heroes' Feast; missing is none.
func DecodeFeast(stats []byte) (*AidEffect, error) {
	feast, err := decodeHPBonus(stats, FeastKey)
	if err != nil {
		return nil, fmt.Errorf("invalid saved Heroes' Feast effect")
	}
	return feast, nil
}

func decodeHPBonus(stats []byte, key string) (*AidEffect, error) {
	var envelope map[string]json.RawMessage
	if len(stats) == 0 || json.Unmarshal(stats, &envelope) != nil || len(envelope[key]) == 0 {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(envelope[key]))
	d.DisallowUnknownFields()
	var effect AidEffect
	if err := d.Decode(&effect); err != nil {
		return nil, err
	}
	if !effect.valid(key) || slices.ContainsFunc(effect.Suppressed, func(s AidEffect) bool { return !s.valid(key) || s.Suppressed != nil }) {
		return nil, fmt.Errorf("invalid saved Hit Point bonus")
	}
	return &effect, nil
}

// MaximumBonus is what the live spells and the character's magic items add to
// its saved Hit Point maximum: Aid's bonus, Heroes' Feast's and a higher
// Constitution's.
func MaximumBonus(stats []byte) (int, error) {
	items, err := DecodeItemHitPoints(stats)
	if err != nil {
		return 0, err
	}
	spells, err := MaximumHeldBySpells(stats)
	return items + spells, err
}

// MaximumHeldBySpells is the part of it that Aid and Heroes' Feast lend, which ends with
// them.
func MaximumHeldBySpells(stats []byte) (int, error) {
	aid, err := DecodeAid(stats)
	if err != nil {
		return 0, err
	}
	feast, err := DecodeFeast(stats)
	if err != nil {
		return 0, err
	}
	bonus := 0
	for _, e := range []*AidEffect{aid, feast} {
		if e != nil {
			bonus += e.Bonus
		}
	}
	return bonus, nil
}
