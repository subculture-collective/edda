package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Character buff state (SRD 5.2.1 PDF pp. 17-18, 59, 129, 133, 137-138, 143
// and 145; adapted, see Attribution): the pool of Temporary Hit Points, and the
// spells and the Ranger feature that need it or the per-character effect
// store. The spells are cohort spells, so a Sorcerer or Wizard whose printed
// list names one casts it through the spell cohort path.
const (
	FalseLifeSpell           = "false-life"
	MageArmorSpell           = "mage-armor"
	InvisibilitySpell        = "invisibility"
	GreaterInvisibilitySpell = "greater-invisibility"
	FlySpell                 = "fly"

	// TempHPKey holds a character's Temporary Hit Points in its stats.
	TempHPKey = "srd521_temp_hp"
	// TempHPSource is the rule every pool follows.
	TempHPSource = prefix + "rules-glossary/temporary-hit-points"

	// InvisibilitySource and GreaterInvisibilitySource are the sources of the
	// Invisible condition the two spells give.
	InvisibilitySource        = prefix + "spells/invisibility"
	GreaterInvisibilitySource = prefix + "spells/greater-invisibility"

	// FlySpeedFeet is the Fly Speed the Fly spell gives.
	FlySpeedFeet = 60
	// MageArmorBaseAC is Mage Armor's base Armor Class, before Dexterity.
	MageArmorBaseAC = 13

	// FeatureTireless is the level 10 Ranger's Tireless, and TirelessKind the
	// action that uses it.
	FeatureTireless = "tireless"
	TirelessKind    = "ranger-tireless"
	TirelessLevel   = 10
	tirelessSource  = prefix + "ranger/tireless"
)

// buffSpells are the cohort spells this file owns.
var buffSpells = []CohortSpell{
	{ID: FalseLifeSpell, Label: "False Life", Level: 1, Casting: CastingAction, Somatic: true, MaterialText: "a drop of alcohol"},
	{ID: MageArmorSpell, Label: "Mage Armor", Level: 1, Casting: CastingAction, RangeFeet: 5, Somatic: true, MaterialText: "a piece of cured leather"},
	{ID: InvisibilitySpell, Label: "Invisibility", Level: 2, Casting: CastingAction, Concentration: 3600, RangeFeet: 5, Somatic: true, MaterialText: "an eyelash in gum arabic"},
	{ID: FlySpell, Label: "Fly", Level: 3, Casting: CastingAction, Concentration: 600, RangeFeet: 5, Somatic: true, MaterialText: "a feather"},
	{ID: GreaterInvisibilitySpell, Label: "Greater Invisibility", Level: 4, Casting: CastingAction, Concentration: 60, RangeFeet: 5, Somatic: true},
}

// IsBuffSpell reports a spell this file owns.
func IsBuffSpell(id string) bool {
	return slices.ContainsFunc(buffSpells, func(s CohortSpell) bool { return s.ID == id })
}

// BuffTargets is how many creatures a buff spell touches with slot:
// Invisibility one more for each slot level above 2, Fly one more for each
// level above 3, the others one.
func BuffTargets(spell string, slot int) int {
	switch spell {
	case InvisibilitySpell:
		return max(1, slot-1)
	case FlySpell:
		return max(1, slot-2)
	}
	return 1
}

// FalseLifeAmount is False Life's Temporary Hit Points from its 2d4 roll: the
// roll plus 4, and 5 more for each slot level above 1.
func FalseLifeAmount(roll, slot int) int { return roll + 4 + 5*max(0, slot-1) }

// InvisibilityEndsEarly reports a spell whose Invisible ends on its target
// right after that target makes an attack roll, deals damage or casts a spell:
// Invisibility, not Greater Invisibility.
func InvisibilityEndsEarly(spell string) bool { return spell == InvisibilitySpell }

// InvisibilitySourceOf is the condition source of an Invisibility spell, or "".
func InvisibilitySourceOf(spell string) string {
	switch spell {
	case InvisibilitySpell:
		return InvisibilitySource
	case GreaterInvisibilitySpell:
		return GreaterInvisibilitySource
	}
	return ""
}

// SpellInvisibleInstance is the Invisible condition a live Invisibility or
// Greater Invisibility gives its target. It is read from the caster's
// Concentration, never saved, so it ends with that Concentration.
func SpellInvisibleInstance(source string) ConditionInstance {
	return ConditionInstance{ID: "spell-invisible", Condition: ConditionInvisible, Source: source}
}

// TempHP is a creature's pool of Temporary Hit Points and the effect that
// gave it. It is not Hit Points: healing can't restore it and the Hit Point
// maximum doesn't cap it. Damage takes it first, and it lasts until it is
// spent or the creature finishes a Long Rest.
type TempHP struct {
	Amount    int    `json:"amount"`
	Source    string `json:"source"`
	GrantedAt int    `json:"granted_at"`
}

func (t TempHP) valid() bool {
	return t.Amount > 0 && strings.HasPrefix(t.Source, trustedSourcePrefix) && t.GrantedAt >= 0
}

// DecodeTempHP strictly reads a character's pool; missing is none.
func DecodeTempHP(stats []byte) (*TempHP, error) {
	var envelope map[string]json.RawMessage
	if len(stats) == 0 || json.Unmarshal(stats, &envelope) != nil || len(envelope[TempHPKey]) == 0 || string(envelope[TempHPKey]) == "null" {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(envelope[TempHPKey]))
	d.DisallowUnknownFields()
	var pool TempHP
	if d.Decode(&pool) != nil || !pool.valid() {
		return nil, fmt.Errorf("invalid saved Temporary Hit Points")
	}
	return &pool, nil
}

// TempHPReceipt is one grant of Temporary Hit Points.
type TempHPReceipt struct {
	Source  string `json:"source"`
	Granted int    `json:"granted"`
	Before  int    `json:"before"`
	After   int    `json:"after"`
	// Kept is "new" when the new pool replaced the old one and "old" when the
	// creature kept the pool it had. Pools never add together.
	Kept string `json:"kept"`
}

// Kept values of a TempHPReceipt.
const (
	KeptNew = "new"
	KeptOld = "old"
)

// GrantTempHP gives amount Temporary Hit Points from source at campaign second
// now. Pools don't add together: the creature keeps the higher, and its own
// when they are equal. Receiving them is not healing.
func GrantTempHP(current *TempHP, amount int, source string, now int) (*TempHP, TempHPReceipt, error) {
	grant := TempHP{Amount: amount, Source: source, GrantedAt: now}
	if !grant.valid() || (current != nil && !current.valid()) {
		return nil, TempHPReceipt{}, fmt.Errorf("invalid Temporary Hit Point grant")
	}
	r := TempHPReceipt{Source: source, Granted: amount, After: amount, Kept: KeptNew}
	if current != nil {
		r.Before = current.Amount
		if current.Amount >= amount {
			r.After, r.Kept = current.Amount, KeptOld
			return current, r, nil
		}
	}
	return &grant, r, nil
}

// AbsorbTempHP takes damage from the pool first. It returns the pool left (nil
// once it is spent) and how much damage it absorbed; the rest carries over to
// Hit Points.
func AbsorbTempHP(current *TempHP, damage int) (*TempHP, int) {
	if current == nil || damage <= 0 {
		return current, 0
	}
	absorbed := min(current.Amount, damage)
	if absorbed == current.Amount {
		return nil, absorbed
	}
	left := *current
	left.Amount -= absorbed
	return &left, absorbed
}

// applyMageArmor replaces the unarmored base Armor Class of 10 with Mage
// Armor's 13. Dexterity and a Shield still add. A sheet with armor, or with
// another base formula, has no such term and keeps its Armor Class.
func applyMageArmor(sheet *CharacterSheet) {
	ac := sheet.Defenses["armor-class"]
	i := slices.IndexFunc(ac.Derivation, func(t Term) bool { return t.SourceID == prefix+"armor/unarmored" })
	if i < 0 {
		return
	}
	ac.Derivation = slices.Clone(ac.Derivation)
	ac.Value += MageArmorBaseAC - ac.Derivation[i].Value
	ac.Derivation[i] = term("Mage Armor base Armor Class", MageArmorBaseAC, "spells/mage-armor")
	sheet.Defenses["armor-class"] = ac
}

// WearsNoArmor reports a character whose saved build wears no armor. A Shield
// is not armor here. An unreadable or other build is not offered.
func WearsNoArmor(stats []byte) bool {
	var envelope struct {
		Build *struct {
			Armor string `json:"armor"`
		} `json:"srd521"`
	}
	return json.Unmarshal(stats, &envelope) == nil && envelope.Build != nil && envelope.Build.Armor == "none"
}

// TirelessUses is how many times the Ranger uses Tireless between Long Rests:
// its Wisdom modifier, at least once.
func TirelessUses(wisdom int) int { return max(1, wisdom) }

// TirelessReason names why the sheet can't use Tireless now, or "".
func TirelessReason(sheet *CharacterSheet) string {
	switch left, _ := resourceUses(sheet, FeatureTireless); {
	case !HasFeature(sheet, FeatureTireless):
		return "Tireless requires a Ranger of level 10 or more."
	case sheet.HP.Value <= 0:
		return "You can't act at 0 Hit Points."
	case left < 1:
		return "No Tireless use remains; a Long Rest restores them."
	}
	return ""
}

// TirelessReceipt is one use of Tireless.
type TirelessReceipt struct {
	RulesVersion string        `json:"rules_version"`
	Kind         string        `json:"kind"`
	Die          int           `json:"die"`
	Wisdom       int           `json:"wisdom"`
	UsesBefore   int           `json:"uses_before"`
	UsesAfter    int           `json:"uses_after"`
	TempHP       TempHPReceipt `json:"temporary_hp"`
	SourceIDs    []string      `json:"source_ids"`
}

// UseTireless spends one use as a Magic action and gives the Ranger 1d8 plus
// its Wisdom modifier Temporary Hit Points, at least 1. It changes only b and
// returns the pool to save.
func UseTireless(b *Build, sheet *CharacterSheet, pool *TempHP, now int, dice Dice) (*TempHP, *TirelessReceipt, error) {
	if reason := TirelessReason(sheet); reason != "" || b == nil || b.Features == nil {
		return nil, nil, fmt.Errorf("Tireless unavailable: %s", reason)
	}
	left, _ := resourceUses(sheet, FeatureTireless)
	wisdom := sheet.Abilities["wisdom"].Modifier.Value
	die := dice.Intn(8) + 1
	after, grant, err := GrantTempHP(pool, max(1, die+wisdom), tirelessSource, now)
	if err != nil {
		return nil, nil, err
	}
	b.Features.TirelessSpent++
	return after, &TirelessReceipt{RulesVersion: "srd-5.2.1", Kind: TirelessKind, Die: die, Wisdom: wisdom, UsesBefore: left, UsesAfter: left - 1, TempHP: grant, SourceIDs: []string{tirelessSource, TempHPSource}}, nil
}
