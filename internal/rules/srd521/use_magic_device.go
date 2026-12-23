package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Use Magic Device (SRD 5.2.1 PDF pp. 64 and 244; adapted, see Attribution),
// the Thief's level 13 feature: attunement to four items (thief_items.go), a
// 1d6 roll that can save a charge, and Intelligence as the casting ability for
// any Spell Scroll. It grants no Spellcasting and no spell list. A scroll's
// real effect must be played by its own qualified owner; these rules decide
// whether the scroll is read, and consume it or not. An effect that is not
// qualified is refused before any die is rolled or any scroll consumed.

const (
	// SpellScrollID is the srd521_id of a Spell Scroll.
	SpellScrollID = "spell-scroll"

	// ChargeConservedRoll is the d6 result that skips spending the charge.
	ChargeConservedRoll = 6

	scrollReliableLevel = 1
	scrollCheckBase     = 10

	// Scroll outcomes.
	ScrollCast         = "cast"
	ScrollDisintegrate = "disintegrates"
	ScrollSpellGone    = "spell-removed"
	ScrollInterrupted  = "interrupted"
)

var spellScrollSource = prefix + "items/spell-scroll"

// scrollSaveDC and scrollAttackBonus are the Spell Scroll table by spell level
// 0 to 9 (PDF p. 244): the fixed save DC and attack bonus of the scroll. Use
// Magic Device supplies Intelligence as the casting ability but does not turn
// these into Intelligence + Proficiency Bonus.
var (
	scrollSaveDC      = [10]int{13, 13, 13, 15, 15, 17, 17, 18, 18, 19}
	scrollAttackBonus = [10]int{5, 5, 5, 7, 7, 9, 9, 10, 10, 11}
)

// ScrollSaveDC and ScrollAttackBonus are the printed table's values.
func ScrollSaveDC(level int) int {
	if level < 0 || level > 9 {
		return 0
	}
	return scrollSaveDC[level]
}

func ScrollAttackBonus(level int) int {
	if level < 0 || level > 9 {
		return 0
	}
	return scrollAttackBonus[level]
}

// ThiefScrollCheckDC is the Intelligence (Arcana) DC a Thief meets to read a
// scroll of level 2 to 9: 10 plus the spell level. A cantrip and a level 1
// scroll need no check.
func ThiefScrollCheckDC(level int) int {
	if level <= scrollReliableLevel || level > 9 {
		return 0
	}
	return scrollCheckBase + level
}

// ChargeSpend is the charges a use paid: its cost, what was spent, and the 1d6
// the Thief's Use Magic Device rolled, if any.
type ChargeSpend struct {
	Cost      int      `json:"cost"`
	Spent     int      `json:"spent"`
	Roll      int      `json:"roll,omitempty"`
	Conserved bool     `json:"conserved"`
	SourceIDs []string `json:"source_ids,omitempty"`
}

// SpendCharges decides what an item property that expends cost charges
// really spends. Without Use Magic Device it spends cost. With it the Thief
// rolls 1d6 once: a 6 spends nothing and 1 to 5 spend the cost. It is generic
// over every charged property; the action cost and the property's effect are
// the caller's and are unchanged. The caller has already checked the item has
// the charges, so a 6 never waives that.
func SpendCharges(sheet *CharacterSheet, cost int, dice Dice) (ChargeSpend, error) {
	if cost < 1 {
		return ChargeSpend{}, fmt.Errorf("a property that expends charges costs at least 1")
	}
	spend := ChargeSpend{Cost: cost, Spent: cost}
	if !HasUseMagicDevice(sheet) {
		return spend, nil
	}
	if dice == nil {
		return ChargeSpend{}, fmt.Errorf("dice source required")
	}
	roll := dice.Intn(6)
	if roll < 0 || roll >= 6 {
		return ChargeSpend{}, fmt.Errorf("dice source returned an invalid d6 value")
	}
	spend.Roll, spend.SourceIDs = roll+1, []string{prefix + "rogue/thief/use-magic-device"}
	if spend.Roll == ChargeConservedRoll {
		spend.Spent, spend.Conserved = 0, true
	}
	return spend, nil
}

// ScrollRequest is one use of a Spell Scroll. The caller states every fact
// from durable server state.
type ScrollRequest struct {
	ItemFacts
	// Spell is the canonical spell identity and Level its level 0 to 9.
	Spell string
	Level int
	// EffectQualified says the spell has an actual qualified, source-bound
	// effect owner. Permission to read the scroll is not execution.
	EffectQualified bool
	// OnClassList says the spell is on the reader's own class's list (the
	// ordinary requirement). A Thief with Use Magic Device needs no list.
	OnClassList bool
	// NormalMax is the highest spell level the reader can normally cast, and
	// Ability its spellcasting ability, for the ordinary check on a scroll of a
	// higher level. A reader with neither passes 0 and "".
	NormalMax int
	Ability   string
	// Conditions are the reader's, for its ability check.
	Conditions *Conditions
	// Interrupted says the casting was interrupted before it finished.
	Interrupted bool
	// Scribe is what a scribed scroll saved of its scribe. Its save DC and
	// attack bonus take the printed table's place. It grants no permission to
	// read and never enters the check against 10 plus the spell level.
	Scribe *ScribeValues
}

// SpellName names the scroll's spell for a reader.
func (r ScrollRequest) SpellName() string {
	if s, ok := CohortSpellByID(r.Spell); ok {
		return s.Label
	}
	for _, s := range scribableSpells {
		if s.Spell == r.Spell {
			return s.Name
		}
	}
	return strings.ReplaceAll(r.Spell, "-", " ")
}

// SaveDC and AttackBonus are the scroll's own: its scribe's saved values, or
// the printed table's for a found scroll. The reader's never count.
func (r ScrollRequest) SaveDC() int {
	if r.Scribe != nil {
		return r.Scribe.SaveDC
	}
	return ScrollSaveDC(r.Level)
}

func (r ScrollRequest) AttackBonus() int {
	if r.Scribe != nil {
		return r.Scribe.AttackBonus
	}
	return ScrollAttackBonus(r.Level)
}

// CantripLevel is the caster level a scroll's cantrip works at: a scribed one
// works as if its caster were the scribe's level, a found one at the reader's
// level.
func (r ScrollRequest) CantripLevel(reader int) int {
	if r.Scribe != nil {
		return r.Scribe.Level
	}
	return reader
}

// HasUseMagicDevice checks the passive feature, which has no activation of its own.
func HasUseMagicDevice(sheet *CharacterSheet) bool {
	return thiefHas(sheet, FeatureUseMagicDevice)
}

// ScrollReason names why the scroll can't be read now, or "". Every refusal
// comes before a die is rolled or a scroll is consumed.
func ScrollReason(sheet *CharacterSheet, req ScrollRequest) string {
	thief := HasUseMagicDevice(sheet)
	switch {
	case !req.Owned || req.ID != SpellScrollID:
		return "That is not your Spell Scroll."
	case req.Spell == "" || req.Level < 0 || req.Level > 9 || (req.Scribe != nil && !req.Scribe.fits(req.Spell)):
		return "The scroll's spell and level are not known."
	case !req.EffectQualified:
		return "Edda does not play that spell's effect yet."
	case !thief && !req.OnClassList:
		return "A Spell Scroll's spell must be on your class's spell list."
	case !thief && req.Level > req.NormalMax && req.Ability == "":
		return "You have no spellcasting ability to read a scroll of a higher level."
	}
	return ""
}

// ScrollReceipt is one reading of a scroll. Cast is true only when the spell
// goes off; the scroll is consumed when it does, when its spell is removed or
// when it disintegrates, and never when the casting is interrupted.
type ScrollReceipt struct {
	Spell        string        `json:"spell"`
	Level        int           `json:"level"`
	Outcome      string        `json:"outcome"`
	Cast         bool          `json:"cast"`
	Consumed     bool          `json:"consumed"`
	Check        *CheckReceipt `json:"check,omitempty"`
	CheckDC      int           `json:"check_dc,omitempty"`
	CastAbility  string        `json:"cast_ability,omitempty"`
	SaveDC       int           `json:"save_dc"`
	AttackBonus  int           `json:"attack_bonus"`
	SlotSpent    int           `json:"slot_spent"`
	SourceIDs    []string      `json:"source_ids"`
	ThiefReading bool          `json:"thief_reading,omitempty"`
	// Scribed says the save DC and attack bonus are the scribe's saved ones.
	Scribed bool `json:"scribed,omitempty"`
}

// UseScroll reads a Spell Scroll. It spends no slot and needs no material
// component, and the spell is cast at its own level.
//
// A Thief with Use Magic Device casts a cantrip or a level 1 scroll reliably,
// and rolls Intelligence (Arcana) against 10 plus the level for a scroll of
// level 2 to 9: a success casts it and a failure disintegrates the scroll with
// no effect. Anyone else needs the spell on their class's list and, for a
// level higher than they can normally cast, an ability check with their
// spellcasting ability against 10 plus the level: a failure removes the spell
// from the scroll with no other effect. Either way the save DC and attack bonus
// are the scroll's: the printed table's, or a scribed scroll's saved ones.
func UseScroll(sheet *CharacterSheet, req ScrollRequest, dice Dice) (*ScrollReceipt, error) {
	if reason := ScrollReason(sheet, req); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	thief := HasUseMagicDevice(sheet)
	r := &ScrollReceipt{Spell: req.Spell, Level: req.Level, SaveDC: req.SaveDC(), AttackBonus: req.AttackBonus(), SourceIDs: []string{spellScrollSource, prefix + "spells/" + req.Spell}, ThiefReading: thief, Scribed: req.Scribe != nil}
	if r.Scribed {
		r.SourceIDs = append(r.SourceIDs, ScrollScribingSourceID)
	}
	if req.Interrupted {
		r.Outcome = ScrollInterrupted
		return r, nil
	}
	var check *Check
	switch {
	case thief:
		r.CastAbility, r.CheckDC = "intelligence", ThiefScrollCheckDC(req.Level)
		r.SourceIDs = append(r.SourceIDs, prefix+"rogue/thief/use-magic-device")
		if r.CheckDC > 0 {
			check = &Check{Kind: AbilityCheck, Ability: "intelligence", Skill: "arcana", Conditions: req.Conditions}
		}
	case req.Level > req.NormalMax:
		r.CastAbility, r.CheckDC = req.Ability, scrollCheckBase+req.Level
		check = &Check{Kind: AbilityCheck, Ability: req.Ability, Conditions: req.Conditions}
	}
	r.Outcome, r.Cast = ScrollCast, true
	if check != nil {
		res, err := ResolveCheck(sheet, *check, Difficulty{Value: r.CheckDC, PlayerKnown: true, OutcomeKnown: true}, dice)
		if err != nil {
			return nil, err
		}
		c := res.PlayerReceipt()
		r.Check = &c
		if !res.Success() {
			r.Cast, r.Outcome = false, ScrollSpellGone
			if thief {
				r.Outcome = ScrollDisintegrate
			}
		}
	}
	r.Consumed = true
	return r, nil
}

// ---- Scroll compositions ----

// Aid through a scroll (PDF p. 107).
const (
	// AidScrollLevel is the Aid scroll's spell level.
	AidScrollLevel = 2
	// AidTargetsMax and AidRangeFeet: up to three creatures within 30 feet.
	AidTargetsMax = 3
	AidRangeFeet  = 30
)

// AidTarget is one creature an Aid from a scroll would reach: its trusted
// distance, and the Aid it already holds.
type AidTarget struct {
	ID           string
	DistanceFeet int
	Stored       *AidEffect
	HP, MaxHP    int
}

// AidGrant is what the scroll's Aid does to one creature: the effect to save
// and the change to its Hit Point maximum and current Hit Points.
type AidGrant struct {
	ID       string    `json:"id"`
	Effect   AidEffect `json:"effect"`
	Gain     int       `json:"gain"`
	HPBefore int       `json:"hp_before"`
	HPAfter  int       `json:"hp_after"`
	MaxAfter int       `json:"max_after"`
}

// ScrollAidReceipt is one Aid scroll: the reading, and the grants when it
// cast.
type ScrollAidReceipt struct {
	Scroll ScrollReceipt `json:"scroll"`
	Grants []AidGrant    `json:"grants,omitempty"`
}

// ScrollAid reads a level 2 Aid scroll and, when it casts, gives each of up to
// three creatures within 30 feet +5 to its Hit Point maximum and current Hit
// Points for 8 hours, through the same stacking and expiry an Aid spell has.
// Four targets, a target farther than 30 feet and a missing distance are
// refused before any die is rolled or the scroll consumed. It spends no slot
// and no material component, and it grants no Cleric spell.
func ScrollAid(sheet *CharacterSheet, req ScrollRequest, targets []AidTarget, castID, casterID string, now int, dice Dice) (*ScrollAidReceipt, error) {
	if req.Spell != AidSpell || req.Level != AidScrollLevel {
		return nil, fmt.Errorf("that is not an Aid scroll")
	}
	if len(targets) < 1 || len(targets) > AidTargetsMax {
		return nil, fmt.Errorf("Aid reaches one to three creatures")
	}
	for i, t := range targets {
		if t.ID == "" || t.DistanceFeet < 0 || t.DistanceFeet > AidRangeFeet || t.HP < 0 || t.MaxHP < 1 || t.HP > t.MaxHP || slices.ContainsFunc(targets[:i], func(o AidTarget) bool { return o.ID == t.ID }) {
			return nil, fmt.Errorf("every target must be a distinct creature within %d feet", AidRangeFeet)
		}
	}
	if castID == "" || casterID == "" || now < 0 {
		return nil, fmt.Errorf("a cast identity, a caster and a time are required")
	}
	scroll, err := UseScroll(sheet, req, dice)
	if err != nil {
		return nil, err
	}
	out := &ScrollAidReceipt{Scroll: *scroll}
	if !scroll.Cast {
		return out, nil
	}
	cast := AidEffect{CastID: castID, CasterID: casterID, Bonus: AidBonus(AidScrollLevel), StartedAt: now, ExpiresAt: now + AidDurationSeconds}
	for _, t := range targets {
		next, gain := StackAid(t.Stored, cast, t.ID, now)
		out.Grants = append(out.Grants, AidGrant{ID: t.ID, Effect: next, Gain: gain, HPBefore: t.HP, HPAfter: t.HP + gain, MaxAfter: t.MaxHP + gain})
	}
	return out, nil
}

// ScrollDetectMagicReceipt is one Detect Magic scroll: the reading, and when it
// cast, the concentration it starts and whether magic is sensed. The scroll
// spends no slot and is not a Ritual.
type ScrollDetectMagicReceipt struct {
	Scroll        ScrollReceipt  `json:"scroll"`
	Concentration *Concentration `json:"concentration,omitempty"`
	Presence      bool           `json:"presence"`
	Ritual        bool           `json:"ritual"`
}

// ScrollDetectMagic reads a Detect Magic scroll with Intelligence. Casting
// starts concentration for up to 10 minutes and says only whether adjudicated
// magic is sensed within 30 feet behind no barrier. It composes the existing
// Detect Magic sensing and adds nothing to it.
func ScrollDetectMagic(sheet *CharacterSheet, req ScrollRequest, subjects []DetectMagicSubject, actionID string, now int, dice Dice) (*ScrollDetectMagicReceipt, error) {
	if req.Spell != DetectMagicID || req.Level != 1 {
		return nil, fmt.Errorf("that is not a Detect Magic scroll")
	}
	if actionID == "" || now < 0 {
		return nil, fmt.Errorf("an action identity and a time are required")
	}
	scroll, err := UseScroll(sheet, req, dice)
	if err != nil {
		return nil, err
	}
	out := &ScrollDetectMagicReceipt{Scroll: *scroll}
	if scroll.Cast {
		out.Concentration = &Concentration{ID: actionID, Spell: DetectMagicID, StartedAt: now, ExpiresAt: now + detectMagicSeconds}
		out.Presence = len(SensedDetectMagic(subjects)) > 0
	}
	return out, nil
}

// StudyScrollDetectMagic is the Magic action that follows: while the Detect
// Magic concentration lives it discloses the auras of sensed subjects that
// are visible. An object or creature that is not visible discloses nothing.
func StudyScrollDetectMagic(live *Concentration, subjects []DetectMagicSubject, now int) ([]DetectMagicAura, error) {
	if live == nil || live.Spell != DetectMagicID || live.StartedAt > now || live.ExpiresAt <= now {
		return nil, fmt.Errorf("Detect Magic concentration required")
	}
	auras := []DetectMagicAura{}
	for _, s := range SensedDetectMagic(subjects) {
		if *s.Facts.Visible {
			auras = append(auras, DetectMagicAura{SubjectID: s.ID, Subject: s.Label, DistanceFeet: *s.Facts.DistanceFeet, School: s.Facts.School, Origin: s.Facts.Origin})
		}
	}
	return auras, nil
}
