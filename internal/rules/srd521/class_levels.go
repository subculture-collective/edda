package srd521

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// A character with levels in more than one class (SRD 5.2.1 PDF pp. 24-26)
// keeps one record. Each class owns its own fields of it, and Classes says how
// many levels it has in each and holds the few things every class has of its
// own. Part takes one class out as the single-class record that class's rules
// read, and Merge puts it back.

// ClassShare is one class of a character with levels in more than one, its
// first class first.
type ClassShare struct {
	Class string `json:"class"`
	Level int    `json:"level"`
	// HitDice are the class's unspent Hit Dice.
	HitDice int `json:"hit_dice"`
	// Subclass is empty for the first class, whose subclass the class record
	// has, and for a Monk.
	Subclass string `json:"subclass,omitempty"`
	// Expertise is what this class gave Expertise in.
	Expertise []string `json:"expertise,omitempty"`
	// Spells are the cantrips and prepared spells chosen for this class. A
	// Wizard's are in its spellbook.
	Spells []string `json:"spells,omitempty"`
	// Gained names the proficiencies entering the class gave: a skill or tool.
	Gained []string `json:"gained,omitempty"`
	// Masteries are the weapon kinds a later Paladin, Ranger or Rogue masters.
	// The class record holds a Fighter's and a Barbarian's.
	Masteries []string `json:"masteries,omitempty"`
}

// classPart marks a build that is one class of a character with several.
type classPart struct {
	whole *Build
	// total is the character's level, and later says that this isn't its first
	// class. The first class's part holds every feat.
	total int
	later bool
}

// expertise is how many Expertise skills a class that gives count can add when
// open skills are left. Beside another class with Expertise they can run out.
func (b *Build) expertise(count, open int) int {
	if b.part != nil {
		return min(count, open)
	}
	return count
}

// expertiseFits says whether held Expertise skills match what the class's level
// gives.
func (b *Build) expertiseFits(held, given int) bool {
	return held == given || b.part != nil && held < given
}

// entire is the whole character's record and level, of the class's part and the
// level in it. A record that isn't a part is itself.
func (b *Build) entire(level int) (*Build, int) {
	if b != nil && b.part != nil {
		return b.part.whole, b.part.total
	}
	return b, level
}

// proficiency is the Proficiency Bonus of the character's level.
func (b *Build) proficiency(level, bonus int) Value {
	if b.part != nil {
		level = b.part.total
		bonus = ProficiencyBonus(level)
	}
	return derived(term(fmt.Sprintf("Level %d proficiency", level), bonus, "character/proficiency"))
}

// expert reports Expertise in a skill, from any of the character's classes.
func (b *Build) expert(skill string) bool {
	return slices.Contains(b.Expertise, skill) || b.part != nil && slices.Contains(b.part.whole.Expertise, skill)
}

// saves are the saving throws the class gives proficiency in. A later class
// gives none.
func (b *Build) saves(class []string) []string {
	if b.part != nil && b.part.later {
		return nil
	}
	return class
}

// instruments is how many musical instruments the Bard's class gives.
func (b *Build) instruments() int {
	if b.part != nil && b.part.later {
		return 1
	}
	return 3
}

// Multi reports levels in more than one class.
func (b *Build) Multi() bool { return b != nil && len(b.Classes) > 0 }

// Is reports a level in class.
func (b *Build) Is(class string) bool {
	if b == nil {
		return false
	}
	if !b.Multi() {
		return b.Class == class
	}
	return b.share(class) != nil
}

// LevelIn is how many levels the character of this level has in class.
func (b *Build) LevelIn(class string, level int) int {
	switch s := b.share(class); {
	case s != nil:
		return s.Level
	case b.Multi() || !b.Is(class):
		return 0
	}
	return level
}

// share is a class's own part of a record with several, or nil.
func (b *Build) share(class string) *ClassShare {
	if b == nil {
		return nil
	}
	if i := slices.IndexFunc(b.Classes, func(s ClassShare) bool { return s.Class == class }); i >= 0 {
		return &b.Classes[i]
	}
	return nil
}

// Levels are the character's classes and the level in each, first class first.
func (b *Build) Levels(level int) []ClassLevel {
	if b == nil {
		return nil
	}
	if !b.Multi() {
		return []ClassLevel{{b.Class, level}}
	}
	out := make([]ClassLevel, 0, len(b.Classes))
	for _, s := range b.Classes {
		out = append(out, ClassLevel{s.Class, s.Level})
	}
	return out
}

// sharedFields are the class record's fields that no one class owns.
const (
	sharedField = "every class"
	mixedField  = "divided between the classes"
)

// featureOwners is the class that owns each field of the class record.
var featureOwners = func() map[string]string {
	owners := map[string]string{}
	for class, fields := range map[string]string{
		sharedField: "profile isolated_entitlement armor_class last_long_rest slots_spent created_slots pact_slots_spent",
		mixedField:  "subclass feats fate_spent",
		"barbarian": "barbarian_choices rage_spent relentless_uses persistent_rage_used intimidating_presence_spent",
		"bard":      "inspiration_spent lore_skills bard_instruments bard_cantrip_replaced_at bard_spell_replaced_at bard_discovery_replaced_at discoveries",
		"cleric":    "channel_divinity_spent blessed_strikes divine_intervention_spent intervention_rests spells_prepared_rest cleric_cantrip_replaced_at divine_order",
		"druid":     "druid_unarmored wild_shape_spent known_forms wild_shape wild_resurgence_spent nature_magician_spent elemental_fury natural_recovery_spent natural_recovery_slots_spent druid_cantrip_replaced_at druid_prepared_rest primal_order land",
		"fighter":   "fighter_choices second_wind_spent action_surge_spent indomitable_spent",
		"paladin":   "paladin_style blessed_cantrips blessed_cantrip_replaced_at lay_on_hands_spent oath_channel_spent paladins_smite_spent faithful_steed_spent paladin_prepared_rest holy_nimbus_spent holy_nimbus_until divine_sense_until",
		"ranger":    "hunters_prey tireless_spent natures_veil_spent defensive_tactics deft_languages",
		"rogue":     "language luck_spent",
		"sorcerer":  "sorcery_points_spent innate_sorcery_spent innate_sorcery_until sorcerer_training draconic_hp metamagic restoration_spent elemental_affinity dragon_companion_spent dragon_wings_spent dragon_wings_until sorcerer_cantrip_replaced_at sorcerer_spell_replaced_at",
		"warlock":   "resilience invocations mystic_arcanum arcanum_6_spent arcanum_7_spent arcanum_8_spent arcanum_9_spent own_luck_spent magical_cunning_spent hurl_spent invocation_replaced_at cantrip_replaced_at spell_replaced_at arcanum_replaced_at pact_weapon pact_magic contact_patron_spent depths_spent protectors_spent book_gone book_names",
		"wizard":    "wizard_training spellbook signature_first_spent signature_second_spent arcane_recovery_spent overchannel_spent overchannel_repeats",
	} {
		for _, field := range strings.Fields(fields) {
			owners[field] = class
		}
	}
	return owners
}()

// featureFields calls visit with the name, value and owner of every field of a
// class record.
func featureFields(f *FeatureFixture, visit func(name, owner string, value reflect.Value)) {
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		for i := range v.NumField() {
			field := v.Type().Field(i)
			if field.Anonymous {
				walk(v.Field(i))
				continue
			}
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			visit(name, featureOwners[name], v.Field(i))
		}
	}
	walk(reflect.ValueOf(f).Elem())
}

// castProfiles is the casting record each class's rules expect.
var castProfiles = map[string]string{
	"bard": BardCastProfile, "cleric": ClericCastProfile, "druid": DruidCastProfile, "paladin": PaladinCastProfile, "ranger": RangerCastProfile,
	"sorcerer": ArcaneCastProfile, "warlock": WarlockCastProfile, "wizard": ArcaneCastProfile,
}

// Part is one class of the character as that class's own rules read it, and the
// level in it. A single-class record is its own part.
func (b *Build) Part(class string, level int) (*Build, int) {
	if !b.Multi() {
		return b, level
	}
	share := b.share(class)
	if share == nil {
		return nil, 0
	}
	part := *b
	part.Classes, part.Class = nil, class
	part.Advancement, part.PriorAdvancements = nil, nil
	part.HitDice, part.Expertise = share.HitDice, slices.Clone(share.Expertise)
	part.part = &classPart{whole: b, total: level, later: class != b.Class}
	part.Monk = nil
	record := FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true}
	if b.Features != nil {
		record = b.Features.clone()
	}
	featureFields(&record, func(_, owner string, value reflect.Value) {
		if owner != class && owner != sharedField {
			value.SetZero()
		}
	})
	if b.Features != nil {
		switch {
		case class != b.Class:
			record.Subclass = share.Subclass
		case class != "monk":
			record.Subclass = b.Features.Subclass
		}
		if class != "bard" {
			// A Lore Bard's bonus skills are proficiencies of the whole character.
			part.Skills = append(slices.Clone(b.Skills), b.Features.LoreSkills...)
		}
		if class == b.Class {
			record.ClassFeats = ClassFeats{Feats: slices.Clone(b.Features.Feats), FateSpent: b.Features.FateSpent}
		}
		if class == "paladin" && !b.Is("cleric") {
			record.ChannelDivinitySpent = b.Features.ChannelDivinitySpent
		} else if class == "paladin" {
			record.ChannelDivinitySpent, record.OathChannelSpent = b.Features.OathChannelSpent, 0
		}
	}
	part.Features = &record
	if class == "monk" {
		part.Features = nil
		if b.Monk != nil {
			monk := *b.Monk
			monk.ClassFeats = record.ClassFeats
			part.Monk = &monk
		}
	}
	part.Casting = b.partCasting(share)
	return &part, share.Level
}

// partCasting is the casting record a class's own rules read. The live spells
// stay with it, since a class's action may end or replace any of them.
func (b *Build) partCasting(share *ClassShare) *CastingBuild {
	profile := castProfiles[share.Class]
	if b.Casting == nil || b.Casting.SpellCohort == nil {
		return nil
	}
	if profile == "" {
		// A class without spells of its own holds the feats' and the species' if
		// it is first.
		if share.Class != b.Class || len(spellGrants(b, 20)) == 0 {
			return nil
		}
		profile = InitiateCastProfile
	}
	casting := *b.Casting
	cohort := *b.Casting.SpellCohort
	cohort.Profile, cohort.Spells = profile, append([]string{}, share.Spells...)
	if share.Class != "ranger" {
		cohort.DruidicWarrior, cohort.FightingStyle, cohort.CantripReplacedAt, cohort.PreparedRest, cohort.FavoredEnemySpent = false, "", 0, nil, 0
	}
	casting.SpellCohort = &cohort
	switch {
	case castProfiles[share.Class] == "":
		casting.Focus = true
	case share.Class != b.Class:
		casting.Focus = !holdsFocus(share.Class)
	}
	return &casting
}

// holdsFocus reports a class whose Spellcasting Focus must be in the
// character's hand. The records of the others count theirs as always there.
func holdsFocus(class string) bool {
	return class == "druid" || class == "warlock" || class == "wizard"
}

// Merge puts a class's part back after its rules changed it.
func (b *Build) Merge(part *Build) error {
	if part == b || !b.Multi() {
		if part != b {
			*b = *part
		}
		return nil
	}
	share := b.share(part.Class)
	if share == nil || part.part == nil {
		return fmt.Errorf("the character has no level in %q", part.Class)
	}
	b.HitDice += part.HitDice - share.HitDice
	share.HitDice = part.HitDice
	for _, skill := range share.Expertise {
		if i := slices.Index(b.Expertise, skill); i >= 0 {
			b.Expertise = slices.Delete(slices.Clone(b.Expertise), i, i+1)
		}
	}
	share.Expertise = slices.Clone(part.Expertise)
	b.Expertise = append(slices.Clone(b.Expertise), part.Expertise...)
	b.Skills, b.Species, b.Armor, b.Shield, b.Abilities = part.Skills, part.Species, part.Armor, part.Shield, part.Abilities
	if part.Class != "bard" && b.Features != nil && len(b.Features.LoreSkills) > 0 {
		b.Skills = slices.DeleteFunc(slices.Clone(b.Skills), func(skill string) bool { return slices.Contains(b.Features.LoreSkills, skill) })
	}
	if part.Monk != nil {
		monk := *part.Monk
		if b.Class == "monk" {
			b.Features.ClassFeats = monk.ClassFeats
		}
		monk.ClassFeats = ClassFeats{}
		b.Monk = &monk
		b.Features.LastLongRest = monk.LastLongRest
	}
	if f := part.Features; f != nil {
		if b.Features == nil {
			b.Features = &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true}
		}
		changed := map[string]reflect.Value{}
		featureFields(f, func(name, owner string, value reflect.Value) {
			if owner == part.Class || owner == sharedField {
				changed[name] = value
			}
		})
		featureFields(b.Features, func(name, _ string, value reflect.Value) {
			if from, ok := changed[name]; ok && name != "oath_channel_spent" {
				value.Set(from)
			}
		})
		switch {
		case part.part.later:
			share.Subclass = f.Subclass
		default:
			b.Features.Subclass, b.Features.ClassFeats = f.Subclass, f.ClassFeats
		}
		if part.Class == "paladin" && b.Is("cleric") {
			b.Features.OathChannelSpent = f.ChannelDivinitySpent
		} else if part.Class == "paladin" {
			b.Features.ChannelDivinitySpent = f.ChannelDivinitySpent
		}
	}
	b.mergeCasting(share, part.Casting)
	return nil
}

// mergeCasting saves the live spells and the class's own list. The record's
// list holds every class's spells.
func (b *Build) mergeCasting(share *ClassShare, casting *CastingBuild) {
	if casting == nil || casting.SpellCohort == nil {
		return
	}
	merged, cohort := *casting, *casting.SpellCohort
	if old := b.Casting; old != nil && old.SpellCohort != nil {
		cohort.Profile, merged.Focus = old.SpellCohort.Profile, old.Focus
		if share.Class != "ranger" {
			was := old.SpellCohort
			cohort.DruidicWarrior, cohort.FightingStyle, cohort.CantripReplacedAt, cohort.PreparedRest, cohort.FavoredEnemySpent = was.DruidicWarrior, was.FightingStyle, was.CantripReplacedAt, was.PreparedRest, was.FavoredEnemySpent
		}
	}
	if castProfiles[share.Class] != "" {
		share.Spells = slices.Clone(casting.SpellCohort.Spells)
	}
	cohort.Spells = []string{}
	for _, s := range b.Classes {
		for _, id := range s.Spells {
			if !slices.Contains(cohort.Spells, id) {
				cohort.Spells = append(cohort.Spells, id)
			}
		}
	}
	merged.SpellCohort = &cohort
	b.Casting = &merged
}

// Join returns the record with a first level in the class of entry, which is
// that class's own level 1 record. a is what the level gives in Hit Points, and
// share what the list of classes keeps of the class's choices. level is the
// character's level before it.
func (b *Build) Join(entry *Build, level int, a Advancement, share ClassShare) (*Build, error) {
	switch {
	case classTraitTable[entry.Class].hitDie == 0:
		return nil, fmt.Errorf("unknown class %q", entry.Class)
	case b.Is(entry.Class):
		return nil, fmt.Errorf("the character is already a %s", featureClassLabels[entry.Class])
	case level < 1 || level >= 20 || b.Features == nil && b.Monk == nil:
		return nil, fmt.Errorf("this record can’t take a level in another class")
	}
	out := b.divided(level)
	share.Class, share.Level, share.HitDice, share.Expertise = entry.Class, 1, 1, slices.Clone(entry.Expertise)
	if entry.Casting != nil && entry.Casting.SpellCohort != nil && castProfiles[entry.Class] != "" {
		share.Spells = slices.Clone(entry.Casting.SpellCohort.Spells)
	}
	out.Classes = append(out.Classes, share)
	out.HitDice++
	out.Expertise = append(slices.Clone(out.Expertise), entry.Expertise...)
	for _, id := range share.Gained {
		if _, skill := skillAbilities[id]; skill {
			out.Skills = append(slices.Clone(out.Skills), id)
		}
	}
	if entry.Monk != nil {
		monk := *entry.Monk
		monk.ClassFeats, monk.LastLongRest = ClassFeats{}, out.Features.LastLongRest
		out.Monk = &monk
	}
	if entry.Features != nil {
		given := map[string]reflect.Value{}
		record := entry.Features.clone()
		featureFields(&record, func(name, owner string, value reflect.Value) {
			if owner == entry.Class {
				given[name] = value
			}
		})
		featureFields(out.Features, func(name, _ string, value reflect.Value) {
			if from, ok := given[name]; ok {
				value.Set(from)
			}
		})
	}
	a.Class, a.Level = entry.Class, level+1
	out.gain(a)
	switch {
	case out.Casting == nil && entry.Casting != nil:
		casting := *entry.Casting
		cohort := *casting.SpellCohort
		cohort.Spells = append([]string{}, share.Spells...)
		casting.SpellCohort = &cohort
		out.Casting = &casting
	case entry.Casting != nil:
		part, _ := out.Part(entry.Class, level+1)
		if s := entry.Casting.SpellCohort; entry.Class == "ranger" {
			part.Casting.SpellCohort.DruidicWarrior, part.Casting.SpellCohort.FightingStyle = s.DruidicWarrior, s.FightingStyle
		}
		out.mergeCasting(out.share(entry.Class), part.Casting)
	}
	return out, nil
}

// RaiseClass gives the character a level in a class it has: that class's own
// rules read choices and the Hit Points taken. sheet is the whole character's,
// level its level before.
func (b *Build) RaiseClass(sheet *CharacterSheet, level int, class, choices string, dice Dice) (*AdvancementReceipt, error) {
	part, classLevel := b.Part(class, level)
	if part == nil || !b.Is(class) || level >= 20 {
		return nil, fmt.Errorf("the character has no class %q to raise", class)
	}
	hp, err := BindAdvancementChoice(part, classLevel, choices)
	if err != nil {
		return nil, err
	}
	r, err := Advance(part, sheet.As(class), classLevel, hp, dice)
	if err != nil {
		return nil, err
	}
	r.ClassLevel = classLevel + 1
	if !b.Multi() {
		return r, nil
	}
	gain := *part.Advancement
	gain.Level = level + 1
	if class != b.Class {
		gain.Class = class
	}
	if err := b.Merge(part); err != nil {
		return nil, err
	}
	b.share(class).Level++
	b.gain(gain)
	r.Advancement, r.Class = gain, class
	r.Raised, r.LevelBefore, r.LevelAfter = class, level, level+1
	return r, nil
}

// gain saves what a level gave, after the levels before it.
func (b *Build) gain(a Advancement) {
	if b.Advancement != nil {
		b.PriorAdvancements = append(slices.Clone(b.PriorAdvancements), *b.Advancement)
	}
	b.Advancement = &a
}

// divided is a copy of the record with its list of classes, which a
// single-class record doesn't have yet.
func (b *Build) divided(level int) *Build {
	out := *b
	if b.Multi() {
		out.Classes = slices.Clone(b.Classes)
		record := b.Features.clone()
		out.Features = &record
		return &out
	}
	share := ClassShare{Class: b.Class, Level: level, HitDice: b.HitDice, Expertise: slices.Clone(b.Expertise)}
	if b.Casting != nil && b.Casting.SpellCohort != nil {
		casting, cohort := *b.Casting, *b.Casting.SpellCohort
		share.Spells = slices.Clone(cohort.Spells)
		cohort.Spells = append([]string{}, cohort.Spells...)
		casting.SpellCohort = &cohort
		out.Casting = &casting
	}
	out.Classes = []ClassShare{share}
	if b.Features != nil {
		record := b.Features.clone()
		out.Features = &record
	} else {
		// A Monk's own record can't hold what another class needs.
		monk := *b.Monk
		out.Features = &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true, ClassFeats: monk.ClassFeats, LastLongRest: monk.LastLongRest}
		monk.ClassFeats = ClassFeats{}
		out.Monk = &monk
	}
	return &out
}
