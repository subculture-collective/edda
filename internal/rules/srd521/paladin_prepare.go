package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Preparing and changing a Paladin's spells (SRD 5.2.1 PDF pp. 53-54;
// adapted, see Attribution), on the isolated class feature Paladin with the
// cast entitlement. The `paladin-spell-choice` action changes the saved
// prepared spells through the same preview, confirmation and receipt as the
// other creation choices. Its entry is one of:
//
//	learn-paladin-spell/<spell>      prepare a Paladin spell while fewer than the table's count are held
//	swap-paladin-spell/<old>/<new>   replace one prepared spell, once for each completed Long Rest
//
// An always-prepared spell (Paladin's Smite, Faithful Steed and the oath's
// spells) is never learned, replaced or counted.
const (
	// ChoosePaladinSpells is the Paladin's spell choice action.
	ChoosePaladinSpells = "paladin-spell-choice"

	paladinLearnVerb = "learn-paladin-spell"
	paladinSwapVerb  = "swap-paladin-spell"
)

// PaladinSpellChoice is what one confirmed Paladin spell choice changed.
type PaladinSpellChoice struct {
	Entry   string   `json:"entry"`
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
}

// ComposedPaladinEntry reports an entry shaped like a Paladin spell choice,
// which the player may compose rather than pick from a menu.
func ComposedPaladinEntry(entry string) bool {
	verb, _, ok := strings.Cut(entry, "/")
	return ok && (verb == paladinLearnVerb || verb == paladinSwapVerb)
}

// paladinRefusal is a reason shown to the player as written.
type paladinRefusal string

func (r paladinRefusal) Error() string { return string(r) }

func refusePaladin(format string, args ...any) error {
	return paladinRefusal(fmt.Sprintf(format, args...))
}

// paladinHeld counts the prepared spells the Paladin chose itself.
func paladinHeld(b *Build, level int) int {
	always, held := paladinAlwaysPrepared(b, level), 0
	for _, id := range b.Casting.SpellCohort.Spells {
		if !slices.Contains(always, id) {
			held++
		}
	}
	return held
}

// paladinChoosable reports a spell the Paladin may prepare now: one on the
// printed list that it can cast, of a level it has Paladin slots for, and not
// prepared already.
func paladinChoosable(b *Build, level int, id string) error {
	listed, onList := PaladinListSpell(id)
	_, cohort := CohortSpellByID(id)
	if !onList || (!cohort && id != BlessSpell) {
		return refusePaladin("%s is not a Paladin spell the fixture can cast.", id)
	}
	if slices.Contains(paladinAlwaysPrepared(b, level), id) {
		return refusePaladin("%s is always prepared.", listed.Name)
	}
	if RangerSlots(level)[listed.Level-1] == 0 {
		return refusePaladin("You have no Paladin spell slot of level %d for %s.", listed.Level, listed.Name)
	}
	if slices.Contains(b.Casting.SpellCohort.Spells, id) {
		return refusePaladin("You already prepare %s.", listed.Name)
	}
	if cohort {
		with := cloneWarlockBuild(b)
		with.Casting.SpellCohort.Spells = append(with.Casting.SpellCohort.Spells, id)
		if !CohortEntitledAt(with, level, id) || (id == DispelMagicLow && !paladinDispel(b, level)) {
			return refusePaladin("The fixture Paladin can't cast %s at this level.", listed.Name)
		}
	}
	return nil
}

// ApplyPaladinSpellChoice applies one Paladin spell choice to a copy of b and
// returns the copy and what changed.
func ApplyPaladinSpellChoice(b *Build, level int, entry string) (*Build, *PaladinSpellChoice, error) {
	if !isPaladinCaster(b) || level < 1 || level > 20 {
		return nil, nil, refusePaladin("Paladin spell choices need the isolated Paladin with the cast entitlement.")
	}
	verb, rest, _ := strings.Cut(entry, "/")
	parts := strings.Split(rest, "/")
	if !ComposedPaladinEntry(entry) || slices.Contains(parts, "") || (verb == paladinSwapVerb && len(parts) != 2) || (verb == paladinLearnVerb && len(parts) != 1) {
		return nil, nil, refusePaladin("A Paladin spell choice is learn-paladin-spell/spell or swap-paladin-spell/old/new.")
	}
	next := cloneWarlockBuild(b)
	f, held := next.Features, &next.Casting.SpellCohort.Spells
	choice := &PaladinSpellChoice{Entry: entry, Added: []string{}, Removed: []string{}}
	switch verb {
	case paladinLearnVerb:
		if n := paladinHeld(b, level); n >= PaladinPreparedCount(level) {
			return nil, nil, refusePaladin("You already prepare %d spells, the most your level allows; replace one after a Long Rest.", n)
		}
		if err := paladinChoosable(b, level, parts[0]); err != nil {
			return nil, nil, err
		}
		*held = append(*held, parts[0])
		choice.Added = append(choice.Added, parts[0])
	case paladinSwapVerb:
		old, add := parts[0], parts[1]
		i := slices.Index(*held, old)
		switch {
		case f.LastLongRest == nil || (f.PaladinPreparedRest != nil && *f.PaladinPreparedRest >= *f.LastLongRest):
			return nil, nil, refusePaladin("You replace a prepared spell only after a Long Rest you have finished and not yet prepared for.")
		case i < 0 || slices.Contains(paladinAlwaysPrepared(b, level), old):
			return nil, nil, refusePaladin("You don't have %q to replace.", old)
		}
		if err := paladinChoosable(b, level, add); err != nil {
			return nil, nil, err
		}
		(*held)[i] = add
		at := *f.LastLongRest
		f.PaladinPreparedRest = &at
		choice.Added, choice.Removed = append(choice.Added, add), append(choice.Removed, old)
	}
	if err := validatePaladinCasting(next, level); err != nil {
		return nil, nil, fmt.Errorf("check the Paladin's spells: %w", err)
	}
	return next, choice, nil
}

// ResolvePaladinSpellChoice describes the Paladin spell choice an entry names.
// It writes nothing; the returned build is what the confirmation saves.
func ResolvePaladinSpellChoice(b *Build, sheet *CharacterSheet, entry string) (*CreationChoiceReceipt, *Build, error) {
	level := PaladinLevel(sheet)
	if !IsClassFeatureFixture(sheet) || level < 1 {
		return nil, nil, refusePaladin("Paladin spell choices need the isolated Paladin.")
	}
	next, choice, err := ApplyPaladinSpellChoice(b, level, entry)
	if err != nil {
		return nil, nil, err
	}
	reason := "Prepare " + paladinSpellName(choice.Added[0]) + "."
	if len(choice.Removed) > 0 {
		reason = fmt.Sprintf("Replace %s with %s; the next replacement needs another Long Rest.", paladinSpellName(choice.Removed[0]), paladinSpellName(choice.Added[0]))
	}
	return &CreationChoiceReceipt{RulesVersion: "srd-5.2.1", Kind: ChoosePaladinSpells, Class: "paladin", ClassLevel: level, Choice: entry, Name: "Paladin spells", SourceIDs: []string{prefix + "paladin/spellcasting"}, Reason: reason, Paladin: choice}, next, nil
}

func paladinSpellName(id string) string {
	if listed, ok := PaladinListSpell(id); ok {
		return listed.Name
	}
	return id
}

// projectPaladinPreparation offers each spell the Paladin may still prepare.
// A replacement is composed by the player.
func projectPaladinPreparation(sheet *CharacterSheet, b *Build, level int) {
	sheet.PaladinReplacement = paladinReplacement(b, level)
	if paladinHeld(b, level) >= PaladinPreparedCount(level) {
		return
	}
	for _, spell := range PaladinSpellList() {
		if paladinChoosable(b, level, spell.ID) == nil {
			sheet.CreationChoices = append(sheet.CreationChoices, CreationChoice{Kind: ChoosePaladinSpells, EntryID: paladinLearnVerb + "/" + spell.ID, Label: fmt.Sprintf("Prepare %s (level %d)", spell.Name, spell.Level)})
		}
	}
}

// PaladinReplacement is the one replacement an unused Long Rest allows.
type PaladinReplacement struct {
	From []SpellChoice `json:"from"`
	To   []SpellChoice `json:"to"`
}

func paladinReplacement(b *Build, level int) *PaladinReplacement {
	f := b.Features
	if f.LastLongRest == nil || (f.PaladinPreparedRest != nil && *f.PaladinPreparedRest >= *f.LastLongRest) {
		return nil
	}
	r, always := &PaladinReplacement{}, paladinAlwaysPrepared(b, level)
	for _, id := range b.Casting.SpellCohort.Spells {
		if !slices.Contains(always, id) {
			r.From = append(r.From, SpellChoice{ID: id, Label: paladinSpellName(id)})
		}
	}
	for _, spell := range PaladinSpellList() {
		if paladinChoosable(b, level, spell.ID) == nil {
			r.To = append(r.To, SpellChoice{ID: spell.ID, Label: spell.Name})
		}
	}
	if len(r.From) == 0 || len(r.To) == 0 {
		return nil
	}
	return r
}

// validatePaladinPreparation checks the Paladin's replacement record: only a
// Paladin has one, and it follows a completed Long Rest.
func validatePaladinPreparation(b *Build) error {
	f := b.Features
	if f.PaladinPreparedRest != nil && (b.Class != "paladin" || f.LastLongRest == nil || *f.PaladinPreparedRest < 0 || *f.PaladinPreparedRest > *f.LastLongRest) {
		return fmt.Errorf("invalid Paladin preparation record")
	}
	return nil
}
