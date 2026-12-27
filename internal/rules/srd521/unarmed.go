package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The Unarmed Strike (SRD 5.2.1 Rules Glossary p. 190; adapted, see
// Attribution): damage, Grapple or Shove against a creature within 5 feet.

// The choices of one Unarmed Strike.
const (
	UnarmedDamage     = "damage"
	UnarmedGrapple    = "grapple"
	UnarmedShovePush  = "shove-push"
	UnarmedShoveProne = "shove-prone"

	// UnarmedSource is the rule, and the source a grapple it starts records.
	UnarmedSource = prefix + "rules-glossary/unarmed-strike"
)

// UnarmedOptions lists the choices in the order a preview names them.
// UnarmedRecklessDamage is offered only to a Barbarian with Reckless Attack.
var UnarmedOptions = []string{UnarmedDamage, UnarmedRecklessDamage, UnarmedGrapple, UnarmedShovePush, UnarmedShoveProne}

// Modifiers an Unarmed Strike entry may add to its choice, in this order:
// "martial-arts+dex+bonus" or "damage-reckless+brutal-hamstring-blow". A
// Forceful Blow may end with "+follow-N".
const (
	// UnarmedDexterity uses Dexterity in place of Strength (Martial Arts).
	UnarmedDexterity = "dex"
	// UnarmedBonus makes the strike with the Bonus Action (Martial Arts).
	UnarmedBonus = "bonus"
	// UnarmedFlurry makes the strike one of the two of a Flurry of Blows, a
	// Bonus Action that spends 1 Focus Point.
	UnarmedFlurry = "flurry"
	// UnarmedStun adds a Stunning Strike if the strike hits.
	UnarmedStun = "stun"
	// UnarmedPalm starts a Quivering Palm if the strike hits.
	UnarmedPalm = "palm"
	// UnarmedGrab is the Grappler feat's Punch and Grab: a hit also grapples
	// (grappler.go). It comes last.
	UnarmedGrab = "grab"
	// unarmedBrutal prefixes the Brutal Strike effect the attack chooses.
	unarmedBrutal = "brutal-"
)

// UnarmedReachFeet is how far an Unarmed Strike reaches.
const UnarmedReachFeet = 5

// UnarmedChoice is one parsed Unarmed Strike entry.
type UnarmedChoice struct {
	// Hurl uses Hurl Through Hell on a hit, and HurlSlot first restores it.
	Hurl, HurlSlot bool
	// Base is the entry without its modifiers.
	Base string
	// Option is UnarmedDamage for every entry that makes an attack roll, or
	// the Grapple or Shove entry.
	Option                       string
	MartialArts, Force, Reckless bool
	Dexterity, Bonus             bool
	// Flurry, Stun and Palm are the Monk's Focus choices (monk_features.go).
	Flurry, Stun, Palm bool
	// Techniques are the Open Hand Technique effects of a Flurry of Blows, one
	// per strike in order.
	Techniques []Technique
	// Brutal is the chosen Brutal Strike effect, or "". Follow is the move
	// toward the target after a Forceful Blow, in feet.
	Brutal string
	// Brutal2 is the second, different Brutal Strike effect of a level 17
	// Barbarian, or "".
	Brutal2 string
	Follow  int
	// Grab is Punch and Grab.
	Grab bool
	// SuperiorPrey is the ID of the creature Superior Hunter's Prey's extra
	// damage goes to, on a Ranger's damaging strike.
	SuperiorPrey string
	// KnockOut leaves the target Unconscious at 1 Hit Point when a strike would
	// reduce it to 0 (knock_out.go).
	KnockOut bool
}

// Ability is the ability the strike uses.
func (c UnarmedChoice) Ability() string {
	if c.Dexterity {
		return "dexterity"
	}
	return "strength"
}

// BrutalEffects are the Brutal Strike effects the strike chose, in order.
func (c UnarmedChoice) BrutalEffects() []string {
	switch {
	case c.Brutal == "":
		return nil
	case c.Brutal2 != "":
		return []string{c.Brutal, c.Brutal2}
	}
	return []string{c.Brutal}
}

// UnarmedEntry is the entry typed options stand for: a whole one, such as
// "grapple" or "martial-arts+dex", or what they add to a damaging strike, such
// as "stun". No options are the damaging strike.
func UnarmedEntry(options string) (string, bool) {
	if options == "" {
		return UnarmedDamage, true
	}
	for _, entry := range []string{options, UnarmedDamage + "+" + options} {
		if _, ok := ParseUnarmedEntry(entry); ok {
			return entry, true
		}
	}
	return "", false
}

// ParseUnarmedEntry reads an entry: a base choice followed by "+dex",
// "+bonus" and "+brutal-<effect>", each at most once and in that order. A
// Reckless Attack uses Strength, and only an attack roll is a Brutal Strike.
// "+knock-out" may stand anywhere after a base choice that deals damage.
func ParseUnarmedEntry(entry string) (UnarmedChoice, bool) {
	entry, prey := SplitSuperiorPrey(entry)
	parts := strings.Split(entry, "+")
	c := UnarmedChoice{Base: parts[0]}
	var damage bool
	c.MartialArts, c.Force, damage = UnarmedDamageChoice(c.Base)
	c.Reckless = c.Base == UnarmedRecklessDamage
	switch {
	case damage:
		c.Option = UnarmedDamage
	case slices.Contains([]string{UnarmedGrapple, UnarmedShovePush, UnarmedShoveProne}, c.Base):
		c.Option = c.Base
	default:
		return UnarmedChoice{}, false
	}
	for _, part := range parts[1:] {
		switch {
		// Only damage can reduce a creature to 0 Hit Points.
		case part == KnockOutOption && c.Option == UnarmedDamage && !c.KnockOut:
			c.KnockOut = true
		case c.Grab:
			return UnarmedChoice{}, false
		case part == UnarmedGrab:
			c.Grab = true
		// Hurl Through Hell needs an attack roll, which only damage makes.
		case (part == HurlOption || part == HurlSlotOption) && c.Option == UnarmedDamage && !c.Hurl:
			c.Hurl, c.HurlSlot = true, part == HurlSlotOption
		case part == UnarmedDexterity && !c.Dexterity && !c.Bonus && !c.Flurry && !c.Stun && !c.Palm && c.Brutal == "":
			c.Dexterity = true
		case part == UnarmedBonus && !c.Bonus && !c.Flurry && !c.Stun && !c.Palm && c.Brutal == "":
			c.Bonus = true
		case part == UnarmedFlurry && !c.Bonus && !c.Flurry && !c.Stun && !c.Palm && c.Brutal == "":
			c.Flurry = true
		case part == UnarmedStun && !c.Stun && !c.Palm && c.Brutal == "":
			c.Stun = true
		case part == UnarmedPalm && !c.Stun && !c.Palm && !c.Flurry && c.Brutal == "":
			c.Palm = true
		case c.Flurry && strings.HasPrefix(part, HandPrefix) && len(c.Techniques) < 3:
			technique, ok := ParseTechnique(part)
			if !ok {
				return UnarmedChoice{}, false
			}
			c.Techniques = append(c.Techniques, technique)
		case strings.HasPrefix(part, unarmedBrutal) && c.Brutal == "" && slices.Contains(BrutalStrikeEffects, strings.TrimPrefix(part, unarmedBrutal)):
			c.Brutal = strings.TrimPrefix(part, unarmedBrutal)
		case strings.HasPrefix(part, unarmedBrutal) && c.Brutal != "" && c.Brutal2 == "" && c.Follow == 0 && slices.Contains(BrutalStrikeEffects, strings.TrimPrefix(part, unarmedBrutal)) && strings.TrimPrefix(part, unarmedBrutal) != c.Brutal:
			c.Brutal2 = strings.TrimPrefix(part, unarmedBrutal)
		case (c.Brutal == BrutalForcefulBlow || c.Brutal2 == BrutalForcefulBlow) && c.Follow == 0 && strings.HasPrefix(part, followPrefix):
			n, ok := parseFollow(part)
			if !ok {
				return UnarmedChoice{}, false
			}
			c.Follow = n
		default:
			return UnarmedChoice{}, false
		}
	}
	if c.Grab && (c.Option != UnarmedDamage || c.Bonus || c.Flurry || c.Stun || c.Palm || c.Brutal != "") || c.Reckless && c.Dexterity || c.Brutal != "" && (c.Option != UnarmedDamage || c.Dexterity) || (c.Flurry || c.Stun || c.Palm) && (c.Option != UnarmedDamage || c.Reckless) {
		return UnarmedChoice{}, false
	}
	if prey != "" && c.Option != UnarmedDamage {
		return UnarmedChoice{}, false
	}
	c.SuperiorPrey = prey
	return c, true
}

// UnarmedAttackRoll reports an entry that makes an attack roll.
func UnarmedAttackRoll(entry string) bool {
	c, ok := ParseUnarmedEntry(entry)
	return ok && c.Option == UnarmedDamage
}

// UnarmedModifier is the attack bonus: the ability's modifier (Strength, or
// Dexterity through Martial Arts) plus the Proficiency Bonus. Every creature
// is proficient with its Unarmed Strike.
func UnarmedModifier(sheet *CharacterSheet, ability string) Value {
	label, source := "Strength", "character/ability-modifiers"
	if ability == "dexterity" {
		label, source = "Dexterity (Martial Arts)", "monk/martial-arts"
	}
	return derived(term(label, sheet.Abilities[ability].Modifier.Value, source), term("Proficiency Bonus", sheet.Proficiency.Value, "rules-glossary/unarmed-strike"))
}

// UnarmedDC is 8 plus the ability's modifier plus the Proficiency Bonus: the
// save against a Grapple or Shove, and the DC to escape that grapple.
func UnarmedDC(sheet *CharacterSheet, ability string) int {
	return 8 + UnarmedModifier(sheet, ability).Value
}

// UnarmedDamageAmount is 1 plus the ability's modifier, never below 0.
func UnarmedDamageAmount(sheet *CharacterSheet, ability string) int {
	return max(0, 1+sheet.Abilities[ability].Modifier.Value)
}

// UnarmedSizeAllows reports a target no more than one size larger than the
// attacker. Unknown sizes are an error.
func UnarmedSizeAllows(attacker, target string) (bool, error) {
	a, t := slices.Index(creatureSizes, attacker), slices.Index(creatureSizes, target)
	if a < 0 || t < 0 {
		return false, fmt.Errorf("Clarify both creatures' sizes before a Grapple or Shove.")
	}
	return t-a <= 1, nil
}

// TargetSave is the target's saving throw against a Grapple or Shove. Its
// modifier and total stay on the server.
type TargetSave struct {
	// Ability is the one the target chose, before any die.
	Ability string `json:"ability"`
	Dice    []int  `json:"dice"`
	Mode    string `json:"mode"`
	Outcome string `json:"outcome"`
	// AutomaticFailure names the condition that failed it without a roll.
	AutomaticFailure string     `json:"automatic_failure,omitempty"`
	DisadvantageFrom []string   `json:"disadvantage_from,omitempty"`
	AdvantageFrom    []string   `json:"advantage_from,omitempty"`
	Bless            *BlessRoll `json:"bless,omitempty"`
}

// ResolveTargetSave chooses the target's save and rolls it. modifiers holds its
// trusted "strength" and "dexterity" saving throw modifiers. Edda's ruling for
// the target's choice: the higher modifier, counting Disadvantage as -5, Advantage as +5
// and an automatic failure as lowest; Strength wins a tie.
func ResolveTargetSave(modifiers map[string]int, conditions Conditions, bless string, dc int, dice Dice) (*TargetSave, error) {
	if err := conditions.Validate(); err != nil {
		return nil, err
	}
	score := func(ability string) int {
		n := modifiers[ability]
		if conditions.SaveDisadvantage(ability) != "" {
			n -= 5
		}
		if conditions.SaveAdvantage(ability) != "" {
			n += 5
		}
		if conditions.AutoFailsSave(ability) {
			n -= 100
		}
		return n
	}
	for _, ability := range []string{"strength", "dexterity"} {
		if _, ok := modifiers[ability]; !ok {
			return nil, fmt.Errorf("the target's saving throw modifiers are unknown")
		}
	}
	ability := "strength"
	if score("dexterity") > score("strength") {
		ability = "dexterity"
	}
	return rollTargetSave(ability, modifiers[ability], conditions, bless, dc, dice)
}

// ResolveTargetSaveOf rolls the target's saving throw with ability and its
// trusted modifier, as a Stunning Strike or a redirected hit forces.
func ResolveTargetSaveOf(ability string, modifier int, conditions Conditions, bless string, dc int, dice Dice) (*TargetSave, error) {
	if err := conditions.Validate(); err != nil {
		return nil, err
	}
	return rollTargetSave(ability, modifier, conditions, bless, dc, dice)
}

func rollTargetSave(ability string, modifier int, conditions Conditions, bless string, dc int, dice Dice) (*TargetSave, error) {
	save := &TargetSave{Ability: ability, Dice: []int{}, Mode: "ordinary", Outcome: "failure"}
	if name := conditions.AutoFailCondition(save.Ability); name != "" {
		save.AutomaticFailure = "the target is " + name
		return save, nil
	}
	count := 1
	if reason := conditions.SaveDisadvantage(save.Ability); reason != "" {
		count, save.Mode, save.DisadvantageFrom = 2, "disadvantage", []string{reason}
	}
	if reason := conditions.SaveAdvantage(save.Ability); reason != "" {
		save.AdvantageFrom = []string{reason}
		if count == 2 {
			count, save.Mode = 1, "ordinary" // They cancel.
		} else {
			count, save.Mode = 2, "advantage"
		}
	}
	for range count {
		roll := dice.Intn(20)
		if roll < 0 || roll >= 20 {
			return nil, fmt.Errorf("invalid d20")
		}
		save.Dice = append(save.Dice, roll+1)
	}
	kept := slices.Min(save.Dice)
	if save.Mode == "advantage" {
		kept = slices.Max(save.Dice)
	}
	var err error
	if save.Bless, err = rollBless(bless, dice); err != nil {
		return nil, err
	}
	total := kept + modifier + save.Bless.Bonus()
	change, err := fateSaved(ability, total, dc, dice)
	if err != nil {
		return nil, err
	}
	if total+change >= dc {
		save.Outcome = "success"
	}
	return save, nil
}

// UnarmedReceipt is the player-visible record of one Unarmed Strike.
type UnarmedReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	Option       string `json:"option"`
	TargetID     string `json:"target_id"`
	Target       string `json:"target"`
	// Attack is set for the damage option only.
	Attack *AttackReceipt `json:"attack,omitempty"`
	// DC and Save are set for a Grapple or Shove.
	DC   int         `json:"dc,omitempty"`
	Save *TargetSave `json:"save,omitempty"`
	// Applied reports a hit, or a failed save and its effect.
	Applied bool `json:"applied"`
	// Strikes holds both attack rolls of a Flurry of Blows; Attack is the
	// first. A strike aimed at a creature that is already down is not made.
	Strikes []*AttackReceipt `json:"strikes,omitempty"`
	// Stun, Palm and Focus are set when the choice spent Focus Points.
	Stun *StunningStrikeReceipt `json:"stunning_strike,omitempty"`
	// Techniques are the Open Hand Techniques the Flurry's hits added.
	Techniques []*TechniqueReceipt `json:"techniques,omitempty"`
	Palm       *PalmReceipt        `json:"quivering_palm,omitempty"`
	Focus      *FocusSpend         `json:"focus,omitempty"`
	// Hand is the free hand a grapple now occupies.
	Hand string `json:"hand,omitempty"`
	// Grabbed reports Punch and Grab's grapple after the hit; DC and Save are
	// its saving throw.
	Grabbed   bool     `json:"grabbed,omitempty"`
	Effect    string   `json:"effect"`
	SourceIDs []string `json:"source_ids"`
}
