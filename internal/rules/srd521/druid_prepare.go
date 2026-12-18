package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Choosing and changing a Druid's spells (SRD 5.2.1 PDF pp. 41-45; adapted,
// see Attribution), on the isolated class feature Druid with the cast
// entitlement. The `druid-choice` action changes the saved prepared spells
// through the same preview, confirmation and receipt as the other
// [creation choices](../../../docs/creation-choices.md) and the [Druid features](../../../docs/druid-features.md). Its entry is one of:
//
//	learn-druid-cantrip/<spell>      prepare a Druid cantrip while fewer than the table's count are held
//	learn-druid-spell/<spell>        prepare a Druid spell of a level the Druid has slots for while fewer than the table's count are held
//	swap-druid-cantrip/<old>/<new>   replace one cantrip, once for each Druid level
//	prepare-druid-spells/<a>,<b>,…   replace the whole list of prepared leveled spells, once for each completed Long Rest
//
// A Circle of the Land spell is always prepared: it is never learned, replaced or
// counted. A Magician's Primal Order (features.primal_order) adds one cantrip to
// the table's count.
const (
	// ChooseDruid is the Druid's spell choice action.
	ChooseDruid = "druid-choice"

	druidChoiceSource = druidSpellcastingSource
)

// DruidChoice is what one confirmed Druid choice changed.
type DruidChoice struct {
	Entry   string   `json:"entry"`
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
}

// ComposedDruidEntry reports an entry shaped like a Druid choice, which the
// player composes rather than picks from a menu.
func ComposedDruidEntry(entry string) bool {
	verb, _, ok := strings.Cut(entry, "/")
	return ok && slices.Contains([]string{"learn-druid-cantrip", "learn-druid-spell", "swap-druid-cantrip", "prepare-druid-spells"}, verb)
}

// druidHeld counts the prepared cantrips and leveled spells a Druid chose
// itself: the always-prepared class-feature spells are in neither count.
func druidHeld(spells, circle []string) (cantrips, leveled int) {
	for _, id := range spells {
		if slices.Contains(circle, id) {
			continue
		}
		if listed, ok := DruidListSpell(id); ok && listed.Level == 0 {
			cantrips++
		} else {
			leveled++
		}
	}
	return cantrips, leveled
}

// druidChoosable reports a spell a Druid may prepare now: a cohort spell on
// the printed list that is not always prepared already, and a leveled one of a
// level the Druid has slots for.
func druidChoosable(id string, level int, circle []string, cantrip bool) error {
	listed, onList := DruidListSpell(id)
	if _, cohort := CohortSpellByID(id); !cohort || !onList {
		return fmt.Errorf("%s is not a Druid spell the fixture can cast.", id)
	}
	if slices.Contains(circle, id) {
		if id == SpeakWithAnimalsSpell {
			return fmt.Errorf("Speak with Animals is always prepared by Druidic.")
		}
		return fmt.Errorf("%s is always prepared by your circle.", listed.Name)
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

// ApplyDruidChoice applies one Druid choice to a copy of b and returns the
// copy and what changed. A new choice must be on the printed Druid list,
// within the table's counts; a cantrip is replaced once for each Druid level
// and the prepared spells once for each completed Long Rest.
func ApplyDruidChoice(b *Build, level int, entry string) (*Build, *DruidChoice, error) {
	if !isDruidCaster(b) || level < 1 || level > 20 {
		return nil, nil, fmt.Errorf("Druid choices need the isolated Druid with the cast entitlement.")
	}
	verb, rest, _ := strings.Cut(entry, "/")
	parts := strings.Split(rest, "/")
	if !ComposedDruidEntry(entry) || slices.Contains(parts, "") || (verb == "swap-druid-cantrip") != (len(parts) == 2) || (verb != "swap-druid-cantrip" && len(parts) != 1) {
		return nil, nil, fmt.Errorf("A Druid choice is learn-druid-cantrip/…, learn-druid-spell/…, swap-druid-cantrip/old/new or prepare-druid-spells/a,b,….")
	}
	next := cloneWarlockBuild(b)
	f, held := next.Features, &next.Casting.SpellCohort.Spells
	circle := druidPreparedGrants(b, level)
	cantrips, leveled := druidHeld(*held, circle)
	choice := &DruidChoice{Entry: entry, Added: []string{}, Removed: []string{}}
	switch verb {
	case "learn-druid-cantrip":
		if cantrips >= DruidCantrips(level)+druidExtraCantrips(b) {
			return nil, nil, fmt.Errorf("You already prepare %d cantrips, the most your level allows.", cantrips)
		}
		if err := druidChoosable(parts[0], level, circle, true); err != nil {
			return nil, nil, err
		}
		if slices.Contains(*held, parts[0]) {
			return nil, nil, fmt.Errorf("You already prepare %s.", parts[0])
		}
		*held = append(*held, parts[0])
		choice.Added = append(choice.Added, parts[0])
	case "learn-druid-spell":
		if leveled >= DruidPreparedCount(level) {
			return nil, nil, fmt.Errorf("You already prepare %d spells, the most your level allows; replace them after a Long Rest.", leveled)
		}
		if err := druidChoosable(parts[0], level, circle, false); err != nil {
			return nil, nil, err
		}
		if slices.Contains(*held, parts[0]) {
			return nil, nil, fmt.Errorf("You already prepare %s.", parts[0])
		}
		*held = append(*held, parts[0])
		choice.Added = append(choice.Added, parts[0])
	case "swap-druid-cantrip":
		old, add := parts[0], parts[1]
		i := slices.Index(*held, old)
		switch {
		case old == add:
			return nil, nil, fmt.Errorf("Replace %s with a different cantrip.", old)
		case f.DruidCantripReplacedAt >= level:
			return nil, nil, fmt.Errorf("You already replaced a cantrip at Druid level %d.", level)
		case i < 0 || slices.Contains(circle, old):
			return nil, nil, fmt.Errorf("You don't prepare the cantrip %q.", old)
		case slices.Contains(*held, add):
			return nil, nil, fmt.Errorf("You already prepare %s.", add)
		}
		if listed, ok := DruidListSpell(old); !ok || listed.Level != 0 {
			return nil, nil, fmt.Errorf("%s is not a cantrip.", old)
		}
		if err := druidChoosable(add, level, circle, true); err != nil {
			return nil, nil, err
		}
		(*held)[i] = add
		f.DruidCantripReplacedAt = level
		choice.Added, choice.Removed = append(choice.Added, add), append(choice.Removed, old)
	case "prepare-druid-spells":
		if f.LastLongRest == nil || (f.DruidPreparedRest != nil && *f.DruidPreparedRest >= *f.LastLongRest) {
			return nil, nil, fmt.Errorf("You change your prepared spells only after a Long Rest you have finished and not yet prepared for.")
		}
		list := strings.Split(rest, ",")
		if len(list) > DruidPreparedCount(level) || slices.Contains(list, "") {
			return nil, nil, fmt.Errorf("You prepare at most %d spells at level %d.", DruidPreparedCount(level), level)
		}
		for i, id := range list {
			if slices.Contains(list[:i], id) {
				return nil, nil, fmt.Errorf("You can't prepare %s twice.", id)
			}
			if err := druidChoosable(id, level, circle, false); err != nil {
				return nil, nil, err
			}
		}
		var kept []string
		for _, id := range *held {
			if listed, ok := DruidListSpell(id); slices.Contains(circle, id) || (ok && listed.Level == 0) {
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
		f.DruidPreparedRest = &at
	}
	if err := validateDruidCasting(next, level); err != nil {
		return nil, nil, fmt.Errorf("That choice leaves the Druid's spells unreadable: %w", err)
	}
	return next, choice, nil
}

// ResolveDruidChoice describes the Druid choice an entry names. It writes
// nothing; the returned build is what the confirmation saves.
func ResolveDruidChoice(b *Build, sheet *CharacterSheet, entry string) (*CreationChoiceReceipt, *Build, error) {
	level := DruidLevel(sheet)
	if !IsClassFeatureFixture(sheet) || level < 1 {
		return nil, nil, fmt.Errorf("Druid choices need the isolated Druid.")
	}
	next, choice, err := ApplyDruidChoice(b, level, entry)
	if err != nil {
		return nil, nil, err
	}
	reason := fmt.Sprintf("Druid choice %s", entry)
	switch {
	case len(choice.Added) > 0 && len(choice.Removed) > 0:
		reason += fmt.Sprintf(" adds %s and removes %s.", strings.Join(choice.Added, ", "), strings.Join(choice.Removed, ", "))
	case len(choice.Added) > 0:
		reason += fmt.Sprintf(" adds %s.", strings.Join(choice.Added, ", "))
	default:
		reason += fmt.Sprintf(" removes %s.", strings.Join(choice.Removed, ", "))
	}
	reason += " The always-prepared Circle spells and other sources' spells are unchanged."
	return &CreationChoiceReceipt{RulesVersion: "srd-5.2.1", Kind: ChooseDruid, Class: "druid", ClassLevel: level, Choice: entry, Name: "Druid choice", SourceIDs: []string{druidChoiceSource}, Reason: reason, Druid: choice}, next, nil
}

// validateDruidPreparation checks the Druid's replacement record: only a
// Druid has one, never later than its level, and a prepared-spell change
// follows a completed Long Rest.
func validateDruidPreparation(b *Build, level int) error {
	f := b.Features
	if b.Class != "druid" {
		if f.DruidCantripReplacedAt != 0 || f.DruidPreparedRest != nil || f.PrimalOrder != "" {
			return fmt.Errorf("invalid class feature fixture resources")
		}
		return nil
	}
	if f.PrimalOrder != "" && f.PrimalOrder != PrimalOrderMagician && f.PrimalOrder != PrimalOrderWarden {
		return fmt.Errorf("the Primal Order is Magician or Warden")
	}
	if f.DruidCantripReplacedAt < 0 || f.DruidCantripReplacedAt > level || (f.DruidPreparedRest != nil && (f.LastLongRest == nil || *f.DruidPreparedRest < 0 || *f.DruidPreparedRest > *f.LastLongRest)) {
		return fmt.Errorf("invalid Druid preparation record")
	}
	return nil
}
