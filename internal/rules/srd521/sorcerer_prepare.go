package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Choosing and changing a Sorcerer's spells (SRD 5.2.1 PDF pp. 64-65; adapted,
// see Attribution), on the isolated class feature Sorcerer with the cast
// entitlement. The `sorcerer-choice` action changes the saved prepared spells
// through the same preview, confirmation and receipt as the other
// [creation choices](../../../docs/creation-choices.md). Its entry is one of:
//
//	learn-sorcerer-cantrip/<spell>        know a Sorcerer cantrip while fewer than the table's count are held
//	learn-sorcerer-spell/<spell>          prepare a Sorcerer spell of a level the Sorcerer has slots for while fewer than the table's count are held
//	swap-sorcerer-cantrip/<old>/<new>     replace one cantrip, once for each Sorcerer level
//	swap-sorcerer-spell/<old>/<new>       replace one prepared spell, once for each Sorcerer level
//	learn-metamagic/<option>/<option>     choose the two Metamagic options the level gives (2, 10 or 17)
//
// A Sorcerer has no rewrite after a rest: the Prepared Spells column grows with
// level and each Sorcerer level gained allows one replacement of each kind. A
// Draconic Sorcerer's Draconic Spells are always prepared: they count as
// Sorcerer spells, but they are never learned, replaced or counted by the
// four entries above.
const (
	// ChooseSorcerer is the Sorcerer's spell choice action.
	ChooseSorcerer = "sorcerer-choice"

	sorcererChoiceSource = sorcererSpellcastingSource

	// learnMetamagic chooses the two Metamagic options a level gives.
	learnMetamagic = "learn-metamagic"
)

// draconicSpells are the spells a Draconic Sorcerer always has prepared from
// each Sorcerer level (PDF p. 70).
var draconicSpells = []struct {
	level  int
	spells []string
}{
	{3, []string{"alter-self", ChromaticOrbSpell, "command", "dragons-breath"}},
	{5, []string{"fear", FlySpell}},
	{7, []string{"arcane-eye", CharmMonsterSpell}},
	{9, []string{"legend-lore", "summon-dragon"}},
}

// sorcererAlwaysPrepared is the Draconic Spells the Sorcerer has at this
// class level: always prepared, outside the prepared count. Only a Draconic
// Sorcerer whose class level reaches the feature has any.
func sorcererAlwaysPrepared(b *Build, level int) []string {
	if b == nil || b.Class != "sorcerer" || b.Features == nil || !hasDraconicFeature(level, b.Features.Subclass, "draconic-spells") {
		return nil
	}
	var out []string
	for _, row := range draconicSpells {
		if level >= row.level {
			out = append(out, row.spells...)
		}
	}
	return out
}

// SorcererChoice is what one confirmed Sorcerer choice changed.
type SorcererChoice struct {
	Entry   string   `json:"entry"`
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
}

// ComposedSorcererEntry reports an entry shaped like a Sorcerer choice, which
// the player composes rather than picks from a menu.
func ComposedSorcererEntry(entry string) bool {
	verb, _, ok := strings.Cut(entry, "/")
	return ok && slices.Contains([]string{"learn-sorcerer-cantrip", "learn-sorcerer-spell", "swap-sorcerer-cantrip", "swap-sorcerer-spell", learnMetamagic}, verb)
}

// isSorcererCaster reports a class feature Sorcerer with the cast entitlement.
func isSorcererCaster(b *Build) bool { return isArcaneCaster(b) && b.Class == "sorcerer" }

// SorcererLevel is the Sorcerer's class level, or 0 for any other sheet.
func SorcererLevel(sheet *CharacterSheet) int { return fixtureClassLevel(sheet, "sorcerer") }

// SorcererPreparedCount is the Prepared Spells column at a Sorcerer level.
func SorcererPreparedCount(level int) int { return sorcererPrepared[level-1] }

// sorcererHeld counts the cantrips and leveled spells a Sorcerer chose
// itself: Draconic Spells are in neither count.
func sorcererHeld(spells, always []string) (cantrips, leveled int) {
	for _, id := range spells {
		if slices.Contains(always, id) {
			continue
		}
		if listed, ok := SorcererListSpell(id); ok && listed.Level == 0 {
			cantrips++
		} else {
			leveled++
		}
	}
	return cantrips, leveled
}

// sorcererChoosable reports a spell a Sorcerer may choose now: a cohort spell
// on the printed Sorcerer list that no feature always prepares, of the asked
// kind, and a leveled one of a level the Sorcerer has slots for.
func sorcererChoosable(id string, level int, always []string, cantrip bool) error {
	listed, onList := SorcererListSpell(id)
	if _, cohort := CohortSpellByID(id); !cohort || !onList {
		return fmt.Errorf("%s is not a Sorcerer spell the fixture can cast.", id)
	}
	if slices.Contains(always, id) {
		return fmt.Errorf("%s is always prepared by Draconic Spells.", listed.Name)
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

// ApplySorcererChoice applies one Sorcerer choice to a copy of b and returns
// the copy and what changed. A new choice must be on the printed Sorcerer list
// within the table's counts; each replacement happens once for each Sorcerer
// level, so a Long Rest alone never allows one.
func ApplySorcererChoice(b *Build, level int, entry string) (*Build, *SorcererChoice, error) {
	if !isSorcererCaster(b) || level < 1 || level > 20 {
		return nil, nil, fmt.Errorf("Sorcerer choices need the isolated Sorcerer with the cast entitlement.")
	}
	verb, rest, _ := strings.Cut(entry, "/")
	parts := strings.Split(rest, "/")
	pair := strings.HasPrefix(verb, "swap-") || verb == learnMetamagic
	if !ComposedSorcererEntry(entry) || slices.Contains(parts, "") || pair != (len(parts) == 2) || (!pair && len(parts) != 1) {
		return nil, nil, fmt.Errorf("A Sorcerer choice is learn-sorcerer-cantrip/…, learn-sorcerer-spell/…, swap-sorcerer-cantrip/old/new, swap-sorcerer-spell/old/new or learn-metamagic/option/option.")
	}
	next := cloneWarlockBuild(b)
	if verb == learnMetamagic {
		if err := ChooseMetamagic(next, level, parts); err != nil {
			return nil, nil, fmt.Errorf("Metamagic: %w.", err)
		}
		return next, &SorcererChoice{Entry: entry, Added: parts, Removed: []string{}}, nil
	}
	f, held := next.Features, &next.Casting.SpellCohort.Spells
	always := sorcererAlwaysPrepared(b, level)
	cantrips, leveled := sorcererHeld(*held, always)
	choice := &SorcererChoice{Entry: entry, Added: []string{}, Removed: []string{}}
	switch verb {
	case "learn-sorcerer-cantrip":
		if cantrips >= sorcererCantrips(level) {
			return nil, nil, fmt.Errorf("You already know %d cantrips, the most your level allows.", cantrips)
		}
		if err := sorcererChoosable(parts[0], level, always, true); err != nil {
			return nil, nil, err
		}
		if slices.Contains(*held, parts[0]) {
			return nil, nil, fmt.Errorf("You already know %s.", parts[0])
		}
		*held = append(*held, parts[0])
		choice.Added = append(choice.Added, parts[0])
	case "learn-sorcerer-spell":
		if leveled >= SorcererPreparedCount(level) {
			return nil, nil, fmt.Errorf("You already prepare %d spells, the most your level allows; replace one when you gain a Sorcerer level.", leveled)
		}
		if err := sorcererChoosable(parts[0], level, always, false); err != nil {
			return nil, nil, err
		}
		if slices.Contains(*held, parts[0]) {
			return nil, nil, fmt.Errorf("You already prepare %s.", parts[0])
		}
		*held = append(*held, parts[0])
		choice.Added = append(choice.Added, parts[0])
	default:
		old, add := parts[0], parts[1]
		cantrip := verb == "swap-sorcerer-cantrip"
		replaced, kind := &f.SorcererSpellReplacedAt, "prepared spell"
		if cantrip {
			replaced, kind = &f.SorcererCantripReplacedAt, "cantrip"
		}
		i := slices.Index(*held, old)
		switch {
		case old == add:
			return nil, nil, fmt.Errorf("Replace %s with a different spell.", old)
		case *replaced >= level:
			return nil, nil, fmt.Errorf("You already replaced a %s at Sorcerer level %d.", kind, level)
		case i < 0 || slices.Contains(always, old):
			return nil, nil, fmt.Errorf("You don't prepare %q.", old)
		case slices.Contains(*held, add):
			return nil, nil, fmt.Errorf("You already prepare %s.", add)
		}
		if listed, ok := SorcererListSpell(old); !ok || (listed.Level == 0) != cantrip {
			return nil, nil, fmt.Errorf("%s is not a %s.", old, kind)
		}
		if err := sorcererChoosable(add, level, always, cantrip); err != nil {
			return nil, nil, err
		}
		(*held)[i] = add
		*replaced = level
		choice.Added, choice.Removed = append(choice.Added, add), append(choice.Removed, old)
	}
	if err := validateArcaneCasting(next, level); err != nil {
		return nil, nil, fmt.Errorf("That choice leaves the Sorcerer's spells unreadable: %w", err)
	}
	return next, choice, nil
}

// ResolveSorcererChoice describes the Sorcerer choice an entry names. It
// writes nothing; the returned build is what the confirmation saves.
func ResolveSorcererChoice(b *Build, sheet *CharacterSheet, entry string) (*CreationChoiceReceipt, *Build, error) {
	level := SorcererLevel(sheet)
	if !IsClassFeatureFixture(sheet) || level < 1 {
		return nil, nil, fmt.Errorf("Sorcerer choices need the isolated Sorcerer.")
	}
	next, choice, err := ApplySorcererChoice(b, level, entry)
	if err != nil {
		return nil, nil, err
	}
	reason := fmt.Sprintf("Sorcerer choice %s", entry)
	if len(choice.Removed) > 0 {
		reason += fmt.Sprintf(" adds %s and removes %s.", strings.Join(choice.Added, ", "), strings.Join(choice.Removed, ", "))
	} else {
		reason += fmt.Sprintf(" adds %s.", strings.Join(choice.Added, ", "))
	}
	sources := []string{sorcererChoiceSource}
	if strings.HasPrefix(entry, learnMetamagic+"/") {
		reason = fmt.Sprintf("Sorcerer choice %s adds the Metamagic options %s.", entry, strings.Join(choice.Added, ", "))
		sources = []string{metamagicSource}
	} else {
		reason += " The always-prepared Draconic Spells and other sources' spells are unchanged."
	}
	return &CreationChoiceReceipt{RulesVersion: "srd-5.2.1", Kind: ChooseSorcerer, Class: "sorcerer", ClassLevel: level, Choice: entry, Name: "Sorcerer choice", SourceIDs: sources, Reason: reason, Sorcerer: choice}, next, nil
}
