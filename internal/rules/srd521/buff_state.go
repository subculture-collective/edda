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
	{ID: SpiderClimbSpell, Label: "Spider Climb", Level: 2, Casting: CastingAction, Concentration: SpiderClimbSeconds, RangeFeet: 5, Somatic: true, MaterialText: "a drop of bitumen and a spider"},
	{ID: FlySpell, Label: "Fly", Level: 3, Casting: CastingAction, Concentration: 600, RangeFeet: 5, Somatic: true, MaterialText: "a feather"},
	{ID: GaseousFormSpell, Label: "Gaseous Form", Level: 3, Casting: CastingAction, Concentration: GaseousFormSeconds, RangeFeet: 5, Somatic: true, MaterialText: "a bit of gauze"},
	{ID: GreaterInvisibilitySpell, Label: "Greater Invisibility", Level: 4, Casting: CastingAction, Concentration: 60, RangeFeet: 5, Somatic: true},
	{ID: AlterSelfSpell, Label: "Alter Self", Level: 2, Casting: CastingAction, Concentration: 3600, Somatic: true},
}

// IsBuffSpell reports a spell this file owns.
func IsBuffSpell(id string) bool {
	return slices.ContainsFunc(buffSpells, func(s CohortSpell) bool { return s.ID == id }) || slices.Contains(buffSpellIDs, id)
}

// BuffTargets is how many creatures a buff spell touches with slot:
// Invisibility and Spider Climb one more for each slot level above 2, Fly and
// Gaseous Form one more for each level above 3, the others one.
func BuffTargets(spell string, slot int) int {
	switch spell {
	case InvisibilitySpell, SpiderClimbSpell:
		return max(1, slot-1)
	case FlySpell, GaseousFormSpell:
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
	case MisleadSpell:
		return SourceID(MisleadSpell)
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
	// Kept is "new" when the creature had no pool and takes the new one, and
	// "pending" when it already had one: the new grant then waits as an offer
	// until the creature chooses which pool to keep (ChooseTempHP). Pools
	// never add together.
	Kept string `json:"kept"`
}

// Kept values of a TempHPReceipt and a TempHPChoiceReceipt.
const (
	KeptNew     = "new"
	KeptOld     = "old"
	KeptPending = "pending"
)

// TempHPOfferKey holds a grant waiting for the creature's keep-or-replace
// choice in its stats.
const TempHPOfferKey = "srd521_temp_hp_offer"

// GrantTempHP gives amount Temporary Hit Points from source at campaign second
// now. A creature with no pool takes them. One that has a pool keeps it for
// now, and the grant comes back as an offer: the creature decides which pool
// to keep (ChooseTempHP). Pools never add together. Receiving them is not
// healing.
func GrantTempHP(current *TempHP, amount int, source string, now int) (pool, offer *TempHP, r TempHPReceipt, err error) {
	grant := TempHP{Amount: amount, Source: source, GrantedAt: now}
	if !grant.valid() || (current != nil && !current.valid()) {
		return nil, nil, TempHPReceipt{}, fmt.Errorf("invalid Temporary Hit Point grant")
	}
	r = TempHPReceipt{Source: source, Granted: amount, After: amount, Kept: KeptNew}
	if current != nil {
		r.Before, r.After, r.Kept = current.Amount, current.Amount, KeptPending
		return current, &grant, r, nil
	}
	return &grant, nil, r, nil
}

// RefreshTempHP is an automatic grant that comes with no decision point, such
// as Heroism's at each turn start: the creature keeps the higher pool, and its
// own when they are equal (Kept "old" or "new"). A passive benefit opens no
// keep-or-replace choice, which would add an activation the source does not
// have.
func RefreshTempHP(current *TempHP, amount int, source string, now int) (*TempHP, TempHPReceipt, error) {
	pool, offer, r, err := GrantTempHP(current, amount, source, now)
	if err != nil || r.Kept != KeptPending {
		return pool, r, err
	}
	if offer.Amount > current.Amount {
		r.After, r.Kept = offer.Amount, KeptNew
		return offer, r, nil
	}
	r.Kept = KeptOld
	return current, r, nil
}

// DecodeTempHPOffer strictly reads a waiting grant; missing is none.
func DecodeTempHPOffer(stats []byte) (*TempHP, error) {
	var envelope map[string]json.RawMessage
	if len(stats) == 0 || json.Unmarshal(stats, &envelope) != nil || len(envelope[TempHPOfferKey]) == 0 || string(envelope[TempHPOfferKey]) == "null" {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(envelope[TempHPOfferKey]))
	d.DisallowUnknownFields()
	var offer TempHP
	if d.Decode(&offer) != nil || !offer.valid() {
		return nil, fmt.Errorf("invalid saved Temporary Hit Point offer")
	}
	return &offer, nil
}

// The keep-or-replace choice on a waiting grant of Temporary Hit Points.
const (
	TempHPChoice  = "temp-hp-choice"
	TempHPKeep    = "keep"
	TempHPReplace = "replace"
)

// TempHPChoiceReceipt records which pool the creature kept.
type TempHPChoiceReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	Choice       string `json:"choice"`
	// Held is the pool the creature had when it chose (0 when damage spent
	// it meanwhile), Offered the waiting grant and After the pool it has now.
	Held    int    `json:"held"`
	Offered int    `json:"offered"`
	After   int    `json:"after"`
	Kept    string `json:"kept"`
	Source  string `json:"source"`
	// SourceIDs are the rule and the offered grant's source.
	SourceIDs []string `json:"source_ids"`
}

// ChooseTempHP settles a waiting grant: keep the pool held, or replace it with
// the offer. Either way the offer ends and nothing adds together.
func ChooseTempHP(current, offer *TempHP, choice string) (*TempHP, *TempHPChoiceReceipt, error) {
	if offer == nil || !offer.valid() || (current != nil && !current.valid()) {
		return nil, nil, fmt.Errorf("no Temporary Hit Points are waiting for a choice")
	}
	r := &TempHPChoiceReceipt{RulesVersion: "srd-5.2.1", Kind: TempHPChoice, Choice: choice, Offered: offer.Amount, Source: offer.Source, SourceIDs: []string{TempHPSource, offer.Source}}
	if current != nil {
		r.Held = current.Amount
	}
	switch choice {
	case TempHPKeep:
		r.After, r.Kept = r.Held, KeptOld
		return current, r, nil
	case TempHPReplace:
		r.After, r.Kept = offer.Amount, KeptNew
		kept := *offer
		return &kept, r, nil
	}
	return nil, nil, fmt.Errorf("choose to keep your Temporary Hit Points or replace them")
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

// applyMageArmor sets the base Armor Class to Mage Armor's 13. Dexterity and a
// Shield still add. A sheet with armor has no such term and keeps its Armor
// Class. A creature has one base formula (SRD 5.2.1 PDF p. 145), so beside
// Unarmored Defense or Draconic Resilience the spell replaces that formula
// only when its own total is higher.
func applyMageArmor(sheet *CharacterSheet) {
	ac := sheet.Defenses["armor-class"]
	i := slices.IndexFunc(ac.Derivation, func(t Term) bool { return t.SourceID == prefix+"armor/unarmored" })
	if i < 0 {
		applyMageArmorOverFormula(sheet, ac)
		return
	}
	ac.Derivation = slices.Clone(ac.Derivation)
	ac.Value += MageArmorBaseAC - ac.Derivation[i].Value
	ac.Derivation[i] = term("Mage Armor base Armor Class", MageArmorBaseAC, "spells/mage-armor")
	sheet.Defenses["armor-class"] = ac
}

// applyMageArmorOverFormula swaps an Unarmored Defense (Barbarian, Monk) or
// Draconic Resilience formula for Mage Armor's base, keeping every term that
// is not part of the formula, and only when that is the higher Armor Class.
func applyMageArmorOverFormula(sheet *CharacterSheet, ac Value) {
	draconic := ""
	if subclass, ok := classSubclass("sorcerer"); ok {
		draconic = subclass.FeatureSourceID("draconic-resilience")
	}
	formula := func(t Term) bool {
		return t.SourceID == barbarianUnarmoredDefenseSource || t.SourceID == unarmoredDefenseSource || (draconic != "" && t.SourceID == draconic)
	}
	i := slices.IndexFunc(ac.Derivation, formula)
	if i < 0 {
		return
	}
	// Draconic Resilience adds Charisma beside the Dexterity every base has.
	drops := ac.Derivation[i].SourceID == draconic && draconic != ""
	terms := []Term{term("Mage Armor base Armor Class", MageArmorBaseAC, "spells/mage-armor")}
	for _, t := range ac.Derivation {
		if formula(t) || (drops && t.Label == "charisma") {
			continue
		}
		terms = append(terms, t)
	}
	if mage := derived(terms...); mage.Value > ac.Value {
		sheet.Defenses["armor-class"] = mage
	}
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
// returns the pool to save, and the offer to save when the Ranger already had
// a pool.
func UseTireless(b *Build, sheet *CharacterSheet, pool *TempHP, now int, dice Dice) (*TempHP, *TempHP, *TirelessReceipt, error) {
	if reason := TirelessReason(sheet); reason != "" || b == nil || b.Features == nil {
		return nil, nil, nil, fmt.Errorf("Tireless unavailable: %s", reason)
	}
	left, _ := resourceUses(sheet, FeatureTireless)
	wisdom := sheet.Abilities["wisdom"].Modifier.Value
	die := dice.Intn(8) + 1
	after, offer, grant, err := GrantTempHP(pool, max(1, die+wisdom), tirelessSource, now)
	if err != nil {
		return nil, nil, nil, err
	}
	b.Features.TirelessSpent++
	return after, offer, &TirelessReceipt{RulesVersion: "srd-5.2.1", Kind: TirelessKind, Die: die, Wisdom: wisdom, UsesBefore: left, UsesAfter: left - 1, TempHP: grant, SourceIDs: []string{tirelessSource, TempHPSource}}, nil
}
