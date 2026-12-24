package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// A declared saving throw against damage (SRD 5.2.1 PDF pp. 7, 16-17, 29 and
// 51; adapted, see Attribution): one server-declared effect the character
// saves against for half damage. The save is ResolveCheck, so Bless and Danger
// Sense apply there, and the damage goes through the shared damage pipeline.
const (
	SaveDamageResolve = "save-damage-resolve"

	SaveDamageMaxDice = 40

	saveSource       = prefix + "d20-tests/saving-throws"
	saveDamageSource = prefix + "damage/saving-throws-and-damage"
)

var saveDamageDieSides = []int{4, 6, 8, 10, 12}

// PendingSaveDamage is the declared effect waiting for the actor. A client can
// only name it by ID. The other fields are set only for a declaration the
// supported rules accept, and DC only when it is known to the player.
type PendingSaveDamage struct {
	ID         string `json:"id"`
	Ability    string `json:"ability,omitempty"`
	DC         *int   `json:"dc,omitempty"`
	DamageType string `json:"damage_type,omitempty"`
	DiceCount  int    `json:"dice_count,omitempty"`
	DieSides   int    `json:"die_sides,omitempty"`
}

// SaveDamage is the trusted effect and the saver's facts at the moment of the
// save. Nothing here comes from a client.
type SaveDamage struct {
	Ability    string
	DC         int
	DCKnown    bool
	DamageType string
	DiceCount  int
	DieSides   int
	Conditions Conditions
	Bless      string
	// Burst adds the Sphinx of Wonder's Burst of Ingenuity to the save.
	Burst        bool
	SpectralPack bool
	// Survivor is the Monk's standing choice to reroll this save with
	// Disciplined Survivor if it fails (monk_features.go).
	Survivor bool
	// StrokeOfLuck is the Rogue's standing choice to turn this save's d20
	// into a 20 if it fails with a DC the player knows (rogue.go).
	StrokeOfLuck bool
}

// Validate accepts one damage type, rolled with one kind of die, against one
// saving throw for half.
func (s SaveDamage) Validate() error {
	if !slices.Contains(abilityNames, s.Ability) || s.DC < 1 || s.DC > 30 || !ValidDamageType(s.DamageType) || s.DiceCount < 1 || s.DiceCount > SaveDamageMaxDice || !slices.Contains(saveDamageDieSides, s.DieSides) {
		return fmt.Errorf("unsupported saving throw effect")
	}
	return nil
}

// SaveForHalfDamage is the damage of an effect that a save halves: the whole
// roll on a failure and half, rounded down, on a success. With Evasion, for a
// Dexterity save only, a success takes nothing and a failure half. It is part
// of the effect's own arithmetic, so it comes before Resistance.
func SaveForHalfDamage(ability string, rolled int, success, hasEvasion bool) int {
	if hasEvasion && ability == "dexterity" {
		if success {
			return 0
		}
		return rolled / 2
	}
	if success {
		return rolled / 2
	}
	return rolled
}

// EvasionSource is the Monk's or the Rogue's Evasion.
func EvasionSource(sheet *CharacterSheet) string {
	if IsRogueFixture(sheet) {
		return rogueEvasionSource
	}
	return evasionSource
}

// EvasionApplies reports a Dexterity save for half that Evasion changes: the
// sheet has it and its holder is not Incapacitated.
func EvasionApplies(sheet *CharacterSheet, ability string, conditions Conditions) bool {
	return ability == "dexterity" && HasFeature(sheet, FeatureEvasion) && !conditions.IsIncapacitated()
}

// SaveDamageReceipt is the player-visible account of one declared effect.
// SaveDamage is the damage after the save and Evasion; Damage is what the
// character took after Resistance. DC is set only when the player knows it.
type SaveDamageReceipt struct {
	RulesVersion string        `json:"rules_version"`
	Ability      string        `json:"ability"`
	DC           *int          `json:"dc,omitempty"`
	Check        *CheckReceipt `json:"check,omitempty"`
	// AutoFail names the condition that failed the save without a roll.
	AutoFail   string             `json:"auto_fail,omitempty"`
	Outcome    string             `json:"outcome"`
	DamageType string             `json:"damage_type"`
	DieSides   int                `json:"die_sides"`
	Dice       []int              `json:"dice"`
	Rolled     int                `json:"rolled"`
	Evasion    bool               `json:"evasion"`
	SaveDamage int                `json:"save_damage"`
	Resistance *ResistanceReceipt `json:"resistance,omitempty"`
	Damage     int                `json:"damage"`
	HPBefore   int                `json:"hp_before"`
	HPAfter    int                `json:"hp_after"`
	// Indomitable records a failed save the Fighter rerolled.
	Indomitable *IndomitableReroll `json:"indomitable,omitempty"`
	// Inspiration records a Bardic Inspiration die added to the failed save.
	Inspiration *InspirationSpend `json:"bardic_inspiration,omitempty"`
	// OwnLuck records the Fiend Patron's 1d10 added to the failed save.
	OwnLuck *InspirationSpend `json:"dark_ones_own_luck,omitempty"`
	// Fate records Boon of Fate's 2d4 added to the failed save.
	Fate *FateReceipt `json:"improve_fate,omitempty"`
	// Ring records a failed save a Ring of Evasion turned into a success.
	Ring *RingSave `json:"ring,omitempty"`
	// Waiting lists the choices of a failed save whose damage waits for the
	// character (failed_save.go). Damage and HP are unchanged while it waits.
	Waiting []string `json:"waiting,omitempty"`
	// Survivor records a failed save the Monk rerolled with Focus.
	Survivor *SurvivorReroll `json:"survivor,omitempty"`
	// StrokeOfLuck records a failed save whose d20 the Rogue turned into 20.
	StrokeOfLuck *StrokeOfLuck `json:"stroke_of_luck,omitempty"`
	// Concentration is the caster's Constitution save after the damage.
	Concentration *EffectReceipt `json:"concentration,omitempty"`
	// ZeroHP records dropping to 0 HP: Unconscious, or death by massive damage.
	ZeroHP    *ZeroHPReceipt `json:"zero_hp,omitempty"`
	SourceIDs []string       `json:"source_ids"`
}

// ResolveSaveDamage rolls the effect's damage once, then the character's
// saving throw, and derives the damage after the save. It applies no
// Resistance and changes no Hit Points: the damage pipeline does both.
func ResolveSaveDamage(sheet *CharacterSheet, effect SaveDamage, dice Dice) (*SaveDamageReceipt, error) {
	if sheet == nil || dice == nil || sheet.HP.Value <= 0 {
		return nil, fmt.Errorf("conscious or living supported character and dice required")
	}
	if err := effect.Validate(); err != nil {
		return nil, err
	}
	if err := effect.Conditions.Validate(); err != nil {
		return nil, err
	}
	r := &SaveDamageReceipt{RulesVersion: "srd-5.2.1", Ability: effect.Ability, DamageType: effect.DamageType, DieSides: effect.DieSides, Dice: []int{}, HPBefore: sheet.HP.Value, HPAfter: sheet.HP.Value, SourceIDs: []string{saveSource, saveDamageSource}}
	if effect.DCKnown {
		dc := effect.DC
		r.DC = &dc
	}
	for range effect.DiceCount {
		value := dice.Intn(effect.DieSides)
		if value < 0 || value >= effect.DieSides {
			return nil, fmt.Errorf("invalid damage die")
		}
		r.Dice = append(r.Dice, value+1)
		r.Rolled += value + 1
	}
	success := false
	if name := effect.Conditions.AutoFailCondition(effect.Ability); name != "" {
		r.AutoFail = name
		r.SourceIDs = append(r.SourceIDs, prefix+"rules-glossary/"+strings.ToLower(name))
	} else {
		conditions := effect.Conditions
		resolution, err := ResolveCheck(sheet, Check{Kind: SavingThrow, Ability: effect.Ability, Bless: effect.Bless, Burst: effect.Burst, SpectralPack: effect.SpectralPack, Conditions: &conditions}, Difficulty{Value: effect.DC, PlayerKnown: effect.DCKnown, OutcomeKnown: true}, dice)
		if err != nil {
			return nil, err
		}
		check := resolution.PlayerReceipt()
		r.Check, success = &check, resolution.Success()
		r.SourceIDs = append(r.SourceIDs, check.SourceIDs...)
		if !success && effect.Survivor {
			reroll, rerolled, ok, err := rerollSurvivor(sheet, effect, conditions, r.Check.Luck != nil, dice)
			if err != nil {
				return nil, err
			}
			reroll.Original = *r.Check
			r.Survivor, r.Check, success = reroll, rerolled, ok
			r.SourceIDs = append(r.SourceIDs, survivorSource)
		}
		if !success && effect.StrokeOfLuck {
			if reason := StrokeOfLuckReason(sheet, effect.DCKnown); reason != "" {
				return nil, fmt.Errorf("%s", reason)
			}
			luck := &StrokeOfLuck{Original: *r.Check, SourceIDs: []string{strokeOfLuckSource}}
			r.StrokeOfLuck = luck
			r.Check, success = strokeOfLuck(r.Check, effect.DC)
			r.SourceIDs = append(r.SourceIDs, strokeOfLuckSource)
		}
	}
	r.Outcome = "failure"
	if success {
		r.Outcome = "success"
	}
	r.Evasion = EvasionApplies(sheet, effect.Ability, effect.Conditions)
	if r.Evasion {
		r.SourceIDs = append(r.SourceIDs, EvasionSource(sheet))
	}
	r.SaveDamage = SaveForHalfDamage(effect.Ability, r.Rolled, success, r.Evasion)
	r.Damage = r.SaveDamage
	return r, nil
}

// SaveDamageNote describes how the save turned the roll into damage.
func (r *SaveDamageReceipt) SaveDamageNote() string {
	switch {
	case r.Evasion && r.Outcome == "success":
		return "Evasion: a success takes no damage."
	case r.Evasion:
		return fmt.Sprintf("Evasion: a failure takes half, %d.", r.SaveDamage)
	case r.Outcome == "success":
		return fmt.Sprintf("A success takes half, %d, rounded down.", r.SaveDamage)
	}
	return fmt.Sprintf("A failure takes all %d.", r.SaveDamage)
}

// Narrative is the saved account of the effect for the named character.
func (r *SaveDamageReceipt) Narrative(name string) string {
	var b strings.Builder
	ability := damageLabel(r.Ability)
	dice := make([]string, len(r.Dice))
	for i, value := range r.Dice {
		dice[i] = fmt.Sprint(value)
	}
	fmt.Fprintf(&b, "%s makes a %s saving throw against %dd%d %s damage (%s) = %d.", name, ability, len(r.Dice), r.DieSides, damageLabel(r.DamageType), strings.Join(dice, ", "), r.Rolled)
	switch {
	case r.Check == nil:
		fmt.Fprintf(&b, " %s: the save fails without a roll.", r.AutoFail)
	default:
		rolled := make([]string, len(r.Check.Dice))
		for i, die := range r.Check.Dice {
			rolled[i] = fmt.Sprint(die.Value)
		}
		roll := "d20 " + rolled[0]
		if r.Check.Mode != "ordinary" {
			roll = fmt.Sprintf("%s, d20 %s", r.Check.Mode, strings.Join(rolled, " and "))
		}
		fmt.Fprintf(&b, " Saving throw total %d (%s)", r.Check.Total, roll)
		if r.DC != nil {
			fmt.Fprintf(&b, " against DC %d", *r.DC)
		}
		fmt.Fprintf(&b, ": %s.", r.Outcome)
		for _, source := range r.Check.AdvantageFrom {
			fmt.Fprintf(&b, " Advantage from %s.", source)
		}
		if r.Check.Burst > 0 {
			fmt.Fprintf(&b, " Burst of Ingenuity added %d.", r.Check.Burst)
		}
		if r.Check.Bless != nil {
			fmt.Fprintf(&b, " Bless added %d (1d4).", r.Check.Bless.Die)
		}
		b.WriteString(r.Indomitable.IndomitableNote(r.Check))
		if i := r.Inspiration; i != nil {
			fmt.Fprintf(&b, " Bardic Inspiration: the d%d rolls %d and is expended; the failed save (total %d) becomes %d.", i.Die, i.Roll, i.Original, i.Total)
		}
		if l := r.OwnLuck; l != nil {
			fmt.Fprintf(&b, " Dark One's Own Luck: the d10 rolls %d; the failed save (total %d) becomes %d.", l.Roll, l.Original, l.Total)
		}
		b.WriteString(r.Fate.Note())
		b.WriteString(r.Ring.Note(r.Check.Total))
		if l := r.StrokeOfLuck; l != nil {
			fmt.Fprintf(&b, " Stroke of Luck: the failed save (total %d) counts its d20 as 20, for a total of %d.", l.Original.Total, r.Check.Total)
		}
		if s := r.Survivor; s != nil {
			fmt.Fprintf(&b, " Disciplined Survivor: the failed save (total %d) is rerolled; the new roll (total %d) stands. Focus Points %d to %d.", s.Original.Total, r.Check.Total, s.FocusBefore, s.FocusAfter)
		}
	}
	if len(r.Waiting) > 0 {
		labels := make([]string, len(r.Waiting))
		for i, choice := range r.Waiting {
			labels[i] = FailedSaveLabel(choice)
		}
		fmt.Fprintf(&b, " No damage yet: choose %s.", strings.Join(labels, ", or "))
		return b.String()
	}
	b.WriteString(" " + r.SaveDamageNote())
	b.WriteString(ResistanceNote(r.Resistance))
	fmt.Fprintf(&b, " %s takes %d %s damage; HP %d to %d.", name, r.Damage, damageLabel(r.DamageType), r.HPBefore, r.HPAfter)
	if r.Concentration != nil {
		b.WriteString(" " + r.Concentration.Reason)
	}
	if r.ZeroHP != nil {
		b.WriteString(" " + r.ZeroHP.Reason)
	}
	return b.String()
}
