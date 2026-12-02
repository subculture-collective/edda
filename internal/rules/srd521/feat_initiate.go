package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Magic Initiate casting (SRD 5.2.1 PDF pp. 87-88; adapted, see Attribution).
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

// InitiateChoice is the cast choice that spends a selection's free use.
func InitiateChoice(list string) string { return initiateChoicePrefix + list }

// initiateChoiceList reads the list a free-cast choice names.
func initiateChoiceList(choice string) (string, bool) {
	list, ok := strings.CutPrefix(choice, initiateChoicePrefix)
	return list, ok && slices.Contains(magicInitiateLists, list)
}

// isInitiateChoice reports a free cast of a Magic Initiate spell.
func isInitiateChoice(choice string) bool {
	_, ok := initiateChoiceList(choice)
	return ok
}

// isInitiateCaster reports a feat selection fixture with the cast entitlement.
func isInitiateCaster(b *Build) bool {
	return b != nil && b.FeatSelection != nil && b.Casting != nil && b.Casting.SpellCohort != nil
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
	if b == nil || b.FeatSelection == nil {
		return nil
	}
	for i := range b.FeatSelection.Feats {
		if m := b.FeatSelection.Feats[i].Spells; m != nil {
			out = append(out, m)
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

// initiateHolds reports a spell some saved selection chose.
func initiateHolds(b *Build, id string) bool {
	return slices.ContainsFunc(initiateSelections(b), func(m *MagicInitiateChoice) bool {
		return m.Spell == id || slices.Contains(m.Cantrips, id)
	})
}

// validateInitiateCasting checks the cast entitlement of a feat selection
// fixture of this level.
func validateInitiateCasting(b *Build, level int) error {
	c := b.Casting
	f := c.SpellCohort
	other := *c
	other.SpellCohort, other.Concentration, other.Verbal, other.Somatic, other.Focus = nil, nil, false, false, false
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

// InitiateAbilityFor is the ability a cast of a spell uses: the one its
// selection chose. A spell two selections chose uses the higher modifier, and
// a free cast names its selection.
func initiateAbilityFor(sheet *CharacterSheet, b *Build, id, choice string) string {
	best := ""
	for _, m := range initiateSelections(b) {
		held := m.Spell == id || slices.Contains(m.Cantrips, id)
		if list, free := initiateChoiceList(choice); free {
			held = m.List == list && m.Spell == id
		}
		if held && (best == "" || sheet.Abilities[m.Ability].Modifier.Value > sheet.Abilities[best].Modifier.Value) {
			best = m.Ability
		}
	}
	return best
}

// InitiateCastSheet points the sheet's spellcasting ability at the ability
// the cast's selection chose, for the preview and the confirmation of one
// cast. It changes nothing for any other sheet or spell.
func InitiateCastSheet(sheet *CharacterSheet, b *Build, entry string) {
	if sheet == nil || sheet.Spellcasting == nil || !isInitiateCaster(b) || !IsFeatSelectionFixture(sheet) {
		return
	}
	spell, choice, ok := ParseCohortEntry(entry)
	if !ok {
		return
	}
	if ability := initiateAbilityFor(sheet, b, spell.ID, choice); ability != "" {
		sheet.Spellcasting.Ability, sheet.Spellcasting.Modifier = ability, sheet.Abilities[ability].Modifier
	}
}

// initiateAccessReason names why a cast is refused, or "": a free cast needs
// its selection's level 1 spell, its fixed level and an unspent use.
func initiateAccessReason(b *Build, spell CohortSpell, choice string, slot int) string {
	list, free := initiateChoiceList(choice)
	if !free {
		if FreeCast(choice) {
			return spell.Label + " has no free casting for this caster."
		}
		return ""
	}
	m := initiateSelection(b, list)
	switch {
	case m == nil || m.Spell != spell.ID:
		return spell.Label + " is not the level 1 spell chosen with that Magic Initiate."
	case slot != spell.Level:
		return fmt.Sprintf("Magic Initiate casts %s at level %d without a slot; cast it with a slot to cast it higher.", spell.Label, spell.Level)
	case m.Used:
		return fmt.Sprintf("You have cast %s without a slot since your last Long Rest.", spell.Label)
	}
	return ""
}

// spendInitiate marks a selection's free use spent.
func spendInitiate(b *Build, choice string) {
	if list, ok := initiateChoiceList(choice); ok {
		if m := initiateSelection(b, list); m != nil {
			m.Used = true
		}
	}
}

// initiateResource is a selection's free-cast use on the sheet.
func initiateResource(m *MagicInitiateChoice) Resource {
	current := 1
	if m.Used {
		current = 0
	}
	return Resource{ResourceInitiatePrefix + m.List, "Magic Initiate (" + titleWord(m.List) + "): free cast of " + magicInitiateName(m.List, 1, m.Spell), current, 1, initiateSource}
}

func titleWord(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// projectInitiateCasting adds the entitled fixture's Magic Initiate spells to
// its sheet: the ability of the first selection as the default, each chosen
// spell with the slot levels the character owns, its choices and the free
// cast of the level 1 spell, the owned slots and each free use as resources,
// and the saved concentration. A spell the cohort does not cast yet is listed
// but not playable.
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
	selections := initiateSelections(b)
	if len(selections) == 0 {
		return nil
	}
	sheet.Spellcasting = &Spellcasting{Ability: selections[0].Ability, Modifier: sheet.Abilities[selections[0].Ability].Modifier, Spells: []Spell{}}
	index := map[string]int{}
	add := func(m *MagicInitiateChoice, id string, spellLevel int) {
		var free *SpellChoice
		cohort, playable := CohortSpellByID(id)
		if spellLevel == 1 {
			label := "Magic Initiate (" + titleWord(m.List) + "): cast once without a slot, regained on a Long Rest"
			if m.Used {
				label += " (spent)"
			}
			free = &SpellChoice{ID: InitiateChoice(m.List), Label: label}
		}
		if i, dup := index[id]; dup {
			if free != nil {
				sheet.Spellcasting.Spells[i].Choices = append(sheet.Spellcasting.Spells[i].Choices, *free)
			}
			return
		}
		spell := Spell{ID: id, Label: magicInitiateName(m.List, spellLevel, id), Known: true, Prepared: true, Playable: playable, Components: []string{}, SlotLevels: []int{}, Choices: []SpellChoice{}, SourceID: prefix + "spells/" + id}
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
				if table[l-1] > 0 {
					spell.SlotLevels = append(spell.SlotLevels, l)
				}
			}
			spell.Choices, spell.ChoiceRequired = cohort.Choices(), cohort.ChoiceRequired()
			if free != nil && !cohort.ChoiceRequired() {
				spell.Choices = append(spell.Choices, *free)
			}
		}
		index[id] = len(sheet.Spellcasting.Spells)
		sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, spell)
	}
	for _, m := range selections {
		sheet.Resources = append(sheet.Resources, initiateResource(m))
		for _, id := range m.Cantrips {
			add(m, id, 0)
		}
		add(m, m.Spell, 1)
	}
	for i := range sheet.Capabilities {
		if c := &sheet.Capabilities[i]; c.ID == featCapabilityID(magicInitiateFeat) {
			c.Label, c.Playable = "Feat: Magic Initiate (the chosen cohort spells are playable)", true
		}
	}
	sheet.Concentration = b.Casting.Concentration
	return nil
}

// recoverInitiate makes every selection's free cast usable again after a
// completed Long Rest. A Short Rest or an interrupted Long Rest gives nothing,
// and neither do owned slots: the slots return with the Long Rest as well.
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
	if !isInitiateCaster(b) || event == nil || event.Event != LongRestCompleted {
		return nil
	}
	var changes []ResourceChange
	for _, m := range initiateSelections(b) {
		if m.Used {
			if apply {
				m.Used = false
			}
			changes = append(changes, ResourceChange{ID: ResourceInitiatePrefix + m.List, Label: initiateResource(m).Label, Before: 0, After: 1})
		}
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
	// A Long Rest's sleep ends concentration.
	if apply && b.Casting.Concentration != nil {
		b.Casting.Concentration = nil
	}
	return changes
}

// InitiateFreeList is the list a free-cast choice names.
func InitiateFreeList(choice string) (string, bool) { return initiateChoiceList(choice) }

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
	if level <= grantLevel(saved.Grant) {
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
	if b == nil || b.FeatSelection == nil {
		return nil, nil, fmt.Errorf("unavailable feat selection")
	}
	i := slices.IndexFunc(b.FeatSelection.Feats, func(t SelectedFeat) bool { return t.Spells != nil && t.Spells.List == fields[miList] })
	if i < 0 {
		return nil, nil, fmt.Errorf("You have no Magic Initiate with the %s list.", fields[miList])
	}
	saved := b.FeatSelection.Feats[i]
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
	replaced := SelectedFeat{Grant: InitiateReplaceGrant, Feat: magicInitiateFeat, Spells: &m}
	return &replaced, &InitiateReplacement{List: m.List, Level: level, Dropped: drop, Added: add, SpellLevel: spellLevel}, nil
}

// ApplyInitiateReplacement saves a replacement on the fixture, keeping the
// selection's free use. It reports false when no selection of that list
// exists.
func ApplyInitiateReplacement(f *FeatSelectionFixture, replaced SelectedFeat) bool {
	if f == nil || replaced.Grant != InitiateReplaceGrant || replaced.Spells == nil {
		return false
	}
	i := slices.IndexFunc(f.Feats, func(t SelectedFeat) bool { return t.Spells != nil && t.Spells.List == replaced.Spells.List })
	if i < 0 {
		return false
	}
	used := f.Feats[i].Spells.Used
	f.Feats[i].Spells = replaced.Spells
	f.Feats[i].Spells.Used = used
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
	receipt := &CreationChoiceReceipt{RulesVersion: "srd-5.2.1", Kind: SelectFeat, Class: b.Class, ClassLevel: level, Choice: strings.Join(parts, "/"), Name: creationChoiceClasses[b.Class].label + " feat: Magic Initiate spell change", SourceIDs: []string{initiateSource}, Reason: reason, Feat: selection}
	return receipt, replaced, nil
}
