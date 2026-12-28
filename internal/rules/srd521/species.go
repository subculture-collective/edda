package srd521

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Species (SRD 5.2.1 PDF pp. 83-86; adapted, see Attribution). A character
// record holds the species, its lineage or ancestry and what its limited
// traits have spent. Everything a trait gives is derived from speciesTable
// each time, so a corrected trait reaches saved characters. A record saved
// before species were open names none and is a Human.

// SpeciesRecord is the species part of a saved character.
type SpeciesRecord struct {
	ID string `json:"id"`
	// Lineage is the lineage, ancestry or legacy of a species that has one.
	Lineage string `json:"lineage,omitempty"`
	// Ability is the spellcasting ability of the species' spells.
	Ability string `json:"ability,omitempty"`
	// Cantrip is the Wizard cantrip a High Elf has in place of its own.
	Cantrip string `json:"cantrip,omitempty"`
	// Used counts the spent uses of each limited trait or free spell, by its
	// resource ID. A finished Long Rest clears it.
	Used map[string]int `json:"used,omitempty"`
	// FlightUntil is the campaign second a Dragonborn's Draconic Flight ends.
	FlightUntil *int `json:"flight_until,omitempty"`
	// LargeUntil is the campaign second a Goliath's Large Form ends.
	LargeUntil *int `json:"large_until,omitempty"`
	// TremorsenseUntil is the campaign second a Dwarf's Stonecunning ends.
	TremorsenseUntil int `json:"tremorsense_until,omitempty"`
	// Devices are the Rock Gnome's clockwork devices.
	Devices []ClockworkDevice `json:"devices,omitempty"`
	// Reborn marks the species of a body that Reincarnate made, and Skills the skill
	// proficiencies that came with it. Those of a first species are in the record of the
	// character's creation.
	Reborn bool     `json:"reborn,omitempty"`
	Skills []string `json:"skills,omitempty"`

	// raised is what a worn magic item adds to the Proficiency Bonus, and so to the
	// uses that are as many as it. It is read from the item, never saved here.
	raised int
}

// limits are the uses of each trait and spell at that level.
func (r SpeciesRecord) limits(level int) map[string]int {
	limits := map[string]int{}
	for _, t := range r.traits(level) {
		if t.uses != nil {
			limits[t.id] = r.most(t.uses, level)
		}
	}
	for _, s := range r.spells(level) {
		if s.uses != nil {
			limits[ResourceSpeciesSpellPrefix+s.id] = r.most(s.uses, level)
		}
	}
	return limits
}

// raise gives b what a worn magic item adds to the sheet's Proficiency Bonus, and with it to
// the uses of a trait.
func (b *Build) raise(sheet *CharacterSheet) {
	if b != nil && b.Species != nil && sheet != nil && sheet.species != nil {
		b.Species.raised = sheet.species.raised
	}
}

// most are the uses of a trait or spell at that level.
func (r SpeciesRecord) most(uses func(int) int, level int) int {
	n := uses(level)
	if n > 1 {
		n += r.raised
	}
	return n
}

const (
	speciesSource = prefix + "species/"
	// CohortSpecies is the cast choice that spends a species spell's free use.
	CohortSpecies = "species"
	// ResourceSpeciesSpellPrefix names a species spell's free casts.
	ResourceSpeciesSpellPrefix = "species-spell-"

	speciesHuman = "human"
)

// Species traits another rule asks for. Each is a capability on the sheet.
const (
	TraitDragonbornBreath    = "breath-weapon"
	TraitDraconicFlight      = "draconic-flight"
	TraitDwarvenResilience   = "dwarven-resilience"
	TraitDwarvenToughness    = "dwarven-toughness"
	TraitStonecunning        = "stonecunning"
	TraitFeyAncestry         = "fey-ancestry"
	TraitTrance              = "trance"
	TraitGnomishCunning      = "gnomish-cunning"
	TraitClockworkDevice     = "clockwork-device"
	TraitPowerfulBuild       = "powerful-build"
	TraitLargeForm           = "large-form"
	TraitCloudsJaunt         = "clouds-jaunt"
	TraitFiresBurn           = "fires-burn"
	TraitFrostsChill         = "frosts-chill"
	TraitHillsTumble         = "hills-tumble"
	TraitStonesEndurance     = "stones-endurance"
	TraitStormsThunder       = "storms-thunder"
	TraitBrave               = "brave"
	TraitHalflingNimbleness  = "halfling-nimbleness"
	TraitHalflingLuck        = "halfling-luck"
	TraitNaturallyStealthy   = "naturally-stealthy"
	TraitAdrenalineRush      = "adrenaline-rush"
	TraitRelentlessEndurance = "relentless-endurance"
)

// speciesTrait is one trait the sheet lists.
type speciesTrait struct {
	id, label string
	level     int
	// uses is how often the trait works between rests, by character level; nil
	// for a trait that is always on.
	uses func(level int) int
	// short says a Short Rest restores the uses too.
	short bool
	// playable is false while Edda can't use the trait yet.
	playable bool
}

// speciesSpell is a spell a species or lineage always has prepared from a
// character level on. A leveled spell has free casts per Long Rest.
type speciesSpell struct {
	id    string
	level int
	uses  func(level int) int
}

type speciesLineage struct {
	id, name, summary string
	speed, darkvision int
	resistance        string
	spells            []speciesSpell
	traits            []speciesTrait
}

type speciesEntry struct {
	name, summary     string
	sizes             []string
	speed, darkvision int
	// hpPerLevel raises the Hit Point maximum once for every level.
	hpPerLevel int
	resistance string
	// skills are the skills of which the species gives one.
	skills       []string
	lineageLabel string
	lineages     []speciesLineage
	// ability says the player picks the ability of the species' spells.
	ability bool
	spells  []speciesSpell
	traits  []speciesTrait
}

func once(int) int { return 1 }

// levelSpells are a lineage's level 3 and level 5 spells, each cast once
// without a slot per Long Rest.
func levelSpells(cantrip, third, fifth string) []speciesSpell {
	return []speciesSpell{{id: cantrip, level: 1}, {id: third, level: 3, uses: once}, {id: fifth, level: 5, uses: once}}
}

// speciesAbilities are the abilities a species' spells can use.
var speciesAbilities = []string{"intelligence", "wisdom", "charisma"}

func dragonAncestry(color, damage string) speciesLineage {
	return speciesLineage{id: color, name: titleWord(color) + " (" + titleWord(damage) + ")", summary: "Breath Weapon and Resistance: " + titleWord(damage) + ".", resistance: damage}
}

func giantAncestry(id, name, trait, label string, playable bool) speciesLineage {
	return speciesLineage{id: id, name: name, summary: label + ".", traits: []speciesTrait{{id: trait, label: label, level: 1, uses: ProficiencyBonus, playable: playable}}}
}

var speciesTable = map[string]speciesEntry{
	"dragonborn": {
		name: "Dragonborn", summary: "Breath Weapon, Resistance to your ancestry's damage and Darkvision 60 feet.",
		sizes: []string{"medium"}, speed: 30, darkvision: 60, lineageLabel: "Draconic Ancestry",
		lineages: []speciesLineage{
			dragonAncestry("black", "acid"), dragonAncestry("blue", "lightning"), dragonAncestry("brass", "fire"), dragonAncestry("bronze", "lightning"), dragonAncestry("copper", "acid"),
			dragonAncestry("gold", "fire"), dragonAncestry("green", "poison"), dragonAncestry("red", "fire"), dragonAncestry("silver", "cold"), dragonAncestry("white", "cold"),
		},
		traits: []speciesTrait{
			{id: TraitDragonbornBreath, label: "Breath Weapon (replace one attack of your Attack action with a 15-foot Cone or 30-foot Line of your ancestry's damage)", level: 1, uses: ProficiencyBonus, playable: true},
			{id: TraitDraconicFlight, label: "Draconic Flight (Bonus Action: wings give you a Fly Speed equal to your Speed for 10 minutes)", level: draconicFlightAt, uses: once, playable: true},
		},
	},
	"dwarf": {
		name: "Dwarf", summary: "One more Hit Point each level, Resistance to Poison damage, Advantage against being Poisoned and Darkvision 120 feet.",
		sizes: []string{"medium"}, speed: 30, darkvision: 120, hpPerLevel: 1, resistance: "poison",
		traits: []speciesTrait{
			{id: TraitDwarvenResilience, label: "Dwarven Resilience (Resistance to Poison damage; Advantage on saving throws against being Poisoned)", level: 1, playable: true},
			{id: TraitDwarvenToughness, label: "Dwarven Toughness (Hit Point maximum +1 for each level)", level: 1, playable: true},
			{id: TraitStonecunning, label: "Stonecunning (Bonus Action on stone: Tremorsense 60 feet for 10 minutes)", level: 1, uses: ProficiencyBonus, playable: true},
		},
	},
	"elf": {
		name: "Elf", summary: "A lineage with spells of its own, one skill, Advantage against being Charmed and a Long Rest in 4 hours.",
		sizes: []string{"medium"}, speed: 30, darkvision: 60, skills: []string{"insight", "perception", "survival"}, lineageLabel: "Elven Lineage", ability: true,
		lineages: []speciesLineage{
			{id: "drow", name: "Drow", summary: "Darkvision 120 feet and Dancing Lights; Faerie Fire at level 3 and Darkness at level 5.", darkvision: 120, spells: levelSpells(DancingLightsSpell, FaerieFireSpell, DarknessSpell)},
			{id: "high-elf", name: "High Elf", summary: "Prestidigitation, which you can change to another Wizard cantrip after a Long Rest; Detect Magic at level 3 and Misty Step at level 5.", spells: levelSpells(PrestidigitationSpell, DetectMagicID, MistyStepSpell)},
			{id: "wood-elf", name: "Wood Elf", summary: "Speed 35 feet and Druidcraft; Longstrider at level 3 and Pass without Trace at level 5.", speed: 35, spells: levelSpells(DruidcraftSpell, LongstriderSpell, PassWithoutTrace)},
		},
		traits: []speciesTrait{
			{id: TraitFeyAncestry, label: "Fey Ancestry (Advantage on saving throws against being Charmed)", level: 1, playable: true},
			{id: TraitTrance, label: "Trance (a Long Rest takes 4 hours; magic can't put you to sleep)", level: 1, playable: true},
		},
	},
	"gnome": {
		name: "Gnome", summary: "Advantage on Intelligence, Wisdom and Charisma saving throws, and a lineage with spells of its own.",
		sizes: []string{"small"}, speed: 30, darkvision: 60, lineageLabel: "Gnomish Lineage", ability: true,
		lineages: []speciesLineage{
			{id: "forest-gnome", name: "Forest Gnome", summary: "Minor Illusion, and Speak with Animals without a slot as often as your Proficiency Bonus.", spells: []speciesSpell{{id: MinorIllusionSpell, level: 1}, {id: SpeakWithAnimalsSpell, level: 1, uses: ProficiencyBonus}}},
			{id: "rock-gnome", name: "Rock Gnome", summary: "Mending, Prestidigitation and small clockwork devices.", spells: []speciesSpell{{id: MendingSpell, level: 1}, {id: PrestidigitationSpell, level: 1}},
				traits: []speciesTrait{{id: TraitClockworkDevice, label: "Clockwork devices (up to three Tiny devices, each with one Prestidigitation effect)", level: 1, playable: true}}},
		},
		traits: []speciesTrait{{id: TraitGnomishCunning, label: "Gnomish Cunning (Advantage on Intelligence, Wisdom and Charisma saving throws)", level: 1, playable: true}},
	},
	"goliath": {
		name: "Goliath", summary: "Speed 35 feet, a giant's boon, and the size to carry more and break free of a grapple.",
		sizes: []string{"medium"}, speed: 35, lineageLabel: "Giant Ancestry",
		lineages: []speciesLineage{
			giantAncestry("cloud", "Cloud Giant", TraitCloudsJaunt, "Cloud's Jaunt (as a Bonus Action, teleport up to 30 feet to a free space you can see)", true),
			giantAncestry("fire", "Fire Giant", TraitFiresBurn, "Fire's Burn (when you hit a creature and deal damage, deal 1d10 Fire damage more)", true),
			giantAncestry("frost", "Frost Giant", TraitFrostsChill, "Frost's Chill (when you hit a creature and deal damage, deal 1d6 Cold damage more and slow it by 10 feet until your next turn)", true),
			giantAncestry("hill", "Hill Giant", TraitHillsTumble, "Hill's Tumble (when you hit a Large or smaller creature and deal damage, knock it Prone)", true),
			giantAncestry("stone", "Stone Giant", TraitStonesEndurance, "Stone's Endurance (as a Reaction to damage, take 1d12 plus your Constitution modifier less)", true),
			giantAncestry("storm", "Storm Giant", TraitStormsThunder, "Storm's Thunder (as a Reaction to damage from a creature within 60 feet, deal it 1d8 Thunder damage)", true),
		},
		traits: []speciesTrait{
			{id: TraitPowerfulBuild, label: "Powerful Build (Advantage on checks to end being Grappled; you carry as if one size larger)", level: 1, playable: true},
			{id: TraitLargeForm, label: "Large Form (as a Bonus Action, become Large for 10 minutes: Advantage on Strength checks and 10 feet more Speed)", level: 5, uses: once, playable: true},
		},
	},
	"halfling": {
		name: "Halfling", summary: "Reroll a 1 on a D20 Test, Advantage against being Frightened, and room to move and hide behind larger creatures.",
		sizes: []string{"small"}, speed: 30,
		traits: []speciesTrait{
			{id: TraitBrave, label: "Brave (Advantage on saving throws against being Frightened)", level: 1, playable: true},
			{id: TraitHalflingNimbleness, label: "Halfling Nimbleness (move through the space of a creature one size or more larger)", level: 1, playable: true},
			{id: TraitHalflingLuck, label: "Luck (reroll a 1 on the d20 of a D20 Test)", level: 1, playable: true},
			{id: TraitNaturallyStealthy, label: "Naturally Stealthy (hide behind a creature one size or more larger)", level: 1, playable: true},
		},
	},
	speciesHuman: {
		name: "Human", summary: "Four more skills, Heroic Inspiration after each Long Rest, and Medium or Small size.",
		sizes: []string{"medium", "small"}, speed: humanSpeedFeet,
	},
	"orc": {
		name: "Orc", summary: "Dash as a Bonus Action with Temporary Hit Points, and drop to 1 Hit Point instead of 0 once per Long Rest.",
		sizes: []string{"medium"}, speed: 30, darkvision: 120,
		traits: []speciesTrait{
			{id: TraitAdrenalineRush, label: "Adrenaline Rush (Dash as a Bonus Action and gain Temporary Hit Points equal to your Proficiency Bonus)", level: 1, uses: ProficiencyBonus, short: true, playable: true},
			{id: TraitRelentlessEndurance, label: "Relentless Endurance (drop to 1 Hit Point instead of 0, unless the damage kills you outright)", level: 1, uses: once, playable: true},
		},
	},
	"tiefling": {
		name: "Tiefling", summary: "A fiendish legacy with a damage Resistance and spells of its own, Thaumaturgy, and Medium or Small size.",
		sizes: []string{"medium", "small"}, speed: 30, darkvision: 60, lineageLabel: "Fiendish Legacy", ability: true,
		lineages: []speciesLineage{
			{id: "abyssal", name: "Abyssal", summary: "Resistance to Poison and Poison Spray; Ray of Sickness at level 3 and Hold Person at level 5.", resistance: "poison", spells: levelSpells(PoisonSpraySpell, RayOfSicknessSpell, HoldPersonSpell)},
			{id: "chthonic", name: "Chthonic", summary: "Resistance to Necrotic and Chill Touch; False Life at level 3 and Ray of Enfeeblement at level 5.", resistance: "necrotic", spells: levelSpells(ChillTouchSpell, FalseLifeSpell, RayOfEnfeeblementSpell)},
			{id: "infernal", name: "Infernal", summary: "Resistance to Fire and Fire Bolt; Hellish Rebuke at level 3 and Darkness at level 5.", resistance: "fire", spells: levelSpells(FireBoltSpell, HellishRebukeSpell, DarknessSpell)},
		},
		spells: []speciesSpell{{id: ThaumaturgySpell, level: 1}},
	},
}

// picks are the species' own creation choices.
func (e speciesEntry) picks() []CreationPick {
	picks := []CreationPick{}
	add := func(field, label string, options []CreationOption) {
		picks = append(picks, CreationPick{Field: field, Label: label, Count: 1, Options: options})
	}
	if len(e.lineages) > 0 {
		options := make([]CreationOption, len(e.lineages))
		for i, l := range e.lineages {
			options[i] = CreationOption{ID: l.id, Name: l.name, Summary: l.summary}
		}
		add("lineage", e.lineageLabel, options)
	}
	if len(e.skills) > 0 {
		add("species_skill", "skill from your species", skillOptions(e.skills))
	}
	if e.ability {
		options := make([]CreationOption, len(speciesAbilities))
		for i, name := range speciesAbilities {
			options[i] = CreationOption{ID: name, Name: titleWord(name)}
		}
		add("spell_ability", "ability for your species' spells", options)
	}
	if len(e.sizes) > 1 {
		add("size", "size", []CreationOption{{ID: "medium", Name: "Medium"}, {ID: "small", Name: "Small"}})
	}
	return picks
}

// startingSpells are the spells each lineage has at level 1.
func (e speciesEntry) startingSpells() map[string][]string {
	known := map[string][]string{}
	add := func(lineage string, spells []speciesSpell) {
		for _, s := range spells {
			if s.level == 1 {
				known[lineage] = append(known[lineage], s.id)
			}
		}
	}
	add("", e.spells)
	for _, l := range e.lineages {
		add(l.id, l.spells)
	}
	return known
}

// SpeciesName is the species' name, or "" for an unknown ID.
func SpeciesName(id string) string { return speciesTable[id].name }

// SpeciesID reads a species name or ID, or "" when Edda has no such species.
func SpeciesID(name string) string {
	id := strings.ToLower(strings.TrimSpace(name))
	if _, ok := speciesTable[id]; ok {
		return id
	}
	return ""
}

// species returns the build's species, Human when it names none.
func (b *Build) species() SpeciesRecord {
	if b == nil || b.Species == nil {
		return SpeciesRecord{ID: speciesHuman}
	}
	return *b.Species
}

func (r SpeciesRecord) entry() speciesEntry { return speciesTable[r.ID] }

func (r SpeciesRecord) lineage() speciesLineage {
	for _, l := range r.entry().lineages {
		if l.id == r.Lineage {
			return l
		}
	}
	return speciesLineage{}
}

// Label is the species with its lineage: "Elf (Wood Elf)" or "Halfling".
func (r SpeciesRecord) Label() string {
	if l := r.lineage(); l.name != "" {
		return r.entry().name + " (" + l.name + ")"
	}
	return r.entry().name
}

func (r SpeciesRecord) source() string { return speciesSource + r.ID }

// Speed is the walking Speed in feet.
func (r SpeciesRecord) Speed() int { return max(r.entry().speed, r.lineage().speed) }

func (r SpeciesRecord) darkvision() int { return max(r.entry().darkvision, r.lineage().darkvision) }

// resistances are the damage types the species resists.
func (r SpeciesRecord) resistances() []string {
	return slices.DeleteFunc([]string{r.entry().resistance, r.lineage().resistance}, func(s string) bool { return s == "" })
}

// traits are the traits the character has at this level.
func (r SpeciesRecord) traits(level int) []speciesTrait {
	return slices.DeleteFunc(slices.Concat(r.entry().traits, r.lineage().traits), func(t speciesTrait) bool { return t.level > level })
}

// spells are the spells the species always has prepared at this level.
func (r SpeciesRecord) spells(level int) []speciesSpell {
	spells := slices.DeleteFunc(slices.Concat(r.entry().spells, r.lineage().spells), func(s speciesSpell) bool { return s.level > level })
	if r.Cantrip != "" {
		for i := range spells {
			if spells[i].id == PrestidigitationSpell {
				spells[i].id = r.Cantrip
			}
		}
	}
	return spells
}

// validate refuses a record the species table can't have made.
func (r SpeciesRecord) validate(level int) error {
	entry, ok := speciesTable[r.ID]
	if !ok {
		return fmt.Errorf("unknown species %q", r.ID)
	}
	if (len(entry.lineages) > 0) != (r.lineage().id != "") || r.Lineage != r.lineage().id {
		return fmt.Errorf("choose one %s for a %s", entry.lineageLabel, entry.name)
	}
	if entry.ability != slices.Contains(speciesAbilities, r.Ability) || !entry.ability && r.Ability != "" {
		return fmt.Errorf("choose Intelligence, Wisdom or Charisma for the %s's spells", entry.name)
	}
	if r.Cantrip != "" {
		if s, listed := WizardListSpell(r.Cantrip); r.Lineage != "high-elf" || !listed || s.Level != 0 {
			return fmt.Errorf("only a High Elf changes its cantrip, to another Wizard cantrip")
		}
	}
	if r.FlightUntil != nil && (r.ID != "dragonborn" || level < draconicFlightAt || *r.FlightUntil < 0) {
		return fmt.Errorf("only a Dragonborn of level %d or more has Draconic Flight", draconicFlightAt)
	}
	if err := r.validateDevices(); err != nil {
		return err
	}
	if len(r.Skills) > 0 && (!r.Reborn || r.ID != speciesHuman && len(entry.skills) == 0) {
		return fmt.Errorf("a %s has no such skill", entry.name)
	}
	if r.TremorsenseUntil < 0 || r.TremorsenseUntil > 0 && r.ID != "dwarf" {
		return fmt.Errorf("only a Dwarf has Stonecunning")
	}
	// The uses spent while a magic item raised the Proficiency Bonus stay spent without
	// it.
	raised := r
	raised.raised = max(r.raised, masteryRaise)
	limits := raised.limits(level)
	for id, used := range r.Used {
		if used < 1 || used > limits[id] {
			return fmt.Errorf("invalid saved uses of %q", id)
		}
	}
	if r.LargeUntil != nil && (*r.LargeUntil < 0 || limits[TraitLargeForm] < 1) {
		return fmt.Errorf("invalid saved Large Form")
	}
	return nil
}

// speciesSpeedTerm is the walking Speed every class's Speed starts from.
func speciesSpeedTerm(b *Build) Term {
	r := b.species()
	return Term{Label: "Walking Speed (" + r.entry().name + ")", Value: r.Speed(), SourceID: r.source()}
}

// speciesHP is what the species adds to the Hit Point maximum.
func speciesHP(b *Build, level int) int { return b.species().entry().hpPerLevel * level }

// HasSpeciesTrait reports a trait of the character's species that Edda plays.
func HasSpeciesTrait(sheet *CharacterSheet, id string) bool {
	return sheet != nil && sheet.species != nil && slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == id && c.Playable })
}

// SpeciesFormReason is why a Wild Shape form in force at campaign second now
// stops the character using a species trait, or "". The form's statistics
// replace the Druid's: it keeps class features and feats, not species traits.
func SpeciesFormReason(b *Build, name string, now int) string {
	if !Shifted(b, now) {
		return ""
	}
	return "In a Wild Shape form you don't have your species' traits, so you can't use " + name + "."
}

// SpeciesTraitReason names why a character can't use a limited species trait at
// campaign second now, or "".
func SpeciesTraitReason(b *Build, sheet *CharacterSheet, id, name, needs string, now int) string {
	if reason := SpeciesFormReason(b, name, now); reason != "" {
		return reason
	}
	switch {
	case b == nil || !HasSpeciesTrait(sheet, id):
		return name + " needs " + needs + "."
	case SpeciesUsesLeft(sheet, id) < 1:
		return "You have no use of " + name + " left until you finish a rest that restores it."
	}
	b.raise(sheet) // For SpendSpecies, which follows.
	return ""
}

// setAsideSpecies takes the species's Resistances, senses and traits off a
// sheet a Wild Shape form is projected onto: the form's statistics replace
// them, and only the creature type stays. Spells and Hit Points are kept.
func setAsideSpecies(sheet *CharacterSheet) {
	r := sheet.species
	if r == nil {
		return
	}
	source := r.source()
	sheet.Resistances = slices.DeleteFunc(sheet.Resistances, func(s ResistanceSource) bool { return s.Origin == source })
	sheet.Senses = slices.DeleteFunc(sheet.Senses, func(s SheetSense) bool { return s.Source == source })
	for i, c := range sheet.Capabilities {
		if c.SourceID == source && c.Playable {
			sheet.Capabilities[i].Label, sheet.Capabilities[i].Playable = c.Label+" (not in a Wild Shape form)", false
		}
	}
}

// conditionTraits give Advantage on a saving throw to avoid or end a condition.
var conditionTraits = map[string]struct{ trait, name string }{
	ConditionPoisoned:   {TraitDwarvenResilience, "Dwarven Resilience"},
	ConditionCharmed:    {TraitFeyAncestry, "Fey Ancestry"},
	ConditionFrightened: {TraitBrave, "Brave"},
}

// SpeciesSaveAdvantage names the species trait or the worn item that gives a
// saving throw with this ability Advantage, and its source, or "". against is the
// condition the save avoids or ends, or "".
func SpeciesSaveAdvantage(sheet *CharacterSheet, ability, against string) (name, source string) {
	if slices.Contains(speciesAbilities, ability) && HasSpeciesTrait(sheet, TraitGnomishCunning) {
		return "Gnomish Cunning", sheet.species.source()
	}
	if t, ok := conditionTraits[against]; ok && HasSpeciesTrait(sheet, t.trait) {
		return t.name, sheet.species.source()
	}
	// A foe has no sheet.
	if sheet == nil {
		return "", ""
	}
	item := sheet.itemSave[against]
	return item.Label, item.SourceID
}

// EscapeAdvantage names the species trait that gives an ability check to end
// the Grappled condition Advantage, and its source, or "".
func EscapeAdvantage(sheet *CharacterSheet) (name, source string) {
	if HasSpeciesTrait(sheet, TraitPowerfulBuild) {
		return "Powerful Build", sheet.species.source()
	}
	return "", ""
}

// CarryingSize is the size a character counts as for its carrying capacity: a
// Goliath's Powerful Build makes it one size larger.
func CarryingSize(sheet *CharacterSheet) string {
	i := slices.Index(creatureSizes, sheet.Size)
	if i < 0 || i+1 == len(creatureSizes) || !HasSpeciesTrait(sheet, TraitPowerfulBuild) {
		return sheet.Size
	}
	return creatureSizes[i+1]
}

// SpeciesOf is the character's species record; a Human's for an older record.
func SpeciesOf(b *Build) SpeciesRecord { return b.species() }

// SpeciesUsesLeft are the unspent uses of a limited trait.
func SpeciesUsesLeft(sheet *CharacterSheet, id string) int {
	left, _ := resourceUses(sheet, id)
	return left
}

// SpeciesCasting is the cast entitlement a species with spells gives a class
// without Spellcasting, or nil.
func SpeciesCasting(b *Build, class string) *CastingBuild {
	if len(b.species().spells(20)) == 0 || slices.Contains(spellcastingClasses, class) || class == "warlock" {
		return nil
	}
	return initiateCasting()
}

// speciesRecovery gives back the spent uses of the species' traits and free
// casts: all of them on a Long Rest, and on a Short Rest those that it
// restores. With apply false it changes nothing.
func speciesRecovery(b *Build, sheet *CharacterSheet, long, apply bool) []ResourceChange {
	if b == nil || b.Species == nil || len(b.Species.Used) == 0 {
		return nil
	}
	next, level := *b.Species, hitDiceLevel(sheet)
	next.Used = maps.Clone(next.Used)
	short := map[string]bool{}
	for _, t := range next.traits(level) {
		short[t.id] = t.short
	}
	var changes []ResourceChange
	for _, id := range sortedKeys(b.Species.Used) {
		if !long && !short[id] {
			continue
		}
		for _, r := range sheet.Resources {
			if r.ID == id {
				changes = append(changes, ResourceChange{ID: id, Label: r.Label, Before: r.Current, After: r.Maximum})
			}
		}
		delete(next.Used, id)
	}
	if apply {
		b.Species = &next
	}
	return changes
}

// SpendSpecies spends one use of a limited trait or species spell.
func SpendSpecies(b *Build, level int, id string) error {
	if b == nil || b.Species == nil {
		return fmt.Errorf("this character's species has no such trait")
	}
	next := *b.Species
	next.Used = maps.Clone(next.Used)
	if next.Used == nil {
		next.Used = map[string]int{}
	}
	next.Used[id]++
	if limits := next.limits(level); next.Used[id] > limits[id] || next.validate(level) != nil {
		return fmt.Errorf("no use of that trait is left")
	}
	b.Species = &next
	return nil
}

// recordSpecies is the species a character's stats name. A character guided
// creation made before species were open is a Human and names it only in its
// origin. An isolated record names none.
func recordSpecies(stats []byte) *SpeciesRecord {
	var saved struct {
		Creation struct {
			Origin string `json:"origin"`
		} `json:"srd521_creation"`
		Build *Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &saved) != nil || saved.Build == nil {
		return nil
	}
	b := saved.Build
	if b.Species == nil && saved.Creation.Origin == "Human" && b.Multiclass == nil && (b.Features != nil || b.Monk != nil) {
		return &SpeciesRecord{ID: speciesHuman}
	}
	return b.Species
}

// OriginSpecies is the species ID a character's creation record names, or "".
func OriginSpecies(stats []byte) string {
	var saved struct {
		Creation struct {
			Origin string `json:"origin"`
		} `json:"srd521_creation"`
	}
	if json.Unmarshal(stats, &saved) != nil {
		return ""
	}
	return SpeciesID(saved.Creation.Origin)
}

// SpeciesNamed is the ID of the species a character's stats name, or "".
func SpeciesNamed(stats []byte) string {
	if r := recordSpecies(stats); r != nil {
		return r.ID
	}
	return ""
}

// SpeciesDarkvision is the Darkvision of the species a character's stats name,
// in feet, and whether they name one.
func SpeciesDarkvision(stats []byte) (int, bool) {
	r := recordSpecies(stats)
	if r == nil {
		return 0, false
	}
	return r.darkvision(), true
}

// applySpecies adds the Speed, senses, Resistances, traits and uses of the
// species the stats name to a projected sheet. Hit Points and spells are
// derived with the class.
func applySpecies(sheet *CharacterSheet, stats []byte, level int) error {
	r := recordSpecies(stats)
	if r == nil {
		return nil
	}
	r.raised = proficiencyRaise(stats)
	if err := r.validate(level); err != nil {
		return err
	}
	sheet.species, sheet.Species = r, r.Label()
	if sheet.Speed == nil {
		speed := derived(speciesSpeedTerm(&Build{Species: r}))
		if sheet.HP.Value == 0 {
			speed = derived(append(speed.Derivation, term("Unconscious: Speed is 0", -speed.Value, "rules-glossary/unconscious"))...)
		}
		sheet.Speed = &speed
	}
	if feet := r.darkvision(); feet > 0 {
		sheet.Senses = append(sheet.Senses, SheetSense{ID: "darkvision", Label: "Darkvision", Feet: feet, Source: r.source()})
	}
	for _, damage := range r.resistances() {
		sheet.Resistances = append(sheet.Resistances, ResistanceSource{ID: "species-" + damage, DamageType: damage, Name: r.Label(), Origin: r.source(), Ends: "never: it is part of your species"})
	}
	if r.Lineage == "high-elf" {
		sheet.LineageCantrips = lineageCantrips(sheet, stats, level)
	}
	for _, t := range r.traits(level) {
		sheet.Capabilities = append(sheet.Capabilities, Capability{t.id, t.label, r.source(), t.playable})
		if t.uses != nil {
			most := r.most(t.uses, level)
			sheet.Resources = append(sheet.Resources, Resource{t.id, t.label, max(0, most-r.Used[t.id]), most, r.source()})
		}
	}
	return nil
}
