package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Choosing and changing a Bard's spells (SRD 5.2.1 PDF pp. 31-33 and 35;
// adapted, see Attribution), on the isolated class feature Bard with the cast
// entitlement. The `bard-choice` action changes the saved prepared spells
// through the same preview, confirmation and receipt as the other
// [creation choices](../../../docs/creation-choices.md). Its entry is one of:
//
//	learn-bard-cantrip/<spell>         know a Bard cantrip while fewer than the table's count are held
//	learn-bard-spell/<spell>           prepare a spell of a level the Bard has slots for while fewer than the table's count are held
//	swap-bard-cantrip/<old>/<new>      replace one cantrip, once for each Bard level
//	swap-bard-spell/<old>/<new>        replace one prepared spell, once for each Bard level
//	learn-discovery/<spell>       College of Lore level 6: choose a Magical Discoveries spell while fewer than two are held
//	swap-discovery/<old>/<new>    replace one Magical Discoveries spell, once for each Bard level
//
// A Bard has no whole-list rewrite after a rest: the Prepared Spells column
// grows with level and a level gain allows one replacement of each kind. A
// spell another feature always prepares (Magical Discoveries, Words of
// Creation) is never learned, replaced or counted by the first four entries.
//
// From Bard level 10, Magical Secrets lets a leveled spell on the Cleric,
// Druid or Wizard list fill a slot that the Prepared Spells column opened at
// level 10 or later, or replace any prepared spell. Edda reads "new prepared
// spells" as the slots above the level 9 count of 14.
const (
	// ChooseBard is the Bard's spell choice action.
	ChooseBard = "bard-choice"

	bardChoiceSource = bardSpellcastingSource
)

// BardChoice is what one confirmed Bard choice changed.
type BardChoice struct {
	Entry   string   `json:"entry"`
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
}

// ComposedBardEntry reports an entry shaped like a Bard choice, which the
// player composes rather than picks from a menu.
func ComposedBardEntry(entry string) bool {
	verb, _, ok := strings.Cut(entry, "/")
	return ok && slices.Contains([]string{"learn-bard-cantrip", "learn-bard-spell", "swap-bard-cantrip", "swap-bard-spell", "learn-discovery", "swap-discovery"}, verb)
}

// bardHeld counts the cantrips and leveled spells a Bard chose itself: the
// always-prepared spells are in neither count.
func bardHeld(spells, always []string, level int) (cantrips, leveled int) {
	for _, id := range spells {
		if slices.Contains(always, id) {
			continue
		}
		if spellLevel, ok := bardSpellLevel(id, level); ok && spellLevel == 0 {
			cantrips++
		} else {
			leveled++
		}
	}
	return cantrips, leveled
}

// bardChoosable reports a spell a Bard may prepare now: a cohort spell the
// Bard can hold (bardSpellLevel) that no feature always prepares, of the
// asked kind and of a level the Bard has slots for. A spell from another
// class's list is a new preparation only into a slot the table opened at level
// 10 or later; held counts the leveled spells prepared now.
func bardChoosable(id string, level int, always []string, cantrip, replacing bool, held int) error {
	spellLevel, ok := bardSpellLevel(id, level)
	if _, cohort := CohortSpellByID(id); !cohort || !ok {
		if _, other := otherListLevel(id); other && level < MagicalSecretsLevel {
			return fmt.Errorf("%s is not a Bard spell; Magical Secrets comes at Bard level %d.", id, MagicalSecretsLevel)
		}
		return fmt.Errorf("%s is not a Bard spell the fixture can cast.", id)
	}
	if slices.Contains(always, id) {
		return fmt.Errorf("%s is always prepared by another feature.", id)
	}
	if cantrip != (spellLevel == 0) {
		if cantrip {
			return fmt.Errorf("%s is not a cantrip.", id)
		}
		return fmt.Errorf("%s is a cantrip.", id)
	}
	if spellLevel > 0 && FullCasterSlots(level)[spellLevel-1] == 0 {
		return fmt.Errorf("You have no spell slot of level %d for %s.", spellLevel, id)
	}
	if _, bard := BardListSpell(id); !bard && !replacing && held < BardPreparedCount(MagicalSecretsLevel-1) {
		return fmt.Errorf("Magical Secrets gives %s only to a prepared spell the table added at Bard level %d or later; it is not on the Bard list.", id, MagicalSecretsLevel)
	}
	return nil
}

// discoveryChoosable reports a spell a College of Lore Bard may take as a
// Magical Discoveries spell: a cohort cantrip or spell of a level it has slots
// for on the Cleric, Druid or Wizard list, held no other way.
func discoveryChoosable(b *Build, id string, level int) error {
	spellLevel, ok := otherListLevel(id)
	if _, cohort := CohortSpellByID(id); !cohort || !ok {
		return fmt.Errorf("%s is not a Cleric, Druid or Wizard spell the fixture can cast.", id)
	}
	if spellLevel > 0 && FullCasterSlots(level)[spellLevel-1] == 0 {
		return fmt.Errorf("You have no spell slot of level %d for %s.", spellLevel, id)
	}
	if slices.Contains(b.Casting.SpellCohort.Spells, id) || slices.Contains(b.Features.Discoveries, id) {
		return fmt.Errorf("You already have %s prepared.", id)
	}
	return nil
}

// ApplyBardChoice applies one Bard choice to a copy of b and returns the copy
// and what changed. A new choice must be on the printed Bard list (or, from
// level 10, a list Magical Secrets adds), within the table's counts; each
// replacement happens once for each Bard level.
func ApplyBardChoice(b *Build, level int, entry string) (*Build, *BardChoice, error) {
	if !isBardCaster(b) || level < 1 || level > 20 {
		return nil, nil, fmt.Errorf("Bard choices need the isolated Bard with the cast entitlement.")
	}
	verb, rest, _ := strings.Cut(entry, "/")
	parts := strings.Split(rest, "/")
	swap := strings.HasPrefix(verb, "swap-")
	if !ComposedBardEntry(entry) || slices.Contains(parts, "") || swap != (len(parts) == 2) || (!swap && len(parts) != 1) {
		return nil, nil, fmt.Errorf("A Bard choice is learn-bard-cantrip/…, learn-bard-spell/…, learn-discovery/…, swap-bard-cantrip/old/new, swap-bard-spell/old/new or swap-discovery/old/new.")
	}
	next := cloneWarlockBuild(b)
	f, held := next.Features, &next.Casting.SpellCohort.Spells
	always := bardAlwaysPrepared(b, level)
	cantrips, leveled := bardHeld(*held, always, level)
	choice := &BardChoice{Entry: entry, Added: []string{}, Removed: []string{}}
	switch verb {
	case "learn-bard-cantrip":
		if cantrips >= BardCantrips(level) {
			return nil, nil, fmt.Errorf("You already know %d cantrips, the most your level allows.", cantrips)
		}
		if err := bardChoosable(parts[0], level, always, true, false, leveled); err != nil {
			return nil, nil, err
		}
		if slices.Contains(*held, parts[0]) {
			return nil, nil, fmt.Errorf("You already know %s.", parts[0])
		}
		*held = append(*held, parts[0])
		choice.Added = append(choice.Added, parts[0])
	case "learn-bard-spell":
		if leveled >= BardPreparedCount(level) {
			return nil, nil, fmt.Errorf("You already prepare %d spells, the most your level allows; replace one when you gain a Bard level.", leveled)
		}
		if err := bardChoosable(parts[0], level, always, false, false, leveled); err != nil {
			return nil, nil, err
		}
		if slices.Contains(*held, parts[0]) {
			return nil, nil, fmt.Errorf("You already prepare %s.", parts[0])
		}
		*held = append(*held, parts[0])
		choice.Added = append(choice.Added, parts[0])
	case "swap-bard-cantrip", "swap-bard-spell":
		old, add := parts[0], parts[1]
		cantrip := verb == "swap-bard-cantrip"
		replaced := &f.BardSpellReplacedAt
		if cantrip {
			replaced = &f.BardCantripReplacedAt
		}
		i := slices.Index(*held, old)
		switch {
		case old == add:
			return nil, nil, fmt.Errorf("Replace %s with a different spell.", old)
		case *replaced >= level:
			return nil, nil, fmt.Errorf("You already replaced a %s at Bard level %d.", map[bool]string{true: "cantrip", false: "prepared spell"}[cantrip], level)
		case i < 0 || slices.Contains(always, old):
			return nil, nil, fmt.Errorf("You don't prepare %q.", old)
		case slices.Contains(*held, add):
			return nil, nil, fmt.Errorf("You already prepare %s.", add)
		}
		if spellLevel, ok := bardSpellLevel(old, level); !ok || (spellLevel == 0) != cantrip {
			return nil, nil, fmt.Errorf("%s is not a %s.", old, map[bool]string{true: "cantrip", false: "prepared spell"}[cantrip])
		}
		if err := bardChoosable(add, level, always, cantrip, true, leveled); err != nil {
			return nil, nil, err
		}
		(*held)[i] = add
		*replaced = level
		choice.Added, choice.Removed = append(choice.Added, add), append(choice.Removed, old)
	case "learn-discovery", "swap-discovery":
		if f.Subclass != CollegeOfLore || level < MagicalDiscoveriesLevel {
			return nil, nil, fmt.Errorf("Magical Discoveries is a College of Lore Bard's level %d feature.", MagicalDiscoveriesLevel)
		}
		if verb == "learn-discovery" {
			if len(f.Discoveries) >= MagicalDiscoveriesCount {
				return nil, nil, fmt.Errorf("You already have both Magical Discoveries spells; replace one when you gain a Bard level.")
			}
			if err := discoveryChoosable(next, parts[0], level); err != nil {
				return nil, nil, err
			}
			f.Discoveries = append(f.Discoveries, parts[0])
			choice.Added = append(choice.Added, parts[0])
			break
		}
		old, add := parts[0], parts[1]
		i := slices.Index(f.Discoveries, old)
		switch {
		case old == add:
			return nil, nil, fmt.Errorf("Replace %s with a different spell.", old)
		case f.BardDiscoveryReplacedAt >= level:
			return nil, nil, fmt.Errorf("You already replaced a Magical Discoveries spell at Bard level %d.", level)
		case i < 0:
			return nil, nil, fmt.Errorf("%s is not one of your Magical Discoveries spells.", old)
		}
		if err := discoveryChoosable(next, add, level); err != nil {
			return nil, nil, err
		}
		f.Discoveries[i] = add
		f.BardDiscoveryReplacedAt = level
		choice.Added, choice.Removed = append(choice.Added, add), append(choice.Removed, old)
	}
	if err := validateBardCasting(next, level); err != nil {
		return nil, nil, fmt.Errorf("That choice leaves the Bard's spells unreadable: %w", err)
	}
	return next, choice, nil
}

// ResolveBardChoice describes the Bard choice an entry names. It writes
// nothing; the returned build is what the confirmation saves.
func ResolveBardChoice(b *Build, sheet *CharacterSheet, entry string) (*CreationChoiceReceipt, *Build, error) {
	level := BardLevel(sheet)
	if !IsClassFeatureFixture(sheet) || level < 1 {
		return nil, nil, fmt.Errorf("Bard choices need the isolated Bard.")
	}
	next, choice, err := ApplyBardChoice(b, level, entry)
	if err != nil {
		return nil, nil, err
	}
	reason := fmt.Sprintf("Bard choice %s", entry)
	switch {
	case len(choice.Added) > 0 && len(choice.Removed) > 0:
		reason += fmt.Sprintf(" adds %s and removes %s.", strings.Join(choice.Added, ", "), strings.Join(choice.Removed, ", "))
	default:
		reason += fmt.Sprintf(" adds %s.", strings.Join(choice.Added, ", "))
	}
	sources := []string{bardChoiceSource}
	if verb, _, _ := strings.Cut(entry, "/"); strings.HasSuffix(verb, "discovery") {
		sources = append(sources, magicalDiscoveriesSource)
	} else if slices.ContainsFunc(choice.Added, func(id string) bool { _, bard := BardListSpell(id); return !bard }) {
		sources = append(sources, magicalSecretsSource)
	}
	reason += " The always-prepared spells and other sources' spells are unchanged."
	return &CreationChoiceReceipt{RulesVersion: "srd-5.2.1", Kind: ChooseBard, Class: "bard", ClassLevel: level, Choice: entry, Name: "Bard choice", SourceIDs: sources, Reason: reason, Bard: choice}, next, nil
}
