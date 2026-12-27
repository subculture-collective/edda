package srd521

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// The sheet of a character with several classes: each class's part is worked
// out by its own rules, and the parts are put together here.

// SheetClass is one class of a character with levels in more than one.
type SheetClass struct {
	Class    string `json:"class"`
	Label    string `json:"label"`
	Level    int    `json:"level"`
	Subclass string `json:"subclass,omitempty"`
	// Ability and Modifier are what the class's spells use.
	Ability  string `json:"ability,omitempty"`
	Modifier *Value `json:"modifier,omitempty"`

	weapons []string
	casting *Spellcasting
}

// LevelIn is the character's level in class. A sheet of one class, or of one
// class of several, gives the level its features go by.
func LevelIn(sheet *CharacterSheet, class string) int {
	if len(sheet.Classes) > 0 {
		return fixtureClassLevel(sheet, class)
	}
	return hitDiceLevel(sheet)
}

// all is the character's own sheet, also from the sheet of one of its classes.
func (s *CharacterSheet) all() *CharacterSheet {
	if s != nil && s.whole != nil {
		return s.whole
	}
	return s
}

// every is the classes of the whole character, also on the sheet of one of
// them. It is empty for a character with one class.
func (s *CharacterSheet) every() []SheetClass {
	if s.whole != nil {
		return s.whole.Classes
	}
	return s.Classes
}

// hasClass reports a level in class.
func (s *CharacterSheet) hasClass(class string) bool {
	if every := s.every(); len(every) > 0 {
		return slices.ContainsFunc(every, func(c SheetClass) bool { return c.Class == class })
	}
	return scopeClass(s) == class
}

// weaponClass is the class whose training covers a weapon, or "" when the
// character has none. alone is the class of a character with one.
func (s *CharacterSheet) weaponClass(alone string, w ItemWeapon) string {
	for _, c := range s.every() {
		if weaponTrained(c.weapons, w) {
			return c.Class
		}
	}
	if len(s.every()) > 0 || !WeaponProficient(alone, w) {
		return ""
	}
	return alone
}

// ClassesText names a character's classes and its level in each: "Fighter 4,
// Wizard 1".
func ClassesText(sheet *CharacterSheet) string {
	var out []string
	for _, c := range sheet.Classes {
		out = append(out, fmt.Sprintf("%s %d", c.Label, c.Level))
	}
	return strings.Join(out, ", ")
}

// traits are what the character's classes train it in: everything the first
// class has, and what entering each later one gives (SRD 5.2.1 PDF p. 25).
func (b *Build) traits() classTraits {
	if b == nil {
		return classTraits{}
	}
	if b.part != nil {
		return classTraining(b.Class, b.part.later)
	}
	all := classTraining(b.Class, false)
	for _, s := range b.Classes[min(1, len(b.Classes)):] {
		more := classTraining(s.Class, true)
		all.weapons, all.armor = slices.Concat(all.weapons, more.weapons), slices.Concat(all.armor, more.armor)
		all.tools = slices.Concat(all.tools, more.tools)
	}
	return all
}

func classTraining(class string, later bool) classTraits {
	if !later {
		return classTraitTable[class]
	}
	given, _ := MulticlassProficiencies(class)
	var t classTraits
	for _, id := range given {
		switch {
		case id == "martial-weapons":
			t.weapons = append(t.weapons, "martial")
		case id == "shields":
			t.armor = append(t.armor, id)
		case strings.HasSuffix(id, "-armor"):
			t.armor = append(t.armor, strings.TrimSuffix(id, "-armor"))
		case id == "thieves-tools":
			t.tools = append(t.tools, id)
		}
	}
	return t
}

// validClasses checks the list of classes against the character's level.
func (b *Build) validClasses(level int) error {
	total, dice, spells, expertise := 0, 0, []string{}, []string{}
	for i, s := range b.Classes {
		if classTraitTable[s.Class].hitDie == 0 || b.share(s.Class) != &b.Classes[i] || s.Level < 1 || s.HitDice < 0 || s.HitDice > s.Level {
			return fmt.Errorf("invalid saved class %q", s.Class)
		}
		total, dice, expertise = total+s.Level, dice+s.HitDice, append(expertise, s.Expertise...)
		for _, id := range s.Spells {
			if !slices.Contains(spells, id) {
				spells = append(spells, id)
			}
		}
	}
	saved := []string{}
	if b.Casting != nil && b.Casting.SpellCohort != nil {
		saved = b.Casting.SpellCohort.Spells
	}
	same := func(a, b []string) bool {
		return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
	}
	if len(b.Classes) < 2 || b.Classes[0].Class != b.Class || total != level || level > 20 || dice != b.HitDice || b.Features == nil || !same(spells, saved) || !same(expertise, b.Expertise) ||
		len(slices.Compact(slices.Sorted(slices.Values(expertise)))) != len(expertise) {
		return fmt.Errorf("the saved classes don’t match the character")
	}
	return nil
}

// classesMaxHP is the Hit Point maximum of every class's levels: the first
// class's first level gives its whole die, and each later level what was saved.
func (b *Build) classesMaxHP(level, constitution int) (Value, error) {
	first := featureClassLabels[b.Class]
	die := classTraitTable[b.Class].hitDie
	terms := []Term{term(first+" first-level Hit Die", die, b.Class+"/core-traits"), term("constitution", constitution, "character/hit-points")}
	history := slices.Clone(b.PriorAdvancements)
	if b.Advancement != nil {
		history = append(history, *b.Advancement)
	}
	left := map[string]int{}
	for _, s := range b.Classes {
		left[s.Class] = s.Level
	}
	fixedTo := level - len(history)
	if fixedTo < 1 {
		return Value{}, fmt.Errorf("invalid saved advancements")
	}
	left[b.Class] -= fixedTo
	if fixedTo > 1 {
		each := die/2 + 1
		terms = append(terms, term(fmt.Sprintf("%s levels 2 to %d (fixed %d + Constitution each)", first, fixedTo, each), (fixedTo-1)*max(1, each+constitution), "character/level-advancement"))
	}
	for i := range history {
		a := history[i]
		class := cmp.Or(a.Class, b.Class)
		die := classTraitTable[class].hitDie
		saved, err := classFixture{hitDie: die, perLevel: die/2 + 1}.savedAdvancementTerm(&a, fixedTo+1+i, constitution)
		if err != nil {
			return Value{}, err
		}
		left[class]--
		saved.Label = featureClassLabels[class] + ": " + saved.Label
		terms = append(terms, saved)
	}
	for _, s := range b.Classes {
		if left[s.Class] != 0 {
			return Value{}, fmt.Errorf("the saved advancements don’t match the class levels")
		}
	}
	if b.Features.DraconicHP {
		subclass, _ := classSubclass("sorcerer")
		terms = append(terms, Term{"Draconic Resilience", b.LevelIn("sorcerer", level), subclass.FeatureSourceID("draconic-resilience")})
	}
	if more := speciesHP(b, level); more != 0 {
		terms = append(terms, Term{b.species().Label() + " (each level)", more, b.species().source()})
	}
	return derived(terms...), nil
}

// projectClasses is projectBuild for a character with several classes.
func projectClasses(stats []byte, b *Build, level, hp, maxHP, xp int) (*CharacterSheet, error) {
	if err := b.validClasses(level); err != nil {
		return nil, err
	}
	if xp < clericLevelXP[level] {
		return nil, fmt.Errorf("the saved experience doesn’t match the character level")
	}
	conditions, err := DecodeConditions(stats)
	if err != nil {
		return nil, err
	}
	sheets := make([]*CharacterSheet, len(b.Classes))
	for i, share := range b.Classes {
		part, classLevel := b.Part(share.Class, level)
		part.alone()
		sheet, err := newSheet(part)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			sheet.background = recordBackground(stats, b.Class)
		}
		classXP := classXP(xp, level, classLevel)
		if share.Class == "monk" {
			sheet, err = projectMonkFixture(sheet, part, conditions, classLevel, hp, maxHP, classXP)
		} else {
			sheet, err = projectFeatureFixture(sheet, part, classLevel, hp, maxHP, classXP)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", featureClassLabels[share.Class], err)
		}
		sheets[i] = sheet
	}
	return b.mergeSheets(sheets, level, hp, xp)
}

// classXP is the experience a class's own rules see: enough for its next level
// once the character's next level is earned.
func classXP(xp, level, classLevel int) int {
	if level < 20 && classLevel < 20 && xp >= clericLevelXP[level+1] {
		return clericLevelXP[classLevel+1]
	}
	return clericLevelXP[classLevel]
}

// As is the sheet as one class's own rules read it, beside Build.Part: that
// class's level, spells and spellcasting ability, and everything else of the
// whole character. The sheet of a single-class character is its own.
func (s *CharacterSheet) As(class string) *CharacterSheet {
	i := slices.IndexFunc(s.Classes, func(c SheetClass) bool { return c.Class == class })
	if i < 0 {
		return s
	}
	// A caller may put the result in s's own place, so whole is a copy.
	c, out, whole := s.Classes[i], *s, *s
	out.Classes, out.total, out.levels, out.whole = nil, CharacterLevel(s), c.Level, &whole
	out.Resources = s.resourcesOf(class)
	out.Scope = fmt.Sprintf("%s-%d%s", class, c.Level, featureScopeSuffix)
	xp := classXP(s.Progression.CurrentXP, out.total, c.Level)
	out.Progression = Progression{xp, clericLevelXP[c.Level], clericLevelXP[min(c.Level+1, 20)], s.Progression.SourceID}
	for _, other := range classLevelOrder {
		if other != class {
			*out.choicesFor(other) = nil
		}
	}
	out.Spellcasting = nil
	if c.casting != nil && s.Spellcasting != nil {
		// What changed after the classes were put together, such as an item that
		// raises an ability or a shape that can't cast, holds here too.
		casting := *c.casting
		casting.Modifier = s.Abilities[casting.Ability].Modifier
		casting.Spells = slices.DeleteFunc(slices.Clone(casting.Spells), func(spell Spell) bool {
			return !slices.ContainsFunc(s.Spellcasting.Spells, func(h Spell) bool { return h.ID == spell.ID })
		})
		casting.Item = s.Spellcasting.Item
		out.Spellcasting = &casting
	}
	return &out
}

// alone drops from a part what only the whole character has: its spell slots
// and its Concentration.
func (b *Build) alone() {
	if b.Features != nil {
		b.Features.SlotsSpent, b.Features.CreatedSlots = nil, nil
		if b.Class != "warlock" {
			b.Features.PactSlotsSpent = 0
		}
	}
	if b.Casting != nil {
		b.Casting.Concentration = nil
	}
}

// mergeSheets puts the classes' sheets together, the first class's first.
func (b *Build) mergeSheets(sheets []*CharacterSheet, level, hp, xp int) (*CharacterSheet, error) {
	out := *sheets[0]
	scope := make([]string, len(sheets))
	for i, s := range b.Classes {
		scope[i] = fmt.Sprintf("%s-%d", s.Class, s.Level)
		out.Classes = append(out.Classes, sheetClass(b, sheets[i], s))
	}
	out.Scope = strings.Join(scope, "-") + featureScopeSuffix
	out.levels = level
	out.Progression = Progression{xp, clericLevelXP[level], 0, prefix + "character/level-advancement"}
	if level < 20 {
		out.Progression.NextLevelXP = clericLevelXP[level+1]
	}
	for _, sheet := range sheets[1:] {
		betterValues(out.Saves, sheet.Saves)
		betterValues(out.Skills, sheet.Skills)
		betterValues(out.Defenses, sheet.Defenses)
		// Only the first class trains its character with Simple weapons.
		given := slices.DeleteFunc(slices.Clone(sheet.Capabilities), func(c Capability) bool {
			return c.ID == wizardTraining || c.ID == sorcererTraining
		})
		out.Capabilities = mergeCapabilities(out.Capabilities, given)
		for _, c := range sheet.CreationChoices {
			if !slices.Contains(out.CreationChoices, c) {
				out.CreationChoices = append(slices.Clone(out.CreationChoices), c)
			}
		}
		out.Resistances = append(slices.Clone(out.Resistances), sheet.Resistances...)
		out.Senses = append(slices.Clone(out.Senses), sheet.Senses...)
		takeMissing(&out, sheet)
	}
	// A Fighting Style another class gave can't be chosen again.
	out.CreationChoices = slices.DeleteFunc(slices.Clone(out.CreationChoices), func(c CreationChoice) bool {
		_, style, ok := strings.Cut(c.EntryID, "-style/")
		return ok && slices.ContainsFunc(heldStyles(b, level), func(held SelectedFeat) bool { return held.Feat == style })
	})
	out.PassivePerception = ProjectPassivePerception(out.Skills["perception"])
	ac, err := b.classesArmorClass(&out, sheets, level)
	if err != nil {
		return nil, err
	}
	out.Defenses["armor-class"] = ac
	mergeSpeeds(&out, b, sheets, hp)
	slots, err := b.mergeResources(&out, sheets, level)
	if err != nil {
		return nil, err
	}
	if err := b.mergeSpells(&out, sheets, slots); err != nil {
		return nil, err
	}
	return &out, nil
}

func sheetClass(b *Build, sheet *CharacterSheet, s ClassShare) SheetClass {
	out := SheetClass{Class: s.Class, Label: featureClassLabels[s.Class], Level: s.Level, weapons: classTraining(s.Class, s.Class != b.Class).weapons, casting: sheet.Spellcasting}
	subclass := s.Subclass
	switch {
	case s.Class == "monk" && b.Monk != nil:
		subclass = b.Monk.Subclass
	case s.Class == b.Class:
		subclass = b.Features.Subclass
	}
	if chosen, ok := classSubclass(s.Class); ok && subclass == chosen.ID {
		out.Subclass = chosen.Name
	}
	if sheet.Spellcasting != nil && castProfiles[s.Class] != "" {
		modifier := sheet.Spellcasting.Modifier
		out.Ability, out.Modifier = sheet.Spellcasting.Ability, &modifier
	}
	return out
}

// betterValues keeps the higher of two values with the same name.
func betterValues(have, other map[string]Value) {
	for name, value := range other {
		if old, ok := have[name]; !ok || value.Value > old.Value {
			have[name] = value
		}
	}
}

// mergeCapabilities joins two lists. A feature both classes give is one entry
// that says what each gives.
func mergeCapabilities(have, more []Capability) []Capability {
	out := slices.Clone(have)
	for _, c := range more {
		i := slices.IndexFunc(out, func(h Capability) bool { return h.ID == c.ID })
		if i < 0 {
			out = append(out, c)
			continue
		}
		if !strings.Contains(out[i].Label, c.Label) {
			out[i].Label += "; " + c.Label
		}
		out[i].Playable = out[i].Playable || c.Playable
	}
	return out
}

// takeMissing copies every exported field the merged sheet has no value for.
func takeMissing(out, from *CharacterSheet) {
	to, other := reflect.ValueOf(out).Elem(), reflect.ValueOf(from).Elem()
	for i := range to.NumField() {
		if to.Type().Field(i).IsExported() && to.Field(i).IsZero() {
			to.Field(i).Set(other.Field(i))
		}
	}
}

// classesArmorClass is the best Armor Class the classes give: one calculation
// applies at a time (PDF p. 25).
func (b *Build) classesArmorClass(sheet *CharacterSheet, sheets []*CharacterSheet, level int) (Value, error) {
	worn := b.Armor
	if worn == "none" {
		worn = ""
	}
	defense := slices.ContainsFunc(b.Classes, func(s ClassShare) bool {
		part, classLevel := b.Part(s.Class, level)
		return hasStyle(part, classLevel, "defense")
	})
	trained := ArmorTraining(b)
	best, err := featArmorClass(sheet, &FeatSelectionFixture{Armor: worn, Shield: b.Shield}, trained, defense)
	if err != nil || worn != "" {
		return best, err
	}
	for i, s := range b.Classes {
		ac := sheets[i].Defenses["armor-class"]
		if s.Class == "sorcerer" && b.Shield && hasDraconicFeature(s.Level, b.subclassOf("sorcerer"), "draconic-resilience") {
			ac = featShield(&FeatSelectionFixture{Shield: true}, trained, ac.Derivation)
		}
		if ac.Value > best.Value {
			best = ac
		}
	}
	return best, nil
}

// subclassOf is the subclass the character chose in class, or "".
func (b *Build) subclassOf(class string) string {
	switch s := b.share(class); {
	case class == "monk" && b.Monk != nil:
		return b.Monk.Subclass
	case s != nil && class != b.Class:
		return s.Subclass
	case b.Class == class && b.Features != nil:
		return b.Features.Subclass
	}
	return ""
}

// mergeSpeeds adds up what every class adds to the Speed.
func mergeSpeeds(out *CharacterSheet, b *Build, sheets []*CharacterSheet, hp int) {
	base := speciesSpeedTerm(b)
	terms, stopped := []Term{base}, hp == 0
	climb, swim, changed := false, false, false
	for _, sheet := range sheets {
		if sheet.Speed == nil {
			continue
		}
		changed = true
		climb, swim = climb || sheet.ClimbSpeed > 0, swim || sheet.SwimSpeed > 0
		for _, t := range sheet.Speed.Derivation {
			switch {
			case t.SourceID == prefix+"rules-glossary/unconscious":
				stopped = true
			case t != base:
				terms = append(terms, t)
			}
		}
	}
	if !changed {
		return
	}
	if stopped {
		terms = append(terms, term("Unconscious: Speed is 0", -derived(terms...).Value, "rules-glossary/unconscious"))
	}
	speed := derived(terms...)
	out.Speed, out.ClimbSpeed, out.SwimSpeed = &speed, 0, 0
	if climb {
		out.ClimbSpeed = speed.Value
	}
	if swim {
		out.SwimSpeed = speed.Value
	}
}

// hitDiceID is the resource of the Hit Dice of one size. The first class's keep
// the plain name.
func hitDiceID(first, die int) string {
	if die == first {
		return "hit-dice"
	}
	return fmt.Sprintf("hit-dice-d%d", die)
}

// mergeResources lists the pooled Hit Dice, the shared spell slots, and each
// class's own resources. It returns the highest slots the character has.
func (b *Build) mergeResources(out *CharacterSheet, sheets []*CharacterSheet, level int) ([9]int, error) {
	first := classTraitTable[b.Class].hitDie
	out.Resources = nil
	add := func(r Resource) { out.Resources = append(out.Resources, r) }
	for _, s := range b.Classes {
		die := classTraitTable[s.Class].hitDie
		id := hitDiceID(first, die)
		if i := slices.IndexFunc(out.Resources, func(r Resource) bool { return r.ID == id }); i >= 0 {
			out.Resources[i].Current += s.HitDice
			out.Resources[i].Maximum += s.Level
			continue
		}
		add(Resource{id, fmt.Sprintf("Hit Dice (d%d)", die), s.HitDice, s.Level, prefix + "character/hit-dice"})
	}
	slots, err := MulticlassSpellSlots(b.Levels(level))
	if err != nil {
		return slots, err
	}
	for i, spent := range b.Features.SlotsSpent {
		if i >= len(slots) || spent < 0 || spent > slots[i] {
			return slots, fmt.Errorf("the saved spell slots don’t match the class levels")
		}
	}
	for i, maximum := range slots {
		if maximum > 0 {
			spent := 0
			if i < len(b.Features.SlotsSpent) {
				spent = b.Features.SlotsSpent[i]
			}
			add(Resource{fmt.Sprintf("spell-slot-%d", i+1), fmt.Sprintf("Level %d spell slots", i+1), maximum - spent, maximum, multiclassSource})
		}
	}
	for i, sheet := range sheets {
		class := b.Classes[i].Class
		for _, r := range sheet.Resources {
			switch {
			case r.ID == "hit-dice":
				continue
			case strings.HasPrefix(r.ID, "spell-slot-") && class == "warlock" && r.SourceID == pactMagicSource:
				r.ID = "pact-slot-" + strings.TrimPrefix(r.ID, "spell-slot-")
			case strings.HasPrefix(r.ID, "spell-slot-"):
				continue
			case slices.ContainsFunc(out.Resources, func(h Resource) bool { return h.ID == r.ID }):
				r.ID, r.Label = classResourceID(class, r.ID), r.Label+" ("+featureClassLabels[class]+")"
			}
			add(r)
		}
	}
	if err := validateCreatedSlots(b.Features); err != nil {
		return slots, err
	}
	for i, n := range b.Features.CreatedSlots {
		if n > 0 {
			source := fontOfMagicSource
			if !b.Is("sorcerer") {
				source = wildResurgenceSource
			}
			add(Resource{fmt.Sprintf("created-slot-%d", i+1), fmt.Sprintf("Created level %d spell slots (gone after a Long Rest)", i+1), n, n, source})
			slots[i] += n
		}
	}
	return slots, nil
}

// mergeSpells lists every class's spells once. A spell two classes prepare
// uses the better spellcasting ability, and any prepared spell can use the
// shared slots and the Pact Magic slots.
func (b *Build) mergeSpells(out *CharacterSheet, sheets []*CharacterSheet, slots [9]int) error {
	pact := PactSlotLevel(b.LevelIn("warlock", 0))
	out.Spellcasting = nil
	for i, sheet := range sheets {
		casting := sheet.Spellcasting
		if casting == nil {
			continue
		}
		if out.Spellcasting == nil {
			out.Spellcasting = &Spellcasting{Ability: casting.Ability, Modifier: casting.Modifier, Spells: []Spell{}}
		}
		for j := range casting.Spells {
			spell := &casting.Spells[j]
			spell.Class = b.Classes[i].Class
			if spell.Prepared && len(spell.SlotLevels) > 0 {
				spell.SlotLevels = slices.Clone(spell.SlotLevels)
				lowest := slices.Min(spell.SlotLevels)
				if s, ok := CohortSpellByID(spell.ID); ok {
					lowest = s.Level
				}
				for l := lowest; l <= 9; l++ {
					if (slots[l-1] > 0 || l == pact) && !slices.Contains(spell.SlotLevels, l) {
						spell.SlotLevels = append(spell.SlotLevels, l)
					}
				}
				slices.Sort(spell.SlotLevels)
			}
			at := slices.IndexFunc(out.Spellcasting.Spells, func(h Spell) bool { return h.ID == spell.ID })
			if at < 0 {
				out.Spellcasting.Spells = append(out.Spellcasting.Spells, *spell)
				continue
			}
			out.Spellcasting.Spells[at] = betterSpell(out, out.Spellcasting.Spells[at], *spell)
		}
	}
	if b.Casting == nil {
		return nil
	}
	c := b.Casting.Concentration
	blesses := b.Is("cleric") || b.Is("paladin")
	if c != nil && !validCohortConcentration(c) && (!blesses || !validClassBless(c, slots, b.Casting.SpellCohort.Spells)) {
		return fmt.Errorf("invalid saved concentration")
	}
	out.Concentration = c
	return nil
}

// betterSpell is the entry of a spell two classes have: the prepared one, then
// the one with the higher modifier. It keeps the other's extra ways to cast.
func betterSpell(sheet *CharacterSheet, a, b Spell) Spell {
	modifier := func(s Spell) int {
		for _, c := range sheet.Classes {
			if c.Class == s.Class && c.Modifier != nil {
				return c.Modifier.Value
			}
		}
		return -10
	}
	if b.Prepared && !a.Prepared || b.Prepared == a.Prepared && modifier(b) > modifier(a) {
		a, b = b, a
	}
	a.Choices = slices.Clone(a.Choices)
	for _, c := range b.Choices {
		if !slices.ContainsFunc(a.Choices, func(h SpellChoice) bool { return h.ID == c.ID }) {
			a.Choices = append(a.Choices, c)
		}
	}
	return a
}

// classResourceID is a resource's ID when another of the character's classes
// already gave one of the same name, such as a second Channel Divinity.
func classResourceID(class, id string) string { return class + "-" + id }

// resourcesOf are the character's resources as class's own rules name them.
func (s *CharacterSheet) resourcesOf(class string) []Resource {
	out := slices.Clone(s.Resources)
	for _, r := range s.Resources {
		id, own := strings.CutPrefix(r.ID, class+"-")
		i := slices.IndexFunc(out, func(h Resource) bool { return h.ID == id })
		if !own || i < 0 {
			continue
		}
		r.ID, r.Label = id, strings.TrimSuffix(r.Label, " ("+featureClassLabels[class]+")")
		out[i] = r
	}
	return out
}
