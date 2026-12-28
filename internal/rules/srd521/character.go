package srd521

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
)

// Build is an explicit read-only fixture contract, not a character creator.
// Stored beneath stats.srd521, it never interprets legacy free-form stats.
type Build struct {
	casterStep *casterStep
	part       *classPart
	// Classes are the character's classes when it has levels in more than one,
	// its first class first (class_levels.go). Class is then the first class.
	Classes             []ClassShare `json:"classes,omitempty"`
	ActionSurgeSpent    bool         `json:"action_surge_spent,omitempty"`
	LastFighterLongRest *int         `json:"last_fighter_long_rest,omitempty"`
	Advancement         *Advancement `json:"advancement,omitempty"`
	// PriorAdvancements are the saved gains before Advancement, oldest first
	// and one for each level.
	PriorAdvancements []Advancement  `json:"prior_advancements,omitempty"`
	Casting           *CastingBuild  `json:"casting,omitempty"`
	Wizard            *WizardFixture `json:"wizard,omitempty"`
	// Bard and Barbarian are isolated test entitlements; no production path
	// writes them.
	Bard      *BardFixture      `json:"bard,omitempty"`
	Barbarian *BarbarianFixture `json:"barbarian,omitempty"`
	// Features is a Barbarian or Monk class feature fixture's
	// entitlement.
	Features *FeatureFixture `json:"features,omitempty"`
	// Monk is a Monk's entitlement.
	Monk *MonkFixture `json:"monk,omitempty"`
	// Multiclass is the isolated multiclass fixture's entitlement.
	Multiclass *MulticlassFixture `json:"multiclass,omitempty"`
	// CreationChoices is the isolated starting equipment or subclass
	// entitlement.
	CreationChoices *CreationChoiceFixture `json:"creation_choices,omitempty"`
	// FeatSelection is the isolated feat selection entitlement.
	FeatSelection *FeatSelectionFixture `json:"feat_selection,omitempty"`
	// Species is the character's species, lineage and spent species traits; nil
	// on a record saved before species were open, which is a Human's.
	Species *SpeciesRecord `json:"species,omitempty"`
	// Polymorph is the Beast's shape a live Polymorph gives the character.
	Polymorph *Polymorphed `json:"polymorph,omitempty"`
	// Host is the Humanoid whose body the character's soul is in through Magic Jar.
	// HitDice, Armor and Shield are then that body's.
	Host          *Host          `json:"host,omitempty"`
	FightingStyle string         `json:"fighting_style"`
	Class         string         `json:"class"`
	Abilities     map[string]int `json:"abilities"`
	Skills        []string       `json:"skills"`
	Expertise     []string       `json:"expertise,omitempty"`
	Armor         string         `json:"armor"`
	Shield        bool           `json:"shield"`
	SecondWind    int            `json:"second_wind"`
	HitDice       int            `json:"hit_dice"`
}

type Term struct {
	Label    string `json:"label"`
	Value    int    `json:"value"`
	SourceID string `json:"source_id"`
}
type Value struct {
	Value      int    `json:"value"`
	Derivation []Term `json:"derivation"`
}
type Ability struct {
	Score    int   `json:"score"`
	Modifier Value `json:"modifier"`
}
type Resource struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Current  int    `json:"current"`
	Maximum  int    `json:"maximum"`
	SourceID string `json:"source_id"`
}
type Capability struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	SourceID string `json:"source_id"`
	Playable bool   `json:"playable"`
}
type Progression struct {
	CurrentXP   int    `json:"current_xp"`
	LevelXP     int    `json:"level_xp"`
	NextLevelXP int    `json:"next_level_xp"`
	SourceID    string `json:"source_id"`
}

// LevelChoices are the choices of the class's next level, in order.
func (s *CharacterSheet) LevelChoices() []CasterLevelChoice {
	all := []CasterLevelChoice{}
	for _, class := range classLevelOrder {
		if groups := s.choicesFor(class); groups != nil {
			all = append(all, *groups...)
		}
	}
	return all
}

var classLevelOrder = []string{"barbarian", "bard", "cleric", "druid", "ranger", "sorcerer", "warlock", "wizard"}

// choicesFor is where the sheet lists the choices of a class's next level, or
// nil for a class that has none or, like the Fighter, asks in another way.
func (s *CharacterSheet) choicesFor(class string) *[]CasterLevelChoice {
	switch class {
	case "barbarian":
		return &s.BarbarianLevelChoices
	case "bard":
		return &s.BardLevelChoices
	case "cleric":
		return &s.ClericLevelChoices
	case "druid":
		return &s.DruidLevelChoices
	case "ranger":
		return &s.RangerLevelChoices
	case "sorcerer":
		return &s.SorcererLevelChoices
	case "warlock":
		return &s.WarlockLevelChoices
	case "wizard":
		return &s.WizardLevelChoices
	}
	return nil
}

// CharacterSheet is derived on the server; clients display values and sources.
type CharacterSheet struct {
	// background is the SRD background the stats name (class_feats.go).
	background string
	// species is the character's species record (species.go), nil on an
	// isolated record that names none.
	species *SpeciesRecord
	// fullHitDice says each Hit Point Die spent gives its maximum.
	fullHitDice bool
	// ownScores are the scores that a worn magic item or a potion sets, without it
	// (magic_items.go).
	ownScores map[string]int
	// buildConstitution is the Constitution the build's levels have, itemHitPoints
	// the part of the saved Hit Point maximum above it, and studied what manuals
	// and tomes added to each score (ability_items.go).
	buildConstitution, itemHitPoints int
	studied                          map[string]int
	// levels is the character's level where the "hit-dice" resource is not about it: in
	// a host, whose Hit Point Dice it has (magic_jar.go).
	levels int
	// total is the character's level on a sheet that shows one of its classes
	// (class_sheets.go).
	total int
	// whole is the character's sheet, on the sheet of one of its classes.
	whole *CharacterSheet
	// spellAttack are the bonuses held magic items add to spell attack rolls, and
	// pastHalfCover says those rolls ignore Half Cover.
	spellAttack []Term
	// spellDC are what they add to its spell save DC.
	spellDC       []Term
	pastHalfCover bool
	// checkBonus are the bonuses worn magic items add to every ability check, which
	// Skills already hold. itemAdvantage names the item behind each roll with
	// Advantage, itemBonus what one adds to a check for what it involves, and
	// itemSave the item behind each save to avoid or end a condition. noCritical,
	// lightArmor and trainedArmor are worn_effects.go's.
	checkBonus              []Term
	itemAdvantage, itemSave map[string]Term
	// spellSave is the item that gives Advantage on saving throws against spells,
	// arrowShield the shield that adds to the Armor Class against ranged attack rolls, and
	// tells are what the storyteller has to know about the worn items.
	spellSave, arrowShield   Term
	tells                    []string
	itemBonus                map[string]Term
	noCritical               string
	lightArmor, trainedArmor bool
	// striding boots let no armor reduce Speed. mending is the source of the item
	// that helps Death Saving Throws and Hit Point Dice, or "", and bows what an
	// item adds to damage rolls with a Longbow or a Shortbow (worn_effects.go).
	striding bool
	mending  string
	// nourished names the item whose wearer needs no food or drink.
	nourished string
	bows      Term
	// armor is what the worn armor costs, and ArmorPenalties says it in words
	// (armor_penalties.go).
	armor wornArmor
	// Species is the species with its lineage, for example "Elf (Wood Elf)".
	Species string `json:"species,omitempty"`
	// Classes are the classes of a character with levels in more than one.
	Classes        []SheetClass   `json:"classes,omitempty"`
	StartingScores string         `json:"starting_scores,omitempty"`
	OriginResults  []string       `json:"origin_results,omitempty"`
	Coverage       CoverageReport `json:"coverage"`
	Concentration  *Concentration `json:"concentration,omitempty"`
	RulesVersion   string         `json:"rules_version"`
	Scope          string         `json:"scope"`
	// Familiar is the familiar at the character's scene (chain_forms.go).
	Familiar *SheetFamiliar `json:"familiar,omitempty"`
	// HeroicInspiration reports the character holds Heroic Inspiration.
	HeroicInspiration bool               `json:"heroic_inspiration,omitempty"`
	Abilities         map[string]Ability `json:"abilities"`
	Proficiency       Value              `json:"proficiency"`
	Saves             map[string]Value   `json:"saves"`
	Skills            map[string]Value   `json:"skills"`
	// PassivePerception is 10 plus the Wisdom (Perception) modifier.
	PassivePerception PassivePerception `json:"passive_perception"`
	// Speed is the walking Speed in feet, set only by a build whose Speed Edda
	// derives; without it an encounter uses 30 feet.
	Speed *Value `json:"speed,omitempty"`
	// Senses are the senses a live spell gives the character, such as the
	// Darkvision spell's 150 feet.
	Senses []SheetSense `json:"senses,omitempty"`
	// ClimbSpeed and SwimSpeed are a Ranger's Roving Speeds in feet,
	// equal to its Speed; 0 without the feature.
	ClimbSpeed int `json:"climb_speed,omitempty"`
	SwimSpeed  int `json:"swim_speed,omitempty"`
	// FlySpeed is the Fly Speed in feet a live Fly spell gives; 0 without one.
	FlySpeed int `json:"fly_speed,omitempty"`
	// Jumps are how far and how high the character jumps now.
	Jumps *Jumps `json:"jumps,omitempty"`
	// Languages are the languages the character knows.
	Languages []string `json:"languages,omitempty"`
	// Size is the character's trusted size (SizeKey), one category larger while
	// an Enlarge lasts; empty when no size is stated. EnlargedBy names the live
	// Enlarge cast, empty without one.
	Size       string `json:"size,omitempty"`
	EnlargedBy string `json:"enlarged_by,omitempty"`
	// ResizedBy names the live Enlarge or Reduce, for HasResized.
	ResizedBy string `json:"-"`
	// BoomingVoice marks a live Thaumaturgy voice: Advantage on Charisma
	// (Intimidation) checks.
	BoomingVoice bool `json:"booming_voice,omitempty"`
	// BeaconOfHope marks a live Beacon of Hope: Advantage on Wisdom and Death
	// Saving Throws, and maximum healing.
	BeaconOfHope bool `json:"beacon_of_hope,omitempty"`
	// Wards are the live Foresight, Mind Blank, Heroes' Feast and Holy Aura on
	// the character. Capabilities says what they do.
	Wards Wards `json:"-"`
	// Seared says that the character still holds or wears the metal that a Heat Metal burned
	// it with: Disadvantage on ability checks.
	Seared bool `json:"-"`
	// RaiseDeadPenalty is the penalty a revived character takes on every D20
	// Test until its Long Rests remove it.
	RaiseDeadPenalty int `json:"raise_dead_penalty,omitempty"`
	// Strain says what raising a creature dead a year or longer costs the caster until
	// its next Long Rest, or is "".
	Strain string `json:"strain,omitempty"`
	// TemporaryHP is the character's pool of Temporary Hit Points
	// (buff_state.go). It is not part of HP.
	TemporaryHP int `json:"temporary_hp,omitempty"`
	// Curses are the curses on the character; rotting says that one of them keeps it
	// from regaining Hit Points (rotting_fist.go).
	Curses  []SheetCurse `json:"curses,omitempty"`
	rotting bool
	// restored is what a Long Rest would put back (rest_restores.go).
	restored RestRestoration
	// Exhaustion is the character's Exhaustion level (exhaustion.go). Each
	// level takes 2 from its D20 Tests and 5 feet from its Speed.
	Exhaustion int `json:"exhaustion,omitempty"`
	// FailedSave is a failed declared saving throw whose damage waits for the
	// character's choice (failed_save.go).
	FailedSave *WaitingFailedSave `json:"failed_save,omitempty"`
	// TemporaryHPOffer is a grant of Temporary Hit Points waiting for the
	// character's keep-or-replace choice; 0 when none waits.
	TemporaryHPOffer int `json:"temporary_hp_offer,omitempty"`
	// RageDamage is a Barbarian's Rage Damage.
	RageDamage int `json:"rage_damage,omitempty"`
	// WizardLevel records the confirmed class level for mixed Wizard casts.
	WizardLevel int `json:"wizard_level,omitempty"`
	// MonkLevel is the class level of the isolated Monk fixture.
	MonkLevel int `json:"monk_level,omitempty"`
	// FocusSaveDC is a Monk's Focus save DC from Monk level 2.
	FocusSaveDC *Value `json:"focus_save_dc,omitempty"`
	// QuiveringPalm is the creature the isolated Open Hand Monk's vibrations
	// are in, from Monk level 17.
	QuiveringPalm *QuiveringPalm `json:"quivering_palm,omitempty"`
	// ArmorPenalties says what the worn armor and Shield cost the character.
	ArmorPenalties        []string            `json:"armor_penalties,omitempty"`
	HP                    Value               `json:"hp"`
	MaxHP                 Value               `json:"max_hp"`
	Defenses              map[string]Value    `json:"defenses"`
	Resources             []Resource          `json:"resources"`
	Capabilities          []Capability        `json:"capabilities"`
	WizardLevelChoices    []CasterLevelChoice `json:"wizard_level_choices,omitempty"`
	ClericLevelChoices    []CasterLevelChoice `json:"cleric_level_choices,omitempty"`
	SorcererLevelChoices  []CasterLevelChoice `json:"sorcerer_level_choices,omitempty"`
	BardLevelChoices      []CasterLevelChoice `json:"bard_level_choices,omitempty"`
	WarlockLevelChoices   []CasterLevelChoice `json:"warlock_level_choices,omitempty"`
	DruidLevelChoices     []CasterLevelChoice `json:"druid_level_choices,omitempty"`
	RangerLevelChoices    []CasterLevelChoice `json:"ranger_level_choices,omitzero"`
	BarbarianLevelChoices []CasterLevelChoice `json:"barbarian_level_choices,omitempty"`
	// WildShapeOptions are the Beasts a Druid can learn in place of a known form.
	WildShapeOptions []SpellChoice `json:"wild_shape_options,omitempty"`
	// RangerSwap is the prepared spell replacement a Long Rest has opened.
	RangerSwap *CasterLevelChoice `json:"ranger_swap,omitempty"`
	// FighterMasteryOptions lists unselected kinds only at a mastery increase.
	FighterMasteryOptions []string `json:"fighter_mastery_options,omitempty"`
	// ClassOptions are the classes an earned level can be taken in. A sheet
	// that is served carries them.
	ClassOptions []ClassOption `json:"class_options,omitempty"`
	Progression  Progression   `json:"progression"`
	Spellcasting *Spellcasting `json:"spellcasting,omitempty"`
	// Spellbook is a Wizard's saved spells, shown to its owner.
	Spellbook *SheetSpellbook `json:"spellbook,omitempty"`
	// CreationChoices are the options of a one-time choice still open.
	CreationChoices []CreationChoice `json:"creation_choices,omitempty"`
	// SpeciesActions are the actions the character's species traits give, and
	// the clockwork devices in reach. A sheet that is served carries them.
	SpeciesActions []CreationChoice `json:"species_actions,omitempty"`
	// ClassActions are the actions the character's class features give. A sheet
	// that is served carries them.
	ClassActions []ClassAction `json:"class_actions,omitempty"`
	// GearActions are what the character can do with the gear at hand and with what it left
	// within reach. A sheet that is served carries them.
	GearActions []ClassAction `json:"gear_actions,omitempty"`
	// LineageCantrips are the Wizard cantrips a High Elf can take in place of
	// its own as a Long Rest finishes.
	LineageCantrips []CreationOption `json:"lineage_cantrips,omitempty"`
	// PaladinReplacement is open after a Long Rest the Paladin has not yet
	// used to replace a prepared spell.
	PaladinReplacement *PaladinReplacement `json:"paladin_replacement,omitempty"`
	// FeatGrants are the feat selection fixture's grants and saved feats.
	FeatGrants []FeatGrantStatus `json:"feat_grants,omitempty"`

	// Resistances are the character's own sources of damage Resistance.
	Resistances []ResistanceSource `json:"resistances,omitempty"`
	// SaveDamage is the server-declared saving throw effect waiting to be
	// resolved (game.PendingSaveDamage).
	SaveDamage *PendingSaveDamage `json:"save_damage,omitempty"`

	// PendingCast is the casting attempt waiting for a Counterspell decision.
	PendingCast *PendingCast `json:"pending_cast,omitempty"`

	// Light is the caster's saved Light; game.ApplyLight drops an ended one and
	// names the object, which is empty once it is no longer carried.
	Light     *LightEffect `json:"light,omitempty"`
	LightItem string       `json:"light_item,omitempty"`

	// Fall is the server-declared fall waiting to be resolved (game.PendingFall).
	Fall *PendingFall `json:"fall,omitempty"`
	// Economy is the owner-only coin state (game.ReadSheetEconomy).
	Economy *SheetEconomy `json:"economy,omitempty"`
	// Transports is the owner-only state of owned animals, drawn vehicles and
	// vessels (game.ReadSheetTransports).
	Transports *SheetTransports `json:"transports,omitempty"`
	// Crafting is the owner-only crafting state (game.ReadSheetCrafting).
	Crafting *SheetCrafting `json:"crafting,omitempty"`
	// DeathSaves is the 0-HP state, set while the character has 0 HP or is dead.
	DeathSaves *DeathSaves `json:"death_saves,omitempty"`
	// Prone is the Prone condition saved outside encounters; an active
	// encounter holds it on its player actor instead.
	Prone bool `json:"prone,omitempty"`
	// Doors are the doors the character knows at its location, and TravelPaces
	// is set when a known connected route has declared facts
	// (game.ApplyExploration).
	Doors       []SheetDoor `json:"doors,omitempty"`
	TravelPaces []string    `json:"travel_paces,omitempty"`
}

var abilityNames = []string{"strength", "dexterity", "constitution", "intelligence", "wisdom", "charisma"}
var skillAbilities = map[string]string{
	"acrobatics": "dexterity", "animal-handling": "wisdom", "arcana": "intelligence", "athletics": "strength", "deception": "charisma", "history": "intelligence", "insight": "wisdom", "intimidation": "charisma", "investigation": "intelligence", "medicine": "wisdom", "nature": "intelligence", "perception": "wisdom", "performance": "charisma", "persuasion": "charisma", "religion": "intelligence", "sleight-of-hand": "dexterity", "stealth": "dexterity", "survival": "wisdom",
}

const prefix = "srd-5.2.1:content/"

func derived(terms ...Term) Value {
	v := Value{Derivation: terms}
	for _, t := range terms {
		v.Value += t.Value
	}
	return v
}
func term(label string, value int, source string) Term { return Term{label, value, prefix + source} }

// ErrCoverageUnavailable marks the Project error that wraps an internal
// failure. Every other Project error describes the character's saved build.
var ErrCoverageUnavailable = errors.New("load SRD coverage")

// newSheet starts a projection with the explicit ability scores and coverage
// every supported build requires.
func newSheet(b *Build) (*CharacterSheet, error) {
	if len(b.Abilities) != 6 {
		return nil, fmt.Errorf("six explicit ability scores required")
	}
	register, err := Load()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCoverageUnavailable, err)
	}
	return &CharacterSheet{Coverage: register.Coverage(), RulesVersion: "srd-5.2.1", Abilities: map[string]Ability{}, Saves: map[string]Value{}, Skills: map[string]Value{}, Defenses: map[string]Value{}}, nil
}

// projectAbilities derives ability modifiers, saving throws and skills from
// the build's scores and recorded proficiencies. sheet.Proficiency must be set.
func projectAbilities(sheet *CharacterSheet, b *Build, label, source string, saveProficiencies ...string) error {
	return projectAbilitiesWith(sheet, b, nil, label, source, saveProficiencies...)
}

// projectAbilitiesWith is projectAbilities with a class feature's ability score
// increases (raise, by name) applied to the saved scores. The saved scores stay
// at most 20; a feature's raise is derived each time and never written back.
func projectAbilitiesWith(sheet *CharacterSheet, b *Build, raise func(name string, score int) int, label, source string, saveProficiencies ...string) error {
	for _, name := range abilityNames {
		score, ok := b.Abilities[name]
		if !ok || score < 1 || score > scoreLimit(b) {
			return fmt.Errorf("invalid %s score", name)
		}
		if raise != nil {
			score = raise(name, score)
		}
		modifier := int(math.Floor(float64(score-10) / 2))
		sheet.Abilities[name] = Ability{score, derived(term("Ability modifier", modifier, "character/ability-modifiers"))}
		terms := []Term{term(name, modifier, "character/ability-modifiers")}
		if slices.Contains(saveProficiencies, name) {
			terms = append(terms, term(label+" saving throw proficiency", sheet.Proficiency.Value, source))
		}
		sheet.Saves[name] = derived(terms...)
	}
	trained := map[string]bool{}
	for _, skill := range b.Skills {
		if _, ok := skillAbilities[skill]; !ok || trained[skill] {
			return fmt.Errorf("invalid or duplicate skill %s", skill)
		}
		trained[skill] = true
	}
	expertise := map[string]bool{}
	for _, skill := range b.Expertise {
		if !trained[skill] || expertise[skill] {
			return fmt.Errorf("expertise requires a distinct proficient skill: %s", skill)
		}
		expertise[skill] = true
	}
	for skill, ability := range skillAbilities {
		terms := []Term{term(ability, sheet.Abilities[ability].Modifier.Value, "character/ability-modifiers")}
		if expertise[skill] {
			terms = append(terms, term("Recorded skill expertise (2 × proficiency)", 2*sheet.Proficiency.Value, "character/expertise"))
		} else if trained[skill] {
			terms = append(terms, term("Recorded skill proficiency", sheet.Proficiency.Value, "character/skill-proficiencies"))
		}
		sheet.Skills[skill] = derived(terms...)
	}
	sheet.PassivePerception = ProjectPassivePerception(sheet.Skills["perception"])
	return nil
}

// Project supports the level-one Fighter and unarmored Cleric casting fixtures
// and a Wizard, Spirit Guardians and class feature fixtures, each
// with the character's saved damage Resistances. It rejects unsupported input
// rather than manufacturing unearned features.
func Project(stats []byte, level, hp, maxHP, xp int) (*CharacterSheet, error) {
	aid, err := DecodeAid(stats)
	if err != nil {
		return nil, err
	}
	feast, err := DecodeFeast(stats)
	if err != nil {
		return nil, err
	}
	reductions, err := DecodeHPMaxReductions(stats)
	if err != nil {
		return nil, err
	}
	weakened, err := DecodeAbilityReductions(stats)
	if err != nil {
		return nil, err
	}
	curses, err := DecodeCurses(stats)
	if err != nil {
		return nil, err
	}
	restored, err := LongRestRestores(stats)
	if err != nil {
		return nil, err
	}
	studied, err := DecodeStudied(stats)
	if err != nil {
		return nil, err
	}
	itemHP, err := DecodeItemHitPoints(stats)
	if err != nil {
		return nil, err
	}
	// The saved Hit Point maximum includes a live Aid, a live Heroes' Feast, what
	// magic items give and every reduction, so the build is checked without them
	// and their source terms are added back.
	bonus, lowered, err := maximumChanges(stats)
	if err != nil {
		return nil, err
	}
	adjusted := bonus > 0 || lowered > 0
	buildHP, buildMax := hp, maxHP
	if adjusted && hp <= maxHP {
		buildMax = maxHP - bonus + lowered
		buildHP = min(hp, buildMax)
	}
	// The build of a character in a host is checked with the Hit Points of its own body.
	host, own := readBuild(stats).host(), stats
	ownHP, ownMax := buildHP, buildMax
	if host != nil {
		if own, err = host.ownView(stats); err != nil {
			return nil, err
		}
		ownHP, ownMax, studied = host.Own.BaseHP, host.Own.BaseHP, ownScoresOnly(studied)
	}
	sheet, err := projectBuild(own, level, ownHP, ownMax, xp)
	if err != nil {
		return nil, err
	}
	if err := applySpecies(sheet, stats, level); err != nil {
		return nil, err
	}
	if host != nil {
		if err := applyHost(sheet, host, readBuild(stats).HitDice, buildHP, buildMax); err != nil {
			return nil, err
		}
	}
	build := readBuild(stats)
	sheet.Languages = languagesOf(sheet, stats, build)
	nameMasteries(sheet, stats, build)
	// The held flag is shown only; an unreadable one shows as not held, and the
	// Heroic Inspiration action refuses it.
	sheet.HeroicInspiration, _ = DecodeHeroicInspiration(stats)
	// A failed save whose damage waits is shown for the choice; an unreadable
	// one shows nothing, and the choice action refuses it.
	if w, err := DecodeFailedSave(stats); err == nil && w != nil {
		sheet.FailedSave = &WaitingFailedSave{Ability: w.Receipt.Ability, Total: w.Receipt.Check.Total, DC: w.Receipt.DC, Text: failedSaveText(w.Receipt.Ability, "", w.Receipt.Check.Total, w.Receipt.DC), Choices: FailedSaveAnswers([]string{FailedSaveAccept}, "")}
	}
	// So is one that holds a whole action.
	if h, err := DecodeHeldSave(stats); err == nil && h != nil {
		sheet.FailedSave = h.Waiting()
	}
	if adjusted {
		if hp > maxHP {
			return nil, fmt.Errorf("invalid saved Hit Point vitals")
		}
		terms := sheet.MaxHP.Derivation
		if aid != nil {
			terms = append(terms, term("Aid", aid.Bonus, "spells/aid"))
		}
		if feast != nil {
			terms = append(terms, term("Heroes' Feast", feast.Bonus, "spells/heroes-feast"))
		}
		if itemHP > 0 {
			terms = append(terms, term("Constitution from magic items", itemHP, "magic-items/wearing-and-wielding-items"))
		}
		for _, r := range reductions {
			terms = append(terms, Term{Label: "Hit Point maximum reduction", Value: -r.Amount, SourceID: r.Source})
		}
		for _, r := range weakened {
			if r.HPMaximum > 0 {
				terms = append(terms, Term{Label: "Constitution score reduction", Value: -r.HPMaximum, SourceID: r.Source})
			}
		}
		sheet.MaxHP = derived(terms...)
		sheet.HP = derived(term("Current hit points", hp, "character/hit-points"))
	}
	applyAbilityReductions(sheet, weakened)
	sheet.Curses, sheet.rotting, sheet.restored = sheetCurses(curses), Rotting(curses), restored
	if err := applyWishStress(sheet, stats); err != nil {
		return nil, err
	}
	sheet.buildConstitution, sheet.itemHitPoints = sheet.Abilities["constitution"].Score, itemHP
	applyStudied(sheet, studied)
	derivedResistances := sheet.Resistances
	if sheet.Resistances, err = CharacterResistances(stats); err != nil {
		return nil, err
	}
	sheet.Resistances = append(sheet.Resistances, derivedResistances...)
	if err := applyWornItems(sheet, stats, false); err != nil {
		return nil, err
	}
	if err := applyPotions(sheet, stats); err != nil {
		return nil, err
	}
	applyArmorPenalties(sheet, stats)
	if err := applyPolymorph(sheet, stats); err != nil {
		return nil, err
	}
	if err := applyWildShape(sheet, stats); err != nil {
		return nil, err
	}
	exhaustion, err := DecodeExhaustion(stats)
	if err != nil {
		return nil, err
	}
	penalty, err := DecodeRaiseDeadPenalty(stats)
	if err != nil {
		return nil, err
	}
	if penalty != nil {
		sheet.RaiseDeadPenalty = penalty.Penalty
	}
	if err := applyStrain(sheet, stats); err != nil {
		return nil, err
	}
	if sheet.Exhaustion = exhaustion.Level(); (sheet.Exhaustion > 0 || sheet.RaiseDeadPenalty > 0) && sheet.Defenses != nil {
		sheet.Defenses["initiative"] = withExhaustion(sheet, sheet.Defenses["initiative"])
	}
	sheet.Jumps = jumpsOf(sheet)
	return sheet, nil
}

// maximumChanges are what the saved Hit Point maximum has on top of the one the levels
// give, from Aid, Heroes' Feast and magic items, and what is taken off it.
func maximumChanges(stats []byte) (bonus, lowered int, err error) {
	aid, err := DecodeAid(stats)
	if err != nil {
		return 0, 0, err
	}
	feast, err := DecodeFeast(stats)
	if err != nil {
		return 0, 0, err
	}
	reductions, err := DecodeHPMaxReductions(stats)
	if err != nil {
		return 0, 0, err
	}
	weakened, err := DecodeAbilityReductions(stats)
	if err != nil {
		return 0, 0, err
	}
	if bonus, err = DecodeItemHitPoints(stats); err != nil {
		return 0, 0, err
	}
	lowered = totalReduction(reductions)
	for _, r := range weakened {
		lowered += r.HPMaximum
	}
	if aid != nil {
		bonus += aid.Bonus
	}
	if feast != nil {
		bonus += feast.Bonus
	}
	return bonus, lowered, nil
}

func projectBuild(stats []byte, level, hp, maxHP, xp int) (*CharacterSheet, error) {
	var envelope struct {
		Creation json.RawMessage `json:"srd521_creation"`
		Build    *Build          `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, fmt.Errorf("invalid SRD build data")
	}
	b := envelope.Build
	if b.Multi() {
		return projectClasses(stats, b, level, hp, maxHP, xp)
	}
	// A multiclass entitlement is projected only as the isolated fixture.
	if b != nil && b.Multiclass != nil {
		sheet, err := newSheet(b)
		if err != nil {
			return nil, err
		}
		return projectMulticlassFixture(sheet, b, level, hp, maxHP, xp)
	}
	// A feat selection build is projected only as its isolated fixture.
	if b != nil && b.FeatSelection != nil {
		sheet, err := newSheet(b)
		if err != nil {
			return nil, err
		}
		if b.FeatSelection.HumanChoice != nil {
			size := CharacterSize(stats)
			if !b.FeatSelection.humanValid(level, size) {
				return nil, fmt.Errorf("invalid Human origin")
			}
			if size != "" {
				sheet.Size = size
				speed := derived(Term{Label: "Human walking Speed", Value: 30, SourceID: humanSource})
				sheet.Speed = &speed
			}
		}
		sheet, err = projectFeatSelectionFixture(sheet, b, level, hp, maxHP, xp)
		if err == nil && b.FeatSelection.Resourceful() {
			sheet.CreationChoices = append(sheet.CreationChoices, CreationChoice{Kind: LongRest, EntryID: ResourcefulRest, Label: "Long Rest with Resourceful"})
			if held, e := DecodeHeroicInspiration(stats); e == nil && held {
				var declaration struct {
					Recipient string `json:"srd521_resourceful_recipient"`
				}
				if json.Unmarshal(stats, &declaration) == nil && declaration.Recipient != "" {
					sheet.CreationChoices = append(sheet.CreationChoices, CreationChoice{Kind: LongRest, EntryID: ResourcefulShare, Label: "Long Rest and offer the extra Heroic Inspiration to your declared party member"})
				}
			}
		}
		return sheet, err
	}
	// A creation choice build is projected only as its isolated fixture.
	if b != nil && b.CreationChoices != nil {
		sheet, err := newSheet(b)
		if err != nil {
			return nil, err
		}
		return projectCreationChoiceFixture(sheet, b, level, hp, maxHP, xp)
	}
	// A Monk entitlement is projected only as the isolated Monk fixture.
	if b != nil && b.Monk != nil {
		sheet, err := newSheet(b)
		if err != nil {
			return nil, err
		}
		conditions, err := DecodeConditions(stats)
		if err != nil {
			return nil, err
		}
		sheet.background = recordBackground(stats, b.Class)
		return projectMonkFixture(sheet, b, conditions, level, hp, maxHP, xp)
	}
	// A Bard or Barbarian is projected only as its isolated fixture.
	if b != nil && (b.Bard != nil || b.Barbarian != nil) {
		sheet, err := newSheet(b)
		if err != nil {
			return nil, err
		}
		if b.Barbarian != nil {
			conditions, err := DecodeConditions(stats)
			if err != nil {
				return nil, err
			}
			return projectBarbarianFixture(sheet, b, conditions, level, hp, maxHP, xp)
		}
		return projectBardFixture(sheet, b, level, hp, maxHP, xp)
	}
	// Any other Wizard build keeps the general unsupported reason below.
	if b != nil && b.Class == "wizard" && b.Wizard != nil {
		sheet, err := newSheet(b)
		if err != nil {
			return nil, err
		}
		return projectWizardFixture(sheet, b, level, hp, maxHP, xp)
	}
	// A Barbarian or Monk is projected only as the isolated feature fixture.
	if b != nil && featureFixtureLevels[b.Class] != nil && b.Features != nil {
		sheet, err := newSheet(b)
		if err != nil {
			return nil, err
		}
		sheet.background = recordBackground(stats, b.Class)
		return projectFeatureFixture(sheet, b, level, hp, maxHP, xp)
	}
	// The spell cohort Cleric or Ranger is projected only as its isolated fixture.
	if b != nil && (b.Class == "cleric" || b.Class == "ranger") && b.Casting != nil && b.Casting.SpellCohort != nil {
		sheet, err := newSheet(b)
		if err != nil {
			return nil, err
		}
		return projectSpellCohortFixture(sheet, b, level, hp, maxHP, xp)
	}
	// A level 5 or 7 Cleric is projected only as the isolated fixture.
	if b != nil && b.Class == "cleric" && b.Casting != nil && b.Casting.SpiritGuardians != nil {
		sheet, err := newSheet(b)
		if err != nil {
			return nil, err
		}
		return projectSpiritGuardiansFixture(sheet, b, level, hp, maxHP, xp)
	}
	if b == nil || b.Features != nil || (level != 1 && (level != 2 || b.Class != "fighter" || b.Advancement == nil)) || (level == 1 && b.Advancement != nil) || (b.Class != "fighter" && b.Class != "cleric") || (b.Class == "fighter" && (b.FightingStyle != "defense" || (b.Armor != "chain-mail" && b.Armor != "none"))) || (b.Class == "cleric" && ((b.Armor != "none" && b.Armor != "chain-shirt" && !(b.Armor == "chain-mail" && HeavyArmorTraining(b))) || b.FightingStyle != "" || b.SecondWind != 0)) {
		return nil, fmt.Errorf("supported projection: Fighter or Cleric with supported ordinary equipment and training")
	}
	sheet, err := newSheet(b)
	if err != nil {
		return nil, err
	}
	sheet.Scope = "fighter-1-chain-mail-defense-read-only"
	sheet.Proficiency = derived(term("Level 1 proficiency", 2, "character/proficiency"))
	saves := []string{"strength", "constitution"}
	if b.Class == "cleric" {
		saves = []string{"wisdom", "charisma"}
	}
	if err := projectAbilities(sheet, b, classLabel(b.Class), b.Class+"/core-traits", saves...); err != nil {
		return nil, err
	}
	hitDie := 10
	if b.Class == "cleric" {
		hitDie = 8
	}
	sheet.MaxHP = derived(term(classLabel(b.Class)+" first-level Hit Die", hitDie, b.Class+"/core-traits"), term("constitution", sheet.Abilities["constitution"].Modifier.Value, "character/hit-points"))
	if level == 2 {
		a := b.Advancement
		if xp < 300 || (a.Choice != "fixed" && a.Choice != "roll") || a.Die < 1 || a.Die > 10 || (a.Choice == "fixed" && a.Die != 6) || a.HPGain != max(1, a.Die+sheet.Abilities["constitution"].Modifier.Value) {
			return nil, fmt.Errorf("invalid saved advancement")
		}
		sheet.MaxHP = derived(append(sheet.MaxHP.Derivation, term("Level 2 HP (saved choice)", a.HPGain, "character/level-advancement"))...)
		sheet.Scope = "fighter-2-chain-mail-defense-fixture"
	}
	if maxHP != sheet.MaxHP.Value || hp < 0 || hp > maxHP || xp < 0 || b.SecondWind < 0 || b.SecondWind > 2 || b.HitDice < 0 || b.HitDice > level {
		return nil, fmt.Errorf("invalid level-one vitals or resources")
	}
	sheet.HP = derived(term("Current hit points", hp, "character/hit-points"))
	if b.Class == "fighter" && b.Armor == "none" {
		sheet.Scope = fmt.Sprintf("fighter-%d-unarmored-defense-fixture", level)
	}
	ac := []Term{term("Unarmored", 10, "armor/unarmored"), term("dexterity", sheet.Abilities["dexterity"].Modifier.Value, "character/ability-modifiers")}
	if b.Armor == "chain-mail" {
		ac = []Term{term("Chain mail", 16, "armor/chain-mail")}
		if b.FightingStyle == "defense" {
			ac = append(ac, term("Defense fighting style", 1, "feats/defense"))
		}
	}
	// Every Cleric has Medium armor training (PDF p. 36).
	if b.Armor == "chain-shirt" {
		ac = []Term{term("Chain shirt", 13, "armor/chain-shirt"), term("dexterity (maximum 2)", min(2, sheet.Abilities["dexterity"].Modifier.Value), "armor/chain-shirt")}
	}
	if b.Shield {
		ac = append(ac, term("Shield", 2, "armor/shield"))
	}
	sheet.Defenses["armor-class"] = derived(ac...)
	sheet.Defenses["initiative"] = derived(term("dexterity", sheet.Abilities["dexterity"].Modifier.Value, "combat/initiative"))
	sheet.Resources = []Resource{{"second-wind", "Second Wind", b.SecondWind, 2, prefix + "fighter/second-wind"}, {"hit-dice", "Hit Dice (d10)", b.HitDice, level, prefix + "character/hit-dice"}}
	sheet.Capabilities = []Capability{{"attack", "Attack", prefix + "actions/attack", false}, {"second-wind", "Second Wind", prefix + "fighter/second-wind", false}, {"weapon-mastery", "Weapon Mastery", prefix + "fighter/weapon-mastery", false}}
	if b.Class == "cleric" {
		if b.Casting == nil || b.Casting.Slots < 0 || b.Casting.Slots > 2 {
			return nil, fmt.Errorf("explicit level-one cleric casting resources required")
		}
		sheet.Scope = "cleric-1-cure-wounds-self-fixture"
		sheet.Resources = []Resource{{"spell-slot-1", "Level 1 spell slots", b.Casting.Slots, 2, prefix + "cleric/spellcasting"}, {"hit-dice", "Hit Dice (d8)", b.HitDice, 1, prefix + "character/hit-dice"}}
		sheet.Capabilities = []Capability{}
		sheet.Spellcasting = &Spellcasting{Ability: "wisdom", Modifier: sheet.Abilities["wisdom"].Modifier, Spells: []Spell{{ID: "cure-wounds", Playable: true, Label: "Cure Wounds", Known: true, Prepared: b.Casting.Prepared, Components: []string{"verbal", "somatic"}, ComponentsAvailable: b.Casting.Verbal && b.Casting.Somatic, SlotLevels: []int{1}, SourceID: prefix + "spells/cure-wounds"}}}
	}
	if b.Class == "cleric" && b.Casting.Choices != nil {
		choices := b.Casting.Choices
		expected := (&SupportedBuild{Class: "Cleric"}).CastingChoices()
		expected.FeatUses = choices.FeatUses
		if choices.FeatUses < 0 || choices.FeatUses > 1 || !reflect.DeepEqual(choices, expected) {
			return nil, fmt.Errorf("unsupported caster choices")
		}
		sheet.Resources = append(sheet.Resources, Resource{"magic-initiate", "Magic Initiate (Detect Magic free use)", choices.FeatUses, 1, prefix + "feats/magic-initiate"})
		sheet.Spellcasting.Choices = choices
		for _, group := range [][]string{choices.PreparedSpells, choices.Cantrips, choices.FeatCantrips, {choices.FeatSpell}} {
			for _, name := range group {
				if name == "Cure Wounds" {
					continue
				}
				if name == "Light" {
					sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, lightSpell(b.Casting))
					continue
				}
				spell := Spell{ID: strings.ReplaceAll(strings.ToLower(name), " ", "-"), Label: name, Known: true, Prepared: true, SourceID: prefix + "spells/" + strings.ReplaceAll(strings.ToLower(name), " ", "-")}
				if name == choices.FeatSpell && spell.ID == DetectMagicID {
					// Only the Magic Initiate free use is playable; slot and ritual casting stay unavailable.
					spell.Label, spell.Playable, spell.Components, spell.ComponentsAvailable, spell.SlotLevels = "Detect Magic (Magic Initiate free use)", true, []string{"verbal", "somatic"}, b.Casting.Verbal && b.Casting.Somatic, []int{}
				}
				sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, spell)
			}
		}
	}

	if b.Class == "cleric" {
		if l := b.Casting.Light; l != nil && (b.Casting.Choices == nil || l.Validate() != nil) {
			return nil, fmt.Errorf("invalid saved Light effect")
		}
		sheet.Light = b.Casting.Light
		if pending := b.Casting.PendingCast; pending != nil {
			if err := pending.Validate(); err != nil {
				return nil, err
			}
			sheet.PendingCast = pending
		}
		if c := b.Casting.Concentration; c != nil {
			if !validConcentration(c, b.Casting) {
				return nil, fmt.Errorf("invalid saved concentration")
			}
			sheet.Concentration = c
			if c.Spell == "shield-of-faith" && c.RecipientID == "" {
				ac := sheet.Defenses["armor-class"]
				sheet.Defenses["armor-class"] = derived(append(ac.Derivation, term("Shield of Faith", 2, "spells/shield-of-faith"))...)
			}
		}
		// Only an explicitly entitled caster can play its recorded Bless.
		if BlessEligible(b) {
			for i := range sheet.Spellcasting.Spells {
				if sheet.Spellcasting.Spells[i].ID == BlessSpell {
					sheet.Spellcasting.Spells[i] = blessSpell(b.Casting)
				}
			}
		}
		// The old Cure Wounds fixture can opt into the second spell explicitly.
		found := false
		for i := range sheet.Spellcasting.Spells {
			if sheet.Spellcasting.Spells[i].ID == "shield-of-faith" {
				found = true
				sheet.Spellcasting.Spells[i] = shieldSpell(b.Casting)
			}
		}
		if !found && b.Casting.ShieldPrepared {
			sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, shieldSpell(b.Casting))
		}
	}
	legacyLevelChoices(sheet, stats, level, hp, maxHP, xp)
	sheet.Progression = Progression{xp, 0, 300, prefix + "character/level-advancement"}
	if level == 2 {
		sheet.Progression.LevelXP, sheet.Progression.NextLevelXP = 300, 900
		sheet.Resources = append(sheet.Resources, Resource{"action-surge", "Action Surge", ActionSurgeUses(b), 1, prefix + "fighter/action-surge"})
		sheet.Capabilities = append(sheet.Capabilities, Capability{"action-surge", "Action Surge", prefix + "fighter/action-surge", SupportsActionSurge(stats, level)}, Capability{"tactical-mind", "Tactical Mind", prefix + "fighter/tactical-mind", false})
	}
	sheet.StartingScores = startingScoreSummary(envelope.Creation, b.Class)
	if level == 1 && xp == 0 && hp == maxHP {
		pending, options, err := scoreOptions(envelope.Creation, b)
		if err != nil {
			return nil, err
		}
		if pending != nil {
			sheet.CreationChoices = options
			sheet.StartingScores = "Starting scores are provisional until the background adjustment is confirmed."
		}
	}
	return sheet, nil
}

// validConcentration accepts the supported saved effects with their exact
// durations and recipient shapes.
func validConcentration(c *Concentration, casting *CastingBuild) bool {
	if c.ID == "" || c.StartedAt < 0 {
		return false
	}
	if casting.SpellCohort != nil {
		return c.SpiritGuardians == nil && validCohortConcentration(c)
	}
	if (c.SpiritGuardians != nil) != (c.Spell == SpiritGuardians) {
		return false
	}
	duration := c.ExpiresAt - c.StartedAt
	switch c.Spell {
	case SpiritGuardians:
		return duration == SpiritGuardiansDurationSeconds && len(c.RecipientIDs) == 0 && c.RecipientID == "" && casting.SpiritGuardians != nil && c.SpiritGuardians.Valid()
	case "shield-of-faith":
		return duration == 600 && len(c.RecipientIDs) == 0
	case DetectMagicID:
		return duration == 600 && len(c.RecipientIDs) == 0 && c.RecipientID == "" && casting.Choices != nil
	case BlessSpell:
		return duration == BlessDurationSeconds && validBlessRecipients(c.RecipientIDs) && c.RecipientID == "" && casting.Choices != nil
	}
	return false
}

func classLabel(class string) string {
	if class == "cleric" {
		return "Cleric"
	}
	return "Fighter"
}

func shieldSpell(c *CastingBuild) Spell {
	return Spell{ID: "shield-of-faith", Label: "Shield of Faith", Known: true, Prepared: c.ShieldPrepared, Playable: true, Components: []string{"verbal", "somatic", "material (Holy Symbol focus)"}, ComponentsAvailable: c.Verbal && c.Somatic && c.Focus, SlotLevels: []int{1}, SourceID: prefix + "spells/shield-of-faith"}
}
