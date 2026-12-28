package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Magic Initiate casting (SRD 5.2.1 PDF pp. 87-88; adapted, see Attribution).
// A class record casts the spells its saved Magic Initiate chose beside its
// class's own, from the same slots. A Fighter, Rogue, Monk or Barbarian has no
// Spellcasting, so it saves the cast entitlement below, without slots.
//
// A feat selection fixture that also holds the cast entitlement
// `casting.spell_cohort` with InitiateCastProfile casts its Magic Initiate
// spells through the spell cohort path, like the class fixtures do. The
// entitlement names no spell: the spells are the ones each saved selection
// chose, always prepared. Its `slots` are the character's own spell slots,
// at most what the class table gives (none for a class without Spellcasting).
//
//   - the two cantrips are cast at will, with the selection's ability;
//   - the level 1 spell is cast once without a slot (choice "initiate-<list>"),
//     regained on a completed Long Rest, or with any owned slot of level 1 or
//     higher as an ordinary casting;
//   - each saved selection keeps its own free use and its own ability;
//   - at a new character level a selection may replace one of its spells with
//     another of the same level on the same list (ResolveInitiateReplacement).
const (
	InitiateCastProfile = "magic-initiate-cast-isolated-v1"

	// InitiateReplaceGrant marks the saved entry a replacement makes; it is
	// never a grant, so a build that carries it as a feat is refused.
	InitiateReplaceGrant = "replace"

	initiateSource       = prefix + "feats/magic-initiate"
	initiateChoicePrefix = "initiate-"
	// ResourceInitiatePrefix names a selection's free-cast use on the sheet.
	ResourceInitiatePrefix = "magic-initiate-"
)

// spellGrant is one spell a character always has prepared beside its class's
// own: a Magic Initiate selection or its species gives it.
type spellGrant struct {
	id, name   string
	spellLevel int
	// ability is the grant's own spellcasting ability.
	ability string
	// choice names the free cast of a leveled spell, resource its uses on the
	// sheet, and used how many are spent. A Long Rest restores them all.
	choice, resource string
	uses, used       int
	label, source    string
}

func (g spellGrant) left() int { return max(0, g.uses-g.used) }

// free is the grant's free-cast choice for the sheet.
func (g spellGrant) free() *SpellChoice {
	label := g.label + ": cast once without a slot, regained on a Long Rest"
	if g.uses > 1 {
		label = fmt.Sprintf("%s: cast without a slot, %d times until a Long Rest", g.label, g.uses)
	}
	if g.left() < 1 {
		label += " (spent)"
	}
	return &SpellChoice{ID: g.choice, Label: label, Slotless: true}
}

func (g spellGrant) resourceRow() Resource {
	return Resource{g.resource, g.label + ": free cast of " + g.name, g.left(), g.uses, g.source}
}

// spellGrants are the grants of a build of this character level. A caller
// that doesn't know the level passes 0 and gets the level 1 grants.
func spellGrants(b *Build, level int) []spellGrant {
	var grants []spellGrant
	if b != nil && b.part != nil {
		if b.part.later {
			return nil
		}
		level = b.part.total
	}
	for _, m := range initiateSelections(b) {
		label := "Magic Initiate (" + titleWord(m.List) + ")"
		for _, id := range m.Cantrips {
			grants = append(grants, spellGrant{id: id, name: magicInitiateName(m.List, 0, id), ability: m.Ability, label: label, source: initiateSource})
		}
		used := 0
		if m.Used {
			used = 1
		}
		grants = append(grants, spellGrant{id: m.Spell, name: magicInitiateName(m.List, 1, m.Spell), spellLevel: 1, ability: m.Ability, choice: InitiateChoice(m.List), resource: ResourceInitiatePrefix + m.List, uses: 1, used: used, label: label, source: initiateSource})
	}
	if b == nil || b.Species == nil {
		return grants
	}
	species := b.species()
	for _, s := range species.spells(max(level, 1)) {
		g := spellGrant{id: s.id, name: s.id, ability: species.Ability, label: species.Label(), source: species.source()}
		if spell, ok := CohortSpellByID(s.id); ok {
			g.name, g.spellLevel = spell.Label, spell.Level
		}
		if s.uses != nil {
			g.choice, g.resource = CohortSpecies, ResourceSpeciesSpellPrefix+s.id
			g.uses, g.used = species.most(s.uses, max(level, 1)), species.Used[g.resource]
		}
		grants = append(grants, g)
	}
	return grants
}

// InitiateChoice is the cast choice that spends a selection's free use.
func InitiateChoice(list string) string { return initiateChoicePrefix + list }

// initiateChoiceList reads the list a free-cast choice names.
func initiateChoiceList(choice string) (string, bool) {
	list, ok := strings.CutPrefix(choice, initiateChoicePrefix)
	return list, ok && slices.Contains(magicInitiateLists, list)
}

// isInitiateChoice reports a free cast of a Magic Initiate or species spell.
func isInitiateChoice(choice string) bool {
	_, ok := initiateChoiceList(choice)
	return ok || choice == CohortSpecies
}

// isInitiateCaster reports a build that casts only through the feat or its
// species: a feat selection fixture, or a class record without Spellcasting, with the cast
// entitlement.
func isInitiateCaster(b *Build) bool {
	return b != nil && b.Casting != nil && b.Casting.SpellCohort != nil && (b.FeatSelection != nil ||
		classFeats(b) != nil && b.Casting.SpellCohort.Profile == InitiateCastProfile && !isClassCaster(b))
}

// initiateCasting is the cast entitlement of a class record without
// Spellcasting, with the component access every other new caster has.
func initiateCasting() *CastingBuild {
	return &CastingBuild{Verbal: true, Somatic: true, Focus: true, SpellCohort: &SpellCohortFixture{Profile: InitiateCastProfile, Entitled: true, Spells: []string{}}}
}

// CastsFromItems reports a class record that can cast a spell an item holds:
// any with a cast entitlement, or one of a class without Spellcasting, which
// gets its entitlement with the first cast (BindItemCaster).
func CastsFromItems(b *Build) bool {
	return b != nil && (b.Casting != nil && b.Casting.SpellCohort != nil || castsNothing(b))
}

// castsNothing reports a class record with no way to cast a spell of its own.
func castsNothing(b *Build) bool {
	return classFeats(b) != nil && b.Casting == nil && !slices.Contains(spellcastingClasses, b.Class) && b.Class != "warlock"
}

// itemSpellcasting is the spellcasting of a character who has none and casts
// from an item: the source gives it a modifier of +0 and its own Proficiency
// Bonus (SRD 5.2.1 pp. 205-206).
func itemSpellcasting() *Spellcasting { return &Spellcasting{Spells: []Spell{}} }

// WithItemCaster returns the stats with the cast entitlement casting from an item
// needs, for a character with no spells of its own, and unchanged for anyone else.
func WithItemCaster(stats []byte) []byte {
	var envelope map[string]json.RawMessage
	var build map[string]json.RawMessage
	if b := readBuild(stats); b == nil || !castsNothing(b) || json.Unmarshal(stats, &envelope) != nil || json.Unmarshal(envelope["srd521"], &build) != nil {
		return stats
	}
	casting, err := json.Marshal(initiateCasting())
	if err != nil {
		return stats
	}
	build["casting"] = casting
	if envelope["srd521"], err = json.Marshal(build); err != nil {
		return stats
	}
	with, err := json.Marshal(envelope)
	if err != nil {
		return stats
	}
	return with
}

// BindItemCaster gives a character with no spells of its own what casting from an
// item needs: a cast entitlement, which the cast saves, and spellcasting for
// this one sheet.
func BindItemCaster(b *Build, sheet *CharacterSheet) {
	if b == nil || sheet == nil {
		return
	}
	if castsNothing(b) {
		b.Casting = initiateCasting()
	}
	if sheet.Spellcasting == nil && isInitiateCaster(b) {
		sheet.Spellcasting = itemSpellcasting()
	}
}

// initiateSlotTable is the spell slot table of the fixture's class: the full
// table of a full caster, the half caster table of a Paladin or Ranger, and
// nothing for any other class (a Warlock's Pact Magic is not owned here).
func initiateSlotTable(class string, level int) [9]int {
	switch class {
	case "bard", "cleric", "druid", "sorcerer", "wizard":
		return FullCasterSlots(level)
	case "paladin", "ranger":
		return RangerSlots(level)
	}
	return [9]int{}
}

// initiateSelections are the saved Magic Initiate selections, in grant order.
func initiateSelections(b *Build) []*MagicInitiateChoice {
	var out []*MagicInitiateChoice
	for _, saved := range savedFeats(b) {
		if saved.Spells != nil {
			out = append(out, saved.Spells)
		}
	}
	return out
}

// initiateSelection is the saved selection of a list.
func initiateSelection(b *Build, list string) *MagicInitiateChoice {
	for _, m := range initiateSelections(b) {
		if m.List == list {
			return m
		}
	}
	return nil
}

// initiateHolds reports a spell a Magic Initiate selection or the species
// gives at this character level.
func initiateHolds(b *Build, level int, id string) bool {
	return slices.ContainsFunc(spellGrants(b, level), func(g spellGrant) bool { return g.id == id })
}

// classPrepares reports a spell the class record has prepared from its class
// rather than from the feat or the species.
func classPrepares(b *Build, level int, id string) bool {
	if !isClassCaster(b) {
		return false
	}
	class := *b
	features := *b.Features
	features.Feats = nil
	class.Features, class.Species = &features, nil
	if isArcaneCaster(b) {
		prepared, _ := arcaneAccess(&class, level, id)
		return prepared
	}
	return CohortEntitledAt(&class, level, id)
}

// initiateUnplayed are listed spells whose casting through Magic Initiate
// isn't played: each works only for some classes' own casting.
var initiateUnplayed = []string{DisguiseSelfSpell, MinorIllusionSpell, SilentImageSpell}

// initiateUncastable names why a class record can't choose a spell with Magic
// Initiate, or "": Edda must cast it for this class, and a level 1 spell also
// without a slot, which has no room for a second choice or a Reaction.
func initiateUncastable(b *Build, level int, id string) string {
	name := id
	for _, list := range magicInitiateLists {
		for l := range 2 {
			if s, ok := magicInitiateSpell(list, l, id); ok {
				name = s.Name
			}
		}
	}
	reason := name + " can't be cast with Magic Initiate in Edda yet; choose another spell."
	spell, ok := CohortSpellByID(id)
	if !ok || slices.Contains(initiateUnplayed, id) || spell.Casting == CastingReaction || spell.Level == 1 && spell.ChoiceRequired() {
		return reason
	}
	holder := &Build{Class: b.Class, Features: &FeatureFixture{ClassFeats: ClassFeats{Feats: []SelectedFeat{{Spells: &MagicInitiateChoice{Spell: id}}}}}, Casting: b.Casting}
	if holder.Casting == nil {
		holder.Casting = initiateCasting()
	}
	if !CohortEntitledAt(holder, level, id) {
		return reason
	}
	return ""
}

// InitiateOptions are the spells of one list Magic Initiate offers.
type InitiateOptions struct {
	List     string           `json:"list"`
	Cantrips []CreationOption `json:"cantrips"`
	Spells   []CreationOption `json:"spells"`
	// Chosen are the two cantrips and the level 1 spell a saved feat has, one
	// of which a change replaces.
	Chosen []CreationOption `json:"chosen,omitempty"`
}

// projectInitiateOptions names the spells a class record may choose for each
// Magic Initiate choice or change it has open.
func projectInitiateOptions(sheet *CharacterSheet, b *Build, level int) {
	for i := range sheet.FeatGrants {
		g := &sheet.FeatGrants[i]
		for _, entry := range g.Compose {
			// The entry names the lists it takes: "list=cleric" or
			// "list=cleric|druid|wizard".
			_, named, ok := strings.Cut(entry, "/"+magicInitiateFeat+"/"+miList+"=")
			if !ok {
				continue
			}
			named, _, _ = strings.Cut(named, "+")
			for _, list := range strings.Split(named, "|") {
				if initiateSelection(b, list) != nil && g.Feat == "" {
					continue
				}
				offer := initiateOffer(b, level, list)
				if m := initiateSelection(b, list); m != nil {
					for _, id := range m.Cantrips {
						offer.Chosen = append(offer.Chosen, CreationOption{ID: id, Name: magicInitiateName(list, 0, id)})
					}
					offer.Chosen = append(offer.Chosen, CreationOption{ID: m.Spell, Name: magicInitiateName(list, 1, m.Spell)})
				}
				g.InitiateSpells = append(g.InitiateSpells, offer)
			}
		}
	}
}

// initiateOffer are the spells of a list that Edda can cast for this character with Magic
// Initiate.
func initiateOffer(b *Build, level int, list string) InitiateOptions {
	offer := InitiateOptions{List: list}
	lists, err := magicInitiateSpells()
	if err != nil {
		return offer
	}
	for _, s := range lists[list]["0"] {
		if initiateUncastable(b, level, s.ID) == "" {
			offer.Cantrips = append(offer.Cantrips, CreationOption{ID: s.ID, Name: s.Name})
		}
	}
	for _, s := range lists[list]["1"] {
		if initiateUncastable(b, level, s.ID) == "" {
			offer.Spells = append(offer.Spells, CreationOption{ID: s.ID, Name: s.Name})
		}
	}
	return offer
}

// validateInitiateCasting checks the cast entitlement of a build of this level
// that casts only through the feat.
func validateInitiateCasting(b *Build, level int) error {
	c := b.Casting
	f := c.SpellCohort
	other := otherCasting(c)
	if f.Profile != InitiateCastProfile || !f.Entitled || len(f.Spells) != 0 || f.Bond != nil || other != (CastingBuild{}) || len(f.Alarms) > 16 || slices.ContainsFunc(f.Alarms, func(w AlarmWard) bool { return !w.valid() }) {
		return fmt.Errorf("invalid Magic Initiate cast entitlement")
	}
	table := initiateSlotTable(b.Class, level)
	for i, n := range f.Slots {
		if n < 0 || n > table[i] {
			return fmt.Errorf("invalid Magic Initiate spell slots")
		}
	}
	if c.Concentration != nil && !validCohortConcentration(c.Concentration) {
		return fmt.Errorf("invalid saved concentration")
	}
	if !f.validWave3() {
		return fmt.Errorf("invalid saved spell effects")
	}
	return nil
}

// initiateAbilityFor is the ability a cast of a spell uses: its grant's. A
// spell two grants give uses the higher modifier, and a free cast names its
// grant.
func initiateAbilityFor(sheet *CharacterSheet, b *Build, id, choice string) string {
	best := ""
	for _, g := range spellGrants(b, CasterClassLevel(sheet)) {
		if g.id != id || isInitiateChoice(choice) && g.choice != choice {
			continue
		}
		if best == "" || sheet.Abilities[g.ability].Modifier.Value > sheet.Abilities[best].Modifier.Value {
			best = g.ability
		}
	}
	return best
}

// InitiateCastSheet points the sheet's spellcasting ability at the ability
// the cast's grant uses, for the preview and the confirmation of one
// cast. It changes nothing for any other sheet or spell, or for a spell the
// class itself prepared that is cast without the feat's free use.
func InitiateCastSheet(sheet *CharacterSheet, b *Build, entry string) {
	if sheet == nil || sheet.Spellcasting == nil || sheet.Spellcasting.Item != nil {
		return
	}
	spell, choice, ok := ParseCohortEntry(entry)
	if !ok || !isInitiateChoice(choice) && classPrepares(b, CasterClassLevel(sheet), spell.ID) {
		return
	}
	if ability := initiateAbilityFor(sheet, b, spell.ID, choice); ability != "" {
		sheet.Spellcasting.Ability, sheet.Spellcasting.Modifier = ability, sheet.Abilities[ability].Modifier
	}
}

// initiateAccessReason names why a cast is refused, or "": a free cast needs
// its grant, its fixed level and an unspent use.
func initiateAccessReason(b *Build, level int, spell CohortSpell, choice string, slot int) string {
	if !isInitiateChoice(choice) {
		if FreeCast(choice) {
			return spell.Label + " has no free casting for this caster."
		}
		if isWarlockCaster(b) && b.part == nil && slot != 0 && slot != PactSlotLevel(level) {
			return fmt.Sprintf("A Pact Magic slot casts %s at level %d.", spell.Label, PactSlotLevel(level))
		}
		return ""
	}
	grants := spellGrants(b, level)
	i := slices.IndexFunc(grants, func(g spellGrant) bool { return g.id == spell.ID && g.choice == choice })
	switch {
	case i < 0 && choice == CohortSpecies:
		return "Your species has no free cast of " + spell.Label + "."
	case i < 0:
		return spell.Label + " is not the level 1 spell chosen with that Magic Initiate."
	case slot != spell.Level && choice == CohortSpecies:
		return fmt.Sprintf("Your species casts %s at level %d without a slot; cast it with a slot to cast it higher.", spell.Label, spell.Level)
	case slot != spell.Level:
		return fmt.Sprintf("Magic Initiate casts %s at level %d without a slot; cast it with a slot to cast it higher.", spell.Label, spell.Level)
	case grants[i].left() < 1 && grants[i].uses > 1:
		return fmt.Sprintf("You have no cast of %s without a slot left until a Long Rest.", spell.Label)
	case grants[i].left() < 1:
		return fmt.Sprintf("You have cast %s without a slot since your last Long Rest.", spell.Label)
	}
	return ""
}

// spendInitiate marks one free cast of a spell spent.
func spendInitiate(b *Build, level int, id, choice string) error {
	if choice == CohortSpecies {
		return SpendSpecies(b, level, ResourceSpeciesSpellPrefix+id)
	}
	if list, ok := initiateChoiceList(choice); ok {
		if m := initiateSelection(b, list); m != nil {
			m.Used = true
		}
	}
	return nil
}

func titleWord(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// projectInitiateCasting adds the spells of a build that casts only through
// Magic Initiate or its species: the ability of the first grant as the default,
// the owned slots as resources, the spells and the saved concentration.
func projectInitiateCasting(sheet *CharacterSheet, b *Build, level int) error {
	if err := validateInitiateCasting(b, level); err != nil {
		return err
	}
	table := initiateSlotTable(b.Class, level)
	f := b.Casting.SpellCohort
	for i, maximum := range table {
		if maximum > 0 {
			sheet.Resources = append(sheet.Resources, Resource{fmt.Sprintf("spell-slot-%d", i+1), fmt.Sprintf("Level %d spell slots", i+1), f.Slots[i], maximum, initiateSource})
		}
	}
	grants := spellGrants(b, level)
	if len(grants) == 0 {
		// Without a spell of its own, a character has one only while a spell an
		// item cast is live.
		if b.Casting.Concentration != nil || len(f.ItemEffects) > 0 {
			sheet.Spellcasting, sheet.Concentration = itemSpellcasting(), b.Casting.Concentration
		}
		return nil
	}
	sheet.Spellcasting = &Spellcasting{Ability: grants[0].ability, Modifier: sheet.Abilities[grants[0].ability].Modifier, Spells: []Spell{}}
	addInitiateSpells(sheet, b, level)
	sheet.Concentration = b.Casting.Concentration
	return nil
}

// projectClassInitiate adds a class record's Magic Initiate and species spells
// to its sheet, after the class's own casting.
func projectClassInitiate(sheet *CharacterSheet, b *Build, level int) error {
	if isInitiateCaster(b) {
		return projectInitiateCasting(sheet, b, level)
	}
	if isClassCaster(b) && sheet.Spellcasting != nil {
		addInitiateSpells(sheet, b, level)
	}
	return nil
}

// addInitiateSpells lists each granted spell with the slot levels the character
// owns, its choices and the free cast of a leveled spell, and each free use as
// a resource. A spell the class already prepared keeps its entry and gains
// the free cast. A spell Edda does not cast for this build yet is listed but
// not playable.
func addInitiateSpells(sheet *CharacterSheet, b *Build, level int) {
	index := map[string]int{}
	for i, spell := range sheet.Spellcasting.Spells {
		index[spell.ID] = i
	}
	add := func(g spellGrant) {
		id := g.id
		var free *SpellChoice
		cohort, playable := CohortSpellByID(id)
		playable = playable && (b.FeatSelection != nil || CohortEntitledAt(b, level, id))
		if g.uses > 0 {
			free = g.free()
			sheet.Resources = append(sheet.Resources, g.resourceRow())
		}
		i, dup := index[id]
		if dup && sheet.Spellcasting.Spells[i].Prepared {
			if free != nil && (b.FeatSelection != nil || !cohort.ChoiceRequired()) {
				sheet.Spellcasting.Spells[i].Choices = append(sheet.Spellcasting.Spells[i].Choices, *free)
			}
			return
		}
		spell := Spell{ID: id, Label: g.name, Known: true, Prepared: true, Playable: playable, Components: []string{}, SlotLevels: []int{}, Choices: []SpellChoice{}, SourceID: prefix + "spells/" + id}
		if playable {
			spell.Label = cohort.Label
			spell.Components = verbalComponents(cohort)
			if cohort.Somatic {
				spell.Components = append(spell.Components, "somatic")
			}
			if cohort.MaterialText != "" {
				spell.Components = append(spell.Components, "material ("+cohort.MaterialText+")")
			}
			spell.ComponentsAvailable = b.Casting.CohortComponents(cohort) == ""
			for l := max(1, cohort.Level); cohort.Level > 0 && l <= 9; l++ {
				_, owned := resourceUses(sheet, fmt.Sprintf("spell-slot-%d", l))
				_, created := resourceUses(sheet, fmt.Sprintf("created-slot-%d", l))
				if owned+created > 0 {
					spell.SlotLevels = append(spell.SlotLevels, l)
				}
			}
			spell.Choices, spell.ChoiceRequired = cohort.Choices(), cohort.ChoiceRequired()
			if free != nil && !cohort.ChoiceRequired() {
				spell.Choices = append(spell.Choices, *free)
				if len(spell.SlotLevels) == 0 {
					// Without slots the free cast is the first and only way.
					spell.Choices, spell.ChoiceRequired = append([]SpellChoice{*free}, cohort.Choices()...), true
				}
			}
		}
		if dup {
			// An unprepared book spell is prepared through the feat.
			sheet.Spellcasting.Spells[i] = spell
			return
		}
		index[id] = len(sheet.Spellcasting.Spells)
		sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, spell)
	}
	for _, g := range spellGrants(b, level) {
		add(g)
	}
	for i := range sheet.Capabilities {
		if c := &sheet.Capabilities[i]; c.ID == featCapabilityID(magicInitiateFeat) {
			c.Playable = true
		}
	}
}

// recoverInitiate makes every free cast and species trait usable again after a
// completed Long Rest. A Short Rest gives back only the species traits it
// restores, and an interrupted Long Rest gives nothing.
func recoverInitiate(b *Build, sheet *CharacterSheet, event *RechargeEvent) []ResourceChange {
	return initiateRecovery(b, sheet, event, true)
}

// PreviewInitiateRecovery is what a completed rest would give back, changing
// nothing.
func PreviewInitiateRecovery(b *Build, sheet *CharacterSheet, long bool) []ResourceChange {
	event := RestCompleted
	if long {
		event = LongRestCompleted
	}
	return initiateRecovery(b, sheet, &RechargeEvent{Event: event}, false)
}

func initiateRecovery(b *Build, sheet *CharacterSheet, event *RechargeEvent, apply bool) []ResourceChange {
	if event == nil {
		return nil
	}
	changes := speciesRecovery(b, sheet, event.Event == LongRestCompleted, apply)
	if event.Event != LongRestCompleted {
		return changes
	}
	for _, g := range spellGrants(b, hitDiceLevel(sheet)) {
		if g.used > 0 && g.choice != CohortSpecies {
			changes = append(changes, ResourceChange{ID: g.resource, Label: g.resourceRow().Label, Before: g.left(), After: g.uses})
		}
	}
	if apply {
		for _, m := range initiateSelections(b) {
			m.Used = false
		}
	}
	// A class's own slots and concentration follow the class's rest.
	if !isInitiateCaster(b) {
		return changes
	}
	f := b.Casting.SpellCohort
	table := initiateSlotTable(b.Class, hitDiceLevel(sheet))
	for i, maximum := range table {
		if f.Slots[i] != maximum {
			changes = append(changes, ResourceChange{ID: fmt.Sprintf("spell-slot-%d", i+1), Label: fmt.Sprintf("Level %d spell slots", i+1), Before: f.Slots[i], After: maximum})
			if apply {
				f.Slots[i] = maximum
			}
		}
	}
	// A Long Rest's sleep ends concentration. An Elf in a Trance stays awake.
	if c := b.Casting.Concentration; apply && c != nil && (!HasSpeciesTrait(sheet, TraitTrance) || c.ExpiresAt <= event.CompletedAt) {
		b.Casting.Concentration = nil
	}
	return changes
}

// GrantedFreeCast reports a free cast of a Magic Initiate or species spell and
// the resource it spends.
func GrantedFreeCast(spell, choice string) (resource string, ok bool) {
	if choice == CohortSpecies {
		return ResourceSpeciesSpellPrefix + spell, true
	}
	list, ok := initiateChoiceList(choice)
	return ResourceInitiatePrefix + list, ok
}

// Spell replacement at a new level.

// InitiateReplacement is what one confirmed replacement saves and shows.
type InitiateReplacement struct {
	List    string `json:"list"`
	Level   int    `json:"level"`
	Dropped string `json:"dropped"`
	Added   string `json:"added"`
	// SpellLevel is 0 for a cantrip.
	SpellLevel int `json:"spell_level"`
}

// grantLevel is the character level at which a grant is taken.
func grantLevel(grant string) int {
	var level int
	if _, err := fmt.Sscanf(grant, "level-%d", &level); err == nil {
		return level
	}
	return 1
}

// initiateReplaceReason names why a selection can't replace a spell at this
// character level, or "": the level must be newer than the selection's grant
// and than its last replacement.
func initiateReplaceReason(saved SelectedFeat, level int) string {
	m := saved.Spells
	if level <= max(grantLevel(saved.Grant), saved.Wished, saved.Taken) {
		return "Magic Initiate changes a spell only when you gain a new level after taking the feat."
	}
	if level <= m.ReplacedAt {
		return "You already replaced a spell of this Magic Initiate at this level."
	}
	return ""
}

// ResolveInitiateReplacement describes the replacement an entry names:
//
//	replace/magic-initiate/list=wizard+drop=chill-touch+add=fire-bolt
//
// One chosen spell becomes another spell of the same level on the same list,
// once for each selection at each new level. It writes nothing; the caller
// saves the returned selection in place of the saved one.
func ResolveInitiateReplacement(b *Build, level int, text string) (*SelectedFeat, *InitiateReplacement, error) {
	fields := map[string]string{}
	for _, part := range strings.Split(text, "+") {
		key, value, ok := strings.Cut(part, "=")
		if !ok || value == "" || fields[key] != "" || !slices.Contains([]string{miList, "drop", "add"}, key) {
			return nil, nil, fmt.Errorf("invalid Magic Initiate replacement")
		}
		fields[key] = value
	}
	if len(fields) != 3 {
		return nil, nil, fmt.Errorf("a replacement needs list, drop and add")
	}
	feats := savedFeats(b)
	i := slices.IndexFunc(feats, func(t SelectedFeat) bool { return t.Spells != nil && t.Spells.List == fields[miList] })
	if i < 0 {
		return nil, nil, fmt.Errorf("You have no Magic Initiate with the %s list.", fields[miList])
	}
	saved := feats[i]
	if reason := initiateReplaceReason(saved, level); reason != "" {
		return nil, nil, fmt.Errorf("%s", reason)
	}
	drop, add := fields["drop"], fields["add"]
	m := *saved.Spells
	m.Cantrips = slices.Clone(m.Cantrips)
	m.ReplacedAt = level
	spellLevel := 0
	switch {
	case slices.Contains(m.Cantrips, drop):
		if _, ok := magicInitiateSpell(m.List, 0, add); !ok || slices.Contains(m.Cantrips, add) {
			return nil, nil, fmt.Errorf("%q is not another %s cantrip", add, m.List)
		}
		m.Cantrips[slices.Index(m.Cantrips, drop)] = add
	case m.Spell == drop:
		spellLevel = 1
		if _, ok := magicInitiateSpell(m.List, 1, add); !ok || add == drop {
			return nil, nil, fmt.Errorf("%q is not another level 1 %s spell", add, m.List)
		}
		m.Spell = add
	default:
		return nil, nil, fmt.Errorf("%q is not a spell you chose with this feat", drop)
	}
	if classFeats(b) != nil {
		if reason := initiateUncastable(b, level, add); reason != "" {
			return nil, nil, fmt.Errorf("%s", reason)
		}
	}
	replaced := SelectedFeat{Grant: InitiateReplaceGrant, Feat: magicInitiateFeat, Spells: &m}
	return &replaced, &InitiateReplacement{List: m.List, Level: level, Dropped: drop, Added: add, SpellLevel: spellLevel}, nil
}

// ApplyInitiateReplacement saves a replacement on the fixture, keeping the
// selection's free use. It reports false when no selection of that list
// exists.
func ApplyInitiateReplacement(f *FeatSelectionFixture, replaced SelectedFeat) bool {
	return f != nil && replaceInitiate(f.Feats, replaced)
}

func replaceInitiate(feats []SelectedFeat, replaced SelectedFeat) bool {
	if replaced.Grant != InitiateReplaceGrant || replaced.Spells == nil {
		return false
	}
	i := slices.IndexFunc(feats, func(t SelectedFeat) bool { return t.Spells != nil && t.Spells.List == replaced.Spells.List })
	if i < 0 {
		return false
	}
	spells := *replaced.Spells
	spells.Used = feats[i].Spells.Used
	feats[i].Spells = &spells
	return true
}

// resolveInitiateReplacement is ResolveFeatSelection for a replacement entry.
func resolveInitiateReplacement(b *Build, sheet *CharacterSheet, level int, parts []string) (*CreationChoiceReceipt, *SelectedFeat, error) {
	if len(parts) != 3 || parts[1] != magicInitiateFeat {
		return nil, nil, fmt.Errorf("unavailable feat selection")
	}
	replaced, rep, err := ResolveInitiateReplacement(b, level, parts[2])
	if err != nil {
		return nil, nil, err
	}
	kind := "cantrip"
	if rep.SpellLevel == 1 {
		kind = "level 1 spell"
	}
	reason := fmt.Sprintf("Magic Initiate (%s): replace the %s %s with %s at character level %d. The free use and the ability stay as they are; this selection can't change a spell again until the next level.", titleWord(rep.List), kind, magicInitiateName(rep.List, rep.SpellLevel, rep.Dropped), magicInitiateName(rep.List, rep.SpellLevel, rep.Added), level)
	selection := &FeatSelection{Grant: InitiateReplaceGrant, GrantLabel: "Magic Initiate spell change", Feat: magicInitiateFeat, Category: FeatOrigin, Replacement: rep, MaxHPBefore: sheet.MaxHP.Value, MaxHPAfter: sheet.MaxHP.Value}
	receipt := &CreationChoiceReceipt{RulesVersion: "srd-5.2.1", Kind: SelectFeat, Class: b.Class, ClassLevel: level, Choice: strings.Join(parts, "/"), Name: featClasses(b.Class).label + " feat: Magic Initiate spell change", SourceIDs: []string{initiateSource}, Reason: reason, Feat: selection}
	return receipt, replaced, nil
}
