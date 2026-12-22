package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Choosing and changing a Cleric's spells (SRD 5.2.1 PDF pp. 36-37; adapted,
// see Attribution), on the isolated class feature Cleric with the cast
// entitlement. The `cleric-choice` action changes the saved prepared spells
// through the same preview, confirmation and receipt as the other
// [creation choices](../../../docs/creation-choices.md). Its entry is one of:
//
//	learn-cantrip/<spell>      prepare a Cleric cantrip while fewer than the table's count are held
//	learn-spell/<spell>        prepare a Cleric spell of a level the Cleric has slots for while fewer than the table's count are held
//	swap-cantrip/<old>/<new>   replace one cantrip, once for each Cleric level
//	prepare-spells/<a>,<b>,…   replace the whole list of prepared leveled spells, once for each completed Long Rest
//
// A Life Domain spell is always prepared: it is never learned, replaced or
// counted. The Cleric's Divine Order (Thaumaturge's extra cantrip) is not
// recorded on the fixture, so the cantrip count is the table's.
const (
	// ChooseCleric is the Cleric's spell choice action.
	ChooseCleric = "cleric-choice"

	clericChoiceSource = clericSpellcastingSrc
)

// ClericChoice is what one confirmed Cleric choice changed.
type ClericChoice struct {
	Entry   string   `json:"entry"`
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
}

// ComposedClericEntry reports an entry shaped like a Cleric choice, which the
// player composes rather than picks from a menu.
func ComposedClericEntry(entry string) bool {
	verb, _, ok := strings.Cut(entry, "/")
	return ok && slices.Contains([]string{"learn-cantrip", "learn-spell", "swap-cantrip", "prepare-spells"}, verb)
}

// clericHeld counts the prepared cantrips and leveled spells a Cleric chose
// itself: the always-prepared domain spells are in neither count.
func clericHeld(spells, domain []string) (cantrips, leveled int) {
	for _, id := range spells {
		if slices.Contains(domain, id) {
			continue
		}
		if listed, ok := ClericListSpell(id); ok && listed.Level == 0 {
			cantrips++
		} else {
			leveled++
		}
	}
	return cantrips, leveled
}

// clericChoosable reports a spell a Cleric may prepare now: a cohort spell,
// Bless or Sanctuary (which can be scribed) on the printed list that is not always
// prepared already, and a leveled one of a level the Cleric has slots for.
func clericChoosable(id string, level int, domain []string, cantrip bool) error {
	listed, onList := ClericListSpell(id)
	if _, cohort := CohortSpellByID(id); (!cohort && id != SanctuarySpell && id != BlessSpell) || !onList {
		return fmt.Errorf("%s is not a Cleric spell the fixture can cast.", id)
	}
	if slices.Contains(domain, id) {
		return fmt.Errorf("%s is always prepared by your domain.", listed.Name)
	}
	if cantrip != (listed.Level == 0) {
		if cantrip {
			return fmt.Errorf("%s is not a cantrip.", listed.Name)
		}
		return fmt.Errorf("%s is a cantrip.", listed.Name)
	}
	if listed.Level > 0 && FullCasterSlots(level)[listed.Level-1] == 0 {
		return fmt.Errorf("You have no spell slot of level %d for %s.", listed.Level, listed.Name)
	}
	return nil
}

// ApplyClericChoice applies one Cleric choice to a copy of b and returns the
// copy and what changed. A new choice must be on the printed Cleric list,
// within the table's counts; a cantrip is replaced once for each Cleric level
// and the prepared spells once for each completed Long Rest.
func ApplyClericChoice(b *Build, level int, entry string) (*Build, *ClericChoice, error) {
	if !isClericCaster(b) || level < 1 || level > 20 {
		return nil, nil, fmt.Errorf("Cleric choices need the isolated Cleric with the cast entitlement.")
	}
	verb, rest, _ := strings.Cut(entry, "/")
	parts := strings.Split(rest, "/")
	if !ComposedClericEntry(entry) || slices.Contains(parts, "") || (verb == "swap-cantrip") != (len(parts) == 2) || (verb != "swap-cantrip" && len(parts) != 1) {
		return nil, nil, fmt.Errorf("A Cleric choice is learn-cantrip/…, learn-spell/…, swap-cantrip/old/new or prepare-spells/a,b,….")
	}
	next := cloneWarlockBuild(b)
	f, held := next.Features, &next.Casting.SpellCohort.Spells
	domain := clericAlwaysPrepared(b, level)
	cantrips, leveled := clericHeld(*held, domain)
	choice := &ClericChoice{Entry: entry, Added: []string{}, Removed: []string{}}
	switch verb {
	case "learn-cantrip":
		if cantrips >= ClericCantrips(level)+clericExtraCantrips(b) {
			return nil, nil, fmt.Errorf("You already prepare %d cantrips, the most your level allows.", cantrips)
		}
		if err := clericChoosable(parts[0], level, domain, true); err != nil {
			return nil, nil, err
		}
		if slices.Contains(*held, parts[0]) {
			return nil, nil, fmt.Errorf("You already prepare %s.", parts[0])
		}
		*held = append(*held, parts[0])
		choice.Added = append(choice.Added, parts[0])
	case "learn-spell":
		if leveled >= ClericPreparedCount(level) {
			return nil, nil, fmt.Errorf("You already prepare %d spells, the most your level allows; replace them after a Long Rest.", leveled)
		}
		if err := clericChoosable(parts[0], level, domain, false); err != nil {
			return nil, nil, err
		}
		if slices.Contains(*held, parts[0]) {
			return nil, nil, fmt.Errorf("You already prepare %s.", parts[0])
		}
		*held = append(*held, parts[0])
		choice.Added = append(choice.Added, parts[0])
	case "swap-cantrip":
		old, add := parts[0], parts[1]
		i := slices.Index(*held, old)
		switch {
		case old == add:
			return nil, nil, fmt.Errorf("Replace %s with a different cantrip.", old)
		case f.ClericCantripReplacedAt >= level:
			return nil, nil, fmt.Errorf("You already replaced a cantrip at Cleric level %d.", level)
		case i < 0 || slices.Contains(domain, old):
			return nil, nil, fmt.Errorf("You don't prepare the cantrip %q.", old)
		case slices.Contains(*held, add):
			return nil, nil, fmt.Errorf("You already prepare %s.", add)
		}
		if listed, ok := ClericListSpell(old); !ok || listed.Level != 0 {
			return nil, nil, fmt.Errorf("%s is not a cantrip.", old)
		}
		if err := clericChoosable(add, level, domain, true); err != nil {
			return nil, nil, err
		}
		(*held)[i] = add
		f.ClericCantripReplacedAt = level
		choice.Added, choice.Removed = append(choice.Added, add), append(choice.Removed, old)
	case "prepare-spells":
		if f.LastLongRest == nil || (f.SpellsPreparedRest != nil && *f.SpellsPreparedRest >= *f.LastLongRest) {
			return nil, nil, fmt.Errorf("You change your prepared spells only after a Long Rest you have finished and not yet prepared for.")
		}
		list := strings.Split(rest, ",")
		if len(list) > ClericPreparedCount(level) || slices.Contains(list, "") {
			return nil, nil, fmt.Errorf("You prepare at most %d spells at level %d.", ClericPreparedCount(level), level)
		}
		for i, id := range list {
			if slices.Contains(list[:i], id) {
				return nil, nil, fmt.Errorf("You can't prepare %s twice.", id)
			}
			if err := clericChoosable(id, level, domain, false); err != nil {
				return nil, nil, err
			}
		}
		var kept []string
		for _, id := range *held {
			if listed, ok := ClericListSpell(id); slices.Contains(domain, id) || (ok && listed.Level == 0) {
				kept = append(kept, id)
			} else if !slices.Contains(list, id) {
				choice.Removed = append(choice.Removed, id)
			}
		}
		for _, id := range list {
			if !slices.Contains(*held, id) {
				choice.Added = append(choice.Added, id)
			}
		}
		if len(choice.Added) == 0 && len(choice.Removed) == 0 {
			return nil, nil, fmt.Errorf("That is the list you already prepare.")
		}
		*held = slices.Concat(kept, list)
		at := *f.LastLongRest
		f.SpellsPreparedRest = &at
	}
	if err := validateClericCasting(next, level); err != nil {
		return nil, nil, fmt.Errorf("That choice leaves the Cleric's spells unreadable: %w", err)
	}
	return next, choice, nil
}

// ResolveClericChoice describes the Cleric choice an entry names. It writes
// nothing; the returned build is what the confirmation saves.
func ResolveClericChoice(b *Build, sheet *CharacterSheet, entry string) (*CreationChoiceReceipt, *Build, error) {
	level := ClericLevel(sheet)
	if !IsClassFeatureFixture(sheet) || level < 1 {
		return nil, nil, fmt.Errorf("Cleric choices need the isolated Cleric.")
	}
	next, choice, err := ApplyClericChoice(b, level, entry)
	if err != nil {
		return nil, nil, err
	}
	reason := fmt.Sprintf("Cleric choice %s", entry)
	switch {
	case len(choice.Added) > 0 && len(choice.Removed) > 0:
		reason += fmt.Sprintf(" adds %s and removes %s.", strings.Join(choice.Added, ", "), strings.Join(choice.Removed, ", "))
	case len(choice.Added) > 0:
		reason += fmt.Sprintf(" adds %s.", strings.Join(choice.Added, ", "))
	default:
		reason += fmt.Sprintf(" removes %s.", strings.Join(choice.Removed, ", "))
	}
	reason += " The always-prepared domain spells and other sources' spells are unchanged."
	return &CreationChoiceReceipt{RulesVersion: "srd-5.2.1", Kind: ChooseCleric, Class: "cleric", ClassLevel: level, Choice: entry, Name: "Cleric choice", SourceIDs: []string{clericChoiceSource}, Reason: reason, Cleric: choice}, next, nil
}
