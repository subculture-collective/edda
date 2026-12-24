package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Resistance to a damage type (SRD 5.2.1 PDF pp. 5, 17 and 187; adapted, see
// Attribution). This is the one projection of it: a feature registers a named
// source and never halves damage itself. The damage of a resisted type is
// halved and rounded down, once for each instance of damage however many
// sources grant it, after every bonus, penalty and multiplier (a save for half
// is one of those). Vulnerability and Immunity are separate rules that Edda
// does not apply: a stored source that states anything else fails closed.
const (
	// ResistancesKey holds a creature's sources: in a character's stats or in
	// an NPC's properties. The model can write neither.
	ResistancesKey = "srd521_resistances"

	resistanceSource      = prefix + "damage/resistance-and-vulnerability"
	resistanceTermSource  = prefix + "rules-glossary/resistance"
	orderOfApplicationSrc = prefix + "damage/order-of-application"
)

const damageTypeNames = "acid bludgeoning cold fire force lightning necrotic piercing poison psychic radiant slashing thunder"

// ValidDamageType reports one of the source's thirteen damage types.
func ValidDamageType(damageType string) bool {
	return slices.Contains(strings.Fields(damageTypeNames), damageType)
}

// ResistanceSource is one named source of Resistance a creature holds. Origin
// says what grants it and Ends says what removes it; its owner removes it.
type ResistanceSource struct {
	ID         string `json:"id"`
	DamageType string `json:"damage_type"`
	Name       string `json:"name"`
	Origin     string `json:"origin"`
	Ends       string `json:"ends"`
}

// Validate requires an identity, a damage type, a name, an origin and an ending.
func (s ResistanceSource) Validate() error {
	if s.ID == "" || s.Name == "" || s.Origin == "" || s.Ends == "" || !ValidDamageType(s.DamageType) {
		return fmt.Errorf("a source of Resistance needs an ID, a damage type, a name, an origin and an ending")
	}
	return nil
}

func validateResistances(sources []ResistanceSource) error {
	for i, source := range sources {
		if err := source.Validate(); err != nil {
			return err
		}
		if slices.ContainsFunc(sources[:i], func(other ResistanceSource) bool { return other.ID == source.ID }) {
			return fmt.Errorf("sources of Resistance need distinct IDs")
		}
	}
	return nil
}

// DecodeResistances strictly reads a stored list of sources. Missing is none.
// An unknown field or an invalid source returns an error, so damage and
// actions fail closed instead of ignoring it.
func DecodeResistances(raw []byte) ([]ResistanceSource, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var sources []ResistanceSource
	if err := decoder.Decode(&sources); err != nil {
		return nil, fmt.Errorf("these damage Resistances are not covered by the supported rules; damage needs a GM ruling")
	}
	return sources, validateResistances(sources)
}

// CharacterResistances reads a character's sources from its stats.
func CharacterResistances(stats []byte) ([]ResistanceSource, error) {
	if len(stats) == 0 {
		return nil, nil
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, fmt.Errorf("character stats are unreadable")
	}
	return DecodeResistances(envelope[ResistancesKey])
}

// ResistanceChange registers a source, or with Remove ends the one with the
// same ID. Callers build it from a server-resolved result; it is never decoded
// from client input.
type ResistanceChange struct {
	Source ResistanceSource
	Remove bool
}

// ChangeResistances returns the list after change. Registering a source again
// unchanged and ending a source that is already gone change nothing. Another
// source under a used ID fails.
func ChangeResistances(sources []ResistanceSource, change ResistanceChange) ([]ResistanceSource, error) {
	if err := validateResistances(sources); err != nil {
		return nil, err
	}
	index := slices.IndexFunc(sources, func(s ResistanceSource) bool { return s.ID == change.Source.ID })
	if change.Remove {
		if change.Source.ID == "" {
			return nil, fmt.Errorf("name the source of Resistance to end")
		}
		if index < 0 {
			return slices.Clone(sources), nil
		}
		return slices.Delete(slices.Clone(sources), index, index+1), nil
	}
	if err := change.Source.Validate(); err != nil {
		return nil, err
	}
	if index >= 0 {
		if sources[index] != change.Source {
			return nil, fmt.Errorf("another source of Resistance already uses this ID")
		}
		return slices.Clone(sources), nil
	}
	return append(slices.Clone(sources), change.Source), nil
}

// DamagePart is the damage of one type within one instance of damage, after
// every bonus, penalty and multiplier, including a save for half.
type DamagePart struct {
	Type   string
	Amount int
}

// ResistedDamage is the halving of one type and the one source used for it.
type ResistedDamage struct {
	DamageType string `json:"damage_type"`
	Before     int    `json:"before"`
	After      int    `json:"after"`
	SourceID   string `json:"resistance_id"`
	Source     string `json:"source"`
	Origin     string `json:"origin"`
}

// ResistanceReceipt is the public account of the halving in one instance of
// damage. Before and After are the whole instance, resisted or not. It names
// only the sources that applied.
type ResistanceReceipt struct {
	RulesVersion string           `json:"rules_version"`
	Before       int              `json:"before"`
	After        int              `json:"after"`
	Applied      []ResistedDamage `json:"applied"`
	Reason       string           `json:"reason"`
	SourceIDs    []string         `json:"source_ids"`
	// Reduced is the Resistance cantrip's reduction of this instance, and
	// Shared the account of Warding Bond dealing it to the bond's caster.
	Reduced *DamageReduction `json:"reduced,omitempty"`
	// Warmed is what a Ring of Warmth took from the Cold damage.
	Warmed   *RingReduction `json:"warmed,omitempty"`
	Shared   string         `json:"shared,omitempty"`
	OilExtra int            `json:"oil_extra,omitempty"`
}

// DamageReduction is the 1d4 the Resistance cantrip took from damage of its
// chosen type, before any halving.
type DamageReduction struct {
	CastID     string `json:"cast_id"`
	DamageType string `json:"damage_type"`
	Die        int    `json:"die"`
	Before     int    `json:"before"`
	After      int    `json:"after"`
}

// RingReduction is the 2d8 a Ring of Warmth took from Cold damage, before any
// halving.
type RingReduction struct {
	Item   string `json:"item"`
	Dice   []int  `json:"dice"`
	Before int    `json:"before"`
	After  int    `json:"after"`
}

// WarmCold rolls what the worn Ring of Warmth takes from the Cold damage among
// the parts of one instance and takes it. With no Cold damage it rolls nothing.
func WarmCold(ring string, parts []DamagePart, dice Dice) (*RingReduction, error) {
	cold := 0
	for _, p := range parts {
		if p.Type == "cold" {
			cold += p.Amount
		}
	}
	if ring == "" || cold <= 0 {
		return nil, nil
	}
	rolls, total, err := RollCohortDice(2, 8, dice)
	if err != nil {
		return nil, err
	}
	for i := range parts {
		if parts[i].Type == "cold" {
			taken := min(total, parts[i].Amount)
			parts[i].Amount, total = parts[i].Amount-taken, total-taken
		}
	}
	return &RingReduction{Item: ring, Dice: rolls, Before: cold, After: max(0, cold-rolls[0]-rolls[1])}, nil
}

// WithWarmth records a Ring of Warmth's reduction on the damage receipt, making
// one when nothing was halved. after is the damage finally taken.
func WithWarmth(r *ResistanceReceipt, warmed *RingReduction, after int) *ResistanceReceipt {
	if warmed == nil {
		return r
	}
	if r == nil {
		r = &ResistanceReceipt{RulesVersion: "srd-5.2.1", Before: after, After: after, Applied: []ResistedDamage{}}
	}
	r.Before += warmed.Before - warmed.After
	r.Warmed = warmed
	r.Reason = strings.TrimSpace(fmt.Sprintf("%s takes %d (2d8) from Cold damage, %d to %d. %s", warmed.Item, warmed.Dice[0]+warmed.Dice[1], warmed.Before, warmed.After, r.Reason))
	r.SourceIDs = append(r.SourceIDs, itemIdentityPrefix+RingOfWarmthID)
	return r
}

// WithReduction records a reduction on the damage receipt, making one when
// nothing was halved. after is the damage finally taken.
func WithReduction(r *ResistanceReceipt, reduced *DamageReduction, after int) *ResistanceReceipt {
	if reduced == nil {
		return r
	}
	if r == nil {
		r = &ResistanceReceipt{RulesVersion: "srd-5.2.1", Before: reduced.Before, After: after, Applied: []ResistedDamage{}}
	}
	// Before is the whole instance as it was rolled.
	r.Before = reduced.Before
	r.Reduced = reduced
	r.Reason = strings.TrimSpace(fmt.Sprintf("Resistance (cantrip) takes %d (1d4) from %s damage, %d to %d. %s", reduced.Die, reduced.DamageType, reduced.Before, reduced.After, r.Reason))
	r.SourceIDs = append(r.SourceIDs, prefix+"spells/resistance")
	return r
}

// WithShared adds the Warding Bond account to the damage receipt.
func WithShared(r *ResistanceReceipt, note string, taken int) *ResistanceReceipt {
	if note == "" {
		return r
	}
	if r == nil {
		r = &ResistanceReceipt{RulesVersion: "srd-5.2.1", Before: taken, After: taken, Applied: []ResistedDamage{}}
	}
	r.Shared = note
	r.Reason = strings.TrimSpace(r.Reason + " " + note)
	r.SourceIDs = append(r.SourceIDs, prefix+"spells/warding-bond")
	return r
}

// ApplyResistance returns the damage one instance deals to a creature with the
// sources, and the receipt when anything was halved. The damage of each type
// is summed before it is halved, so a type is halved once however its dice are
// split and however many sources resist it. The first registered source of a
// type is the one recorded. Only damage belongs here: healing and Temporary
// Hit Points are never halved.
func ApplyResistance(sources []ResistanceSource, parts ...DamagePart) (int, *ResistanceReceipt, error) {
	if err := validateResistances(sources); err != nil {
		return 0, nil, err
	}
	amounts := map[string]int{}
	order := []string{}
	for _, part := range parts {
		if part.Amount < 0 {
			return 0, nil, fmt.Errorf("damage cannot be negative")
		}
		// A miss deals no damage of any type.
		if part.Amount == 0 {
			continue
		}
		if !ValidDamageType(part.Type) {
			return 0, nil, fmt.Errorf("unsupported damage type %q", part.Type)
		}
		if _, seen := amounts[part.Type]; !seen {
			order = append(order, part.Type)
		}
		amounts[part.Type] += part.Amount
	}
	before, after := 0, 0
	applied := []ResistedDamage{}
	reasons := []string{}
	for _, damageType := range order {
		amount := amounts[damageType]
		before += amount
		index := slices.IndexFunc(sources, func(s ResistanceSource) bool { return s.DamageType == damageType })
		if index < 0 {
			after += amount
			continue
		}
		source := sources[index]
		after += amount / 2
		applied = append(applied, ResistedDamage{DamageType: damageType, Before: amount, After: amount / 2, SourceID: source.ID, Source: source.Name, Origin: source.Origin})
		reasons = append(reasons, fmt.Sprintf("Resistance to %s damage (%s) halves %d to %d, rounded down.", damageLabel(damageType), source.Name, amount, amount/2))
	}
	if len(applied) == 0 {
		return after, nil, nil
	}
	return after, &ResistanceReceipt{RulesVersion: "srd-5.2.1", Before: before, After: after, Applied: applied, Reason: strings.Join(reasons, " "),
		SourceIDs: []string{resistanceSource, orderOfApplicationSrc, resistanceTermSource}}, nil
}

// SilenceImmunity records the Thunder damage that something entirely inside a
// Silence doesn't take.
func SilenceImmunity(amount int) *ResistanceReceipt {
	return &ResistanceReceipt{RulesVersion: "srd-5.2.1", Before: amount, Applied: []ResistedDamage{}, Reason: fmt.Sprintf("Immunity to Thunder damage inside Silence: %d becomes 0.", amount), SourceIDs: []string{SilenceSource}}
}

// ResistanceNote is the receipt's sentence for a narrative, or empty.
func ResistanceNote(r *ResistanceReceipt) string {
	if r == nil {
		return ""
	}
	return " " + r.Reason
}
